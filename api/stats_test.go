package api

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/types"
)

func TestExtendedStatsAPI(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()
	host, p, _ := net.SplitHostPort(mr.Addr())
	port, _ := strconv.Atoi(p)
	db := storage.NewStorage("T", &config.RedisOptions{Network: "tcp", Host: host, Port: port})
	s := testServer(t)
	s.storage = db
	s.SetActiveCounts(func() (int, int, int) { return 1, 2, 3 })
	s.SetNetworkStats(func() engine.NetworkStats {
		return engine.NetworkStats{Status: "available", Difficulty: "600000000", Hashrate: 60000000, HashrateUnit: "H/s", AverageBlockTime: 10, FinalizedHeight: 1000, SampleBlocks: 100}
	})
	db.PutShare(&types.Share{Miner: "private-wallet", Rig: "rig", Diff: 30000})
	for i := 0; i < 200; i++ {
		if mr.HGet("T:pool", "validShares") == "1" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	w := call(s, "GET", "/api/pool", "", nil, "")
	var info PoolInfo
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || info.Hashrate5Min != 100 || info.Hashrate10Min != 50 || info.Hashrate1Min != 500 || info.MinerCount != 1 || info.ActiveMinerCount == nil || *info.ActiveMinerCount != 1 || *info.ActiveWorkerCount != 2 || *info.ActiveConnectionCount != 3 || info.ShareStats == nil || info.ShareStats.Accepted != 1 || info.Network.Hashrate != 60000000 || strings.Contains(w.Body.String(), "private-wallet") {
		t.Fatalf("pool: %s", w.Body.String())
	}
	for _, path := range []string{"/api/miner/private-wallet", "/api/miner/private-wallet/rig/rig"} {
		w = call(s, "GET", path, "", nil, "")
		var rate struct {
			Hashrate5Min  float64 `json:"hashrate5min"`
			Hashrate10Min float64 `json:"hashrate10min"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &rate); err != nil || rate.Hashrate5Min != 100 || rate.Hashrate10Min != 50 {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
	}
	w = call(s, "GET", "/api/network", "", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"difficulty":"600000000"`) {
		t.Fatalf("network: %s", w.Body.String())
	}
}
