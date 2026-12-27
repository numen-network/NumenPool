package numen

import (
	"bytes"
	"errors"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"math/big"
	"path/filepath"
)

// actual_fee includes tip; do not add tip a second time.
func historicalPayoutFee(metadata, events []byte, index uint32, sender string) (*big.Int, error) {
	account, err := numenpayout.Account(sender)
	if err != nil {
		return nil, err
	}
	var fee *big.Int
	err = readChainEvents(metadata, events, func(ev chainEvent) error {
		if ev.Phase != "ApplyExtrinsic" || ev.Extrinsic != index || ev.Pallet != "TransactionPayment" || ev.Name != "TransactionFeePaid" {
			return nil
		}
		who, actual, tip := ev.Fields["who"], ev.Fields["actual_fee"], ev.Fields["tip"]
		if fee != nil || !bytes.Equal(who, account) || len(actual) != 16 || len(tip) != 16 {
			return errors.New("ambiguous historical payout fee")
		}
		fee = fromLE(actual)
		if fromLE(tip).Sign() != 0 {
			return errors.New("unexpected historical payout tip")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if fee == nil {
		return nil, errors.New("historical payout fee event missing")
	}
	return fee, nil
}

// Preserve immutable intent IDs and receipt hashes for older journals.
// This sidecar records actual cost, not a new miner debit.
func persistHistoricalFee(dir string, i payoutItem, fee *big.Int) error {
	record := struct {
		ExtrinsicHash   string `json:"extrinsicHash"`
		BlockHash       string `json:"blockHash"`
		ActualFeeAtomic string `json:"actualFeeAtomic"`
	}{i.Intent.Hash, i.Progress.FinalizedHash, fee.String()}
	b, err := jsonBytes(record)
	if err != nil {
		return err
	}
	return atomicReplace(filepath.Join(dir, i.ID), "historical-fee.json", b)
}
