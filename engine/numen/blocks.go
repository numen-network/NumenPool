package numen

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/numen-network/numen-pool/engine"
)

func (e *Engine) StartBlockTracker() {
	e.blocksOnce.Do(func() {
		if e.blocks == nil {
			return
		}
		if e.ledger != nil {
			go e.rewardProbeLoop()
			if e.ledger.payouts != nil {
				e.ledger.mu.Lock()
				e.ledger.payouts.startPoolClock(time.Now())
				e.ledger.mu.Unlock()
				go e.payoutLoop()
			}
		}
		go func() {
			var lastErr time.Time
			for {
				if err := e.reconcileBlocks(); err != nil {
					if lastErr.IsZero() || time.Since(lastErr) > time.Minute {
						log.Warn("block reconciliation: ", err)
						lastErr = time.Now()
					}
				} else {
					lastErr = time.Time{}
				}
				if e.blocks.hasPending() {
					time.Sleep(5 * time.Second)
				} else {
					time.Sleep(15 * time.Second)
				}
			}
		}()
		go func() {
			for {
				if err := e.captureRewardEvidence(); err != nil {
					log.Debug("reward evidence: ", err)
				}
				e.reconcileAccounting()
				time.Sleep(15 * time.Second)
			}
		}()
	})
}
func (e *Engine) BlockStatus() engine.BlockStats {
	if e.blocks == nil {
		return engine.BlockStats{Status: "degraded", Blocks: []engine.BlockView{}}
	}
	stats := e.blocks.stats()
	if s := e.ledger; s != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		efforts := e.blockEfforts()
		for i := range stats.Blocks {
			b := &stats.Blocks[i]
			if v, ok := efforts[b.ID]; ok {
				b.EffortPercent = &v
				b.LuckPercent = blockLuck(v)
			}
			if r, ok := s.records[b.Hash]; ok {
				b.Accounting = "preview"
				b.RewardAtomic = r.RewardAtomic
				b.SubsidyAtomic = r.SubsidyAtomic
				b.NativeFeeAtomic = r.NativeFeeAtomic
				if p, ok := s.policyFor(r.PolicyID); ok {
					b.RewardMode = p.Mode
				}
			} else if _, ok := s.reviewed[b.Hash]; ok {
				b.Accounting = "review"
			} else if b.Status == "finalized" {
				b.Accounting = "pending"
			}
		}
	}
	return stats
}
func (e *Engine) verifyChainIdentity(ctx context.Context) error {
	var genesis string
	if err := e.payoutRPC(ctx).call(ctx, "chain_getBlockHash", []any{0}, &genesis); err != nil {
		return err
	}
	g, ok := decode32(genesis)
	if !ok || g != e.genesis {
		return errors.New("node is on the wrong chain")
	}
	return nil
}
func (e *Engine) reconcileBlocks() (retErr error) {
	if e.blocks == nil {
		return errors.New("block store unavailable")
	}
	pending := e.blocks.pendingBatch(16)
	var probeReady bool
	var bestHeight, finalHeight uint64
	e.blocks.health("checking", 0)
	defer func() {
		status := "available"
		if retErr != nil {
			status = "degraded"
		}
		e.blocks.finishProbe(status, probeReady, bestHeight, finalHeight)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if err := e.verifyChainIdentity(ctx); err != nil {
		return err
	}
	var finalizedHash, bestHash string
	if err := e.rpc.call(ctx, "chain_getFinalizedHead", []any{}, &finalizedHash); err != nil {
		return err
	}
	finalized, err := e.rpc.header(ctx, finalizedHash)
	if err != nil {
		return err
	}
	finalHeight, err = finalized.height()
	if err != nil {
		return err
	}
	if err = e.rpc.call(ctx, "chain_getBlockHash", []any{}, &bestHash); err != nil {
		return err
	}
	best, err := e.rpc.header(ctx, bestHash)
	if err != nil {
		return err
	}
	bestHeight, err = best.height()
	if err != nil {
		return err
	}
	if bestHeight < finalHeight {
		return errors.New("best height below finality")
	}
	// The node's canonical-by-height lookup must agree with the sampled finality
	// anchor. Never infer finality from a mining submit response.
	var canonicalFinal string
	if err = e.rpc.call(ctx, "chain_getBlockHash", []any{finalHeight}, &canonicalFinal); err != nil {
		return err
	}
	if !strings.EqualFold(canonicalFinal, finalizedHash) {
		return errors.New("finalized anchor not canonical")
	}
	if err = validatePowLayout(finalized); err != nil {
		return err
	}
	if err = validatePowLayout(best); err != nil {
		return err
	}
	probeReady = true
	for _, c := range pending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = e.reconcileCandidate(ctx, c, bestHeight, finalHeight); err != nil {
			retErr = err // preserve existing state on failed or pruned lookup
			continue
		}
	}
	return retErr
}

func (e *Engine) reconcileCandidate(ctx context.Context, c blockRecord, bestHeight, finalHeight uint64) error {
	// Resolve historic parent height without ever using a current-height guess.
	height := c.Height
	if height == 0 {
		parent, err := e.rpc.header(ctx, c.Parent)
		if err != nil {
			return err
		}
		n, err := parent.height()
		if err != nil || n >= uint64(^uint32(0)) {
			return fmt.Errorf("invalid candidate parent height")
		}
		height = n + 1
	}
	now := time.Now().Unix()
	if bestHeight < height {
		return e.blocks.observe(c.ID, "pending", "", height, now)
	}
	var hash string
	if err := e.rpc.call(ctx, "chain_getBlockHash", []any{height}, &hash); err != nil {
		return err
	}
	x, ok := decode32(hash)
	if !ok {
		return errors.New("invalid canonical block hash")
	}
	hash = "0x" + x
	h, err := e.rpc.header(ctx, hash)
	if err != nil {
		return err
	}
	n, err := h.height()
	if err != nil || n != height {
		return errors.New("canonical header height mismatch")
	}
	matches, err := matchCandidate(h, c, e.blocks.account)
	if err != nil {
		return err
	}
	if matches {
		status := "canonical"
		if finalHeight >= height {
			status = "finalized"
		}
		if err = e.blocks.observe(c.ID, status, hash, height, now); err != nil {
			return err
		}
		if status == "finalized" {
			log.Infof("Numen candidate finalized: height=%d hash=%s", height, hash)
		}
	} else if finalHeight >= height {
		// This may be a rejected submission that never entered the best chain.
		// Do not present it as an imported orphan or associate the competing hash.
		if err = e.blocks.observe(c.ID, "not_canonical", "", height, now); err != nil {
			return err
		}
		log.Infof("Numen candidate did not become canonical at finalized height %d", height)
	} else {
		// A best-chain reorg is provisional until finality. Retain the candidate.
		if err = e.blocks.observe(c.ID, "pending", "", height, now); err != nil {
			return err
		}
	}
	return nil
}
