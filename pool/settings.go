package pool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/numen-network/numen-pool/api"
	"github.com/numen-network/numen-pool/config"
)

// Settings is the part of config.json the admin API may edit: exactly the
// settings a reload can apply. Everything else in the file is preserved.
type Settings struct {
	Branding          *BrandingSettings           `json:"branding,omitempty"`
	Installation      *InstallationSettings       `json:"installation,omitempty"`
	Ports             map[int]*config.PortOptions `json:"ports"`
	Banning           *config.BanningOptions      `json:"banning"`
	ConnectionTimeout int                         `json:"connectionTimeout"`
	TCPProxyProtocol  bool                        `json:"tcpProxyProtocol"`
	API               APISettings                 `json:"api"`
}

type BrandingSettings struct {
	Name            string `json:"name"`
	OperatorContact string `json:"operatorContact,omitempty"`
	NoticeText      string `json:"noticeText,omitempty"`
	PrivacyText     string `json:"privacyText,omitempty"`
	MiningText      string `json:"miningText,omitempty"`
	DisclaimerText  string `json:"disclaimerText,omitempty"`
	Host            string `json:"host"`
}
type InstallationSettings struct {
	RPC           string            `json:"rpc"`
	Wallet        string            `json:"wallet"`
	Journal       string            `json:"journal"`
	Logo          string            `json:"logo"`
	PoolFee       uint32            `json:"poolFeeBps"`
	SoloFee       uint32            `json:"soloFeeBps"`
	Minimum       string            `json:"minimumAtomic"`
	Interval      int               `json:"intervalSeconds"`
	Daily         string            `json:"dailyAtomic"`
	Enabled       bool              `json:"enabled"`
	MaxBatch      string            `json:"maxBatchAtomic"`
	MaxRecipients int               `json:"maxBatchRecipients"`
	MaxFee        string            `json:"maxFeeAtomic"`
	Reserve       string            `json:"reserveAtomic"`
	Multiplier    uint32            `json:"poolMultiplier"`
	MinerMinimums map[string]string `json:"minerMinimums"`
}
type APISettings struct {
	AllowedOrigins      []string                 `json:"allowedOrigins"`
	HashesPerDifficulty float64                  `json:"hashesPerDifficulty"`
	Admin               *config.AdminOptions     `json:"admin"`
	TLS                 *config.TLSServerOptions `json:"tls"` // paths only; switching TLS on/off needs a restart
}

func settingsOf(o *config.Options) *Settings {
	s := &Settings{
		Ports: o.Ports, Banning: o.Banning, ConnectionTimeout: o.ConnectionTimeout,
		TCPProxyProtocol: o.TCPProxyProtocol,
	}
	if o.Numen != nil && o.PoolAddress != nil {
		n := o.Numen
		i := &InstallationSettings{RPC: n.NodeRPC, Wallet: o.PoolAddress.Address, Journal: n.Journal}
		if o.API != nil {
			i.Logo = o.API.PoolLogo
		}
		if a := n.Accounting; a != nil {
			i.PoolFee = a.FeeBPS
			i.SoloFee = a.FeeBPS
			if a.SoloFeeBPS != nil {
				i.SoloFee = *a.SoloFeeBPS
			}
			i.Minimum = a.MinimumPayoutAtomic
			i.Multiplier = a.POOLMultiplier
			i.MinerMinimums = a.MinerMinimums
		}
		if a := n.Payouts; a != nil {
			i.Interval = config.NumenPoolPayoutIntervalSeconds
			i.Daily = a.DailySignAtomic
			i.Enabled = a.Enabled
			i.MaxBatch = a.MaxBatchAtomic
			i.MaxRecipients = a.MaxBatchRecipients
			i.MaxFee = a.MaxFeeAtomic
			i.Reserve = a.ReserveAtomic
		}
		s.Installation = i
	}
	if o.API != nil {
		s.Branding = &BrandingSettings{Name: o.API.PoolName, Host: o.API.PublicHost, OperatorContact: o.API.OperatorContact, NoticeText: o.API.NoticeText, PrivacyText: o.API.PrivacyText, MiningText: o.API.MiningText, DisclaimerText: o.API.DisclaimerText}
		s.API = APISettings{o.API.AllowedOrigins, o.API.HashesPerDifficulty, o.API.Admin, o.API.TLS}
	}
	if s.API.AllowedOrigins == nil {
		s.API.AllowedOrigins = []string{}
	}
	return s
}

// SettingsDocument is what GET /admin-api/settings returns.
type SettingsDocument struct {
	Version  string    `json:"version"`
	Pending  bool      `json:"pending"`
	InForce  bool      `json:"inForce"` // the file on disk is the configuration running now
	Settings *Settings `json:"settings"`
}

