package numen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/internal/numenpayout"
)

type payoutIntent struct {
	Daily        bool                `json:"daily,omitempty"`
	Request      numenpayout.Request `json:"request"`
	Extrinsic    string              `json:"extrinsic"`
	Hash         string              `json:"hash"`
	FeeAtomic    string              `json:"feeAtomic"`
	MetadataHash string              `json:"metadataHash"`
	Mode         string              `json:"mode,omitempty"`
	SoloBlock    string              `json:"soloBlock,omitempty"`
	CreatedAt    int64               `json:"createdAt,omitempty"`
	PoolCutoff   int64               `json:"poolCutoff,omitempty"`
}
type payoutProgress struct {
	PaidAt          int64  `json:"paidAt,omitempty"` // UTC inclusion seconds, display only
	State           string `json:"state"`            // pending, paid, expired, review
	NextHeight      uint64 `json:"nextHeight"`
	LastAttempt     int64  `json:"lastAttempt,omitempty"`
	FinalizedHeight uint64 `json:"finalizedHeight,omitempty"`
	FinalizedHash   string `json:"finalizedHash,omitempty"`
	ReceiptHash     string `json:"receiptHash,omitempty"`
}
type payoutItem struct {
	ID       string
	Intent   payoutIntent
	Progress payoutProgress
}
type payoutLedger struct {
	dailyMinimum              *big.Int
	lastDaily                 int64
	feeCache                  map[string]payoutFeeCacheEntry
	dir                       string
	items                     map[string]payoutItem
	options                   config.NumenPayoutOptions
	enabled                   bool
	status                    string
	maxBatch, maxFee, reserve *big.Int
	fault                     bool
	poolStartedAt             time.Time
}

