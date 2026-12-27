package numen

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/types"
)

const address = "nu2eFQS6EvwF5PLbcQxeb7M4fys1ZgpHb6rvPPh8Zsj9Q7A24"
const genesis = "7b7c7b93a0454cf907b400703e67691394db8558bb07d470af3d0ac510d91904"

type session struct {
	prefix []byte
	d      float64
}

func (s session) ExtraNonce1() []byte      { return s.prefix }
func (s session) Difficulty() float64      { return s.d }
func (s session) WorkerName() string       { return address + ".rig" }
func (s session) RemoteAddr() net.Addr     { return &net.TCPAddr{} }
func (s session) Send(string, []any) error { return nil }
func TestAddress(t *testing.T) {
	if !addressValid(address) {
		t.Fatal("known NUMN wallet rejected")
	}
	for _, a := range []string{"x", address + "x", address[:len(address)-1] + "Q"} {
		if addressValid(a) {
			t.Fatalf("invalid address accepted: %s", a)
		}
	}
	e := New()
	if e.ValidateAuthorize([]any{address + ".GPU_1", "x"}) != nil || e.ValidateAuthorize([]any{address + ".bad.rig", "x"}) == nil {
		t.Fatal("worker validation")
	}
}
func TestSealAndTargets(t *testing.T) {
	if got := reverseHexBytes("010203" + strings.Repeat("00", 29)); got != strings.Repeat("00", 29)+"030201" {
		t.Fatal(got)
	}
	d, _ := parseDiff("0x2")
	if !meets("7"+strings.Repeat("f", 63), d) || meets("8"+strings.Repeat("0", 63), d) {
		t.Fatal("target boundary")
	}
	if _, ok := parseDiff("0x0"); ok {
		t.Fatal("zero difficulty")
	}
	if New().ValidatePort(&config.PortOptions{Diff: 1.5}) == nil {
		t.Fatal("fractional diff")
	}
}
func TestRealReplayAndRPC(t *testing.T) {
	v := os.Getenv("NUMEN_VERIFIER_TEST")
	if v == "" {
		t.Skip("set NUMEN_VERIFIER_TEST to compiled canonical verifier")
	}
	pre := strings.Repeat("0", 64)
	var submitted []string
	head := "0x" + strings.Repeat("a", 64)
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params []string
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var out any
		switch req.Method {
		case "chain_getBlockHash":
			if len(req.Params) > 0 {
				out = "0x" + genesis
			} else {
				out = head
			}
		case "mining_getTask":
			out = task{PreHash: "0x" + pre, Difficulty: "0x1", Miner: address, Protocol: "poscan-v1"}
		case "mining_submitSeal":
			submitted = req.Params
			out = true
		default:
			t.Errorf("unexpected RPC %s", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": out})
	}))
	defer rpc.Close()
	e := New()
	e.rpc = newRPC(rpc.URL)
	e.poolAddress = address
	e.verifier = v
	e.verify = e.commandVerify
	e.verifySlots = make(chan struct{}, 1)
	jpath := filepath.Join(t.TempDir(), "journal.jsonl")
	var err error
	e.journal, err = os.OpenFile(jpath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer e.journal.Close()
	if _, err = e.refresh(); err != nil {
		t.Fatal(err)
	}
	prefix := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	s := session{prefix, 1}
	nonce := "0102030405060708" + strings.Repeat("0", 48)
	work, err := e.verify(context.Background(), pre, nonce)
	if err != nil {
		t.Fatal(err)
	}
	id := e.cur.id
	if got := e.OnSubmit(s, []any{s.WorkerName(), id, nonce, work}); got.ErrorCode != 0 {
		t.Fatalf("valid share rejected: %+v", got)
	}
	if len(submitted) != 2 || submitted[0] != "0x"+pre || submitted[1] != "0x"+reverseHexBytes(nonce)+work {
		t.Fatalf("wrong SCALE seal: %v", submitted)
	}
	if got := e.OnSubmit(s, []any{s.WorkerName(), id, nonce, work}); got.ErrorCode != types.ErrDuplicateShare {
		t.Fatal("duplicate accepted", got)
	}
	fake := nonce[:62] + "01"
	if got := e.OnSubmit(s, []any{s.WorkerName(), id, fake, strings.Repeat("0", 64)}); got.ErrorCode != types.ErrInvalidWork {
		t.Fatal("forged hash accepted", got)
	}
	if got := e.OnSubmit(s, []any{address, id, nonce, work}); got.ErrorCode != types.ErrWorkerMismatch {
		t.Fatal("wrong user accepted", got)
	}
	if got := e.OnSubmit(s, []any{s.WorkerName(), "wrong", nonce, work}); got.ErrorCode != types.ErrJobNotFound {
		t.Fatal("stale ID accepted", got)
	}
	b, _ := os.ReadFile(jpath)
	for _, status := range []string{"share", "candidate", "imported"} {
		if !strings.Contains(string(b), `"status":"`+status+`"`) {
			t.Fatalf("missing %s: %s", status, b)
		}
	}
}
