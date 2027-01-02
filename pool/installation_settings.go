package pool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/internal/numenpayout"
)

type pendingConfig struct {
	BaseVersion string          `json:"baseVersion"`
	Config      json.RawMessage `json:"config"`
}

func pendingSettings(path string, base []byte) ([]byte, bool, error) {
	raw, err := os.ReadFile(path + ".pending")
	if os.IsNotExist(err) {
		return base, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var draft pendingConfig
	if err = json.Unmarshal(raw, &draft); err != nil {
		return nil, false, err
	}
	if draft.BaseVersion != fileVersion(base) {
		return nil, false, errors.New("pending settings conflict with active file; review pending file offline")
	}
	return draft.Config, true, nil
}
func savePendingSettings(path string, base, next []byte) error {
	b, err := json.MarshalIndent(pendingConfig{fileVersion(base), next}, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(b); err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(file.Name(), path+".pending"); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func validateInstallation(file *config.Options, i *InstallationSettings) error {
	if file.Numen == nil || file.Numen.Accounting == nil || file.Numen.Payouts == nil || file.PoolAddress == nil {
		return errors.New("complete Numen configuration required")
	}
	old := settingsOf(file).Installation
	if _, err := numenpayout.Account(i.Wallet); err != nil {
		return errors.New("invalid Numen reward address")
	}
	if i.Wallet != old.Wallet && i.Journal == old.Journal {
		return errors.New("reward wallet rotation requires an unused new journal path; old ledger will be checked offline and retained")
	}
	u, err := url.Parse(i.RPC)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback()) {
		return errors.New("RPC must use private loopback HTTP")
	}
	if u.Port() != "" {
		n, err := strconv.Atoi(u.Port())
		if err != nil || n < 1 || n > 65535 {
			return errors.New("invalid RPC port")
		}
	}
	if !filepath.IsAbs(i.Journal) || filepath.Clean(i.Journal) != i.Journal || strings.ContainsAny(i.Journal, "\r\n") {
		return errors.New("journal must be a clean absolute path")
	}
	if i.Journal != old.Journal {
		for _, suffix := range []string{"", ".blocks.jsonl", ".accounting", ".evidence"} {
			if _, err := os.Lstat(i.Journal + suffix); err == nil || !os.IsNotExist(err) {
				return errors.New("journal target must be unused")
			}
		}
	}
	if i.Logo != old.Logo && i.Logo != "" {
		if !filepath.IsAbs(i.Logo) {
			return errors.New("logo must be an absolute PNG path or blank")
		}
		st, err := os.Stat(i.Logo)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
			return errors.New("logo must be a regular PNG up to 2 MiB")
		}
		f, err := os.Open(i.Logo)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
		f.Close()
		if err != nil || len(raw) > 2<<20 {
			return errors.New("invalid logo")
		}
		c, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || c.Width < 1 || c.Height < 1 || c.Width > 1024 || c.Height > 1024 {
			return errors.New("invalid PNG dimensions")
		}
		if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
			return errors.New("invalid PNG")
		}
	}
	if i.PoolFee > 10000 || i.SoloFee > 10000 || i.Multiplier < 1 || i.Multiplier > 20 {
		return errors.New("fees must be 0–100%; POOL window multiplier 1–20")
	}
	if i.Interval != config.NumenPoolPayoutIntervalSeconds || i.MaxRecipients < 1 || i.MaxRecipients > numenpayout.MaxRecipients {
		return errors.New("POOL interval fixed at 10 minutes; recipients 1–64")
	}
	amounts := map[string]*big.Int{}
	for k, v := range map[string]string{"minimum": i.Minimum, "maximum batch": i.MaxBatch, "daily": i.Daily, "fee cap": i.MaxFee, "reserve": i.Reserve} {
		n, err := numenpayout.Atomic(v)
		if err != nil || n.String() != v || (k != "daily" && n.Sign() == 0) {
			return fmt.Errorf("invalid %s amount", k)
		}
		amounts[k] = n
	}
	min, batch, daily := amounts["minimum"], amounts["maximum batch"], amounts["daily"]
	cap, _ := new(big.Int).SetString("172800000000000000000000", 10)
	if min.Cmp(batch) > 0 || daily.Cmp(cap) > 0 || (daily.Sign() > 0 && daily.Cmp(min) < 0) {
		return errors.New("minimum must fit batch and daily limit; daily maximum 172800 NUMN")
	}
	if file.Numen.Payouts != nil && file.Numen.Payouts.DailyPayoutEnabled {
		threshold, err := numenpayout.Atomic(file.Numen.Payouts.DailyMinimumPayoutAtomic)
		if err != nil || threshold.Sign() <= 0 || threshold.Cmp(min) > 0 {
			return errors.New("normal POOL minimum cannot be below the configured daily minimum")
		}
	}
	if len(i.MinerMinimums) > 50000 {
		return errors.New("too many miner minimum overrides")
	}
	for wallet, v := range i.MinerMinimums {
		if _, err := numenpayout.Account(wallet); err != nil {
			return errors.New("invalid miner minimum wallet")
		}
		n, err := numenpayout.Atomic(v)
		if err != nil || n.Cmp(min) < 0 || n.Cmp(batch) > 0 {
			return errors.New("minimum/batch conflicts with an existing miner-specific minimum")
		}
	}
	if i.Enabled && (file.Numen.Payouts.ConfirmGenesis != file.Numen.GenesisHash || !filepath.IsAbs(file.Numen.Payouts.SignerSocket)) {
		return errors.New("configure signer socket and chain confirmation before enabling")
	}
	return nil
}
