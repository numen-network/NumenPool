package numen

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func syntheticHeader(parent string, height uint64, state string, author []byte) rpcHeader {
	h := rpcHeader{ParentHash: parent, Number: fmt.Sprintf("0x%x", height), StateRoot: "0x" + strings.Repeat(state, 32), ExtrinsicsRoot: "0x" + strings.Repeat("33", 32)}
	h.Digest.Logs = []string{"0x" + hex.EncodeToString(digestItem(6, author))}
	return h
}
func mustHash(t *testing.T, h rpcHeader) string {
	t.Helper()
	v, err := h.hash()
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestScaleHeaderHashVector(t *testing.T) {
	account, _ := hex.DecodeString(strings.Repeat("44", 32))
	h := syntheticHeader("0x"+strings.Repeat("11", 32), 100, "22", account)
	if v := mustHash(t, h); v != "0x7be7dde02aacc183e70fb5d0a18f2ee14bc71a4028be5afee987437b059bbc1a" {
		t.Fatal(v)
	}
	seal, _ := hex.DecodeString(strings.Repeat("ab", 64))
	h.Digest.Logs = append(h.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, seal)))
	if v := mustHash(t, h); v != "0xf1216092a154e7d652c6a56f9efa2a386805c443c868e768e82eb2747d9232d8" {
		t.Fatal(v)
	}
}
func TestCandidateFinalityAndEvidence(t *testing.T) {
	verifier := os.Getenv("NUMEN_VERIFIER_TEST")
	if verifier == "" {
		t.Skip("canonical verifier required")
	}
	account, _ := accountBytes(address)
	parent := syntheticHeader("0x"+strings.Repeat("aa", 32), 100, "11", account)
	parent.Digest.Logs = append(parent.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
	parentHash := mustHash(t, parent)
	candidate := syntheticHeader(parentHash, 101, "22", account)
	preHash := mustHash(t, candidate)
	competitor := syntheticHeader(parentHash, 101, "44", account)
	competitor.Digest.Logs = append(competitor.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, make([]byte, 64))))
	competitorHash := mustHash(t, competitor)
	var candidateHash string
	best, final := parentHash, parentHash
	var submitted int
	wrongRPC := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params []any
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "chain_getBlockHash":
			if len(req.Params) == 0 {
				result = best
			} else {
				switch req.Params[0] {
				case float64(0):
					result = "0x" + genesis
				case float64(100):
					result = parentHash
				case float64(101):
					result = best
				}
			}
		case "chain_getHeader":
			switch req.Params[0] {
			case parentHash:
				result = parent
			case candidateHash:
				result = candidate
			case competitorHash:
				result = competitor
			}
			if wrongRPC && req.Params[0] == candidateHash {
				result = competitor
			}
		case "chain_getFinalizedHead":
			result = final
		case "mining_getTask":
			result = task{PreHash: preHash, Difficulty: "0x1", Miner: address, Protocol: "poscan-v1"}
		case "mining_submitSeal":
			submitted++
			if req.Params[0] != preHash {
				t.Errorf("prehash mismatch")
			}
			payload, err := hex.DecodeString(strings.TrimPrefix(req.Params[1].(string), "0x"))
			if err != nil {
				t.Error(err)
				return
			}
			candidate.Digest.Logs = append(candidate.Digest.Logs, "0x"+hex.EncodeToString(digestItem(5, payload)))
			candidateHash = mustHash(t, candidate)
			best = candidateHash
			// Simulate the connection failing after the actual block import.
			http.Error(w, "response lost", 500)
			return
		case "state_getRuntimeVersion":
			if req.Params[0] != parentHash {
				t.Error("runtime version requested at wrong block")
			}
			result = runtimeIdentity{SpecName: "numen", SpecVersion: 10400, TransactionVersion: 2}
		case "state_getMetadata":
			if req.Params[0] != parentHash {
				t.Error("metadata requested at wrong block")
			}
			result = "0x6d6574610f00" // mock-only metadata envelope
		case "state_getStorage":
			if req.Params[0] != systemEventsKey || req.Params[1] != candidateHash {
				t.Errorf("wrong event query %v", req.Params)
			}
			result = "0x00" // mock SCALE empty event vector
		default:
			t.Errorf("unexpected RPC %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	defer srv.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "shares.jsonl")
	e := New()
	e.poolAddress = address
	e.genesis = genesis
	e.rpc = newRPC(srv.URL)
	e.verifier = verifier
	e.verify = e.commandVerify
	e.verifySlots = make(chan struct{}, 1)
	var err error
	e.journal, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer e.journal.Close()
	e.blocks, err = openBlockStore(path+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.blocks.migrate(path); err != nil {
		t.Fatal(err)
	}
	e.evidenceDirectory = path + ".evidence"
	if _, err = e.refresh(); err != nil {
		t.Fatal(err)
	}
	if err = e.reconcileBlocks(); err != nil || !e.BlockStatus().ChainReady || e.BlockStatus().Candidates != 0 {
		t.Fatalf("idle live-chain readiness: %v %+v", err, e.BlockStatus())
	}
	nonce := "0102030405060708" + strings.Repeat("00", 24)
	work, err := e.verify(context.Background(), preHash[2:], nonce)
	if err != nil {
		t.Fatal(err)
	}
	s := session{[]byte{1, 2, 3, 4, 5, 6, 7, 8}, 1}
	sh := e.OnSubmit(s, []any{s.WorkerName(), e.cur.id, nonce, work})
	if sh.ErrorCode != 0 || submitted != 1 {
		t.Fatalf("candidate submission %+v/%d", sh, submitted)
	}
	b := e.BlockStatus()
	if b.Pending != 1 || b.Blocks[0].Submission != "unknown" || b.Finalized != 0 {
		t.Fatalf("RPC response lost: %+v", b)
	}
	if err = e.reconcileBlocks(); err != nil {
		t.Fatal(err)
	}
	b = e.BlockStatus()
	if b.Canonical != 1 || b.Finalized != 0 || b.Blocks[0].Hash != candidateHash {
		t.Fatalf("not yet finalized: %+v", b)
	}
	wrongRPC = true
	if err = e.reconcileBlocks(); err == nil {
		t.Fatal("mismatched header accepted")
	}
	if e.BlockStatus().Canonical != 1 || e.BlockStatus().Status != "degraded" {
		t.Fatal("RPC error changed chain result")
	}
	wrongRPC = false
	best = competitorHash
	if err = e.reconcileBlocks(); err != nil {
		t.Fatal(err)
	}
	if b = e.BlockStatus(); b.Pending != 1 || b.NotCanonical != 0 {
		t.Fatalf("pre-finality reorg marked terminal: %+v", b)
	}
	best, final = candidateHash, candidateHash
	if err = e.reconcileBlocks(); err != nil {
		t.Fatal(err)
	}
	b = e.BlockStatus()
	if b.Finalized != 1 || b.Blocks[0].Evidence != "pending" || b.Blocks[0].Hash != candidateHash {
		t.Fatalf("finality missing: %+v", b)
	}
	if err = e.captureRewardEvidence(); err != nil {
		t.Fatal(err)
	}
	if e.BlockStatus().Blocks[0].Evidence != "captured" {
		t.Fatal("metadata/events not retained")
	}
	if entries, err := os.ReadDir(e.evidenceDirectory); err != nil || len(entries) != 2 {
		t.Fatalf("evidence files %v %v", entries, err)
	}
	// A second candidate at this now-finalized height cannot be credited, even
	// if the old RPC said it imported.
	otherNonce := "0102030405060708" + strings.Repeat("01", 24)
	otherWork, err := e.verify(context.Background(), preHash[2:], otherNonce)
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.blocks.Add(e.cur, s.WorkerName(), otherNonce, otherWork, 1, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err = e.blocks.submission(id, "imported"); err != nil {
		t.Fatal(err)
	}
	if err = e.reconcileBlocks(); err != nil {
		t.Fatal(err)
	}
	b = e.BlockStatus()
	if b.Finalized != 1 || b.NotCanonical != 1 {
		t.Fatalf("false import accepted: %+v", b)
	}
	if err = e.blocks.file.Close(); err != nil {
		t.Fatal(err)
	}
	e.blocks, err = openBlockStore(path+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	defer e.blocks.file.Close()
	if err = e.blocks.migrate(path); err != nil {
		t.Fatal(err)
	}
	b = e.BlockStatus()
	if b.Finalized != 1 || b.NotCanonical != 1 || b.Candidates != 2 || submitted != 1 {
		t.Fatalf("restart lost candidates or resubmitted: %+v", b)
	}
}
func TestLegacyCandidateMigrationAndLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shares.jsonl")
	now := time.Now().UTC()
	row := map[string]any{"time": now, "status": "candidate", "head": "0x" + strings.Repeat("11", 32), "preHash": "0x" + strings.Repeat("22", 32), "worker": address + ".rig", "nonceBE": strings.Repeat("ab", 32), "work": strings.Repeat("01", 32), "shareDifficulty": uint64(1), "networkDifficulty": "1"}
	a, _ := json.Marshal(row)
	row["status"] = "imported"
	b, _ := json.Marshal(row)
	if err := os.WriteFile(path, append(append(append(a, '\n'), b...), '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openBlockStore(path+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.migrate(path); err != nil {
		t.Fatal(err)
	}
	if b := s.stats(); b.Pending != 1 || b.Blocks[0].Submission != "imported" {
		t.Fatal(b)
	}
	if locked, err := openBlockStore(path+".blocks.jsonl", genesis, address); err == nil {
		locked.file.Close()
		t.Fatal("two processes can write same block journal")
	}
	s.file.Close()
	// Simulate an interrupted append after the last fsync'd record.
	f, err := os.OpenFile(path+".blocks.jsonl", os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{\"kind\":")
	_ = f.Close()
	s, err = openBlockStore(path+".blocks.jsonl", genesis, address)
	if err != nil {
		t.Fatal(err)
	}
	defer s.file.Close()
	if err = s.migrate(path); err != nil || s.stats().Candidates != 1 {
		t.Fatalf("restart migration: %v %+v", err, s.stats())
	}
}
