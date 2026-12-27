package numen

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/numen-network/numen-pool/engine"
)

const maxJournalLine = 1 << 20

type blockRecord struct {
	engine.BlockView
	Genesis           string `json:"genesis"`
	RewardAddress     string `json:"rewardAddress"`
	Parent            string `json:"parent"`
	PreHash           string `json:"preHash"`
	Seal              string `json:"seal"` // exact SCALE payload submitted to node, hex without 0x
	Worker            string `json:"worker"`
	NetworkDifficulty string `json:"networkDifficulty"`
	PolicyID          string `json:"policyId,omitempty"`
	ShareDifficulty   uint64 `json:"shareDifficulty"`
}
type blockJournalRow struct {
	Kind          string       `json:"kind"`
	Record        *blockRecord `json:"record,omitempty"`
	Genesis       string       `json:"genesis,omitempty"`
	RewardAddress string       `json:"rewardAddress,omitempty"`
}
type blockStore struct {
	mu                          sync.Mutex
	file                        *os.File
	records                     map[string]blockRecord
	genesis, address            string
	account                     []byte
	migrated                    bool
	fault                       bool // a failed append/fsync halts transitions until restart
	status                      string
	checkedAt                   int64
	chainReady                  bool
	bestHeight, finalizedHeight uint64
	cursor                      int
	evidenceCursor              int
}

func terminal(status string) bool { return status == "finalized" || status == "not_canonical" }
func (s *blockStore) validate(c blockRecord) error {
	if c.Genesis != s.genesis || c.RewardAddress != s.address {
		return errors.New("block journal belongs to a different chain or reward address")
	}
	p, pok := decode32(c.Parent)
	pre, ok := decode32(c.PreHash)
	seal, err := hex.DecodeString(c.Seal)
	if !pok || !ok || err != nil || len(seal) != 64 || c.Parent != "0x"+p || c.PreHash != "0x"+pre || c.FoundAt <= 0 || c.UpdatedAt < c.FoundAt {
		return errors.New("invalid candidate journal record")
	}
	if c.PolicyID != "" {
		if _, ok := decode32(c.PolicyID); !ok {
			return errors.New("invalid candidate policy")
		}
	}
	if c.ID != candidateID(pre, c.Seal) {
		return errors.New("invalid candidate identity")
	}
	diff, ok := parseDiff(c.NetworkDifficulty)
	if !ok || c.ShareDifficulty < 1 || c.ShareDifficulty > 9007199254740992 || !meets(c.Seal[64:], diff) {
		return errors.New("invalid candidate difficulty")
	}
	switch c.Status {
	case "pending", "canonical", "finalized", "not_canonical":
	default:
		return errors.New("invalid candidate status")
	}
	switch c.Submission {
	case "pending", "imported", "rejected", "unknown":
	default:
		return errors.New("invalid submission status")
	}
	if c.Status == "canonical" || c.Status == "finalized" {
		if _, ok := decode32(c.Hash); !ok || c.Height == 0 {
			return errors.New("chain match lacks block identity")
		}
	}
	if c.Status == "finalized" && c.FinalizedAt <= 0 {
		return errors.New("finalization timestamp missing")
	}
	if c.Status != "finalized" && (c.Evidence != "" || c.FinalizedAt != 0) {
		return errors.New("invalid evidence state")
	}
	if c.Status == "finalized" && c.Evidence != "pending" && c.Evidence != "captured" {
		return errors.New("invalid evidence status")
	}
	return nil
}
func candidateID(pre, seal string) string {
	a, _ := hex.DecodeString(pre)
	b, _ := hex.DecodeString(seal)
	return hashHex(append(a, b...))
}
func openBlockStore(path, genesis, address string) (*blockStore, error) {
	account, err := accountBytes(address)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	if err = lockBlockJournal(f); err != nil {
		return nil, fmt.Errorf("block journal already in use: %w", err)
	}
	if err = f.Chmod(0600); err != nil {
		return nil, err
	}
	s := &blockStore{file: f, records: map[string]blockRecord{}, genesis: genesis, address: address, account: account, status: "idle"}
	reader := bufio.NewReaderSize(f, maxJournalLine)
	var offset int64
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF {
			if len(line) > 0 { // uncommitted torn tail only; prior complete rows remain
				if err = f.Truncate(offset); err != nil {
					return nil, err
				}
				if err = f.Sync(); err != nil {
					return nil, err
				}
				log.Warn("discarded incomplete block journal tail")
			}
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read block journal: %w", err)
		}
		offset += int64(len(line))
		var row blockJournalRow
		if err = json.Unmarshal(line, &row); err != nil {
			return nil, fmt.Errorf("invalid complete block journal row: %w", err)
		}
		switch row.Kind {
		case "metadata":
			if row.Genesis != genesis || row.RewardAddress != address {
				return nil, errors.New("block journal identity mismatch")
			}
		case "migrated":
			if row.Genesis != genesis || row.RewardAddress != address {
				return nil, errors.New("migration identity mismatch")
			}
			s.migrated = true
		case "record":
			if row.Record == nil {
				return nil, errors.New("empty block journal record")
			}
			c := *row.Record
			if err = s.validate(c); err != nil {
				return nil, err
			}
			if prev, exists := s.records[c.ID]; exists {
				if prev.Parent != c.Parent || prev.PreHash != c.PreHash || prev.Seal != c.Seal || prev.Worker != c.Worker || prev.FoundAt != c.FoundAt || prev.PolicyID != c.PolicyID {
					return nil, errors.New("candidate identity changed")
				}
				if terminal(prev.Status) && (prev.Status != c.Status || prev.Hash != c.Hash || prev.Height != c.Height) {
					return nil, errors.New("terminal candidate changed")
				}
			}
			s.records[c.ID] = c
		default:
			return nil, errors.New("unknown block journal record")
		}
	}
	if offset == 0 {
		if err = s.appendLocked(blockJournalRow{Kind: "metadata", Genesis: genesis, RewardAddress: address}); err != nil {
			return nil, err
		}
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	err = parent.Sync()
	_ = parent.Close()
	if err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}
