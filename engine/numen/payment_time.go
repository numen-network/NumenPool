package numen

import (
	"context"
	"strings"
	"time"

	"github.com/numen-network/numen-pool/engine"
)

// Derive the unsigned Timestamp.set call identifier from runtime metadata.
// This is display-only. No accounting or payout decision uses this value.
type timeCall struct {
	pallet, call byte
	valid        bool
}

func timestampCall(metadata []byte) timeCall {
	g, err := parseRegistry(metadata)
	if err != nil {
		return timeCall{}
	}
	for _, kind := range g {
		if !strings.HasPrefix(kind.path, "numen_runtime::") || !strings.HasSuffix(kind.path, "::RuntimeCall") {
			continue
		}
		index, p, ok := registryVariant(kind, "Timestamp")
		if !ok || len(p.fields) != 1 {
			continue
		}
		calls := g[p.fields[0].id]
		method, v, ok := registryVariant(calls, "set")
		if ok && strings.HasPrefix(calls.path, "pallet_timestamp::") && len(v.fields) == 1 && v.fields[0].name == "now" {
			return timeCall{index, method, true}
		}
	}
	return timeCall{}
}

func paymentSeconds(ms uint64) int64 {
	if ms < 1_000_000_000_000 || ms/1000 > uint64(time.Now().Unix()+60) {
		return 0
	}
	return int64(ms / 1000)
}

func inherentTime(encoded string, c timeCall) int64 {
	if !c.valid || len(encoded) > 50 {
		return 0
	}
	b, err := strictHex(encoded)
	if err != nil {
		return 0
	}
	r := scale(b)
	n := r.compact()
	if !n.IsUint64() || n.Uint64() != uint64(len(b)-r.p) {
		return 0
	}
	// Timestamp.set is a bare inherent. Signed and general extrinsics are not eligible.
	version := r.u8()
	if (version != 4 && version != 5) || r.u8() != c.pallet || r.u8() != c.call {
		return 0
	}
	ms := r.compact()
	if r.err != nil || r.p != len(b) || !ms.IsUint64() {
		return 0
	}
	return paymentSeconds(ms.Uint64())
}

// A verified payout block may include a bare timestamp before its transfers.
func blockPaidAt(xs []string, meta []byte) int64 {
	if len(xs) < 2 {
		return 0
	}
	return inherentTime(xs[0], timestampCall(meta))
}

// The journal already verified this finalized transfer. On pruned nodes use
// its canonical block body only if both the header and the transfer match.
func (e *Engine) receiptTime(ctx context.Context, row engine.PaymentView, c timeCall) int64 {
	hash := row.BlockHash
	if !validRPCHash(hash) || row.Height == 0 {
		return 0
	}
	if cached, ok := e.publicPayoutTimes.Load(hash); ok {
		return cached.(int64)
	}
	ms, err := e.timestamp(ctx, hash)
	var seconds int64
	if err == nil {
		seconds = paymentSeconds(ms)
	}
	if seconds == 0 && c.valid && validRPCHash(row.TxHash) && ctx.Err() == nil {
		var b rpcSignedBlock
		if e.rpc.callLimited(ctx, "chain_getBlock", []any{hash}, &b, 16<<20) != nil {
			return 0
		}
		actual, err := b.Block.Header.hash()
		height, herr := b.Block.Header.height()
		if err != nil || herr != nil || !strings.EqualFold(actual, hash) || height != row.Height || len(b.Block.Extrinsics) < 2 {
			return 0
		}
		var found bool
		for _, extrinsic := range b.Block.Extrinsics[1:] {
			raw, err := strictHex(extrinsic)
			if err == nil && strings.EqualFold(hashHex(raw), row.TxHash) {
				found = true
				break
			}
		}
		if found {
			seconds = inherentTime(b.Block.Extrinsics[0], c)
		}
	}
	if seconds > 0 {
		e.publicPayoutTimes.Store(hash, seconds)
	}
	return seconds
}
