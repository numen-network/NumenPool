package numen

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
)

const maxAccountingJournal int64 = 1 << 30
const maxWindowShares = 1000000
const maxRecipients = 50000

type distributionPolicy struct {
	Version        int    `json:"version"`
	Genesis        string `json:"genesis"`
	RewardAddress  string `json:"rewardAddress"`
	Mode           string `json:"mode"`
	FeeBPS         uint32 `json:"feeBps"`
	POOLMultiplier uint32 `json:"pplnsMultiplier"`
}
type rewardAllocation struct {
	Address      string `json:"address"`
	Work         string `json:"work"`
	AmountAtomic string `json:"amountAtomic"`
}
type rewardRecord struct {
	FeeRule         uint8              `json:"feeRule,omitempty"`
	FoundAt         int64              `json:"foundAt,omitempty"`
	SubsidyAtomic   string             `json:"subsidyAtomic,omitempty"`
	NativeFeeAtomic string             `json:"nativeFeeAtomic,omitempty"`
	FeeReview       int                `json:"feeReview,omitempty"`
	PolicyID        string             `json:"policyId"`
	CandidateID     string             `json:"candidateId"`
	BlockHash       string             `json:"blockHash"`
	Height          uint64             `json:"height"`
	MetadataHash    string             `json:"metadataHash"`
	EvidenceHash    string             `json:"evidenceHash"`
	EventIndex      int                `json:"eventIndex"`
	RewardAtomic    string             `json:"rewardAtomic"`
	FeeAtomic       string             `json:"feeAtomic"`
	WindowWork      string             `json:"windowWork"`
	TargetWork      string             `json:"targetWork"`
	Allocations     []rewardAllocation `json:"allocations"`
}

func (s *rewardLedger) minimumFor(addr string) *big.Int {
	if v := s.minimums[addr]; v != nil {
		return v
	}
	return s.minimum
}

type rewardLedger struct {
	insight                         earningsIndex
	runtimeChanged, metadataChanged int64
	minimums                        map[string]*big.Int
	payouts                         *payoutLedger
	policies                        map[string]distributionPolicy
	modeIDs                         map[string]string
	probe                           rewardProbe
	mu                              sync.Mutex
	dir, policyID                   string
	legacyPolicyID                  string
	policy                          distributionPolicy
	minimum                         *big.Int
	records                         map[string]rewardRecord
	reviewed                        map[string]string
	status                          string
	checkedAt                       int64
	cursor                          int
}

