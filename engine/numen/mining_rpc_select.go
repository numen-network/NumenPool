package numen

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Called only under miningRefreshMu. Payments retain their original RPC.
func (e *Engine) selectMiningTask(ctx context.Context) (string, task, rpcClient, error) {
	primary := e.rpc
	endpoints := miningFallbacks()
	if len(endpoints) == 0 {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		head, t, err := primary.fetchMiningTask(attempt)
		if err == nil && !e.validMiningTask(t) {
			err = errors.New("invalid primary mining task")
		}
		return head, t, primary, err
	}
	genesis := "0x" + strings.TrimPrefix(e.genesis, "0x")
	fetch := func(r rpcClient) (string, task, uint64, error) {
		attempt, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		height, err := r.validateMiningEndpoint(attempt, genesis, e.miningTrustedHeight)
		if err != nil {
			return "", task{}, 0, err
		}
		head, t, err := r.fetchMiningTask(attempt)
		if err != nil {
			return "", task{}, 0, err
		}
		if !e.validMiningTask(t) {
			return "", task{}, 0, errors.New("invalid mining task")
		}
		h, err := miningHeadHeight(attempt, r, head)
		if err != nil || h < height || h < e.miningTrustedHeight {
			return "", task{}, 0, errors.New("untrusted mining height")
		}
		return head, t, h, nil
	}
	accept := func(r rpcClient, head string, t task, h uint64) (string, task, rpcClient, error) {
		e.miningActiveURL = r.url
		e.miningTrustedHeight = h
		e.miningHeightKnown = true
		if r.url == primary.url {
			e.miningPrimaryHealthySince = time.Time{}
		}
		return head, t, r, nil
	}
	// While the primary is failing, do not stall every healthy backup poll.
	// Never bypass preflight and only reuse an endpoint still configured.
	if e.miningHeightKnown && e.miningActiveURL != "" && e.miningActiveURL != primary.url && time.Now().Before(e.miningNextPrimaryCheck) {
		for _, u := range endpoints {
			if u == e.miningActiveURL {
				backup := newRPC(u)
				if bh, bt, height, err := fetch(backup); err == nil {
					return accept(backup, bh, bt, height)
				}
				break
			}
		}
	}
	head, t, h, err := fetch(primary)
	now := time.Now()
	e.miningNextPrimaryCheck = time.Time{}
	if err != nil && !errors.Is(err, errHeadChanged) {
		e.miningNextPrimaryCheck = now.Add(5 * time.Second)
	}
	if err == nil {
		if e.miningActiveURL == "" || e.miningActiveURL == primary.url {
			return accept(primary, head, t, h)
		}
		if e.miningPrimaryHealthySince.IsZero() {
			e.miningPrimaryHealthySince = now
		}
		if now.Sub(e.miningPrimaryHealthySince) >= 30*time.Second {
			return accept(primary, head, t, h)
		}
	} else {
		e.miningPrimaryHealthySince = time.Time{}
	}
	if !e.miningHeightKnown {
		return "", task{}, primary, err
	}
	// Prefer the currently working backup, avoiding unnecessary job churn.
	ordered := make([]string, 0, len(endpoints))
	for _, u := range endpoints {
		if u == e.miningActiveURL && u != primary.url {
			ordered = append(ordered, u)
		}
	}
	for _, u := range endpoints {
		if u != e.miningActiveURL && u != primary.url {
			ordered = append(ordered, u)
		}
	}
	for _, u := range ordered {
		if ctx.Err() != nil {
			break
		}
		backup := newRPC(u)
		bh, bt, bheight, be := fetch(backup)
		if be == nil {
			return accept(backup, bh, bt, bheight)
		}
	}
	// A healthy primary is preferable to stopping mining when all backups fail.
	if err == nil {
		return accept(primary, head, t, h)
	}
	return "", task{}, primary, err
}

func (e *Engine) validMiningTask(t task) bool {
	_, a := decode32(t.PreHash)
	_, b := parseDiff(t.Difficulty)
	return a && b && t.Miner == e.poolAddress && t.Protocol == "poscan-v1"
}

func miningHeadHeight(ctx context.Context, r rpcClient, head string) (uint64, error) {
	var h rpcHeader
	if err := r.callOnce(ctx, "chain_getHeader", []any{head}, &h, 65536); err != nil {
		return 0, err
	}
	actual, err := h.hash()
	if err != nil || !strings.EqualFold(actual, head) {
		return 0, errors.New("mining header hash mismatch")
	}
	return h.height()
}
