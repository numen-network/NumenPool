package numen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/numen-network/numen-pool/types"
)

func TestSameParentTemplatesAndOfflineRecovery(t *testing.T) {
	v := os.Getenv("NUMEN_VERIFIER_TEST")
	if v == "" {
		t.Skip("canonical verifier required")
	}
	var stateMu sync.Mutex
	pre := strings.Repeat("1", 64)
	head := "0x" + strings.Repeat("a", 64)
	offline := false
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stateMu.Lock()
		defer stateMu.Unlock()
		if offline {
			http.Error(w, "offline", 503)
			return
		}
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var out any
		switch req.Method {
		case "chain_getBlockHash":
			out = head
		case "mining_getTask":
			out = task{PreHash: "0x" + pre, Difficulty: "0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", Miner: address, Protocol: "poscan-v1"}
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
	var err error
	e.journal, err = os.OpenFile(filepath.Join(t.TempDir(), "journal.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer e.journal.Close()
	refresh := func() {
		t.Helper()
		if _, err := e.refresh(); err != nil {
			t.Fatal(err)
		}
	}
	change := func(newHead, newPre string, down bool) {
		stateMu.Lock()
		head, pre, offline = newHead, newPre, down
		stateMu.Unlock()
	}
	refresh()
	first := e.cur
	if !first.clean {
		t.Fatal("first notification must be clean")
	}
	sess := session{[]byte{1, 2, 3, 4, 5, 6, 7, 8}, 1}
	nonce := "0102030405060708" + strings.Repeat("0", 48)
	work, err := e.verify(context.Background(), first.pre, nonce)
	if err != nil {
		t.Fatal(err)
	}
	change(head, strings.Repeat("2", 64), false)
	refresh()
	second := e.cur
	if second.clean {
		t.Fatal("same parent must not invalidate prior jobs")
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), first.id, nonce, work}); got.ErrorCode != 0 {
		t.Fatal("same-parent share rejected", got)
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), first.id, nonce, work}); got.ErrorCode != types.ErrDuplicateShare {
		t.Fatal("duplicate accepted", got)
	}
	// An old parent's task may still be returned for one poll. Reject that
	// combination rather than publishing an old task under a different parent.
	change("0x"+strings.Repeat("b", 64), second.pre, false)
	if changed, err := e.refresh(); err == nil || !changed || e.WorkAvailable() {
		t.Fatal("old task was relabelled under a new head")
	}
	change("0x"+strings.Repeat("b", 64), strings.Repeat("3", 64), false)
	refresh()
	third := e.cur
	if !third.clean {
		t.Fatal("new parent must invalidate old jobs")
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), first.id, nonce, work}); got.ErrorCode != types.ErrStaleJob {
		t.Fatal("stale job did not return neutral rejection", got)
	}
	thirdWork, err := e.verify(context.Background(), third.pre, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), third.id, nonce, thirdWork}); got.ErrorCode != 0 {
		t.Fatal("new work rejected", got)
	}
	change(head, pre, true)
	if changed, err := e.refresh(); err == nil || !changed || e.WorkAvailable() {
		t.Fatal("node failure did not suspend work")
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), third.id, nonce, thirdWork}); got.ErrorCode != types.ErrNodeUnavailable {
		t.Fatal("offline did not produce neutral rejection", got)
	}
	change(head, pre, false)
	refresh()
	if e.cur.id != third.id || !e.cur.clean {
		t.Fatal("same task recovery must retain ID and duplicate set")
	}
	if got := e.OnSubmit(sess, []any{sess.WorkerName(), third.id, nonce, thirdWork}); got.ErrorCode != types.ErrDuplicateShare {
		t.Fatal("recovery erased duplicate set", got)
	}
}
