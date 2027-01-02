package pool

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/numen-network/numen-pool/api"
	"github.com/numen-network/numen-pool/config"
)

func (h *harness) settings() *SettingsDocument {
	h.t.Helper()
	doc, err := h.pool.Settings()
	if err != nil {
		h.t.Fatal(err)
	}
	return doc
}

func TestSettingsWriteTheFileAndApplyIt(t *testing.T) {
	h := newHarness(t)
	before, _ := os.ReadFile(h.path)
	doc := h.settings()
	if !doc.InForce || doc.Settings.Ports[h.portA].Diff != 8 {
		t.Fatalf("settings: %+v", doc)
	}

	s := doc.Settings
	s.Ports[h.portB] = &config.PortOptions{Diff: 16}
	s.ConnectionTimeout = 1200
	report, err := h.pool.UpdateSettings(doc.Version, s, "operator@127.0.0.1")
	if err != nil || !report.OK || report.Actor != "operator@127.0.0.1" {
		t.Fatalf("update: %+v %v", report, err)
	}
	if !accepts(h.portB) || h.pool.Live.Get().ConnectionTimeout != 1200 {
		t.Fatal("settings not applied")
	}
	// The settings editor must never emit legacy fee options.
	for _, c := range report.Changes {
		if strings.Contains(c, "rewardRecipients") {
			t.Fatalf("spurious change reported: %v", report.Changes)
		}
	}

	after, _ := os.ReadFile(h.path)
	written, err := DecodeConfig(after)
	if err != nil || written.Ports[h.portB].Diff != 16 || written.ConnectionTimeout != 1200 || written.Coin.Name != "Numen" || written.Engine != "numen" {
		t.Fatalf("file not updated correctly: %s", after)
	}
	// Top-level keys keep their order; settings the editor does not own are untouched.
	keysBefore, _, _ := objectEntries(before)
	keysAfter, _, _ := objectEntries(after)
	if strings.Join(keysBefore, ",") != strings.Join(keysAfter, ",") {
		t.Fatalf("key order changed: %v -> %v", keysBefore, keysAfter)
	}
	if backup, _ := os.ReadFile(h.path + ".bak"); !bytes.Equal(backup, before) {
		t.Fatal("previous config not backed up")
	}
	audit, _ := os.ReadFile(h.path + ".audit.log")
	if !strings.Contains(string(audit), `"actor":"operator@127.0.0.1"`) || !strings.Contains(string(audit), "port "+strconv.Itoa(h.portB)+" added") {
		t.Fatalf("audit log: %s", audit)
	}
	if next := h.settings(); !next.InForce || next.Version == doc.Version {
		t.Fatal("version should change and the new file be in force")
	}
}

func TestSettingsRejectStaleOrInvalidChangesWithoutWriting(t *testing.T) {
	h := newHarness(t)
	doc := h.settings()

	// A manual edit on disk makes the editor's copy stale.
	h.set("connectionTimeout", 700)
	if h.settings().InForce {
		t.Fatal("unreloaded manual edit should not be reported as in force")
	}
	if _, err := h.pool.UpdateSettings(doc.Version, doc.Settings, "x"); !errors.Is(err, api.ErrSettingsConflict) {
		t.Fatalf("stale version: %v", err)
	}

	current := h.settings()
	edited, _ := os.ReadFile(h.path)
	for name, change := range map[string]func(s *Settings){
		"no ports":         func(s *Settings) { s.Ports = map[int]*config.PortOptions{} },
		"enabling API TLS": func(s *Settings) { s.API.TLS = &config.TLSServerOptions{CertFile: "a", KeyFile: "b"} },
	} {
		fresh := h.settings().Settings
		change(fresh)
		report, err := h.pool.UpdateSettings(current.Version, fresh, "x")
		if err != nil || report.OK {
			t.Errorf("%s accepted: %+v %v", name, report, err)
		}
		if now, _ := os.ReadFile(h.path); !bytes.Equal(now, edited) {
			t.Fatalf("%s: rejected settings were written", name)
		}
	}
	if accepts(h.portB) || h.pool.Live.Get().ConnectionTimeout != 600 {
		t.Fatal("rejected settings changed the pool")
	}

	if _, err := h.pool.UpdateSettingsJSON(current.Version, json.RawMessage(`{"ports":{},"coin":{"name":"x"}}`), "x"); !errors.Is(err, api.ErrSettingsInvalid) {
		t.Fatalf("unknown field accepted: %v", err)
	}
}

func TestHTTPSettingsRemoved(t *testing.T) {
	h := newHarness(t)
	before, _ := os.ReadFile(h.path)
	for _, path := range []string{"/admin-api/settings", "/api/settings"} {
		for _, method := range []string{"GET", "PUT", "POST"} {
			if w := h.request(method, path, "obsolete", &http.Cookie{Name: "numen_admin_session", Value: "retired"}, `{"connectionTimeout":1500}`); w.Code != 404 {
				t.Fatalf("%s %s: %d", method, path, w.Code)
			}
		}
	}
	after, _ := os.ReadFile(h.path)
	if !bytes.Equal(before, after) || h.pool.Live.Get().ConnectionTimeout != 600 {
		t.Fatal("HTTP modified configuration")
	}
}