func openPayoutLedger(s *rewardLedger) (*payoutLedger, error) {
	p := &payoutLedger{dir: filepath.Join(s.dir, "payouts"), items: map[string]payoutItem{}, status: "disabled"}
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		return nil, err
	}
	if err := syncEvidenceDirs(p.dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		if _, ok := decode32(id); !ok || len(id) != 64 {
			return nil, errors.New("invalid payout directory")
		}
		dir := filepath.Join(p.dir, id)
		b, err := readBounded(filepath.Join(dir, "intent.json"), 1<<20)
		if os.IsNotExist(err) {
			if _, e := os.Stat(filepath.Join(dir, "progress.json")); !os.IsNotExist(e) {
				return nil, errors.New("payout progress without intent")
			}
			if _, e := os.Stat(filepath.Join(dir, "receipt.json")); !os.IsNotExist(e) {
				return nil, errors.New("payout receipt without intent")
			}
			continue
		} // staged dir before immutable signed intent commit; never broadcast
		if err != nil {
			return nil, err
		}
		var intent payoutIntent
		if err = json.Unmarshal(b, &intent); err != nil {
			return nil, err
		}
		if hashHex(b)[2:] != id {
			return nil, errors.New("payout intent checksum mismatch")
		}
		if err = p.validateIntent(s, intent); err != nil {
			return nil, err
		}
		item := payoutItem{ID: id, Intent: intent, Progress: payoutProgress{State: "pending", NextHeight: intent.Request.BirthHeight}}
		b, err = readBounded(filepath.Join(dir, "progress.json"), 1<<20)
		if err == nil {
			if err = json.Unmarshal(b, &item.Progress); err != nil {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if err = p.validateProgress(item); err != nil {
			return nil, err
		}
		if item.Progress.State == "paid" {
			if err = p.verifyReceipt(item); err != nil {
				return nil, err
			}
		}
		for _, old := range p.items {
			if old.Intent.Hash == intent.Hash {
				return nil, errors.New("duplicate signed payout hash")
			}
		}
		p.items[id] = item
	}
	credits, _, _, _ := s.sumsLocked()
	paid, held := p.debits()
	unresolved := 0
	for _, item := range p.items {
		if item.Progress.State == "pending" || item.Progress.State == "review" {
			unresolved++
		}
	}
	if unresolved > 1 {
		return nil, errors.New("multiple unresolved payout batches")
	}
	for addr, b := range paid {
		if credits[addr] == nil || b.Cmp(credits[addr]) > 0 {
			return nil, errors.New("payout exceeds accounted credits")
		}
	}
	for addr, b := range held {
		if credits[addr] == nil {
			return nil, errors.New("unknown payout recipient")
		}
		sum := new(big.Int).Set(b)
		if paid[addr] != nil {
			sum.Add(sum, paid[addr])
		}
		if sum.Cmp(credits[addr]) > 0 {
			return nil, errors.New("reserved payout exceeds credits")
		}
	}
	return p, nil
}
func (p *payoutLedger) configure(o *config.NumenPayoutOptions, genesis string) error {
	if o == nil || !o.Enabled {
		return nil
	}
	if o.ConfirmGenesis != "0x"+genesis || !filepath.IsAbs(o.SignerSocket) || o.MaxBatchRecipients < 1 || o.MaxBatchRecipients > numenpayout.MaxRecipients {
		return errors.New("invalid explicit payout activation settings")
	}
	var err error
	if p.maxBatch, err = amount(o.MaxBatchAtomic, 128); err != nil || p.maxBatch.Sign() == 0 {
		return errors.New("positive maxBatchAtomic required")
	}
	if p.maxFee, err = amount(o.MaxFeeAtomic, 128); err != nil || p.maxFee.Sign() == 0 {
		return errors.New("positive maxFeeAtomic required")
	}
	if p.reserve, err = amount(o.ReserveAtomic, 128); err != nil || p.reserve.Sign() == 0 {
		return errors.New("positive reserveAtomic required")
	}
	p.options = *o
	p.options.IntervalSeconds = config.NumenPoolPayoutIntervalSeconds
	p.enabled = true
	p.status = "checking"
	return nil
}
func (p *payoutLedger) validateIntent(s *rewardLedger, i payoutIntent) error {
	if i.Daily && (i.Mode != "pool" || i.PoolCutoff <= 0 || i.PoolCutoff != utcDay(i.CreatedAt)) {
		return errors.New("invalid daily payout window")
	}
	switch i.Mode {
	case "":
		if i.SoloBlock != "" || i.CreatedAt != 0 || i.PoolCutoff != 0 {
			return errors.New("invalid legacy payout metadata")
		}
	case "pool":
		if i.SoloBlock != "" || i.CreatedAt <= 0 || i.PoolCutoff < 0 || i.PoolCutoff > i.CreatedAt {
			return errors.New("invalid POOL payout metadata")
		}
	case "solo":
		if _, ok := decode32(i.SoloBlock); !ok || i.CreatedAt <= 0 || i.PoolCutoff != 0 || len(i.Request.Recipients) != 1 {
			return errors.New("invalid SOLO payout metadata")
		}
	default:
		return errors.New("invalid payout mode")
	}

	if i.Request.Genesis != "0x"+s.policy.Genesis || i.Request.Sender != s.policy.RewardAddress {
		return errors.New("payout chain or signer mismatch")
	}
	raw, err := strictHex(i.Extrinsic)
	if err != nil {
		return err
	}
	if hashHex(raw) != i.Hash {
		return errors.New("payout extrinsic hash mismatch")
	}
	if err = i.Request.Verify(raw); err != nil {
		return err
	}
	if _, err = amount(i.FeeAtomic, 128); err != nil {
		return err
	}
	if _, ok := decode32(i.MetadataHash); !ok {
		return errors.New("invalid payout metadata hash")
	}
	return nil
}
func (p *payoutLedger) validateProgress(i payoutItem) error {
	a := i.Progress
	r := i.Intent.Request
	if a.NextHeight < r.BirthHeight || a.NextHeight > r.BirthHeight+numenpayout.EraPeriod {
		return errors.New("invalid payout scan cursor")
	}
	switch a.State {
	case "pending", "review":
		if a.ReceiptHash != "" || a.FinalizedHash != "" || a.FinalizedHeight != 0 {
			return errors.New("unresolved batch contains receipt")
		}
	case "expired":
		if a.NextHeight != r.BirthHeight+numenpayout.EraPeriod || a.ReceiptHash != "" || a.FinalizedHash != "" || a.FinalizedHeight != 0 {
			return errors.New("invalid expired batch")
		}
	case "paid":
		if _, ok := decode32(a.ReceiptHash); !ok {
			return errors.New("invalid receipt hash")
		}
		if _, ok := decode32(a.FinalizedHash); !ok || a.FinalizedHeight < r.BirthHeight || a.FinalizedHeight >= r.BirthHeight+numenpayout.EraPeriod {
			return errors.New("invalid finalized payout")
		}
	default:
		return errors.New("invalid payout state")
	}
	return nil
}
func (p *payoutLedger) verifyReceipt(i payoutItem) error {
	raw, err := readBounded(filepath.Join(p.dir, i.ID, "receipt.json"), 16<<20)
	if err != nil {
		return err
	}
	if hashHex(raw) != i.Progress.ReceiptHash {
		return errors.New("payout receipt checksum mismatch")
	}
	var r payoutReceipt
	if err = json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if r.ID != i.ID || r.Genesis != i.Intent.Request.Genesis || r.BlockHash != i.Progress.FinalizedHash || r.Height != i.Progress.FinalizedHeight || r.ExtrinsicHash != i.Intent.Hash || !matchesPayoutRuntime(r.Runtime, i.Intent.Request) {
		return errors.New("receipt identity mismatch")
	}
	m, err := strictHex(r.Metadata)
	if err != nil {
		return err
	}
	ev, err := strictHex(r.Events)
	if err != nil {
		return err
	}
	return verifyPayoutEvents(m, ev, r.ExtrinsicIndex, i.Intent.Request)
}
func (p *payoutLedger) debits() (map[string]*big.Int, map[string]*big.Int) {
	paid, held := map[string]*big.Int{}, map[string]*big.Int{}
	for _, i := range p.items {
		var dst map[string]*big.Int
		switch i.Progress.State {
		case "paid":
			dst = paid
		case "pending", "review":
			dst = held
		default:
			continue
		}
		for _, a := range i.Intent.Request.Recipients {
			if dst[a.Address] == nil {
				dst[a.Address] = new(big.Int)
			}
			v, _ := amount(a.AmountAtomic, 128)
			dst[a.Address].Add(dst[a.Address], v)
		}
	}
	return paid, held
}
func (p *payoutLedger) pending() *payoutItem {
	for _, i := range p.items {
		if i.Progress.State == "pending" || i.Progress.State == "review" {
			return &i
		}
	}
	return nil
}
func atomicReplace(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, name)); err != nil {
		return err
	}
	return syncEvidenceDirs(dir)
}

