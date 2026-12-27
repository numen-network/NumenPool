package stratum

import "testing"

func TestActiveEngineCounts(t *testing.T) {
	ss := &Server{StratumClients: map[uint64]*Client{}}
	for i, w := range []string{"alice.a", "alice.a", "alice.b", "bob", "carol", ""} {
		c := &Client{SocketClosedEvent: make(chan struct{})}
		if w != "" {
			worker := w
			c.activeWorker.Store(&worker)
		}
		if w == "carol" {
			close(c.SocketClosedEvent)
		}
		ss.StratumClients[uint64(i)] = c
	}
	if rigs := ss.ActiveEngineRigs("alice"); len(rigs) != 2 || rigs[0] != "a" || rigs[1] != "b" {
		t.Fatalf("active rigs: %v", rigs)
	}
	if rigs := ss.ActiveEngineRigs("carol"); len(rigs) != 0 {
		t.Fatalf("closed rig: %v", rigs)
	}
	m, w, c := ss.ActiveEngineCounts()
	if m != 2 || w != 3 || c != 4 {
		t.Fatalf("counts = %d,%d,%d", m, w, c)
	}
}
