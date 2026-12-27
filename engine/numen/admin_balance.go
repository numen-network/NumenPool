package numen

import (
	"context"
	"fmt"
	"math/big"
	"time"
)

// WalletBalance reads free balance at a canonical finalized block, not a payout estimate.
func (e *Engine) WalletBalance(ctx context.Context) (interface{}, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	point, err := e.chainPoint(ctx, true)
	if err != nil {
		return nil, err
	}
	var raw string
	if err = e.payoutRPC(ctx).callLimited(ctx, "state_getMetadata", []any{point.Hash}, &raw, evidenceRPCBytes); err != nil {
		return nil, fmt.Errorf("finalized metadata: %w", err)
	}
	meta, err := strictHex(raw)
	if err != nil {
		return nil, err
	}
	_, free, err := e.readBalance(ctx, point.Hash, meta, false)
	if err != nil {
		return nil, fmt.Errorf("free balance decoding: %w", err)
	}
	_, spendable, err := e.accountAt(ctx, point.Hash, meta)
	if err != nil {
		return map[string]interface{}{"freeAtomic": free.String(), "finalizedHeight": point.Height, "warning": "Spendable balance unavailable", "updatedAt": time.Now().Unix()}, nil
	}
	if e.ledger == nil {
		return map[string]interface{}{"freeAtomic": free.String(), "spendableAtomic": spendable.String(), "finalizedHeight": point.Height, "warning": "Accounting unavailable"}, nil
	}
	debt, err := e.ledger.externalDebt()
	if err != nil {
		return map[string]interface{}{"freeAtomic": free.String(), "spendableAtomic": spendable.String(), "finalizedHeight": point.Height, "warning": "Accounting unavailable"}, nil
	}
	buffer := new(big.Int)
	if p := e.ledger.payouts; p != nil && p.enabled {
		buffer.Add(p.reserve, p.maxFee)
	}
	surplus := new(big.Int).Sub(spendable, debt)
	surplus.Sub(surplus, buffer)
	return map[string]interface{}{"spendableAtomic": spendable.String(), "externalDebtAtomic": debt.String(), "bufferAtomic": buffer.String(), "surplusAtomic": surplus.String(), "freeAtomic": free.String(), "finalizedHeight": point.Height, "updatedAt": time.Now().Unix()}, nil
}