func amount(s string, bits int) (*big.Int, error) {
	v, ok := new(big.Int).SetString(s, 10)
	if !ok || v.Sign() < 0 || v.BitLen() > bits || v.String() != s {
		return nil, errors.New("invalid nonnegative integer amount")
	}
	return v, nil
}
func readBounded(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("file exceeds accounting limit")
	}
	return b, nil
}
func jsonBytes(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

// Legacy policy bytes are immutable: changing them invalidates historical credits.
func legacyPolicyMode(mode string) string {
	if mode == "pool" {
		return "pplns"
	}
	return mode
}
func policyBytes(p distributionPolicy) ([]byte, error) {
	p.Mode = legacyPolicyMode(p.Mode)
	return jsonBytes(p)
}
func openRewardLedger(dir, genesis, address string, opts *config.NumenAccountingOptions, blocks *blockStore) (*rewardLedger, error) {
	p := distributionPolicy{1, genesis, address, "pool", 0, 2}
	multi := uint32(2)
	min := "1000000000000000000"
	if opts != nil {
		if opts.Mode != "" {
			p.Mode = config.NormalizePoolMode(opts.Mode)
		}
		p.FeeBPS = opts.FeeBPS
		if opts.POOLMultiplier != 0 {
			p.POOLMultiplier = opts.POOLMultiplier
			multi = opts.POOLMultiplier
		}
		if opts.MinimumPayoutAtomic != "" {
			min = opts.MinimumPayoutAtomic
		}
	}
	if (p.Mode != "pool" && p.Mode != "solo") || p.FeeBPS > 10000 || p.POOLMultiplier < 1 || p.POOLMultiplier > 20 {
		return nil, errors.New("invalid Numen accounting policy")
	}
	if opts != nil && opts.SoloFeeBPS != nil && *opts.SoloFeeBPS > 10000 {
		return nil, errors.New("invalid SOLO fee")
	}
	if p.Mode == "solo" {
		if opts != nil && opts.SoloFeeBPS != nil {
			p.FeeBPS = *opts.SoloFeeBPS
		}
		p.POOLMultiplier = 1
	}
	minimum, err := amount(min, 128)
	if err != nil || minimum.Sign() == 0 {
		return nil, errors.New("minimum payout must be positive atomic NUMN string")
	}
	data, err := policyBytes(p)
	if err != nil {
		return nil, err
	}
	versioned := opts != nil && opts.VersionedFees
	if err = ensureLegacyPolicy(dir, "policy.json", data, versioned); err != nil {
		return nil, fmt.Errorf("accounting policy differs or cannot be saved; use same policy/journal: %w", err)
	}
	s := &rewardLedger{dir: dir, policy: p, policyID: hashHex(data), minimum: minimum, records: map[string]rewardRecord{}, reviewed: map[string]string{}, status: "preview", probe: rewardProbe{Status: "checking"}}
	if opts != nil {
		s.minimums = map[string]*big.Int{}
		for wallet, value := range opts.MinerMinimums {
			v, err := amount(value, 128)
			if !addressValid(wallet) || err != nil || v.Cmp(minimum) < 0 {
				return nil, errors.New("invalid minerMinimums address or amount below pool minimum")
			}
			s.minimums[wallet] = v
		}
	}
	alternate := p
	if p.Mode == "pool" {
		alternate.Mode = "solo"
		if opts != nil && opts.SoloFeeBPS != nil {
			alternate.FeeBPS = *opts.SoloFeeBPS
		}
		alternate.POOLMultiplier = 1
	} else {
		alternate.Mode = "pool"
		if opts != nil {
			alternate.FeeBPS = opts.FeeBPS
		}
		alternate.POOLMultiplier = multi
	}
	altData, err := policyBytes(alternate)
	if err != nil {
		return nil, err
	}
	if err = ensureLegacyPolicy(dir, "policy-"+legacyPolicyMode(alternate.Mode)+".json", altData, versioned); err != nil {
		return nil, err
	}
	altID := hashHex(altData)
	s.policies = map[string]distributionPolicy{s.policyID: p, altID: alternate}
	s.modeIDs = map[string]string{p.Mode: s.policyID, alternate.Mode: altID}
	if versioned {
		if err = s.loadVersionedPolicies(p, alternate); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dir, "rewards")
	if err = os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	items, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	if len(items) > 100000 {
		return nil, errors.New("accounting file count too large")
	}
	for _, item := range items {
		if !strings.HasPrefix(item.Name(), "block-") || !strings.HasSuffix(item.Name(), ".json") {
			continue
		}
		b, err := readBounded(filepath.Join(path, item.Name()), 16<<20)
		if err != nil {
			return nil, err
		}
		var rec rewardRecord
		if err = json.Unmarshal(b, &rec); err != nil {
			return nil, err
		}
		c, exists := blocks.records[rec.CandidateID]
		if !exists || c.Status != "finalized" || c.Hash != rec.BlockHash || c.Height != rec.Height || c.Evidence != "captured" || rec.PolicyID != s.candidatePolicy(c) {
			return nil, errors.New("reward ledger references unconfirmed block")
		}
		if item.Name() != "block-"+strings.TrimPrefix(rec.BlockHash, "0x")+".json" {
			return nil, errors.New("reward ledger filename mismatch")
		}
		if _, exists = s.records[rec.BlockHash]; exists {
			return nil, errors.New("duplicate block credit")
		}
		if err = s.validate(rec); err != nil {
			return nil, err
		}
		if err = s.bindRewardCandidate(&rec, c); err != nil {
			return nil, err
		}
		evidenceDir := strings.TrimSuffix(dir, ".accounting") + ".evidence"
		proof, evHash, err := s.readRewardProof(c, evidenceDir, blocks.account, rec.FeeRule)
		if err != nil || evHash != rec.EvidenceHash || proof.metadataHash != rec.MetadataHash || proof.index != rec.EventIndex || !matchesRewardProof(proof, rec) {
			return nil, errors.New("reward ledger does not match durable chain evidence")
		}
		if rec.FeeRule == 0 && rec.FeeReview > 0 && rec.SubsidyAtomic != "" {
			updated, h, err := s.readRewardProof(c, evidenceDir, blocks.account, feeRuleZeroTip)
			if err != nil || h != rec.EvidenceHash || s.insight.compare(proof, updated) != nil {
				return nil, errors.New("historical fee comparison failed")
			}
		} else {
			s.insight.unresolved += rec.FeeReview
		}
		policy, _ := s.policyFor(rec.PolicyID)
		s.insight.index(rec, policy.Mode, c.Worker, time.Now().Unix())
		s.records[rec.BlockHash] = rec
	}
	s.payouts, err = openPayoutLedger(s)
	if err != nil {
		return nil, err
	}
	// Never make a previous preview look like a signed payment request.
	if err = s.writePreviewLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// Discovery time and SOLO ownership come from the durable accepted block,
// not the payout configuration or the current list of connected wallets.
func (s *rewardLedger) bindRewardCandidate(r *rewardRecord, c blockRecord) error {
	if c.FoundAt <= 0 || (r.FoundAt != 0 && r.FoundAt != c.FoundAt) {
		return errors.New("reward discovery timestamp mismatch")
	}
	r.FoundAt = c.FoundAt // in-memory backfill for legacy immutable reward files
	if p, ok := s.policyFor(r.PolicyID); ok && p.Mode == "solo" {
		wallet, err := walletFromWorker(c.Worker)
		if err != nil || len(r.Allocations) != 1 || r.Allocations[0].Address != wallet {
			return errors.New("SOLO reward recipient is not the block finder")
		}
	}
	return nil
}

func (s *rewardLedger) validate(r rewardRecord) error {
	p, ok := s.policyFor(r.PolicyID)
	if !ok || r.Height == 0 || r.EventIndex < 0 || len(r.Allocations) == 0 || len(r.Allocations) > maxRecipients {
		return errors.New("invalid reward record")
	}
	for _, v := range []string{r.BlockHash, r.CandidateID, r.MetadataHash, r.EvidenceHash} {
		if _, ok := decode32(v); !ok {
			return errors.New("invalid reward hash")
		}
	}
	gross, err := amount(r.RewardAtomic, 128)
	if err != nil || gross.Sign() == 0 {
		return errors.New("invalid reward amount")
	}
	if r.SubsidyAtomic != "" {
		sub, err := amount(r.SubsidyAtomic, 128)
		if err != nil || sub.Sign() == 0 {
			return errors.New("invalid subsidy")
		}
		f, err := amount(r.NativeFeeAtomic, 128)
		if err != nil || new(big.Int).Add(sub, f).Cmp(gross) != 0 || r.FeeReview < 0 {
			return errors.New("invalid native fee revenue")
		}
	} else if r.NativeFeeAtomic != "" || r.FeeReview != 0 {
		return errors.New("incomplete fee revenue record")
	}
	fee, err := amount(r.FeeAtomic, 128)
	if err != nil {
		return err
	}
	expected := new(big.Int).Div(new(big.Int).Mul(gross, new(big.Int).SetUint64(uint64(p.FeeBPS))), big.NewInt(10000))
	if fee.Cmp(expected) != 0 {
		return errors.New("fee mismatch")
	}
	work, err := amount(r.WindowWork, 300)
	if err != nil || work.Sign() == 0 {
		return errors.New("invalid window work")
	}
	target, err := amount(r.TargetWork, 300)
	if err != nil || target.Sign() == 0 || work.Cmp(target) > 0 {
		return errors.New("invalid target work")
	}
	total := new(big.Int).Set(fee)
	sum := new(big.Int)
	prev := ""
	for _, a := range r.Allocations {
		if !addressValid(a.Address) || a.Address <= prev {
			return errors.New("invalid or unsorted reward recipient")
		}
		prev = a.Address
		w, err := amount(a.Work, 300)
		if err != nil || w.Sign() == 0 {
			return errors.New("invalid participant work")
		}
		sum.Add(sum, w)
		n, err := amount(a.AmountAtomic, 128)
		if err != nil {
			return err
		}
		total.Add(total, n)
	}
	if total.Cmp(gross) != 0 || sum.Cmp(work) != 0 {
		return errors.New("reward ledger conservation failure")
	}
	weights := make(map[string]*big.Int, len(r.Allocations))
	for _, a := range r.Allocations {
		weights[a.Address], _ = amount(a.Work, 300)
	}
	_, expectedParts, err := allocate(gross, p.FeeBPS, weights, work)
	if err != nil {
		return err
	}
	for i, a := range expectedParts {
		if r.Allocations[i] != a {
			return errors.New("reward allocation differs from deterministic split")
		}
	}
	if p.Mode == "solo" && len(r.Allocations) != 1 {
		return errors.New("invalid solo allocation")
	}
	return nil
}

type taggedShare struct {
	Status  string `json:"status"`
	Worker  string `json:"worker"`
	PreHash string `json:"preHash"`
	Nonce   string `json:"nonceBE"`
	Work    string `json:"work"`
	Diff    uint64 `json:"shareDifficulty"`
	Policy  string `json:"accountingPolicy"`
	Head    string `json:"head"`
	Network string `json:"networkDifficulty"`
}
type workItem struct {
	wallet, id string
	weight     *big.Int
}

func walletFromWorker(w string) (string, error) {
	addr, rig, has := strings.Cut(w, ".")
	if !addressValid(addr) || (has && !workerPattern.MatchString(rig)) {
		return "", errors.New("invalid journal worker")
	}
	return addr, nil
}

// Scan only fully committed v0.6 share rows, in durable acceptance order.
// The candidate's OWN accepted share is the cutoff, not a timestamp or the
// later RPC response. Credit a partial oldest share if the window straddles it.
func (s *rewardLedger) candidatePolicy(c blockRecord) string {
	if c.PolicyID != "" {
		return c.PolicyID
	}
	if s.legacyPolicyID != "" {
		return s.legacyPolicyID
	}
	return s.policyID
}
func (s *rewardLedger) policyFor(id string) (distributionPolicy, bool) {
	if id == s.policyID {
		return s.policy, true
	}
	p, ok := s.policies[id]
	return p, ok
}
func (s *rewardLedger) window(journal string, c blockRecord) (map[string]*big.Int, *big.Int, *big.Int, error) {
	policyID := s.candidatePolicy(c)
	p, ok := s.policyFor(policyID)
	if !ok {
		return nil, nil, nil, errors.New("unknown candidate distribution policy")
	}

	target, ok := parseDiff(c.NetworkDifficulty)
	if !ok {
		return nil, nil, nil, errors.New("invalid candidate difficulty")
	}
	target.Mul(target, new(big.Int).SetUint64(uint64(p.POOLMultiplier)))
	f, err := os.Open(journal)
	if err != nil {
		return nil, nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, nil, nil, err
	}
	if info.Size() > maxAccountingJournal {
		return nil, nil, nil, errors.New("share journal exceeds preview scan limit; review required")
	}
	r := bufio.NewReaderSize(io.LimitReader(f, info.Size()), maxJournalLine)
	queue := make([]workItem, 0)
	start := 0
	sum := new(big.Int)
	live := map[string]bool{}
	wantNonce := reverseHexBytes(c.Seal[:64])
	found := false
	for {
		line, err := r.ReadSlice('\n')
		if err == io.EOF {
			break
		} // incomplete concurrent append cannot be a finalized candidate cutoff
		if err != nil {
			return nil, nil, nil, err
		}
		var a taggedShare
		if err = json.Unmarshal(line, &a); err != nil {
			return nil, nil, nil, fmt.Errorf("invalid share journal row: %w", err)
		}
		if a.Status != "share" {
			continue
		}
		if a.Policy != policyID {
			previous, known := s.policyFor(a.Policy)
			if p.Version < 2 || !known || previous.Mode != p.Mode {
				continue
			}
		}
		pre, pok := decode32(a.PreHash)
		nonce, nok := decode32(a.Nonce)
		work, wok := decode32(a.Work)
		wallet, werr := walletFromWorker(a.Worker)
		if !pok || !nok || !wok || werr != nil || a.Diff < 1 || a.Diff > 9007199254740992 || !meets(work, new(big.Int).SetUint64(a.Diff)) {
			return nil, nil, nil, errors.New("invalid tagged accepted share")
		}
		id := pre + nonce
		isCandidate := a.PreHash == c.PreHash && nonce == wantNonce
		if isCandidate && (a.Policy != policyID || a.Worker != c.Worker || work != c.Seal[64:] || a.Head != c.Parent || a.Network != c.NetworkDifficulty || a.Diff != c.ShareDifficulty) {
			return nil, nil, nil, errors.New("candidate share identity mismatch")
		}
		if p.Mode == "solo" {
			if isCandidate {
				w := new(big.Int).SetUint64(a.Diff)
				return map[string]*big.Int{wallet: w}, new(big.Int).Set(w), new(big.Int).Set(w), nil
			}
			continue
		}
		if live[id] {
			return nil, nil, nil, errors.New("duplicate accepted share in reward window")
		}
		w := new(big.Int).SetUint64(a.Diff)
		sum.Add(sum, w)
		live[id] = true
		queue = append(queue, workItem{wallet, id, w})
		for sum.Cmp(target) > 0 && start < len(queue) {
			excess := new(big.Int).Sub(sum, target)
			first := &queue[start]
			if excess.Cmp(first.weight) >= 0 {
				sum.Sub(sum, first.weight)
				delete(live, first.id)
				queue[start] = workItem{}
				start++
			} else {
				first.weight.Sub(first.weight, excess)
				sum.Sub(sum, excess)
				break
			}
		}
		if len(queue)-start > maxWindowShares {
			return nil, nil, nil, errors.New("POOL window exceeds preview memory bound")
		}
		if start > 4096 && start > len(queue)/2 {
			queue = append([]workItem(nil), queue[start:]...)
			start = 0
		}
		if isCandidate {
			found = true
			break
		}
	}
	if !found {
		return nil, nil, nil, errors.New("no v0.6 tagged candidate share: historical block needs review")
	}
	result := map[string]*big.Int{}
	for _, item := range queue[start:] {
		if result[item.wallet] == nil {
			result[item.wallet] = new(big.Int)
		}
		result[item.wallet].Add(result[item.wallet], item.weight)
	}
	if len(result) > maxRecipients {
		return nil, nil, nil, errors.New("too many reward recipients")
	}
	return result, sum, target, nil
}

// Deterministic largest-remainder distribution: preserve every atomic unit.
func allocate(gross *big.Int, bps uint32, weights map[string]*big.Int, total *big.Int) (*big.Int, []rewardAllocation, error) {
	if gross.Sign() <= 0 || total.Sign() <= 0 || len(weights) == 0 {
		return nil, nil, errors.New("empty reward")
	}
	fee := new(big.Int).Div(new(big.Int).Mul(gross, new(big.Int).SetUint64(uint64(bps))), big.NewInt(10000))
	net := new(big.Int).Sub(gross, fee)
	type part struct {
		address           string
		amount, rem, work *big.Int
	}
	parts := make([]part, 0, len(weights))
	used := new(big.Int)
	sum := new(big.Int)
	for addr, w := range weights {
		if w.Sign() <= 0 {
			return nil, nil, errors.New("invalid weight")
		}
		q, r := new(big.Int), new(big.Int)
		q.QuoRem(new(big.Int).Mul(net, w), total, r)
		parts = append(parts, part{addr, q, r, w})
		used.Add(used, q)
		sum.Add(sum, w)
	}
	if sum.Cmp(total) != 0 {
		return nil, nil, errors.New("weight sum mismatch")
	}
	sort.Slice(parts, func(i, j int) bool {
		n := parts[i].rem.Cmp(parts[j].rem)
		if n != 0 {
			return n > 0
		}
		return parts[i].address < parts[j].address
	})
	left := new(big.Int).Sub(net, used)
	if !left.IsInt64() || left.Sign() < 0 || left.Int64() >= int64(len(parts)) {
		return nil, nil, errors.New("allocation remainder mismatch")
	}
	for i := int64(0); i < left.Int64(); i++ {
		parts[i].amount.Add(parts[i].amount, big.NewInt(1))
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].address < parts[j].address })
	out := make([]rewardAllocation, 0, len(parts))
	for _, p := range parts {
		out = append(out, rewardAllocation{p.address, p.work.String(), p.amount.String()})
	}
	return fee, out, nil
}
func (s *rewardLedger) readRewardProof(c blockRecord, evidenceDirectory string, account []byte, rule uint8) (depositEvidence, string, error) {
	var empty depositEvidence
	name, ok := decode32(c.Hash)
	if !ok {
		return empty, "", errors.New("invalid block hash")
	}
	raw, err := readBounded(filepath.Join(evidenceDirectory, "block-"+name+".json"), 16<<20)
	if err != nil {
		return empty, "", err
	}
	var ev rewardEvidence
	if err = json.Unmarshal(raw, &ev); err != nil {
		return empty, "", err
	}
	if ev.Genesis != s.policy.Genesis || ev.RewardAddress != s.policy.RewardAddress || ev.BlockHash != c.Hash || ev.CandidateID != c.ID || ev.ParentHash != c.Parent || ev.Height != c.Height {
		return empty, "", errors.New("reward evidence identity mismatch")
	}
	mh, ok := decode32(ev.MetadataHash)
	if !ok {
		return empty, "", errors.New("invalid metadata hash")
	}
	meta, err := readBounded(filepath.Join(evidenceDirectory, "metadata-"+mh+".scale"), 8<<20)
	if err != nil {
		return empty, "", err
	}
	if hashHex(meta) != ev.MetadataHash {
		return empty, "", errors.New("metadata checksum mismatch")
	}
	events, err := strictHex(ev.EventsScale)
	if err != nil {
		return empty, "", err
	}
	deposit, err := decodeSubsidy(meta, events, account, ev.Runtime, c.Height)
	if err != nil {
		return empty, "", err
	}
	deposit.metadataHash = ev.MetadataHash
	deposit.nativeFees, deposit.feeReview, err = nativeFeesByRule(meta, events, account, rule)
	if err != nil {
		return empty, "", err
	}

	return deposit, hashHex(raw), nil
}
func (s *rewardLedger) prepare(c blockRecord, evidenceDirectory, journal string, account []byte) (rewardRecord, error) {
	var empty rewardRecord
	deposit, evHash, err := s.readRewardProof(c, evidenceDirectory, account, feeRuleZeroTip)
	if err != nil {
		return empty, err
	}
	weights, work, target, err := s.window(journal, c)
	if err != nil {
		return empty, err
	}
	p, ok := s.policyFor(s.candidatePolicy(c))
	if !ok {
		return empty, errors.New("unknown distribution policy")
	}
	gross := new(big.Int).Add(deposit.amount, deposit.nativeFees)
	fee, parts, err := allocate(gross, p.FeeBPS, weights, work)
	if err != nil {
		return empty, err
	}
	rec := rewardRecord{FeeRule: feeRuleZeroTip, PolicyID: s.candidatePolicy(c), CandidateID: c.ID, BlockHash: c.Hash, Height: c.Height, MetadataHash: deposit.metadataHash, EvidenceHash: evHash, EventIndex: deposit.index, RewardAtomic: gross.String(), FeeAtomic: fee.String(), WindowWork: work.String(), TargetWork: target.String(), Allocations: parts, SubsidyAtomic: deposit.amount.String(), NativeFeeAtomic: deposit.nativeFees.String(), FeeReview: deposit.feeReview}
	if err := s.validate(rec); err != nil {
		return empty, err
	}
	if err := s.bindRewardCandidate(&rec, c); err != nil {
		return empty, err
	}
	return rec, nil
}

