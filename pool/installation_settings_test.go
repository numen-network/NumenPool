package pool

import (
	"bytes"
	"encoding/json"
	"github.com/numen-network/numen-pool/config"
	"os"
	"path/filepath"
	"testing"
)

func TestFinancialSettingsStageAndGuard(t *testing.T) {
	h := newHarness(t)
	var sample map[string]interface{}
	data, err := os.ReadFile("../config.numen.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &sample); err != nil {
		t.Fatal(err)
	}
	h.doc["numen"] = sample["numen"]
	h.doc["poolAddress"] = map[string]interface{}{"address": "nu2eF74vPT2U7r2zB193g9SCsZJ7xFToFUtqso9rgsfhyLz6h"}
	h.doc["numen"].(map[string]interface{})["journal"] = filepath.Join(t.TempDir(), "shares.jsonl")
	base := h.write()
	doc := h.settings()
	i := doc.Settings.Installation
	i.Minimum = "2000000000000000000"
	i.Interval = config.NumenPoolPayoutIntervalSeconds
	report, err := h.pool.UpdateSettings(doc.Version, doc.Settings, "test")
	if err != nil || !report.OK || !report.RestartRequired {
		t.Fatalf("stage: %+v %v", report, err)
	}
	raw, _ := os.ReadFile(h.path)
	if !bytes.Equal(raw, base) {
		t.Fatal("active configuration changed")
	}
	next := h.settings()
	if !next.Pending || next.InForce || next.Settings.Installation.Minimum != "2000000000000000000" {
		t.Fatal("draft not returned")
	}
	candidate, _, err := pendingSettings(h.path, base)
	if err != nil {
		t.Fatal(err)
	}
	var options config.Options
	if err = json.Unmarshal(candidate, &options); err != nil {
		t.Fatal(err)
	}
	if options.Numen.Payouts.IntervalSeconds != config.NumenPoolPayoutIntervalSeconds || options.Numen.Accounting.MinimumPayoutAtomic != "2000000000000000000" {
		t.Fatal("draft fields not persisted")
	}
	next.Settings.Installation.Daily = "172800000000000000000001"
	if _, err = h.pool.UpdateSettings(next.Version, next.Settings, "test"); err == nil {
		t.Fatal("invalid limit accepted")
	}
	// Active ledger must never be abandoned by changing its reward identity.
	current, _ := DecodeConfig(base)
	if err = os.WriteFile(current.Numen.Journal, []byte("history"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := settingsOf(current).Installation
	changed.Wallet = "nu43yMMYs9qHTTy3DWhk5PMSL7Lhjpz8LQHX9amn23YsMfakW"
	if err = validateInstallation(current, changed); err == nil {
		t.Fatal("wallet change on existing journal allowed")
	}
	if err = h.pool.DiscardPendingSettings("stale", "test"); err == nil {
		t.Fatal("stale discard accepted")
	}
	if err = h.pool.DiscardPendingSettings(next.Version, "test"); err != nil {
		t.Fatal(err)
	}
	if h.settings().Pending {
		t.Fatal("draft not discarded")
	}
}
