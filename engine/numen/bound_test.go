package numen

import (
	"context"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/numen-network/numen-pool/types"
)

type boundSession struct {
	session
	issued map[string]float64
}

func (s boundSession) AssignedDifficulty(id string) (float64, bool) {
	d, ok := s.issued[id]
	return d, ok
}
func TestExactBoundDifficultyAndNoUnissuedShare(t *testing.T) {
	e := New()
	e.epoch = 1
	e.seq = 2
	j1 := &job{id: "1", pre: strings.Repeat("a", 64), head: "0x" + strings.Repeat("b", 64), diff: big.NewInt(100), epoch: 1, seen: map[string]bool{}}
	j2 := &job{id: "2", pre: strings.Repeat("c", 64), head: j1.head, diff: big.NewInt(100), epoch: 1, seen: map[string]bool{}}
	e.cur = j2
	e.jobs = map[string]*job{"1": j1, "2": j2}
	e.verifySlots = make(chan struct{}, 1)
	e.verify = func(context.Context, string, string) (string, error) { return "4" + strings.Repeat("0", 63), nil }
	var err error
	e.journal, err = os.Create(filepath.Join(t.TempDir(), "share.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.journal.Close()
	sess := boundSession{session{[]byte{1, 2, 3, 4, 5, 6, 7, 8}, 8}, map[string]float64{"1": 2, "2": 8}}
	nonce := "0102030405060708" + strings.Repeat("0", 48)
	work := "4" + strings.Repeat("0", 63)
	sh := e.OnSubmit(sess, []any{sess.WorkerName(), "1", nonce, work})
	if sh.ErrorCode != 0 || sh.Diff != 2 {
		t.Fatalf("old target not honoured: %+v", sh)
	}
	sh = e.OnSubmit(sess, []any{sess.WorkerName(), "2", nonce, work})
	if sh.ErrorCode != types.ErrLowDiffShare {
		t.Fatalf("low target falsely credited: %+v", sh)
	}
	delete(sess.issued, "2")
	if sh = e.OnSubmit(sess, []any{sess.WorkerName(), "2", nonce, work}); sh.ErrorCode != types.ErrStaleJob {
		t.Fatal(sh)
	}
	if _, d := e.BoundJob(200); d != 100 {
		t.Fatal("network clamp", d)
	}
}
