package stratum

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/types"
)

func TestRequestLimit(t *testing.T) {
	var b requestBudget
	now := time.Now()
	for i := 0; i < 20; i++ {
		if !b.allow(now, 10) {
			t.Fatal(i)
		}
	}
	if b.allow(now, 10) || !b.allow(now.Add(time.Second/10), 10) {
		t.Fatal("token count")
	}
}
func TestAdmissionRelease(t *testing.T) {
	s := Server{Options: &config.Options{Numen: &config.NumenOptions{MaxPerIP: 1}}}
	c, ok := s.admitNumen(&fakeConn{})
	if !ok {
		t.Fatal("first")
	}
	if _, ok = s.admitNumen(&fakeConn{}); ok {
		t.Fatal("limit")
	}
	c.Close()
	c.Close()
	if s.admissionTotal != 0 {
		t.Fatal("leak")
	}
}

type pressureEngine struct {
	notifyEngine
	offline atomic.Bool
}

func (e *pressureEngine) WorkAvailable() bool { return !e.offline.Load() }
func (e *pressureEngine) OnSubmit(s engine.Session, _ []any) *types.Share {
	sh := &types.Share{Diff: s.Difficulty()}
	if e.offline.Load() {
		sh.ErrorCode = types.ErrNodeUnavailable
	}
	return sh
}

