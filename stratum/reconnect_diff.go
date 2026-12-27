package stratum

import (
	"container/list"
	"math"
	"net"
	"sync"
	"time"

	"github.com/numen-network/numen-pool/config"
)

// A best-effort, in-memory performance hint, never a source of share credit.
// Do not trust worker names alone: public wallet names can easily be copied.
// Isolate by origin, complete worker name, port, mode and current settings.
// Only store difficulty proven by an accepted current-target share.
const (
	reconnectDiffTTL = 5 * time.Minute
	reconnectDiffMax = 10000
)

type reconnectDiffKey struct {
	host, worker, mode string
	port               int
	start              float64
	settings           config.VarDiffOptions
}
type reconnectDiffEntry struct {
	key        reconnectDiffKey
	difficulty float64
	at         time.Time
}
type reconnectDifficultyCache struct {
	mu      sync.Mutex
	entries map[reconnectDiffKey]*list.Element
	order   list.List
}

func (c *reconnectDifficultyCache) remove(e *list.Element) {
	delete(c.entries, e.Value.(reconnectDiffEntry).key)
	c.order.Remove(e)
}
func (c *reconnectDifficultyCache) get(key reconnectDiffKey, now time.Time) (float64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil {
		return 0, false
	}
	v := e.Value.(reconnectDiffEntry)
	if now.Sub(v.at) >= reconnectDiffTTL || now.Before(v.at) {
		c.remove(e)
		return 0, false
	}
	return v.difficulty, true
}
func (c *reconnectDifficultyCache) put(key reconnectDiffKey, d float64, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[reconnectDiffKey]*list.Element)
	}
	if e := c.entries[key]; e != nil {
		if now.Before(e.Value.(reconnectDiffEntry).at) {
			return
		}
		e.Value = reconnectDiffEntry{key, d, now}
		c.order.MoveToFront(e)
		return
	}
	for e := c.order.Back(); e != nil && (c.order.Len() >= reconnectDiffMax || now.Sub(e.Value.(reconnectDiffEntry).at) >= reconnectDiffTTL); e = c.order.Back() {
		c.remove(e)
	}
	c.entries[key] = c.order.PushFront(reconnectDiffEntry{key, d, now})
}
func (sc *Client) reconnectDiffKey() (reconnectDiffKey, bool) {
	if sc.difficultyCache == nil || sc.VarDiff == nil || sc.PortOptions == nil || sc.WorkerName == "" || sc.RemoteAddress == nil {
		return reconnectDiffKey{}, false
	}
	if _, ok := sc.Engine.(boundJobber); !ok {
		return reconnectDiffKey{}, false
	}
	host, _, err := net.SplitHostPort(sc.RemoteAddress.String())
	if err != nil {
		return reconnectDiffKey{}, false
	}
	return reconnectDiffKey{host: host, worker: sc.WorkerName, mode: config.NormalizePoolMode(sc.PortOptions.RewardMode), port: sc.localPort(), start: sc.portDefaultDiff(), settings: *sc.VarDiff.Options}, true
}
func (sc *Client) reconnectDifficulty(now time.Time) float64 {
	key, ok := sc.reconnectDiffKey()
	if ok {
		if d, found := sc.difficultyCache.get(key, now); found && d >= key.settings.MinDiff && d <= key.settings.MaxDiff && d > 0 && !math.IsNaN(d) && !math.IsInf(d, 0) {
			return d
		}
	}
	return sc.portDefaultDiff()
}
func (sc *Client) rememberDifficulty(credited float64, now time.Time) {
	if credited != sc.engineDiff() || sc.workPaused.Load() {
		return
	}
	key, ok := sc.reconnectDiffKey()
	if ok && credited >= key.settings.MinDiff && credited <= key.settings.MaxDiff && credited > 0 && !math.IsNaN(credited) && !math.IsInf(credited, 0) {
		sc.difficultyCache.put(key, credited, now)
	}
}