// All mutations are made with rewardLedger.mu held. The immutable signed
// intent is persisted before there can be any network submission.
func (p *payoutLedger) commit(s *rewardLedger, intent payoutIntent) (payoutItem, error) {
	if intent.Mode == "" {
		return payoutItem{}, attributionError("new payout intent must specify its mode")
	}
	if intent.Daily {
		if err := p.validateDaily(s, intent, time.Now()); err != nil {
			return payoutItem{}, err
		}
	} else if intent.Mode == "pool" {
		cutoff := p.poolCutoff(time.Now())
		first := p.poolStartedAt.Unix() + int64(config.NumenPoolPayoutIntervalSeconds)
		if cutoff == 0 || intent.PoolCutoff < first || intent.PoolCutoff > cutoff ||
			(intent.PoolCutoff-first)%int64(config.NumenPoolPayoutIntervalSeconds) != 0 {
			return payoutItem{}, attributionError("new POOL payout must reference a closed startup-anchored ten-minute round")
		}
	}
	return p.commitIntent(s, intent)
}

// Recovery records exact, already finalized historic extrinsics, not new payments.
func (p *payoutLedger) commitRecovered(s *rewardLedger, intent payoutIntent) (payoutItem, error) {
	if intent.Mode != "" {
		return payoutItem{}, errors.New("recovered payout must retain legacy attribution")
	}
	return p.commitIntent(s, intent)
}
func (p *payoutLedger) commitIntent(s *rewardLedger, intent payoutIntent) (payoutItem, error) {
	var i payoutItem
	if p.fault || p.pending() != nil {
		return i, errors.New("payout journal unavailable or unresolved batch")
	}
	if err := p.validateIntent(s, intent); err != nil {
		return i, err
	}
	if intent.Mode != "" {
		if intent.CreatedAt <= 0 || intent.CreatedAt > time.Now().Unix() {
			return i, attributionError("invalid payout creation time")
		}
		state, err := p.modeState(s)
		if err != nil {
			return i, err
		}
		if err := state.apply(intent); err != nil {
			return i, err
		}
	}
	b, err := jsonBytes(intent)
	if err != nil {
		return i, err
	}
	id := hashHex(b)[2:]
	if _, exists := p.items[id]; exists {
		return i, errors.New("duplicate payout intent")
	}
	i = payoutItem{ID: id, Intent: intent, Progress: payoutProgress{State: "pending", NextHeight: intent.Request.BirthHeight}}
	if err = writeEvidence(filepath.Join(p.dir, id), "intent.json", b); err != nil {
		p.fault = true
		return i, err
	}
	p.items[id] = i
	return i, nil
}
func (p *payoutLedger) update(i payoutItem) error {
	if p.fault {
		return errors.New("payout journal fault")
	}
	old, ok := p.items[i.ID]
	if !ok || old.Intent.Hash != i.Intent.Hash || old.Progress.State != "pending" || i.Progress.NextHeight < old.Progress.NextHeight {
		return errors.New("invalid payout transition")
	}
	if err := p.validateProgress(i); err != nil {
		return err
	}
	b, err := jsonBytes(i.Progress)
	if err != nil {
		return err
	}
	if err = atomicReplace(filepath.Join(p.dir, i.ID), "progress.json", b); err != nil {
		p.fault = true
		return err
	}
	p.items[i.ID] = i
	return nil
}
func (s *rewardLedger) availableLocked() (map[string]*big.Int, map[string]*big.Int, map[string]*big.Int) {
	balances, _, _, _ := s.sumsLocked()
	return s.subtractDebitsLocked(balances)
}

