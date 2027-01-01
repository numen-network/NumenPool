package numen

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"os"
	"path/filepath"
)

// Decode only the exact signed payout format supported by the local signer.
func decodeRecoveredPayout(raw []byte, req numenpayout.Request, height uint64) (numenpayout.Request, bool, error) {
	r := scale(raw)
	n := r.compact()
	if r.err != nil || !n.IsUint64() || n.Uint64() != uint64(len(raw)-r.p) {
		return req, false, errors.New("invalid extrinsic length")
	}
	if r.u8() != 0x84 || r.u8() != 0 {
		return req, false, nil
	}
	sender, _ := numenpayout.Account(req.Sender)
	if !bytes.Equal(r.take(32), sender) {
		return req, false, nil
	}
	fail := func() (numenpayout.Request, bool, error) {
		return req, true, errors.New("unsupported historical wallet transaction")
	}
	if r.u8() > 1 {
		return fail()
	}
	r.take(64)
	era := r.take(2)
	if len(era) != 2 {
		return fail()
	}
	phase := uint64(binary.LittleEndian.Uint16(era) >> 4)
	if era[0]&15 != 5 || phase >= 64 || height < phase {
		return fail()
	}
	req.BirthHeight = height - (height-phase)%64
	nonce := r.compact()
	if nonce.BitLen() > 32 {
		return fail()
	}
	req.Nonce = uint32(nonce.Uint64())
	if r.compact().Sign() != 0 || r.u8() != 0 || r.u8() != 2 || r.u8() != 2 {
		return fail()
	}
	count := r.count(numenpayout.MaxRecipients)
	for j := 0; j < count; j++ {
		if r.u8() != 3 || r.u8() != 3 || r.u8() != 0 {
			return fail()
		}
		addr, err := numenpayout.Address(r.take(32))
		if err != nil {
			return fail()
		}
		v := r.compact()
		req.Recipients = append(req.Recipients, numenpayout.Recipient{Address: addr, AmountAtomic: v.String()})
	}
	if r.err != nil || r.p != len(raw) || count == 0 {
		return fail()
	}
	return req, true, nil
}

// Scan backwards from finalized head. Persist each verified recovery as a
// normal paid receipt; never sign or broadcast during recovery.
func (e *Engine) recoverMissingPayouts(ctx context.Context, final chainPoint, nonce uint32) error {
	s := e.ledger
	p := s.payouts
	if os.Getenv("NUMEN_RESTORE_DEDICATED_WALLET") != "1" {
		return errors.New("dedicated wallet attestation required")
	}
	cursorPath := filepath.Join(p.dir, "recovery-cursor")
	height := final.Height
	if b, err := os.ReadFile(cursorPath); err == nil {
		var h uint64
		if _, err = fmt.Sscanf(string(b), "%d", &h); err != nil || h > height {
			return errors.New("invalid recovery cursor")
		}
		height = h
	} else if !os.IsNotExist(err) {
		return err
	}
	for ; height > 0; height-- {
		if completeRestoreNonces(p.items, nonce) == nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var hash string
		if err := e.rpc.call(ctx, "chain_getBlockHash", []any{height}, &hash); err != nil {
			return err
		}
		var b rpcSignedBlock
		if err := e.rpc.callLimited(ctx, "chain_getBlock", []any{hash}, &b, 16<<20); err != nil {
			return err
		}
		actual, err := b.Block.Header.hash()
		if err != nil || actual != hash {
			return errors.New("recovery header mismatch")
		}
		for ix, x := range b.Block.Extrinsics {
			raw, err := strictHex(x)
			if err != nil {
				return err
			}
			known := false
			for _, i := range p.items {
				if i.Intent.Hash == hashHex(raw) {
					known = true
					break
				}
			}
			if known {
				continue
			}
			req, match, err := decodeRecoveredPayout(raw, numenpayout.Request{Genesis: "0x" + s.policy.Genesis, Sender: s.policy.RewardAddress}, height)
			if err != nil {
				return err
			}
			if !match {
				continue
			}
			if req.Nonce >= nonce {
				return errors.New("recovered nonce beyond finalized account")
			}
			for _, i := range p.items {
				if i.Progress.State == "paid" && i.Intent.Request.Nonce == req.Nonce {
					return errors.New("duplicate recovered nonce")
				}
			}
			if err = e.rpc.call(ctx, "chain_getBlockHash", []any{req.BirthHeight}, &req.BirthHash); err != nil {
				return err
			}
			// The extrinsic does not carry its runtime version. The parent state
			// holds the runtime that executed this block.
			rt, meta, err := e.historicalMetadataAt(ctx, b.Block.Header.ParentHash)
			if err != nil {
				return err
			}
			req.SpecVersion, req.TransactionVersion = rt.SpecVersion, rt.TransactionVersion
			if err = req.Verify(raw); err != nil {
				return err
			}
			if err = validatePayoutCall(meta, req); err != nil {
				return err
			}
			var events string
			if err = e.rpc.callLimited(ctx, "state_getStorage", []any{systemEventsKey, hash}, &events, evidenceRPCBytes); err != nil {
				return err
			}
			ev, err := strictHex(events)
			if err != nil {
				return err
			}
			if err = verifyPayoutEvents(meta, ev, uint32(ix), req); err != nil {
				return err
			}
			available, _, _ := s.availableLocked()
			for _, a := range req.Recipients {
				v, _ := numenpayout.Atomic(a.AmountAtomic)
				if available[a.Address] == nil || available[a.Address].Cmp(v) < 0 {
					return errors.New("recovered payment exceeds restored credits")
				}
			}
			fee, err := historicalPayoutFee(meta, ev, uint32(ix), req.Sender)
			if err != nil {
				return err
			}
			layout, err := metadataLayoutHash(meta)
			if err != nil {
				return err
			}
			intent := payoutIntent{Request: req, Extrinsic: x, Hash: hashHex(raw), FeeAtomic: fee.String(), MetadataHash: layout}
			i, err := p.commitRecovered(s, intent)
			if err != nil {
				return err
			}
			_, err = p.receipt(i, payoutReceipt{Genesis: req.Genesis, ID: i.ID, BlockHash: hash, Height: height, ExtrinsicIndex: uint32(ix), ExtrinsicHash: intent.Hash, Runtime: rt, Metadata: numenpayout.Hex(meta), Events: events})
			if err != nil {
				return err
			}
		}
		if err := atomicReplace(p.dir, "recovery-cursor", []byte(fmt.Sprint(height-1))); err != nil {
			return err
		}
	}
	return completeRestoreNonces(p.items, nonce)
}
