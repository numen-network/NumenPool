package numen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/numen-network/numen-pool/internal/numenpayout"
)

// Socket-only signer client. It neither reads a key nor exposes a signing API.
func signPayout(ctx context.Context, socket string, req numenpayout.Request) ([]byte, error) {
	st, err := os.Lstat(socket)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeSocket == 0 || (st.Mode().Perm()&0077 != 0 && !(socket == "/run/numen-signer/signer.sock" && st.Mode().Perm() == 0660)) {
		return nil, errors.New("signer socket must be private")
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	b, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", "http://signer/sign", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("signer refused payout (HTTP %d)", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 131073))
	if err != nil || len(raw) > 131072 {
		return nil, errors.New("signer response too large")
	}
	var reply numenpayout.Response
	if err = json.Unmarshal(raw, &reply); err != nil {
		return nil, err
	}
	signed, err := strictHex(reply.Extrinsic)
	if err != nil {
		return nil, err
	}
	if err = req.Verify(signed); err != nil {
		return nil, err
	}
	return signed, nil
}
func maxAmount(a, b *big.Int) *big.Int {
	if a.Cmp(b) > 0 {
		return a
	}
	return b
}
func (s *rewardLedger) externalDebt() (*big.Int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	balances, _, held := s.availableLocked()
	debt := new(big.Int)
	for _, m := range []map[string]*big.Int{balances, held} {
		for addr, n := range m {
			if n.Sign() < 0 {
				return nil, errors.New("negative ledger balance")
			}
			if addr != s.policy.RewardAddress {
				debt.Add(debt, n)
			}
		}
	}
	return debt, nil
}
func (e *Engine) preparePayout(ctx context.Context, recipients []numenpayout.Recipient) (payoutIntent, error) {
	var empty payoutIntent
	if err := e.verifyChainIdentity(ctx); err != nil {
		return empty, err
	}
	final, err := e.chainPoint(ctx, true)
	if err != nil {
		return empty, err
	}
	best, err := e.chainPoint(ctx, false)
	if err != nil {
		return empty, err
	}
	if best.Height < final.Height || best.Height-final.Height > numenpayout.EraPeriod/4 {
		return empty, errors.New("finality lag too large for mortal payout")
	}
	rt, meta, err := e.metadataAt(ctx, final.Hash)
	if err != nil {
		return empty, err
	}
	var current runtimeIdentity
	if err = e.payoutRPC(ctx).call(ctx, "state_getRuntimeVersion", []any{best.Hash}, &current); err != nil || current != rt {
		return empty, errors.New("best runtime differs from finalized runtime")
	}
	nonce, free, err := e.accountAt(ctx, final.Hash, meta)
	if err != nil {
		return empty, err
	}
	pendingNonce, err := e.nextNonce(ctx)
	if err != nil || pendingNonce != nonce {
		return empty, errors.New("pool wallet has unfinalized or external transactions")
	}
	bestNonce, bestFree, err := e.accountAt(ctx, best.Hash, meta)
	if err != nil || bestNonce != nonce {
		return empty, errors.New("best account nonce differs")
	}
	if bestFree.Cmp(free) < 0 {
		free = bestFree
	}
	req := numenpayout.Request{Genesis: "0x" + e.genesis, Sender: e.poolAddress, SpecVersion: rt.SpecVersion, TransactionVersion: rt.TransactionVersion, BirthHash: final.Hash, BirthHeight: final.Height, Nonce: nonce, Recipients: recipients}
	total, err := req.Validate()
	if err != nil {
		return empty, err
	}
	p := e.ledger.payouts
	if total.Cmp(p.maxBatch) > 0 {
		return empty, errors.New("payout exceeds batch limit")
	}
	// Reserve plus the configured maximum fee must stay spendable even if
	// the fee estimate changes slightly. Actual dispatch still uses keep_alive.
	debt, err := e.ledger.externalDebt()
	if err != nil {
		return empty, err
	}
	required := new(big.Int).Add(maxAmount(total, debt), p.reserve)
	required.Add(required, p.maxFee)
	if free.Cmp(required) < 0 {
		return empty, errors.New("insufficient free balance including reserve and fee cap")
	}
	if err = validatePayoutCall(meta, req); err != nil {
		return empty, err
	}
	sign := signPayout
	if e.payoutSign != nil {
		sign = e.payoutSign
	}
	signed, err := sign(ctx, p.options.SignerSocket, req)
	if err != nil {
		return empty, err
	}
	raw := numenpayout.Hex(signed)
	fee, err := e.preflightPayout(ctx, raw, best.Hash)
	if err != nil {
		return empty, err
	}
	if fee.Cmp(p.maxFee) > 0 {
		return empty, errors.New("estimated payout fee exceeds cap")
	}
	// Strict cap and nonce checked again on the latest best point before any
	// transmission; a side transaction from this wallet always blocks new work.
	return payoutIntent{Request: req, Extrinsic: raw, Hash: hashHex(signed), FeeAtomic: fee.String(), MetadataHash: hashHex(meta)}, nil
}
func (e *Engine) submitPending(ctx context.Context, i payoutItem) error {
	s := e.ledger
	p := s.payouts
	if !p.enabled || restorePaymentHold() {
		return nil
	}
	if i.Intent.Mode == "" {
		return nil
	} // pre-upgrade intents: receipt/expiry reconciliation only
	s.mu.Lock()
	_, modeErr := p.modeState(s)
	s.mu.Unlock()
	if modeErr != nil {
		return modeErr
	}

	best, err := e.chainPoint(ctx, false)
	if err != nil {
		return err
	}
	r := i.Intent.Request
	if err := validateBroadcastIntent(i.Intent); err != nil {
		return err
	}
	actual, err := best.Header.hash()
	if err != nil || actual != best.Hash {
		return errors.New("unverified payout best header")
	}
	if best.Height >= r.BirthHeight+numenpayout.EraPeriod {
		return nil
	}
	if best.Height < r.BirthHeight {
		return errors.New("node best height regressed below payout birth")
	}
	// Verify birth anchor and current runtime again. During runtime change or
	// nonce advancement, do not broadcast; finality scanning still runs.
	var birth string
	if err = e.payoutRPC(ctx).call(ctx, "chain_getBlockHash", []any{r.BirthHeight}, &birth); err != nil || birth != r.BirthHash {
		return errors.New("payout birth anchor changed")
	}
	active, meta, err := e.metadataAt(ctx, best.Hash)
	if err != nil {
		return err
	}
	if !matchesPayoutRuntime(active, r) {
		return errors.New("stored payout runtime changed; reconcile before rebroadcast")
	}
	if err = p.verifyStoredIntent(i, meta); err != nil {
		return err
	}
	nonce, free, err := e.accountAt(ctx, best.Hash, meta)
	if err != nil {
		return err
	}
	if nonce != r.Nonce {
		return errors.New("signed payout wallet nonce no longer current")
	}
	total, _ := r.Validate()
	debt, err := e.ledger.externalDebt()
	if err != nil {
		return err
	}
	required := new(big.Int).Add(maxAmount(total, debt), p.reserve)
	required.Add(required, p.maxFee)
	if free.Cmp(required) < 0 {
		return errors.New("payout balance reserve not met")
	}
	// When already in mempool a dry-run still simulates against chain state.
	fee, err := e.preflightPayout(ctx, i.Intent.Extrinsic, best.Hash)
	if err != nil {
		return err
	}
	if fee.Cmp(p.maxFee) > 0 {
		return errors.New("payout fee exceeds cap")
	}
	i.Progress.LastAttempt = time.Now().Unix()
	s.mu.Lock()
	err = p.update(i)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	// RPC receipt is never a balance debit. Lost/duplicate/timeout response
	// leaves the same signed intent pending, never creates another nonce/batch.
	if err = broadcastStoredPayout(ctx, e.payoutRPC(ctx), i.Intent); err != nil {
		return err
	}
	log.Infof("Numen payout batch %s submitted; mode=%s recipients=%d amount_atomic=%s; awaiting finalized receipt", i.ID, i.Intent.Mode, len(r.Recipients), total.String())
	return nil
}

type rpcSignedBlock struct {
	Block struct {
		Header     rpcHeader `json:"header"`
		Extrinsics []string  `json:"extrinsics"`
	} `json:"block"`
}

func (e *Engine) scanPayout(ctx context.Context, i payoutItem, final chainPoint) (payoutItem, error) {
	s := e.ledger
	p := s.payouts
	r := i.Intent.Request
	backup := e.payoutRPC(ctx).url != e.rpc.url
	if err := validateBroadcastIntent(i.Intent); err != nil {
		return i, err
	}
	actualFinal, err := final.Header.hash()
	if err != nil || actualFinal != final.Hash {
		return i, errors.New("unverified payout final header")
	}
	var birth string
	if err := e.payoutRPC(ctx).call(ctx, "chain_getBlockHash", []any{r.BirthHeight}, &birth); err != nil || birth != r.BirthHash {
		return i, errors.New("payout scan birth anchor mismatch")
	}
	death := r.BirthHeight + numenpayout.EraPeriod
	end := min(final.Height, death-1)
	// Each successful block lookup advances a monotonic cursor. Failure or
	// pruning holds the reservation; expiry alone never releases a balance.
	limit := min(end+1, i.Progress.NextHeight+8)
	if backup {
		limit = end + 1
	} // inspect the bounded 64-block era without persisting negative evidence

	for i.Progress.NextHeight < limit {
		height := i.Progress.NextHeight
		var hash string
		if err := e.payoutRPC(ctx).call(ctx, "chain_getBlockHash", []any{height}, &hash); err != nil {
			return i, err
		}
		if _, ok := decode32(hash); !ok {
			return i, errors.New("invalid payout scan block hash")
		}
		var b rpcSignedBlock
		if err := e.payoutRPC(ctx).callLimited(ctx, "chain_getBlock", []any{hash}, &b, 16<<20); err != nil {
			return i, err
		}
		actual, err := b.Block.Header.hash()
		n, nerr := b.Block.Header.height()
		if err != nil || nerr != nil || actual != hash || n != height || b.Block.Extrinsics == nil {
			return i, errors.New("unverified payout scan block")
		}
		found := -1
		for ix, x := range b.Block.Extrinsics {
			raw, err := strictHex(x)
			if err != nil {
				return i, err
			}
			if hashHex(raw) == i.Intent.Hash {
				if found != -1 || x != i.Intent.Extrinsic {
					return i, errors.New("ambiguous payout extrinsic")
				}
				found = ix
			}
		}
		if found >= 0 {
			rt, meta, err := e.metadataAt(ctx, b.Block.Header.ParentHash)
			if err != nil {
				return i, err
			}
			if !matchesPayoutRuntime(rt, r) {
				return i, errors.New("finalized payout runtime mismatch")
			}
			var rawEvents string
			if err = e.payoutRPC(ctx).callLimited(ctx, "state_getStorage", []any{systemEventsKey, hash}, &rawEvents, evidenceRPCBytes); err != nil {
				return i, err
			}
			ev, err := strictHex(rawEvents)
			if err != nil {
				return i, err
			}
			if err = verifyPayoutEvents(meta, ev, uint32(found), r); err != nil {
				// A finalized but unsuccessful or ambiguous batch is quarantined.
				// No automatic retry with a new nonce, and no recipient marked paid.
				i.Progress.State = "review"
				s.mu.Lock()
				saveErr := p.update(i)
				s.mu.Unlock()
				if saveErr != nil {
					return i, saveErr
				}
				return i, fmt.Errorf("finalized payout requires operator review: %w", err)
			}
			receipt := payoutReceipt{Genesis: r.Genesis, ID: i.ID, BlockHash: hash, Height: height, ExtrinsicIndex: uint32(found), ExtrinsicHash: i.Intent.Hash, Runtime: rt, Metadata: numenpayout.Hex(meta), Events: rawEvents}
			i.Progress.NextHeight = height + 1
			i.Progress.PaidAt = blockPaidAt(b.Block.Extrinsics, meta)
			s.mu.Lock()
			updated, err := p.receipt(i, receipt)
			s.mu.Unlock()
			if err == nil {
				log.Infof("Numen payout batch %s finalized at %d; mode=%s recipients=%d", i.ID, height, i.Intent.Mode, len(r.Recipients))
			}
			return updated, err
		}
		i.Progress.NextHeight++
		if backup {
			continue
		}
		// Persist each complete inspected block. A crash cannot skip a receipt.
		s.mu.Lock()
		err = p.update(i)
		s.mu.Unlock()
		if err != nil {
			return i, err
		}
	}
	if !backup && i.Progress.NextHeight == death && final.Height >= death {
		_, meta, err := e.metadataAt(ctx, final.Hash)
		if err != nil {
			return i, err
		}
		nonce, _, err := e.accountAt(ctx, final.Hash, meta)
		if err != nil {
			return i, err
		}
		if nonce == r.Nonce {
			i.Progress.State = "expired"
		} else {
			i.Progress.State = "review"
		}
		s.mu.Lock()
		err = p.update(i)
		s.mu.Unlock()
		if err != nil {
			return i, err
		}
		if i.Progress.State == "review" {
			return i, errors.New("expired payout nonce advanced without exact receipt; review required")
		}
	}
	return i, nil
}
func restorePaymentHold() bool {
	_, err := os.Lstat("/var/lib/numen-pool/restore-payment-hold")
	return !os.IsNotExist(err)
}

func (e *Engine) payoutTick() error {
	s := e.ledger
	p := s.payouts
	if p == nil {
		return nil
	}
	s.mu.Lock()
	if p.fault {
		p.status = "review"
		s.mu.Unlock()
		return errors.New("payout persistence fault")
	}
	item := p.pending()
	enabled := p.enabled && !restorePaymentHold()
	if item != nil && item.Progress.State == "review" {
		p.status = "review"
		s.mu.Unlock()
		return nil
	}
	if item == nil && restorePaymentHold() {
		p.status = "review"
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		return e.reconcileRestore(ctx)
	}
	if item == nil && !enabled {
		p.status = "disabled"
		if restorePaymentHold() {
			p.status = "review"
		}
		s.mu.Unlock()
		return nil
	}
	if item == nil && (s.probe.stale(time.Now().Unix()) || s.probe.Status != "ready" || !s.probe.PayoutCallReady || s.status != "preview") {
		p.status = "checking"
		s.mu.Unlock()
		return nil
	}
	var plan payoutPlan
	if item == nil {
		var err error
		plan, err = p.selectPlan(s, time.Now())
		if err != nil {
			if errors.Is(err, errPayoutAttribution) {
				p.status = "review"
			} else {
				p.status = "degraded"
			}
			s.mu.Unlock()
			return err
		}
		if len(plan.recipients) == 0 {
			p.status = "ready"
			s.mu.Unlock()
			return nil
		}
	}
	p.status = "checking"
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	selected, selectErr := e.selectPayoutRPC(ctx, item != nil)
	if selectErr != nil {
		return selectErr
	}
	ctx = selected
	if err := e.verifyChainIdentity(ctx); err != nil {
		return err
	}
	if item != nil {
		final, err := e.chainPoint(ctx, true)
		if err != nil {
			return err
		}
		i, err := e.scanPayout(ctx, *item, final)
		if err != nil {
			return err
		}
		if i.Progress.State != "pending" {
			return nil
		}
		if e.payoutRPC(ctx).url != e.rpc.url {
			i = *item
		} // never persist a backup-only negative scan cursor
		if enabled && i.Intent.Mode != "" && (i.Progress.LastAttempt == 0 || time.Since(time.Unix(i.Progress.LastAttempt, 0)) >= time.Minute) {
			if err = e.submitPending(ctx, i); err != nil {
				return err
			}
		}
		s.mu.Lock()
		p.status = "pending"
		s.mu.Unlock()
		return nil
	}
	intent, err := e.preparePayout(ctx, plan.recipients)
	if err != nil {
		return err
	}
	intent.Daily = plan.daily
	intent.Mode, intent.SoloBlock, intent.CreatedAt, intent.PoolCutoff = plan.mode, plan.block, plan.createdAt, plan.poolCutoff
	s.mu.Lock()
	// Accounting may advance but cannot debit while the single payout worker
	// is constructing an intent. Recheck available balances before committing.
	available, _, _ := s.availableLocked()
	for _, r := range intent.Request.Recipients {
		v, _ := amount(r.AmountAtomic, 128)
		if available[r.Address] == nil || available[r.Address].Cmp(v) < 0 {
			s.mu.Unlock()
			return errors.New("payout balance changed")
		}
	}
	i, err := p.commit(s, intent)
	if err == nil {
		p.status = "pending"
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return e.submitPending(ctx, i)
}
func (e *Engine) payoutLoop() {
	var last string
	for {
		err := e.payoutTick()
		s := e.ledger
		s.mu.Lock()
		p := s.payouts
		if err != nil {
			if errors.Is(err, errPayoutAttribution) || p.fault || p.pending() != nil && p.pending().Progress.State == "review" {
				p.status = "review"
			} else {
				p.status = "degraded"
			}
		}
		// Poll per-block SOLO maturity independently of the POOL interval.
		// The shared account has one nonce stream, so an unresolved transfer
		// always takes priority over signing a new transaction.
		interval := 15 * time.Second
		if p.pending() == nil && p.enabled {
			now := time.Now()
			if p.dailyMinimum != nil {
				if until := time.Unix(utcDay(now.Unix())+86400, 0).Sub(now); until > 0 && until < interval {
					interval = until
				}
			}
			if until := p.nextPoolBoundary(now).Sub(now); until > 0 && until < interval {
				interval = until
			}
		}
		s.mu.Unlock()
		if err != nil {
			if err.Error() != last {
				log.Warn("Numen payouts: ", err)
				last = err.Error()
			}
		} else {
			last = ""
		}
		time.Sleep(interval)
	}
}
