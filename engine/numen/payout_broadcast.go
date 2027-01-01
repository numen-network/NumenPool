package numen

import (
	"context"
	"errors"
)

// Never reconstruct or sign a transaction during relay. The durable intent
// contains the exact signed bytes and the original nonce and mortality era.
func validateBroadcastIntent(i payoutIntent) error {
	raw, err := strictHex(i.Extrinsic)
	if err != nil {
		return err
	}
	if hashHex(raw) != i.Hash {
		return errors.New("stored payout extrinsic hash mismatch")
	}
	if err := i.Request.Verify(raw); err != nil {
		return err
	}
	return nil
}

func broadcastStoredPayout(ctx context.Context, rpc rpcClient, i payoutIntent) error {
	if err := validateBroadcastIntent(i); err != nil {
		return err
	}
	if _, err := i.Request.ValidateNew(); err != nil {
		return err
	}
	var hash string
	// Exactly one endpoint and one submission attempt. An ambiguous response
	// leaves the durable reservation pending for the next worker tick.
	if err := rpc.callOnce(ctx, "author_submitExtrinsic", []any{i.Extrinsic}, &hash, 65536); err != nil {
		return err
	}
	if hash != i.Hash {
		return errors.New("node returned a different extrinsic hash")
	}
	return nil
}