func (*pressureEngine) StrictStratum() bool { return true }
func (*pressureEngine) OnSubscribe(_ engine.Session, _ []any) (any, []byte, int) {
	return true, make([]byte, 8), 0
}
func TestLocalLoad(t *testing.T) {
	if os.Getenv("NUMEN_LOAD") != "1" {
		t.Skip("run scripts/load-test.sh")
	}
	sizes := []int{100, 500, 1000, 5000}
	if raw := os.Getenv("NUMEN_LOAD_SIZES"); raw != "" {
		sizes = nil
		for _, part := range strings.Split(raw, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 1 || n > 25000 {
				t.Fatalf("invalid load size %q", part)
			}
			sizes = append(sizes, n)
		}
	}
	rounds := 1
	if raw := os.Getenv("NUMEN_LOAD_ROUNDS"); raw != "" {
		var err error
		rounds, err = strconv.Atoi(raw)
		if err != nil || rounds < 1 || rounds > 100000 {
			t.Fatal("invalid load rounds")
		}
	}
	// Optional paced soak, with real TCP sockets and simulated verification.
	duration := func(key string, fallback, max int) time.Duration {
		raw := os.Getenv(key)
		if raw == "" {
			return time.Duration(fallback) * time.Millisecond
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > max {
			t.Fatalf("invalid %s", key)
		}
		return time.Duration(n) * time.Millisecond
	}
	outage := duration("NUMEN_LOAD_OUTAGE_MS", 500, 10000)
	pacing := duration("NUMEN_LOAD_INTERVAL_MS", 0, 60000)
	var soak time.Duration
	if raw := os.Getenv("NUMEN_LOAD_SOAK_SECONDS"); raw != "" {
		sec, err := strconv.Atoi(raw)
		if err != nil || sec < 1 || sec > 172800 {
			t.Fatal("invalid NUMEN_LOAD_SOAK_SECONDS")
		}
		soak = time.Duration(sec) * time.Second
	}
	for _, n := range sizes {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := ln.Addr().(*net.TCPAddr).Port
			opts := &config.Options{Numen: &config.NumenOptions{MaxConnections: n, MaxPerIP: n}, Ports: map[int]*config.PortOptions{port: {Diff: 8}}, Banning: &config.BanningOptions{Time: 600, InvalidPercent: 50, CheckThreshold: 1000, PurgeInterval: 30}}
			ss := NewStratumServer(opts, bans.NewBanningManager(opts.Banning))
			eng := &pressureEngine{}
			ss.Engine = eng
			pl := &portListener{port: port, ln: ln}
			pl.opts.Store(opts.Ports[port])
			ss.serve(pl)
			defer pl.close()
			clients := make([]net.Conn, n)
			readers := make([]*bufio.Reader, n)
			defer func() {
				for _, c := range clients {
					if c != nil {
						c.Close()
					}
				}
			}()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			parallel := func(fn func(int) error) {
				var wg sync.WaitGroup
				jobs := make(chan int, n)
				errs := make(chan error, n)
				for i := 0; i < 32; i++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						for i := range jobs {
							if e := fn(i); e != nil {
								errs <- e
							}
						}
					}()
				}
				for i := 0; i < n; i++ {
					jobs <- i
				}
				close(jobs)
				wg.Wait()
				if len(errs) > 0 {
					t.Fatalf("%d failures: %v", len(errs), <-errs)
				}
			}
			read := func(i int, notify bool) error {
				b, e := readers[i].ReadBytes('\n')
				if e != nil {
					return e
				}
				var v struct {
					Result bool
					Method string
				}
				if json.Unmarshal(b, &v) != nil || (notify && v.Method != "mining.notify") || (!notify && !v.Result) {
					return fmt.Errorf("unexpected response %.100s", b)
				}
				return nil
			}
			parallel(func(i int) error {
				c, e := net.DialTimeout("tcp", ln.Addr().String(), 5*time.Second)
				if e != nil {
					return e
				}
				clients[i] = c
				readers[i] = bufio.NewReader(c)
				c.SetDeadline(time.Now().Add(5 * time.Minute))
				_, e = fmt.Fprintf(c, "{\"id\":1,\"method\":\"mining.subscribe\",\"params\":[]}\n{\"id\":2,\"method\":\"mining.authorize\",\"params\":[\"load.r%d\",\"x\"]}\n", i)
				if e != nil {
					return e
				}
				for _, notify := range []bool{false, false, true} {
					if e = read(i, notify); e != nil {
						return e
					}
				}
				return nil
			})
			_, workers, connections := ss.ActiveEngineCounts()
			if workers != n || connections != n {
				t.Fatal(workers, connections)
			}
			ready := time.Now()
			handshake := ready.Sub(start)
			soakStart := time.Now()
			for round := 0; round < rounds; round++ {
				parallel(func(i int) error { return clients[i].SetDeadline(time.Now().Add(5 * time.Minute)) })
				latency := make([]time.Duration, n)
				// Simulate a node suspension and verify all existing sockets can
				// submit a neutral rejection, then receive work on recovery.
				eng.offline.Store(true)
				ss.BroadcastEngineWork()
				_, _, count := ss.ActiveEngineCounts()
				if count != n {
					t.Fatalf("suspended connections=%d want %d", count, n)
				}
				parallel(func(i int) error {
					_, err := fmt.Fprintf(clients[i], "{\"id\":3,\"method\":\"mining.submit\",\"params\":[]}\n")
					if err != nil {
						return err
					}
					line, err := readers[i].ReadBytes('\n')
					if err != nil {
						return err
					}
					var v struct {
						Result bool
						Error  *struct{ Code int }
					}
					if json.Unmarshal(line, &v) != nil || v.Result || v.Error == nil || v.Error.Code != int(types.ErrNodeUnavailable) {
						return fmt.Errorf("unexpected paused response %.100s", line)
					}
					return nil
				})
				time.Sleep(outage)
				eng.offline.Store(false)
				ready = time.Now()
				ss.BroadcastEngineWork()
				parallel(func(i int) error { err := read(i, true); latency[i] = time.Since(ready); return err })
				elapsed := time.Since(ready)
				parallel(func(i int) error {
					_, err := fmt.Fprintf(clients[i], "{\"id\":4,\"method\":\"mining.submit\",\"params\":[]}\n")
					if err != nil {
						return err
					}
					return read(i, false)
				})
				_, _, count = ss.ActiveEngineCounts()
				if count != n {
					t.Fatalf("recovered connections=%d want %d", count, n)
				}
				sort.Slice(latency, func(i, j int) bool { return latency[i] < latency[j] })
				runtime.ReadMemStats(&after)
				t.Logf("sessions=%d round=%d handshake=%s notify=%s p50=%s p95=%s p99=%s heap_before=%d heap_now=%d goroutines=%d retained=%d neutral_rejections=%d recovered_submits=%d", n, round+1, handshake, elapsed, latency[(n-1)*50/100], latency[(n-1)*95/100], latency[(n-1)*99/100], before.HeapAlloc, after.HeapAlloc, runtime.NumGoroutine(), count, n, n)
				if soak > 0 && time.Since(soakStart) >= soak {
					break
				}
				if round+1 < rounds {
					time.Sleep(pacing)
				}
			}
			if soak > 0 && time.Since(soakStart) < soak {
				t.Fatal("round limit reached before soak duration")
			}
			for _, c := range clients {
				c.Close()
			}
			until := time.Now().Add(30 * time.Second)
			for len(ss.snapshotClients()) != 0 {
				if time.Now().After(until) {
					t.Fatal("sessions leaked")
				}
				time.Sleep(time.Millisecond * 10)
			}
		})
	}
}

func TestSilentSocketDeadline(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	peer, e := net.Dial("tcp", ln.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	conn, e := ln.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	o := &config.Options{ConnectionTimeout: 1, Banning: &config.BanningOptions{Time: 600, InvalidPercent: 50, CheckThreshold: 1000, PurgeInterval: 30}}
	c := NewStratumClient([]byte("12345678"), conn, o, bans.NewBanningManager(o.Banning))
	c.Engine = &pressureEngine{}
	start := time.Now()
	c.SetupSocket()
	select {
	case <-c.SocketClosedEvent:
		if time.Since(start) < 900*time.Millisecond {
			t.Fatal("early disconnect")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("deadline ignored")
	}
}