func matchesRewardProof(proof depositEvidence, r rewardRecord) bool {
	if proof.amount == nil {
		return false
	}
	if r.SubsidyAtomic == "" {
		return proof.amount.String() == r.RewardAtomic
	}
	return proof.nativeFees != nil && proof.amount.String() == r.SubsidyAtomic && proof.nativeFees.String() == r.NativeFeeAtomic && proof.feeReview == r.FeeReview && new(big.Int).Add(proof.amount, proof.nativeFees).String() == r.RewardAtomic
}

// One background writer. A durable immutable per-block file is the commit,
// and on restart it is read exactly once. No Redis float-based money tracking.
func (e *Engine) reconcileAccounting() {
	s := e.ledger
	if s == nil || e.blocks == nil {
		return
	}
	e.blocks.mu.Lock()
	all := make([]blockRecord, 0)
	for _, c := range e.blocks.records {
		if c.Status == "finalized" && c.Evidence == "captured" {
			all = append(all, c)
		}
	}
	account := append([]byte(nil), e.blocks.account...)
	e.blocks.mu.Unlock()
	sort.Slice(all, func(i, j int) bool { return all[i].Height < all[j].Height })
	s.mu.Lock()
	todo := make([]blockRecord, 0)
	for _, c := range all {
		if _, ok := s.records[c.Hash]; !ok {
			todo = append(todo, c)
		}
	}
	if len(todo) > 0 {
		idx := s.cursor % len(todo)
		todo = []blockRecord{todo[idx]}
		s.cursor++
	}
	s.mu.Unlock()
	for _, c := range todo {
		rec, err := s.prepare(c, e.evidenceDirectory, e.journalPath, account)
		s.mu.Lock()
		if err == nil {
			b, encErr := jsonBytes(rec)
			if encErr != nil {
				err = encErr
			} else {
				err = writeEvidence(filepath.Join(s.dir, "rewards"), "block-"+strings.TrimPrefix(c.Hash, "0x")+".json", b)
			}
		}
		if err != nil {
			if s.reviewed[c.Hash] != err.Error() {
				log.Warnf("Numen reward review at height %d: %v", c.Height, err)
			}
			s.reviewed[c.Hash] = err.Error()
		} else {
			s.records[c.Hash] = rec
			delete(s.reviewed, c.Hash)
			policy, _ := s.policyFor(rec.PolicyID)
			s.insight.index(rec, policy.Mode, c.Worker, time.Now().Unix())
			s.insight.unresolved += rec.FeeReview
			log.Infof("Numen reward ledger: height=%d mode=%s reward=%s atomic fee=%s atomic allocations=%d; credited, not yet paid", c.Height, config.NormalizePoolMode(policy.Mode), rec.RewardAtomic, rec.FeeAtomic, len(rec.Allocations))
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkedAt = time.Now().Unix()
	if len(s.reviewed) > 0 {
		s.status = "review"
	} else {
		s.status = "preview"
	}
	if err := s.writePreviewLocked(); err != nil {
		s.status = "degraded"
		log.Warn("Numen payout preview: ", err)
	}
}

func (s *rewardLedger) sumsLocked() (map[string]*big.Int, map[string]int, *big.Int, *big.Int) {
	balances := map[string]*big.Int{}
	counts := map[string]int{}
	gross, fees := new(big.Int), new(big.Int)
	for _, rec := range s.records {
		n, _ := amount(rec.RewardAtomic, 128)
		gross.Add(gross, n)
		n, _ = amount(rec.FeeAtomic, 128)
		fees.Add(fees, n)
		for _, a := range rec.Allocations {
			if balances[a.Address] == nil {
				balances[a.Address] = new(big.Int)
			}
			n, _ = amount(a.AmountAtomic, 128)
			balances[a.Address].Add(balances[a.Address], n)
			counts[a.Address]++
		}
	}
	return balances, counts, gross, fees
}

type previewPayment struct {
	Address      string `json:"address"`
	AmountAtomic string `json:"amountAtomic"`
}
type payoutPreview struct {
	Status     string           `json:"status"`
	PolicyID   string           `json:"policyId"`
	Minimum    string           `json:"minimumPayoutAtomic"`
	Blocks     []string         `json:"blocks"`
	Recipients []previewPayment `json:"recipients"`
}

func (s *rewardLedger) writePreviewLocked() error {
	balances, modeErr := s.eligibleByModeLocked(time.Now().Unix())
	p := payoutPreview{"preview_only_not_a_transaction", s.policyID, s.minimum.String(), []string{}, []previewPayment{}}
	if modeErr != nil {
		p.Status = "review_mode_attribution"
	}
	for h := range s.records {
		p.Blocks = append(p.Blocks, h)
	}
	sort.Strings(p.Blocks)
	for a, b := range balances {
		p.Recipients = append(p.Recipients, previewPayment{a, b.String()})
	}
	sort.Slice(p.Recipients, func(i, j int) bool { return p.Recipients[i].Address < p.Recipients[j].Address })
	b, err := jsonBytes(p)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, "payout-preview.json")
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, b) {
		return nil
	}
	f, err := os.CreateTemp(s.dir, ".preview-")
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
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncEvidenceDirs(s.dir)
}
func (e *Engine) AccountingStatus() engine.AccountingStats {
	s := e.ledger
	if s == nil {
		return engine.AccountingStats{Status: "unavailable"}
	}
	e.blocks.mu.Lock()
	finalized := 0
	for _, c := range e.blocks.records {
		if c.Status == "finalized" {
			finalized++
		}
	}
	e.blocks.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	allCredits, _, gross, fee := s.sumsLocked()
	now := time.Now().Unix()
	var windows [3]big.Int
	var undatedRevenue, invalidRevenue bool
	poolFee, soloFee, unknownFee := new(big.Int), new(big.Int), new(big.Int)
	for _, rec := range s.records {
		n, err := amount(rec.FeeAtomic, 128)
		if err != nil {
			invalidRevenue = true
			continue
		}
		if rec.FoundAt <= 0 || rec.FoundAt > now {
			undatedRevenue = true
		}
		for i, days := range []int64{1, 7, 30} {
			if age := now - rec.FoundAt; rec.FoundAt > 0 && age >= 0 && age < days*86400 {
				windows[i].Add(&windows[i], n)
			}
		}
		p, ok := s.policyFor(rec.PolicyID)
		switch {
		case ok && p.Mode == "pool":
			poolFee.Add(poolFee, n)
		case ok && p.Mode == "solo":
			soloFee.Add(soloFee, n)
		default:
			unknownFee.Add(unknownFee, n)
		}
	}
	balances, paid, held := s.subtractDebitsLocked(allCredits)
	modeEligible, modeErr := s.eligibleByModeLocked(time.Now().Unix())
	eligible, paidSum, heldSum, outstanding, selfCredit := new(big.Int), new(big.Int), new(big.Int), new(big.Int), new(big.Int)
	n := 0
	for a, b := range balances {
		if a == s.policy.RewardAddress {
			selfCredit.Set(b)
			continue
		}
		outstanding.Add(outstanding, b)
		if v := modeEligible[a]; v != nil {
			eligible.Add(eligible, v)
			n++
		}
	}
	for _, b := range paid {
		paidSum.Add(paidSum, b)
	}
	for _, b := range held {
		heldSum.Add(heldSum, b)
	}
	sub, native := new(big.Int), new(big.Int)
	feeReview := 0
	for _, r := range s.records {
		sv := r.SubsidyAtomic
		if sv == "" {
			sv = r.RewardAtomic
		}
		v, _ := amount(sv, 128)
		sub.Add(sub, v)
		if r.NativeFeeAtomic != "" {
			v, _ = amount(r.NativeFeeAtomic, 128)
			native.Add(native, v)
		}
		feeReview += r.FeeReview
	}
	pstatus := "disabled"
	enabled := false
	paidBatches, pendingBatches := 0, 0
	actualFees, knownFees, missingFees := "", 0, 0
	if p := s.payouts; p != nil {
		actualFees, knownFees, missingFees = p.actualFeeStats()
		pstatus = p.status
		if modeErr != nil {
			pstatus = "review"
		}
		enabled = p.enabled
		for _, i := range p.items {
			switch i.Progress.State {
			case "paid":
				paidBatches++
			case "pending", "review":
				pendingBatches++
			}
		}
	}
	mode := s.policy.Mode
	if e.mixedModes {
		mode = "mixed"
	}
	daily := ""
	if s.payouts != nil && s.payouts.dailyMinimum != nil {
		daily = s.payouts.dailyMinimum.String()
	}
	profit := profitLossPeriods(now, &windows, fee, s.payouts, !invalidRevenue && s.payouts != nil && missingFees == 0 && knownFees == paidBatches && s.insight.unresolved == 0 && len(s.reviewed) == 0 && finalized <= len(s.records) && s.status != "degraded" && s.status != "review", undatedRevenue)
	return engine.AccountingStats{ProfitLoss: profit, DailyPayoutEnabled: enabled && daily != "", DailyMinimumPayoutAtomic: daily, Commission24: windows[0].String(), Commission7: windows[1].String(), Commission30: windows[2].String(), HistoricalDifference: s.insight.historic.String(), RemainingFeeReviews: s.insight.unresolved, RuntimeChangedAt: s.runtimeChanged, MetadataChangedAt: s.metadataChanged, ProbeStale: s.probe.stale(now), PayoutActualFeeAtomic: actualFees, PayoutFeeKnownBatches: knownFees, PayoutFeeMissingBatches: missingFees, PoolFeeAtomic: poolFee.String(), SoloFeeAtomic: soloFee.String(), UnclassifiedFeeAtomic: unknownFee.String(), Status: s.status, Mode: mode, FeeBPS: s.policy.FeeBPS, POOLMultiplier: s.policy.POOLMultiplier, MinimumPayoutAtomic: s.minimum.String(), AccountedBlocks: len(s.records), ReviewBlocks: len(s.reviewed), PendingBlocks: max(0, finalized-len(s.records)-len(s.reviewed)), RewardAtomic: gross.String(), FeeAtomic: fee.String(), AllocatedAtomic: new(big.Int).Sub(gross, fee).String(), EligibleAtomic: eligible.String(), EligibleMiners: n, PaidAtomic: paidSum.String(), RuntimeStatus: s.probe.Status, RuntimeProbeStage: s.probe.Stage, PayoutSchemaStatus: s.probe.PayoutSchemaStatus, RuntimeSpecVersion: s.probe.Spec, RuntimeTransactionVersion: s.probe.TransactionVersion, MetadataVersion: s.probe.MetadataVersion, SampleHeight: s.probe.Height, SampleRewardAtomic: s.probe.RewardAtomic, SampleNativeFeeAtomic: s.probe.SampleNativeFeeAtomic, SampleFeeReview: s.probe.SampleFeeReview, PayoutCallReady: s.probe.PayoutCallReady, RuntimeCheckedAt: s.probe.UpdatedAt, AutoPaymentEnabled: enabled, UpdatedAt: s.checkedAt, SubsidyAtomic: sub.String(), NativeFeeAtomic: native.String(), FeeReviewEvents: feeReview, PayoutStatus: pstatus, PendingPaymentAtomic: heldSum.String(), OutstandingAtomic: outstanding.String(), SelfCreditAtomic: selfCredit.String(), FinalizedPayments: paidBatches, PendingPaymentBatches: pendingBatches}

}
func (e *Engine) MinerAccounting(address string) (engine.MinerAccounting, error) {
	out := engine.MinerAccounting{Address: address, Status: "preview", AccountedAtomic: "0", EligibleAtomic: "0", PaidAtomic: "0", Payments: []engine.PaymentView{}, OutstandingAtomic: "0", PendingAtomic: "0", SelfCreditAtomic: "0"}
	if !addressValid(address) {
		return out, errors.New("invalid SS58 address")
	}
	s := e.ledger
	if s == nil {
		return out, errors.New("accounting unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insight.view(address, time.Now().Unix(), &out)
	out.MinimumPayoutAtomic = s.minimumFor(address).String()
	if p := s.payouts; p != nil && p.enabled && p.dailyMinimum != nil {
		out.DailyPayoutEnabled = true
		out.DailyMinimumPayoutAtomic = p.dailyFor(s, address).String()
	}
	out.Status = s.status
	gross, counts, _, _ := s.sumsLocked()
	if b := gross[address]; b != nil {
		out.AccountedAtomic = b.String()
		out.Blocks = counts[address]
	}
	balances, paid, held := s.subtractDebitsLocked(gross)
	if b := balances[address]; b != nil {
		if address == s.policy.RewardAddress {
			out.SelfCreditAtomic = b.String()
		} else {
			out.OutstandingAtomic = b.String()
			if eligible, err := s.eligibility(time.Now().Unix(), &out); err != nil {
				out.Status = "review"
			} else if v := eligible[address]; v != nil {
				out.EligibleAtomic = v.String()
			}
		}
	}
	if b := paid[address]; b != nil {
		out.PaidAtomic = b.String()
	}
	if b := held[address]; b != nil {
		out.PendingAtomic = b.String()
	}
	if s.payouts != nil {
		for _, item := range s.payouts.items {
			if item.Progress.State != "paid" {
				continue
			}
			for _, r := range item.Intent.Request.Recipients {
				if r.Address == address {
					paidAt := item.Progress.PaidAt
					if cached, ok := e.publicPayoutTimes.Load(item.Progress.FinalizedHash); paidAt == 0 && ok {
						paidAt, _ = cached.(int64)
					}
					out.Payments = append(out.Payments, engine.PaymentView{PaidAt: paidAt, RewardMode: item.Intent.Mode, AmountAtomic: r.AmountAtomic, TxHash: item.Intent.Hash, BlockHash: item.Progress.FinalizedHash, Height: item.Progress.FinalizedHeight})
				}
			}
		}
		sort.Slice(out.Payments, func(i, j int) bool { return out.Payments[i].Height > out.Payments[j].Height })
		if len(out.Payments) > 100 {
			out.Payments = out.Payments[:100]
		}
	}

	return out, nil
}

// ModeRewards reports finalized allocations, not transfers.
func (e *Engine) ModeRewards() map[string]map[string]string {
	if e.ledger == nil {
		return nil
	}
	s := e.ledger
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]map[string]string{"pool": {}, "solo": {}}
	for _, r := range s.records {
		p, ok := s.policies[r.PolicyID]
		if !ok {
			continue
		}
		group := out[config.NormalizePoolMode(p.Mode)]
		if group == nil {
			continue
		}
		for _, a := range r.Allocations {
			n, ok := new(big.Int).SetString(a.AmountAtomic, 10)
			if !ok {
				continue
			}
			old, ok := new(big.Int).SetString(group[a.Address], 10)
			if ok {
				n.Add(n, old)
			}
			group[a.Address] = n.String()
		}
	}
	return out
}