// Accept only a fresh private copy returned by sumsLocked.
func (s *rewardLedger) subtractDebitsLocked(balances map[string]*big.Int) (map[string]*big.Int, map[string]*big.Int, map[string]*big.Int) {
	paid, held := map[string]*big.Int{}, map[string]*big.Int{}
	if s.payouts != nil {
		paid, held = s.payouts.debits()
	}
	for a, b := range balances {
		if paid[a] != nil {
			b.Sub(b, paid[a])
		}
		if held[a] != nil {
			b.Sub(b, held[a])
		}
	}
	return balances, paid, held
}
func (p *payoutLedger) verifyStoredIntent(i payoutItem, meta []byte) error {
	if hashHex(meta) != i.Intent.MetadataHash {
		return errors.New("payout metadata differs")
	}
	return validatePayoutCall(meta, i.Intent.Request)
}
func (p *payoutLedger) receipt(i payoutItem, r payoutReceipt) (payoutItem, error) {
	b, err := jsonBytes(r)
	if err != nil {
		return i, err
	}
	if len(b) > 16<<20 {
		return i, fmt.Errorf("payout receipt too large")
	}
	if err = writeEvidence(filepath.Join(p.dir, i.ID), "receipt.json", b); err != nil {
		p.fault = true
		return i, err
	}
	i.Progress.State = "paid"
	i.Progress.FinalizedHeight = r.Height
	i.Progress.FinalizedHash = r.BlockHash
	i.Progress.ReceiptHash = hashHex(b)
	if err = p.verifyReceipt(i); err != nil {
		return i, err
	}
	return i, p.update(i)
}
func equalIntent(a, b payoutIntent) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
