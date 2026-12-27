package numen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/numen-network/numen-pool/config"
)

// The original policy files stay immutable so untagged legacy candidates
// retain their original meaning. New fees are content-addressed; historical
// credits and pending candidates always resolve their original policy ID.
func ensureLegacyPolicy(dir, name string, data []byte, versioned bool) error {
	if versioned {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	return writeEvidence(dir, name, data)
}
func (s *rewardLedger) loadVersionedPolicies(primary, alternate distributionPolicy) error {
	read := func(path string, version int) (distributionPolicy, string, error) {
		var p distributionPolicy
		b, err := readBounded(path, 4096)
		if err != nil {
			return p, "", err
		}
		if err = json.Unmarshal(b, &p); err != nil {
			return p, "", err
		}
		p.Mode = config.NormalizePoolMode(p.Mode)
		canonical, err := policyBytes(p)
		if err != nil || !bytes.Equal(canonical, b) || p.Version != version || p.Genesis != primary.Genesis || p.RewardAddress != primary.RewardAddress || (p.Mode != "pool" && p.Mode != "solo") || p.FeeBPS > 10000 || p.POOLMultiplier < 1 || p.POOLMultiplier > 20 || (p.Mode == "solo" && p.POOLMultiplier != 1) {
			return p, "", errors.New("invalid immutable distribution policy")
		}
		return p, hashHex(b), nil
	}
	original, id, err := read(filepath.Join(s.dir, "policy.json"), 1)
	if err != nil {
		return err
	}
	if original.Mode != primary.Mode {
		return errors.New("cannot change primary accounting mode")
	}
	s.legacyPolicyID = id
	s.policies = map[string]distributionPolicy{id: original}
	other, id, err := read(filepath.Join(s.dir, "policy-"+legacyPolicyMode(alternate.Mode)+".json"), 1)
	if err != nil {
		return err
	}
	if other.Mode != alternate.Mode {
		return errors.New("invalid original alternate policy")
	}
	s.policies[id] = other
	dir := filepath.Join(s.dir, "policies")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) > 10000 {
		return errors.New("too many policy versions")
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		p, id, err := read(filepath.Join(dir, entry.Name()), 2)
		if err != nil {
			return err
		}
		if entry.Name() != strings.TrimPrefix(id, "0x")+".json" {
			return errors.New("policy filename checksum mismatch")
		}
		s.policies[id] = p
	}
	s.modeIDs = map[string]string{}
	for i, p := range []distributionPolicy{primary, alternate} {
		p.Version = 2
		data, err := policyBytes(p)
		if err != nil {
			return err
		}
		id := hashHex(data)
		if err = writeEvidence(dir, strings.TrimPrefix(id, "0x")+".json", data); err != nil {
			return fmt.Errorf("save immutable policy: %w", err)
		}
		s.policies[id] = p
		s.modeIDs[p.Mode] = id
		if i == 0 {
			s.policy = p
			s.policyID = id
		}
	}
	return nil
}
