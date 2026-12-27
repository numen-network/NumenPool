package api

import (
	"encoding/json"
	"github.com/numen-network/numen-pool/engine"
	"strings"
	"testing"
)

func TestReadOnlyBlocksAPI(t *testing.T) {
	s := testServer(t)
	s.RegisterBlockStatus(func() engine.BlockStats {
		return engine.BlockStats{Status: "available", Candidates: 1, Finalized: 1, Blocks: []engine.BlockView{{ID: "candidate", Height: 101, Hash: "0xblock", Status: "finalized", Submission: "unknown", Evidence: "captured"}}}
	})
	w := call(s, "GET", "/api/blocks", "", nil, "")
	var got engine.BlockStats
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got.Finalized != 1 || got.Blocks[0].Evidence != "captured" {
		t.Fatal(w.Body.String())
	}
	for _, forbidden := range []string{`"worker"`, `"seal"`, `"rewardAddress"`, `"eventsScale"`} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatal("private block journal field exposed")
		}
	}
	if w := call(s, "POST", "/api/blocks", "", nil, ""); w.Code != 405 {
		t.Fatalf("block API is read-only: %d", w.Code)
	}
}
