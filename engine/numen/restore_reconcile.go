package numen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// A dedicated payout wallet must have a complete successful nonce history.
// Unknown transactions, account resets and failed dispatches require review.
func completeRestoreNonces(items map[string]payoutItem, nonce uint32) error {
	seen := make(map[uint32]bool)
	for _, i := range items {
		switch i.Progress.State {
		case "expired":
			continue
		case "paid":
			n := i.Intent.Request.Nonce
			if n >= nonce || seen[n] {
				return errors.New("inconsistent historical payout nonce")
			}
			seen[n] = true
		default:
			return errors.New("unresolved historical payout")
		}
	}
	if uint64(len(seen)) != uint64(nonce) {
		return errors.New("historical wallet nonce gap: payment hold retained")
	}
	return nil
}

func (e *Engine) reconcileRestore(ctx context.Context) error {
	if err := e.verifyChainIdentity(ctx); err != nil {
		return err
	}
	final, err := e.payoutEndpoint(ctx, e.rpc, e.payoutTrustedFinal)
	if err != nil {
		return err
	}
	_, meta, err := e.metadataAt(ctx, final.Hash)
	if err != nil {
		return err
	}
	nonce, free, err := e.accountAt(ctx, final.Hash, meta)
	if err != nil {
		return err
	}
	if free.Sign() <= 0 {
		return errors.New("restore wallet must exist and be funded")
	}
	next, err := e.nextNonce(ctx)
	if err != nil || next != nonce {
		return errors.New("wallet has unfinalized transactions")
	}
	s := e.ledger
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.payouts
	if p.fault {
		return errors.New("payout persistence fault")
	}
	if err = completeRestoreNonces(p.items, nonce); err != nil {
		if err = e.recoverMissingPayouts(ctx, final, nonce); err != nil {
			return err
		}
		if err = completeRestoreNonces(p.items, nonce); err != nil {
			return err
		}
	}
	for _, i := range p.items {
		if i.Progress.State != "paid" {
			continue
		}
		if err = p.verifyReceipt(i); err != nil {
			return err
		}
		if i.Progress.FinalizedHeight > final.Height {
			return errors.New("receipt beyond finalized head")
		}
		var hash string
		if err = e.rpc.call(ctx, "chain_getBlockHash", []any{i.Progress.FinalizedHeight}, &hash); err != nil || hash != i.Progress.FinalizedHash {
			return fmt.Errorf("historical receipt canonical mismatch: %s", i.ID)
		}
		var b rpcSignedBlock
		if err = e.rpc.callLimited(ctx, "chain_getBlock", []any{hash}, &b, 16<<20); err != nil {
			return err
		}
		actual, err := b.Block.Header.hash()
		if err != nil || actual != hash {
			return errors.New("historical header mismatch")
		}
		found := -1
		for ix, x := range b.Block.Extrinsics {
			if x == i.Intent.Extrinsic {
				if found >= 0 {
					return errors.New("duplicate historical extrinsic")
				}
				found = ix
			}
		}
		if found < 0 {
			return errors.New("historical extrinsic missing")
		}
		rt, m, err := e.metadataAt(ctx, b.Block.Header.ParentHash)
		if err != nil {
			return err
		}
		if !matchesPayoutRuntime(rt, i.Intent.Request) {
			return errors.New("historical runtime mismatch")
		}
		var raw string
		if err = e.rpc.callLimited(ctx, "state_getStorage", []any{systemEventsKey, hash}, &raw, evidenceRPCBytes); err != nil {
			return err
		}
		ev, err := strictHex(raw)
		if err != nil {
			return err
		}
		if err = verifyPayoutEvents(m, ev, uint32(found), i.Intent.Request); err != nil {
			return err
		}
		fee, err := historicalPayoutFee(m, ev, uint32(found), i.Intent.Request.Sender)
		if err != nil {
			return err
		}
		if err = persistHistoricalFee(p.dir, i, fee); err != nil {
			return err
		}
	}
	if _, err := p.modeState(s); err != nil {
		return err
	}
	// Automatic release is opt-in for a dedicated, never-reaped wallet only.
	// The operator must attest that no account reset or non-payout use occurred.
	if os.Getenv("NUMEN_RESTORE_DEDICATED_WALLET") != "1" {
		return errors.New("dedicated never-reset wallet attestation required")
	}
	next, err = e.nextNonce(ctx)
	if err != nil || next != nonce {
		return errors.New("wallet changed during reconciliation")
	}
	if err = os.Remove(filepath.Join(p.dir, "recovery-cursor")); err != nil && !os.IsNotExist(err) {
		return err
	}
	path := "/var/lib/numen-pool/restore-payment-hold"
	if err = os.Remove(path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
