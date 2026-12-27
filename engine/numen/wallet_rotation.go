package numen

import (
	"errors"
	"github.com/numen-network/numen-pool/config"
	"os"
	"path/filepath"
)

// CheckWalletRotation is an offline, fail-closed ledger check. It never signs,
// broadcasts, or moves funds. The operator must stop both processes first.
func CheckWalletRotation(o *config.Options) error {
	if o == nil || o.Numen == nil || o.PoolAddress == nil || o.Numen.Accounting == nil {
		return errors.New("missing original ledger configuration")
	}
	n := o.Numen
	if !filepath.IsAbs(n.Journal) || !addressValid(o.PoolAddress.Address) {
		return errors.New("invalid original journal or reward wallet")
	}
	genesis, ok := decode32(n.GenesisHash)
	if !ok {
		return errors.New("invalid original genesis")
	}
	if restorePaymentHold() {
		return errors.New("restore payment hold is active")
	}
	journalExists := false
	for _, suffix := range []string{"", ".blocks.jsonl", ".accounting", ".evidence"} {
		if _, err := os.Lstat(n.Journal + suffix); err == nil {
			journalExists = true
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if !journalExists {
		return nil
	}
	for _, path := range []string{n.Journal, n.Journal + ".blocks.jsonl", filepath.Join(n.Journal+".accounting", "policy.json")} {
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			return errors.New("original journal family incomplete; do not rotate")
		}
	}
	blocks, err := openBlockStore(n.Journal+".blocks.jsonl", genesis, o.PoolAddress.Address)
	if err != nil {
		return err
	}
	defer blocks.file.Close()
	if !blocks.migrated {
		return errors.New("original block journal migration incomplete")
	}
	ledger, err := openRewardLedger(n.Journal+".accounting", genesis, o.PoolAddress.Address, n.Accounting, blocks)
	if err != nil {
		return err
	}
	for _, c := range blocks.records {
		if !terminal(c.Status) {
			return errors.New("unresolved block candidates; resume old pool until settled")
		}
		if c.Status == "finalized" {
			if _, ok := ledger.records[c.Hash]; !ok {
				return errors.New("finalized reward not yet accounted; resume old pool")
			}
		}
	}
	if ledger.payouts.pending() != nil {
		return errors.New("pending or review payout; resume old pool")
	}
	debt, err := ledger.externalDebt()
	if err != nil {
		return err
	}
	if debt.Sign() != 0 {
		return errors.New("unpaid miner balance remains; settle old ledger before rotating")
	}
	return nil
}