func (s *blockStore) appendLocked(row blockJournalRow) error {
	if s.fault {
		return errors.New("block journal fault: restart after inspecting disk")
	}
	b, err := json.Marshal(row)
	if err != nil {
		return err
	}
	if len(b) >= maxJournalLine {
		return errors.New("block record exceeds limit")
	}
	if _, err = s.file.Write(append(b, '\n')); err != nil {
		s.fault = true
		return err
	}
	if err = s.file.Sync(); err != nil {
		s.fault = true
		return err
	}
	return nil
}
func (s *blockStore) persistLocked(c blockRecord) error {
	if err := s.validate(c); err != nil {
		return err
	}
	if err := s.appendLocked(blockJournalRow{Kind: "record", Record: &c}); err != nil {
		return err
	}
	s.records[c.ID] = c
	return nil
}

// Add is called before mining_submitSeal. The identity is independent of the
// in-memory job ID, which changes after a restart.
func (s *blockStore) Add(j *job, worker, nonce, work string, diff uint64, found int64, policy ...string) (string, error) {
	parent, ok := decode32(j.head)
	if !ok {
		return "", errors.New("invalid candidate parent")
	}
	c := blockRecord{BlockView: engine.BlockView{Status: "pending", Submission: "pending", FoundAt: found, UpdatedAt: found}, Genesis: s.genesis, RewardAddress: s.address, Parent: "0x" + parent, PreHash: "0x" + j.pre, Seal: reverseHexBytes(nonce) + work, Worker: worker, NetworkDifficulty: j.diff.String(), ShareDifficulty: diff}
	if len(policy) > 0 {
		c.PolicyID = policy[0]
	}
	c.ID = candidateID(j.pre, c.Seal)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fault {
		return "", errors.New("block journal fault")
	}
	if _, exists := s.records[c.ID]; exists {
		return c.ID, errors.New("candidate already recorded; not resubmitting")
	}
	return c.ID, s.persistLocked(c)
}
func (s *blockStore) submission(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.records[id]
	if !ok {
		return errors.New("candidate missing")
	}
	if c.Submission == status {
		return nil
	}
	c.Submission = status
	c.UpdatedAt = max(c.UpdatedAt, time.Now().Unix())
	return s.persistLocked(c)
}
func (s *blockStore) observe(id, status, hash string, height uint64, now int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.records[id]
	if !ok {
		return errors.New("candidate missing")
	}
	if terminal(c.Status) {
		return nil
	}
	if status == c.Status && hash == c.Hash && height == c.Height {
		return nil
	}
	c.Status, c.Hash, c.Height = status, hash, height
	c.UpdatedAt = max(c.UpdatedAt, now)
	if status == "finalized" {
		c.FinalizedAt = now
		c.Evidence = "pending"
	}
	return s.persistLocked(c)
}
func (s *blockStore) evidenceCaptured(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.records[id]
	if !ok || c.Status != "finalized" {
		return errors.New("candidate not finalized")
	}
	if c.Evidence == "captured" {
		return nil
	}
	c.Evidence = "captured"
	c.UpdatedAt = max(c.UpdatedAt, time.Now().Unix())
	return s.persistLocked(c)
}
func (s *blockStore) health(status string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	if at > 0 {
		s.checkedAt = at
	}
}
func (s *blockStore) finishProbe(status string, ready bool, best, final uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	s.checkedAt = time.Now().Unix()
	s.chainReady = ready
	if ready {
		s.bestHeight = best
		s.finalizedHeight = final
	}
}
func (s *blockStore) hasPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.records {
		if !terminal(v.Status) {
			return true
		}
	}
	return false
}
func (s *blockStore) pendingBatch(limit int) []blockRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fault {
		return nil
	}
	all := make([]blockRecord, 0)
	for _, v := range s.records {
		if !terminal(v.Status) {
			all = append(all, v)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if len(all) == 0 {
		return nil
	}
	n := min(len(all), limit)
	out := make([]blockRecord, 0, n)
	start := s.cursor % len(all)
	for i := 0; i < n; i++ {
		out = append(out, all[(start+i)%len(all)])
	}
	s.cursor = (start + n) % len(all)
	return out
}
func (s *blockStore) evidenceBatch(limit int) []blockRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fault {
		return nil
	}
	all := []blockRecord{}
	for _, v := range s.records {
		if v.Status == "finalized" && v.Evidence != "captured" {
			all = append(all, v)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	if len(all) == 0 {
		return nil
	}
	n := min(len(all), limit)
	start := s.evidenceCursor % len(all)
	out := make([]blockRecord, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, all[(start+i)%len(all)])
	}
	s.evidenceCursor = (start + n) % len(all)
	return out
}
func (s *blockStore) stats() engine.BlockStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	stats := engine.BlockStats{Status: s.status, ChainReady: s.chainReady, BestHeight: s.bestHeight, FinalizedHeight: s.finalizedHeight, UpdatedAt: s.checkedAt, Candidates: len(s.records), Blocks: []engine.BlockView{}}
	if s.fault {
		stats.Status = "degraded"
	}
	for _, c := range s.records {
		switch c.Status {
		case "pending":
			stats.Pending++
		case "canonical":
			stats.Canonical++
		case "finalized":
			stats.Finalized++
			stats.LastFinalizedFoundAt = max(stats.LastFinalizedFoundAt, c.FoundAt)
		case "not_canonical":
			stats.NotCanonical++
		}
		stats.Blocks = append(stats.Blocks, c.BlockView)
	}
	sort.Slice(stats.Blocks, func(i, j int) bool {
		if stats.Blocks[i].FoundAt == stats.Blocks[j].FoundAt {
			return stats.Blocks[i].ID < stats.Blocks[j].ID
		}
		return stats.Blocks[i].FoundAt > stats.Blocks[j].FoundAt
	})
	if len(stats.Blocks) > 100 {
		stats.Blocks = stats.Blocks[:100]
	}
	return stats
}

