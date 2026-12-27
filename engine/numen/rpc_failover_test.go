package numen

import (
	"strings"
	"testing"
)

func TestReadFallbackPolicy(t *testing.T) {
	h := "0x" + strings.Repeat("ab", 32)
	t.Setenv("NUMEN_EXPECTED_GENESIS", h)
	t.Setenv("NUMEN_READ_RPC_FALLBACKS", "https://backup.example,https://backup.example,http://unsafe.example,https://user:pass@bad.example")
	if len(readFallbacks("chain_getHeader", []any{h})) != 1 {
		t.Fatal("expected one backup")
	}
	for _, m := range []string{"author_submitExtrinsic", "mining_submitSeal", "mining_getTask", "system_accountNextIndex"} {
		if len(readFallbacks(m, []any{h})) != 0 {
			t.Fatal(m)
		}
	}
	if len(readFallbacks("chain_getHeader", nil)) != 0 {
		t.Fatal("unpinned read")
	}
	if len(readFallbacks("chain_getHeader", []any{"0x" + strings.Repeat("zz", 32)})) != 0 {
		t.Fatal("invalid hash")
	}
}
