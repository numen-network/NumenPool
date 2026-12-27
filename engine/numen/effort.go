package numen

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
)

// Effort is the sum of assigned share difficulty / network difficulty at
// acceptance, expressed as a percentage. Only finalized blocks close rounds.
// The first observed round is deliberately unknown (history may be incomplete).
// Caller holds ledger.mu. Read-only: never changes rewards or payouts.
type effortMarker struct {
	Share   taggedShare
	Key     string
	Segment float64
}
type effortCheckpoint struct {
	Version int
	Offset  int64
	Anchor  string
	Sums    map[string]float64
	Markers []effortMarker
}

// Markers are in journal acceptance order, including candidates not yet finalized.
func effortResults(markers []effortMarker, candidates map[string]blockRecord) map[string]float64 {
	out := map[string]float64{}
	sums := map[string]float64{}
	started := map[string]bool{}
	for _, m := range markers {
		a := m.Share
		sums[m.Key] += m.Segment
		if math.IsInf(sums[m.Key], 0) || math.IsNaN(sums[m.Key]) {
			return map[string]float64{}
		}
		if c, ok := candidates[a.PreHash+a.Nonce]; ok {
			if c.PolicyID != a.Policy || c.Worker != a.Worker || c.ShareDifficulty != a.Diff || c.NetworkDifficulty != a.Network || len(c.Seal) != 128 || c.Seal[64:] != a.Work {
				return map[string]float64{}
			}
			if started[m.Key] {
				out[c.ID] = sums[m.Key]
			}
			started[m.Key] = true
			sums[m.Key] = 0
		}
	}
	return out
}

// Check both ends of the consumed prefix. The journal is append-only; restore
// explicitly discards this derived checkpoint.
func effortAnchor(f *os.File, offset int64) (string, error) {
	h := sha256.New()
	n := offset
	if n > 4096 {
		n = 4096
	}
	for _, pos := range []int64{0, offset - n} {
		if _, err := io.CopyN(h, io.NewSectionReader(f, pos, n), n); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (e *Engine) blockEfforts() map[string]float64 {
	out := map[string]float64{}
	e.blocks.mu.Lock()
	candidates := map[string]blockRecord{}
	for _, c := range e.blocks.records {
		if c.Status == "finalized" && c.PolicyID != "" && len(c.Seal) == 128 {
			candidates[c.PreHash+reverseHexBytes(c.Seal[:64])] = c
		}
	}
	e.blocks.mu.Unlock()
	// Snapshot only committed bytes, without holding the journal lock during replay.
	e.journalMu.Lock()
	if e.journalFault {
		e.journalMu.Unlock()
		return out
	}
	f, err := os.Open(e.journalPath)
	if err != nil {
		e.journalMu.Unlock()
		return out
	}
	defer f.Close()
	info, err := f.Stat()
	e.journalMu.Unlock()
	if err != nil {
		return out
	}
	path := e.journalPath + ".effort.json"
	cp := effortCheckpoint{Version: 2, Sums: map[string]float64{}}
	var saved effortCheckpoint
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &saved) == nil && saved.Version == 2 && saved.Offset >= 0 && saved.Offset <= info.Size() && saved.Sums != nil {
		if anchor, err := effortAnchor(f, saved.Offset); err == nil && anchor == saved.Anchor {
			cp = saved
		}
	}
	sums := cp.Sums
	initialOffset := cp.Offset
	r := bufio.NewReaderSize(io.NewSectionReader(f, cp.Offset, info.Size()-cp.Offset), maxJournalLine)
	for {
		line, err := r.ReadSlice('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			return map[string]float64{}
		}
		cp.Offset += int64(len(line))
		var a taggedShare
		if json.Unmarshal(line, &a) != nil {
			return map[string]float64{}
		}
		if a.Status != "share" {
			continue
		}
		p, ok := e.ledger.policyFor(a.Policy)
		if !ok {
			return map[string]float64{}
		}
		key := a.Policy
		if p.Mode == "solo" {
			wallet, err := walletFromWorker(a.Worker)
			if err != nil {
				return map[string]float64{}
			}
			key += "/" + wallet
		}
		d, ok := parseDiff(a.Network)
		if !ok || a.Diff == 0 {
			return map[string]float64{}
		}
		v := effortShare(a.Diff, d)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return map[string]float64{}
		}
		sums[key] += v
		if math.IsInf(sums[key], 0) || math.IsNaN(sums[key]) {
			return map[string]float64{}
		}
		// Capture every network-target share, even before its candidate record exists.
		if meets(a.Work, d) {
			cp.Markers = append(cp.Markers, effortMarker{Share: a, Key: key, Segment: sums[key]})
			sums[key] = 0
		}
	}
	if cp.Offset != initialOffset {
		anchor, err := effortAnchor(f, cp.Offset)
		if err == nil {
			cp.Anchor = anchor
			if b, err := json.Marshal(cp); err == nil {
				if err := atomicReplace(filepath.Dir(path), filepath.Base(path), b); err != nil {
					log.Warn("effort checkpoint: ", err)
				}
			}
		}
	}
	return effortResults(cp.Markers, candidates)
}
func effortShare(share uint64, network *big.Int) float64 {
	n := new(big.Int).Mul(new(big.Int).SetUint64(share), big.NewInt(100))
	v, _ := new(big.Rat).SetFrac(n, network).Float64()
	return v
}
