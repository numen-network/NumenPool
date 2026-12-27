package numen

import (
	"github.com/numen-network/numen-pool/config"
	"os"
	"path/filepath"
	"testing"
)

func TestWalletRotationMissingHistoryFailsClosed(t *testing.T) {
	j := filepath.Join(t.TempDir(), "shares.jsonl")
	o := &config.Options{PoolAddress: &config.Recipient{Address: otherWallet()}, Numen: &config.NumenOptions{Journal: j, GenesisHash: "0x7b7c7b93a0454cf907b400703e67691394db8558bb07d470af3d0ac510d91904", Accounting: &config.NumenAccountingOptions{}}}
	if err := CheckWalletRotation(o); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(j, []byte("share"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckWalletRotation(o); err == nil {
		t.Fatal("missing journal history accepted")
	}
}
