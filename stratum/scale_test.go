package stratum

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Split client and server file descriptors across processes, even on WSL.
func TestTenThousandLocal(t *testing.T) {
	if os.Getenv("NUMEN_SCALE_TEST") != "1" {
		t.Skip("isolated load test")
	}
	const n = 10000
	if os.Getenv("NUMEN_SCALE_CHILD") == "1" {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		var port int
		if _, err = fmt.Sscan(line, &port); err != nil || port < 1 || port > 65535 {
			t.Fatal("bad test port")
		}
		readers := make([]*bufio.Reader, 0, n)
		read := func(r *bufio.Reader, notify bool) {
			b, e := r.ReadBytes('\n')
			var msg struct {
				Result bool
				Method string
			}
			if e != nil || json.Unmarshal(b, &msg) != nil || (notify && msg.Method != "mining.notify") || (!notify && !msg.Result) {
				t.Fatalf("unexpected reply %s %v", b, e)
			}
		}
		for i := 0; i < n; i++ {
			c, e := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
			if e != nil {
				t.Fatal(i, e)
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Minute))
			r := bufio.NewReader(c)
			readers = append(readers, r)
			fmt.Fprintf(c, "{\"id\":1,\"method\":\"mining.subscribe\",\"params\":[]}\n{\"id\":2,\"method\":\"mining.authorize\",\"params\":[\"scale.r%d\",\"x\"]}\n", i)
			read(r, false)
			read(r, false)
			read(r, true)
		}
		fmt.Println("READY")
		for _, r := range readers {
			read(r, true)
		}
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	opts := &config.Options{Numen: &config.NumenOptions{MaxConnections: n, MaxPerIP: n}, Ports: map[int]*config.PortOptions{port: {Diff: 8}}, Banning: &config.BanningOptions{Time: 600, InvalidPercent: 50, CheckThreshold: 1000, PurgeInterval: 30}}
	ss := NewStratumServer(opts, bans.NewBanningManager(opts.Banning))
	ss.Engine = &pressureEngine{}
	pl := &portListener{port: port, ln: ln}
	pl.opts.Store(opts.Ports[port])
	ss.serve(pl)
	defer pl.close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTenThousandLocal$")
	cmd.Env = append(os.Environ(), "NUMEN_SCALE_CHILD=1")
	cmd.Stderr = os.Stderr
	out, _ := cmd.StdoutPipe()
	in, _ := cmd.StdinPipe()
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(in, port)
	in.Close()
	scanner := bufio.NewScanner(out)
	ready := false
	for scanner.Scan() {
		if scanner.Text() != "READY" {
			t.Log(scanner.Text())
			continue
		}
		_, w, c := ss.ActiveEngineCounts()
		if w != n || c != n {
			cancel()
			t.Errorf("workers %d connections %d", w, c)
			break
		}
		ready = true
		t.Logf("workers=%d connections=%d", w, c)
		ss.BroadcastEngineWork()
	}
	if err = cmd.Wait(); err != nil || !ready {
		t.Fatal("load failed", err)
	}
}
