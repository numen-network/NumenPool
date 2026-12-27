package numen

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/stratum"
)

// Real canonical replay, durable share journal, real Redis, and reconnect churn.
// Chain RPC is simulated; optionally use in-memory Redis for local regression.
// No payment or mainnet transaction is possible.
func TestAccountingLoad(t *testing.T) {
	if os.Getenv("NUMEN_ACCOUNTING_LOAD") != "1" {
		t.Skip("run scripts/accounting-load.sh")
	}
	number := func(key string, fallback, max int) int {
		s := os.Getenv(key)
		if s == "" {
			return fallback
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > max {
			t.Fatalf("invalid %s", key)
		}
		return n
	}
	workers := number("NUMEN_ACCOUNTING_WORKERS", 8, 32)
	shares := number("NUMEN_ACCOUNTING_SHARES", 8, 1000)
	rounds := number("NUMEN_ACCOUNTING_ROUNDS", 3, 1000000)
	duration := time.Duration(number("NUMEN_ACCOUNTING_SECONDS", 1, 259200)) * time.Second
	soak := os.Getenv("NUMEN_ACCOUNTING_SOAK") == "1"
	redisPort := number("NUMEN_TEST_REDIS_PORT", 0, 65535)
	if os.Getenv("NUMEN_ACCOUNTING_MINIREDIS") == "1" {
		if redisPort != 0 {
			t.Fatal("choose miniredis or isolated Redis, not both")
		}
		mr := miniredis.RunT(t)
		redisPort, _ = strconv.Atoi(mr.Port())
	}
	verifier := os.Getenv("NUMEN_VERIFIER_TEST")
	if redisPort == 0 || verifier == "" {
		t.Fatal("isolated Redis and compiled verifier required")
	}
	var epoch atomic.Uint64
	epoch.Store(1)
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params []any
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		var out any
		switch req.Method {
		case "chain_getBlockHash":
			if len(req.Params) > 0 {
				out = "0x" + genesis
			} else {
				out = fmt.Sprintf("0x%064x", epoch.Load()+100)
			}
		case "mining_getTask":
			out = task{PreHash: fmt.Sprintf("0x%064x", epoch.Load()), Difficulty: "0xffffffffffffffff", Miner: address, Protocol: "poscan-v1"}
		default:
			t.Errorf("unexpected RPC %s", req.Method)
			http.Error(w, "unsupported", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": out})
	}))
	defer rpc.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	journal := filepath.Join(t.TempDir(), "journal.jsonl")
	o := &config.Options{DisablePayment: true, Coin: &config.CoinOptions{Name: "Numen", Symbol: "NUMN"}, PoolAddress: &config.Recipient{Address: address}, Numen: &config.NumenOptions{NodeRPC: rpc.URL, GenesisHash: genesis, Verifier: verifier, Journal: journal, VerifierWorkers: workers, MaxConnections: workers * 2, MaxPerIP: workers * 2, RequestsPerSecond: 1000}, Ports: map[int]*config.PortOptions{port: {Diff: 1}}, Banning: &config.BanningOptions{Time: 600, InvalidPercent: 99, CheckThreshold: 1000000, PurgeInterval: 30}, ConnectionTimeout: 120, Storage: &config.RedisOptions{Network: "tcp", Host: "127.0.0.1", Port: redisPort}}
	e := New()
	if err = e.Init(o); err != nil {
		t.Fatal(err)
	}
	db := storage.NewStorage("RC8TEST", o.Storage)
	defer db.Close()
	ctx := context.Background()
	if n, err := db.Exists(ctx, "RC8TEST:pool").Result(); err != nil || n != 0 {
		t.Fatal("Redis test namespace must be empty", n, err)
	}
	srv := stratum.NewStratumServer(o, bans.NewBanningManager(o.Banning))
	srv.Engine = e
	srv.DB = db
	if len(srv.Init()) != 1 {
		t.Fatal("listener failed")
	}
	start := time.Now()
	var total int64
	for round := 0; ; round++ {
		if round > 0 && ((!soak && round >= rounds) || (soak && time.Since(start) >= duration)) {
			break
		}
		epoch.Store(uint64(round + 1))
		if _, err = e.refresh(); err != nil {
			t.Fatal(err)
		}
		batchStart := time.Now()
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				errs <- func() error {
					c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
					if err != nil {
						return err
					}
					defer c.Close()
					r := bufio.NewReader(c)
					user := fmt.Sprintf("%s.r%d", address, i)
					send := func(id int, method string, p []any) error {
						_ = c.SetDeadline(time.Now().Add(30 * time.Second))
						return json.NewEncoder(c).Encode(map[string]any{"id": id, "method": method, "params": p})
					}
					read := func(id int, method string) (map[string]any, error) {
						for {
							line, err := r.ReadBytes('\n')
							if err != nil {
								return nil, err
							}
							var m map[string]any
							if err = json.Unmarshal(line, &m); err != nil {
								return nil, err
							}
							if method != "" {
								if m["method"] == method {
									return m, nil
								}
							} else if m["id"] == float64(id) {
								return m, nil
							}
						}
					}
					if err = send(1, "mining.subscribe", []any{"numen-rc8-test"}); err != nil {
						return err
					}
					m, err := read(1, "")
					if err != nil {
						return err
					}
					sub, ok := m["result"].([]any)
					if !ok || len(sub) != 3 {
						return fmt.Errorf("bad subscribe %v", m)
					}
					extra, ok := sub[1].(string)
					if !ok || len(extra) != 16 {
						return fmt.Errorf("bad prefix")
					}
					if err = send(2, "mining.authorize", []any{user, "x"}); err != nil {
						return err
					}
					m, err = read(2, "")
					if err != nil {
						return err
					}
					if m["result"] != true {
						return fmt.Errorf("auth %v", m)
					}
					m, err = read(0, "mining.notify")
					if err != nil {
						return err
					}
					p, ok := m["params"].([]any)
					if !ok || len(p) < 2 {
						return fmt.Errorf("bad notify %v", m)
					}
					pre, ok := p[1].(string)
					if !ok {
						return fmt.Errorf("bad prehash")
					}
					pre = strings.TrimPrefix(pre, "0x")
					for j := 0; j < shares; j++ {
						nonce := extra + fmt.Sprintf("%048x", j)
						vctx, cancel := context.WithTimeout(ctx, 10*time.Second)
						work, err := e.commandVerify(vctx, pre, nonce)
						cancel()
						if err != nil {
							return err
						}
						params := []any{user, p[0], nonce, work}
						if err = send(3, "mining.submit", params); err != nil {
							return err
						}
						m, err = read(3, "")
						if err != nil {
							return err
						}
						if m["result"] != true {
							return fmt.Errorf("valid share rejected %v", m)
						}
						if j == 0 {
							if err = send(4, "mining.submit", params); err != nil {
								return err
							}
							m, err = read(4, "")
							if err != nil {
								return err
							}
							if m["result"] != false {
								return fmt.Errorf("duplicate accepted %v", m)
							}
						}
					}
					return nil
				}()
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		total += int64(workers * shares)
		invalid := int64((round + 1) * workers)
		deadline := time.Now().Add(60 * time.Second)
		for {
			v, _ := db.HGet(ctx, "RC8TEST:pool", "validShares").Int64()
			bad, _ := db.HGet(ctx, "RC8TEST:pool", "invalidShares").Int64()
			credit, _ := db.HGet(ctx, "RC8TEST:shares:roundCurrent", address).Float64()
			_, _, active := srv.ActiveEngineCounts()
			if v == total && bad == invalid && credit == float64(total) && active == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("accounting mismatch valid=%d/%d invalid=%d/%d credit=%g active=%d", v, total, bad, invalid, credit, active)
			}
			time.Sleep(50 * time.Millisecond)
		}
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		t.Logf("round=%d valid=%d duplicates=%d shares_per_second=%.2f heap=%d goroutines=%d elapsed=%s", round+1, total, invalid, float64(workers*shares)/time.Since(batchStart).Seconds(), mem.HeapAlloc, runtime.NumGoroutine(), time.Since(start))
	}
	f, err := os.Open(journal)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	var count int64
	for scan.Scan() {
		var row struct{ Status string }
		if err = json.Unmarshal(scan.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row.Status == "share" {
			count++
		}
	}
	if err = scan.Err(); err != nil || count != total {
		t.Fatalf("journal count %d expected %d: %v", count, total, err)
	}
}
