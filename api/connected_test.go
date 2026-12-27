package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/storage"
)

func TestConnectedMinersPagination(t *testing.T) {
	s := testServer(t)
	mr := miniredis.RunT(t)
	host, p, _ := net.SplitHostPort(mr.Addr())
	port, _ := strconv.Atoi(p)
	db := storage.NewStorage("T", &config.RedisOptions{Network: "tcp", Host: host, Port: port})
	defer db.Close()
	s.storage = db
	s.SetHashrate(2, "H/s")
	now := time.Now().Unix()
	active := map[string]map[string]int64{"pool": {}, "solo": {}}
	earned := map[string]map[string]string{"pool": {}, "solo": {}}
	ctx := context.Background()
	pipeline := db.Pipeline()
	wallet := func(i int) string { return fmt.Sprintf("nu%05dPRIVATEsegment%06d", i, i) }
	for mode, count := range map[string]int{"pool": 324, "solo": 87} {
		for i := 1; i <= count; i++ {
			id := wallet(i) // Same wallet can be connected in both modes.
			active[mode][id] = now - int64(i*60)
			diff := i
			if mode == "solo" {
				diff *= 10
			}
			member := fmt.Sprintf("%d:%d", diff*300, i)
			for _, key := range []string{"T:mode:" + mode + ":shares", "T:mode:" + mode + ":miner:" + id + ":hashes"} {
				pipeline.ZAdd(ctx, key, &redis.Z{Score: float64(now), Member: member})
			}
			earned[mode][id] = fmt.Sprintf("100000000000000000000000000%03d", i)
		}
	}
	// Reward differs in SOLO even for identical wallet address.
	earned["solo"][wallet(87)] = "2"
	if _, err := pipeline.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int32
	s.RegisterConnectedModes(func() map[string]map[string]int64 { fetches.Add(1); return active }, func() map[string]map[string]string { return earned })
	get := func(query string) connectedResponse {
		t.Helper()
		w := call(s, "GET", "/api/connected-miners"+query, "", nil, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "PRIVATEsegment") {
			t.Fatal("unmasked wallet leaked")
		}
		var r connectedResponse
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := get("")
	if r.Mode != "pool" || r.Total != 324 || r.Page != 1 || r.Limit != 10 || len(r.Rows) != 10 || r.Rows[0].Hashrate != 648 ||
		r.Modes["pool"].Count != 324 || r.Modes["solo"].Count != 87 || r.Modes["pool"].Hashrate != 324*325 || r.Modes["solo"].Hashrate != 87*88*10 {
		t.Fatalf("default page: %+v", r)
	}
	r = get("?page=2")
	if len(r.Rows) != 10 || r.Rows[0].Hashrate != 628 {
		t.Fatalf("page 2: %+v", r)
	}
	r = get("?page=999999999&limit=50")
	if r.Page != 7 || len(r.Rows) != 24 || r.Rows[23].Hashrate != 2 {
		t.Fatalf("last page: %+v", r)
	}
	r = get("?mode=solo&limit=25")
	if len(r.Rows) != 25 || r.Total != 87 || r.Rows[0].Hashrate != 1740 || r.Rows[0].Reward != "2" {
		t.Fatalf("solo: %+v", r)
	}
	r = get("?mode=pool&sort=reward&order=asc")
	if r.Rows[0].Miner != "nu00001…000001" {
		t.Fatalf("exact reward sort: %+v", r.Rows[0])
	}
	r = get("?mode=pool&sort=connected&order=asc")
	if r.Rows[0].Miner != "nu00001…000001" {
		t.Fatalf("connection age sort: %+v", r.Rows[0])
	}
	r = get("?mode=solo&q=" + wallet(87))
	if r.Total != 1 || r.Rows[0].Reward != "2" {
		t.Fatalf("exact wallet filter: %+v", r)
	}
	r = get("?q=PRIVATEsegment")
	if r.Total != 0 || r.Rows == nil {
		t.Fatalf("hidden substring matched: %+v", r)
	}
	r = get("?q=nu00324")
	if r.Total != 1 || r.Modes["pool"].Count != 324 || r.Page != 1 {
		t.Fatalf("visible prefix search: %+v", r)
	}
	for _, query := range []string{"?mode=all", "?limit=1000", "?page=0", "?page=foo", "?sort=wallet", "?order=all"} {
		if w := call(s, "GET", "/api/connected-miners"+query, "", nil, ""); w.Code != 400 {
			t.Fatalf("%s accepted", query)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := call(s, "GET", "/api/connected-miners?mode=solo&page=2", "", nil, "")
			if w.Code != 200 {
				t.Errorf("concurrent request: %d", w.Code)
			}
		}()
	}
	wg.Wait()
	if fetches.Load() != 1 {
		t.Fatalf("snapshot not shared: %d", fetches.Load())
	}
}

func TestConnectedMinersUnavailable(t *testing.T) {
	s := testServer(t)
	s.RegisterConnectedModes(func() map[string]map[string]int64 { return nil }, nil)
	if w := call(s, "GET", "/api/connected-miners", "", nil, ""); w.Code != 503 {
		t.Fatal("missing storage reports misleading data")
	}
}
