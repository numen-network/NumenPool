package numen

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"
)

type payoutRPCKey struct{}

func (e *Engine) payoutRPC(ctx context.Context) rpcClient {
	if r, ok := ctx.Value(payoutRPCKey{}).(rpcClient); ok {
		return r
	}
	return e.rpc
}

// Validate a single endpoint without borrowing responses from other nodes.
func (e *Engine) payoutEndpoint(ctx context.Context, r rpcClient, anchor chainPoint) (chainPoint, error) {
	ctx = context.WithValue(ctx, payoutRPCKey{}, r)
	if _, err := r.validateMiningEndpoint(ctx, "0x"+strings.TrimPrefix(e.genesis, "0x"), anchor.Height); err != nil {
		return chainPoint{}, err
	}
	final, err := e.chainPoint(ctx, true)
	if err != nil {
		return final, err
	}
	actual, err := final.Header.hash()
	if err != nil || actual != final.Hash || final.Height < anchor.Height {
		return final, errors.New("untrusted payout finalized head")
	}
	if anchor.Height != 0 {
		var hash string
		if err := r.callOnce(ctx, "chain_getBlockHash", []any{anchor.Height}, &hash, 65536); err != nil || hash != anchor.Hash {
			return final, errors.New("payout finalized anchor mismatch")
		}
	}
	return final, nil
}

// Only the payout worker calls this selector. A backup requires a previously
// observed primary finality anchor. No new intent is created on a backup.
func (e *Engine) selectPayoutRPC(ctx context.Context, pending bool) (context.Context, error) {
	endpoints := parseFallbackEndpoints(os.Getenv("NUMEN_PAYOUT_RPC_FALLBACKS"))
	if len(endpoints) == 0 {
		return context.WithValue(ctx, payoutRPCKey{}, e.rpc), nil
	}
	attempt, cancel := context.WithTimeout(ctx, 12*time.Second)
	final, err := e.payoutEndpoint(attempt, e.rpc, e.payoutTrustedFinal)
	cancel()
	if err == nil {
		e.payoutTrustedFinal = final
		return context.WithValue(ctx, payoutRPCKey{}, e.rpc), nil
	}
	if !pending || e.payoutTrustedFinal.Height == 0 {
		return ctx, err
	}
	for _, url := range endpoints {
		if url == e.rpc.url || ctx.Err() != nil {
			continue
		}
		r := newRPC(url)
		attempt, cancel := context.WithTimeout(ctx, 12*time.Second)
		_, check := e.payoutEndpoint(attempt, r, e.payoutTrustedFinal)
		cancel()
		if check == nil {
			return context.WithValue(ctx, payoutRPCKey{}, r), nil
		}
	}
	return ctx, err
}