// Upgrade from the pre-v0.5 canonical share journal, once, without replaying
// shares or resubmitting seals. Every imported candidate is still rechecked
// against the configured chain and author. Retain original history untouched.
func (s *blockStore) migrate(path string) error {
	if s.migrated {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, maxJournalLine)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF {
			if len(line) > 0 {
				log.Warn("ignored incomplete legacy share journal tail")
			}
			break
		}
		if err != nil {
			return fmt.Errorf("read legacy journal: %w", err)
		}
		var row struct {
			Time              time.Time `json:"time"`
			Status            string    `json:"status"`
			Head              string    `json:"head"`
			PreHash           string    `json:"preHash"`
			Worker            string    `json:"worker"`
			Nonce             string    `json:"nonceBE"`
			Work              string    `json:"work"`
			ShareDifficulty   uint64    `json:"shareDifficulty"`
			NetworkDifficulty string    `json:"networkDifficulty"`
		}
		if err = json.Unmarshal(line, &row); err != nil {
			return fmt.Errorf("invalid complete legacy journal row: %w", err)
		}
		if row.Status != "candidate" && row.Status != "imported" && row.Status != "rejected" && row.Status != "unknown" {
			continue
		}
		pre, ok := decode32(row.PreHash)
		nonce, nok := decode32(row.Nonce)
		work, wok := decode32(row.Work)
		diff, dok := parseDiff(row.NetworkDifficulty)
		wallet, _, _ := strings.Cut(row.Worker, ".")
		if !ok || !nok || !wok || !dok || !addressValid(wallet) || !meets(work, diff) {
			return errors.New("invalid legacy candidate")
		}
		id := candidateID(pre, reverseHexBytes(nonce)+work)
		if _, exists := s.records[id]; !exists {
			if _, err = s.Add(&job{head: row.Head, pre: pre, diff: diff}, row.Worker, nonce, work, row.ShareDifficulty, row.Time.Unix()); err != nil {
				return err
			}
		}
		if row.Status != "candidate" {
			if err = s.submission(id, row.Status); err != nil {
				return err
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.appendLocked(blockJournalRow{Kind: "migrated", Genesis: s.genesis, RewardAddress: s.address}); err != nil {
		return err
	}
	s.migrated = true
	return nil
}
