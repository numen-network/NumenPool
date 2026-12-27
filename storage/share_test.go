package storage

import (
	"net"
	"strconv"
	"testing"

	"github.com/alicebob/miniredis/v2"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/types"
)

func newTestDB(t *testing.T) (*DB, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	host, portStr, _ := net.SplitHostPort(mr.Addr())
	port, _ := strconv.Atoi(portStr)
	return NewStorage("T", &config.RedisOptions{Network: "tcp", Host: host, Port: port}), mr
}

func TestShareStorageDoesNotStartAnotherLedger(t *testing.T) {
	db, mr := newTestDB(t)
	db.putShareNow(&types.Share{Miner: "wallet", Rig: "rig", Diff: 8})
	if !mr.Exists("T:pool:shares") {
		t.Fatal("missing rate sample")
	}
	for _, key := range []string{"T:blocks:pending", "T:shares:pplnslog", "T:payout:intent"} {
		if mr.Exists(key) {
			t.Fatalf("unexpected payment key %s", key)
		}
	}
}