// SettingsJSON implements api.SettingsEditor.
func (p *Pool) SettingsJSON() (interface{}, error) { return p.Settings() }

// UpdateSettingsJSON implements api.SettingsEditor. Unknown fields are
// rejected so a typo cannot be silently ignored.
func (p *Pool) UpdateSettingsJSON(version string, raw json.RawMessage, actor string) (api.ReloadReport, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s Settings
	if err := dec.Decode(&s); err != nil {
		return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
	}
	return p.UpdateSettings(version, &s, actor)
}

// Settings returns the editable settings from config.json on disk.
func (p *Pool) Settings() (*SettingsDocument, error) {
	p.reload.mu.Lock()
	defer p.reload.mu.Unlock()
	if p.reload.path == "" {
		return nil, errors.New("reload is not enabled")
	}
	raw, err := os.ReadFile(p.reload.path)
	if err != nil {
		return nil, err
	}
	raw, pending, err := pendingSettings(p.reload.path, raw)
	if err != nil {
		return nil, err
	}
	file, err := DecodeConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p.reload.path, err)
	}
	version := fileVersion(raw)
	return &SettingsDocument{Version: version, Pending: pending, InForce: !pending && version == p.reload.applied, Settings: settingsOf(file)}, nil
}

// UpdateSettings writes new settings into config.json and applies them, as
// one change: the file is only written once the whole new configuration has
// validated, and nothing is applied if writing fails. version must match the
// file on disk, so concurrent edits (including manual ones) are not lost.
func (p *Pool) UpdateSettings(version string, s *Settings, actor string) (api.ReloadReport, error) {
	p.reload.mu.Lock()
	defer p.reload.mu.Unlock()
	if p.reload.path == "" {
		return api.ReloadReport{}, errors.New("reload is not enabled")
	}
	raw, err := os.ReadFile(p.reload.path)
	if err != nil {
		return api.ReloadReport{}, err
	}
	base := raw
	raw, pending, err := pendingSettings(p.reload.path, raw)
	if err != nil {
		return api.ReloadReport{}, err
	}
	if version != fileVersion(raw) {
		return api.ReloadReport{}, api.ErrSettingsConflict
	}
	file, err := DecodeConfig(raw)
	if err != nil {
		return api.ReloadReport{}, fmt.Errorf("%s: %w", p.reload.path, err)
	}
	// The web management plane must not rewrite wallet identity, key policy,
	// security configuration or journal paths, including via a pending draft.
	if file.Numen != nil && file.PoolAddress != nil {
		active, decodeErr := DecodeConfig(base)
		if decodeErr != nil {
			return api.ReloadReport{}, decodeErr
		}
		if err := guardWebSettings(settingsOf(active), s); err != nil {
			return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
		}
	}
	candidate, err := patchSettings(raw, file, s)
	if err != nil {
		return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
	}
	next, err := DecodeConfig(candidate)
	if err != nil {
		return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
	}
	restart := restartRequired(p.reload.file, next)
	// Only installation settings understood by the coordinated launcher can
	// be staged here. Keep existing rejection of unrelated restart-only edits.
	installationRestart := len(restart) > 0
	for _, key := range restart {
		if key != "numen" && key != "poolAddress" {
			installationRestart = false
			break
		}
	}
	wizardChanged := !reflect.DeepEqual(settingsOf(file).Branding, settingsOf(next).Branding) || !reflect.DeepEqual(settingsOf(file).Installation, settingsOf(next).Installation)
	if (pending || wizardChanged || installationRestart) && (len(restart) == 0 || installationRestart) {
		if err = validateReloadable(next); err != nil {
			return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
		}
		ports, err := p.StratumServer.PreparePorts(next.Ports)
		if err != nil {
			return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
		}
		ports.Abort()
		if _, err = p.APIServer.PrepareAPI(next.API); err != nil {
			return api.ReloadReport{}, fmt.Errorf("%w: %v", api.ErrSettingsInvalid, err)
		}
		report := api.ReloadReport{At: time.Now().UTC(), Trigger: "settings", Actor: actor, OK: true, RestartRequired: true, Changes: []string{"Saved for next coordinated pool and signer restart"}, Errors: []string{}}
		if err = savePendingSettings(p.reload.path, base, candidate); err != nil {
			return api.ReloadReport{}, err
		}
		p.audit(report)
		return report, nil
	}
	if pending {
		return api.ReloadReport{}, fmt.Errorf("%w: activate or discard pending settings first", api.ErrSettingsInvalid)
	}
	report := p.applyRaw(candidate, "settings", actor, func() error { return writeConfig(p.reload.path, raw, candidate) })
	p.audit(report)
	return report, nil
}

// patchSettings replaces the editable settings in raw, keeping every other
// key and the order of keys.
func patchSettings(raw []byte, file *config.Options, s *Settings) ([]byte, error) {
	if s == nil {
		return nil, errors.New("settings are required")
	}
	type edit struct {
		path  []string
		value interface{}
	}
	edits := []edit{
		{[]string{"ports"}, portsJSON(s.Ports)},
		{[]string{"banning"}, s.Banning},
		{[]string{"connectionTimeout"}, s.ConnectionTimeout},
		{[]string{"tcpProxyProtocol"}, s.TCPProxyProtocol},
		{[]string{"api", "allowedOrigins"}, s.API.AllowedOrigins},
		{[]string{"api", "hashesPerDifficulty"}, s.API.HashesPerDifficulty},
		{[]string{"api", "admin"}, s.API.Admin},
		{[]string{"api", "tls"}, s.API.TLS},
	}
	if s.Installation != nil && !reflect.DeepEqual(s.Installation, settingsOf(file).Installation) {
		if err := validateInstallation(file, s.Installation); err != nil {
			return nil, err
		}
		i := s.Installation
		prev := settingsOf(file).Installation
		edits = append(edits,
			edit{[]string{"numen", "nodeRpc"}, i.RPC}, edit{[]string{"poolAddress", "address"}, i.Wallet},
			edit{[]string{"numen", "journal"}, i.Journal}, edit{[]string{"api", "poolLogo"}, i.Logo},
			edit{[]string{"numen", "accounting", "feeBps"}, i.PoolFee}, edit{[]string{"numen", "accounting", "soloFeeBps"}, i.SoloFee},
			edit{[]string{"numen", "accounting", "minimumPayoutAtomic"}, i.Minimum}, edit{[]string{"numen", "accounting", "poolMultiplier"}, i.Multiplier}, edit{[]string{"numen", "accounting", "minerMinimums"}, i.MinerMinimums},
			edit{[]string{"numen", "payouts", "enabled"}, i.Enabled}, edit{[]string{"numen", "payouts", "intervalSeconds"}, i.Interval},
			edit{[]string{"numen", "payouts", "dailySignAtomic"}, i.Daily}, edit{[]string{"numen", "payouts", "maxBatchAtomic"}, i.MaxBatch},
			edit{[]string{"numen", "payouts", "maxBatchRecipients"}, i.MaxRecipients},
			edit{[]string{"numen", "payouts", "maxFeeAtomic"}, i.MaxFee}, edit{[]string{"numen", "payouts", "reserveAtomic"}, i.Reserve})
		if i.PoolFee != prev.PoolFee || i.SoloFee != prev.SoloFee || i.Multiplier != prev.Multiplier {
			edits = append(edits, edit{[]string{"numen", "accounting", "versionedFees"}, true})
		}
	}
	if s.Branding != nil && !reflect.DeepEqual(s.Branding, settingsOf(file).Branding) {
		name := strings.TrimSpace(s.Branding.Name)
		host := s.Branding.Host
		if name == "" || len([]rune(name)) > 100 || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return nil, errors.New("invalid pool name")
		}
		if host != "" && (len(host) > 253 || !regexp.MustCompile(`^[A-Za-z0-9]+(?:[A-Za-z0-9.-]*[A-Za-z0-9])?$`).MatchString(host)) {
			return nil, errors.New("invalid public hostname")
		}
		edits = append(edits, edit{[]string{"api", "poolName"}, name}, edit{[]string{"api", "publicHost"}, host})
		for key, v := range map[string]string{"operatorContact": s.Branding.OperatorContact, "noticeText": s.Branding.NoticeText, "privacyText": s.Branding.PrivacyText, "miningText": s.Branding.MiningText, "disclaimerText": s.Branding.DisclaimerText} {
			if len(v) > 12000 || strings.ContainsRune(v, 0) {
				return nil, errors.New("invalid legal information")
			}
			edits = append(edits, edit{[]string{"api", key}, v})
		}
	}
	doc := json.RawMessage(raw)
	for _, e := range edits {
		value, err := json.Marshal(e.value)
		if err != nil {
			return nil, err
		}
		// Do not add keys the operator never wrote when the value is the
		// zero value: decoding treats a missing key exactly the same way.
		if zeroJSON(value) && !hasJSON(doc, e.path) && !(s.Installation != nil && e.path[0] == "numen") {
			continue
		}
		if doc, err = setJSON(doc, e.path, value); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, doc, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// portsJSON writes port numbers as JSON object keys.
func portsJSON(ports map[int]*config.PortOptions) map[string]*config.PortOptions {
	out := make(map[string]*config.PortOptions, len(ports))
	for port, opts := range ports {
		out[strconv.Itoa(port)] = opts
	}
	return out
}

// setJSON sets the value at path in a JSON object, creating objects along
// the way and keeping the order of existing keys.
func setJSON(doc json.RawMessage, path []string, value json.RawMessage) (json.RawMessage, error) {
	if len(path) == 0 {
		return value, nil
	}
	keys, values, err := objectEntries(doc)
	if err != nil {
		return nil, err
	}
	i := -1
	for j, k := range keys {
		if k == path[0] {
			i = j
		}
	}
	child := json.RawMessage("{}")
	if i >= 0 && len(path) > 1 && !bytes.Equal(bytes.TrimSpace(values[i]), []byte("null")) {
		child = values[i]
	}
	updated, err := setJSON(child, path[1:], value)
	if err != nil {
		return nil, err
	}
	if i < 0 {
		keys, values = append(keys, path[0]), append(values, updated)
	} else {
		values[i] = updated
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for j, k := range keys {
		if j > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(k)
		b.Write(name)
		b.WriteByte(':')
		b.Write(values[j])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func zeroJSON(v json.RawMessage) bool {
	switch string(v) {
	case "null", "[]", "{}", "false", "0", `""`:
		return true
	}
	return false
}

// hasJSON reports whether path exists in doc.
func hasJSON(doc json.RawMessage, path []string) bool {
	for _, key := range path {
		keys, values, err := objectEntries(doc)
		if err != nil {
			return false
		}
		found := false
		for i, k := range keys {
			if k == key {
				doc, found = values[i], true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func objectEntries(doc json.RawMessage) ([]string, []json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, errors.New("configuration must be a JSON object")
	}
	var keys []string
	var values []json.RawMessage
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, err
		}
		keys, values = append(keys, tok.(string)), append(values, value)
	}
	return keys, values, nil
}

// writeConfig replaces the file atomically: the previous content goes to
// path.bak, the new content to a temporary file that is synced and renamed.
func writeConfig(path string, previous, next []byte) error {
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.WriteFile(path+".bak", previous, 0o600); err != nil {
		return fmt.Errorf("back up config: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
	if err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(next); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// audit appends one JSON line per settings change attempt to
// config.json.audit.log next to the configuration file.
func (p *Pool) audit(report api.ReloadReport) {
	f, err := os.OpenFile(p.reload.path+".audit.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		log.Error("settings audit log: ", err)
		return
	}
	defer f.Close()
	line, _ := json.Marshal(struct {
		At      time.Time `json:"at"`
		Actor   string    `json:"actor"`
		OK      bool      `json:"ok"`
		Changes []string  `json:"changes"`
		Errors  []string  `json:"errors"`
	}{report.At, report.Actor, report.OK, report.Changes, report.Errors})
	_, _ = f.Write(append(line, '\n'))
}

func (p *Pool) DiscardPendingSettings(version, actor string) error {
	p.reload.mu.Lock()
	defer p.reload.mu.Unlock()
	if p.reload.path == "" {
		return errors.New("settings unavailable")
	}
	base, err := os.ReadFile(p.reload.path)
	if err != nil {
		return err
	}
	raw, pending, err := pendingSettings(p.reload.path, base)
	if err != nil {
		return err
	}
	if !pending || fileVersion(raw) != version {
		return api.ErrSettingsConflict
	}
	if err = os.Remove(p.reload.path + ".pending"); err != nil {
		return err
	}
	p.audit(api.ReloadReport{At: time.Now().UTC(), Trigger: "settings-discard", Actor: actor, OK: true, Changes: []string{"Discarded unapplied configuration"}, Errors: []string{}})
	return nil
}

// Local-only settings remain outside the browser trust boundary.
func guardWebSettings(old, next *Settings) error {
	if old.Installation == nil || next.Installation == nil {
		return errors.New("installation settings are required")
	}
	a, b := old.Installation, next.Installation
	if a.Wallet != b.Wallet || a.RPC != b.RPC || a.Journal != b.Journal || a.Logo != b.Logo ||
		a.Daily != b.Daily || a.MaxBatch != b.MaxBatch || a.MaxFee != b.MaxFee || a.Reserve != b.Reserve || a.MaxRecipients != b.MaxRecipients ||
		b.Interval != config.NumenPoolPayoutIntervalSeconds || a.PoolFee != b.PoolFee || a.SoloFee != b.SoloFee || a.Multiplier != b.Multiplier || !reflect.DeepEqual(a.MinerMinimums, b.MinerMinimums) ||
		!reflect.DeepEqual(old.API, next.API) || !reflect.DeepEqual(old.Ports, next.Ports) || old.TCPProxyProtocol != next.TCPProxyProtocol {
		return errors.New("protected settings require local terminal maintenance; web draft rejected")
	}
	return nil
}
