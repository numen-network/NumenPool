package pool

import (
	"github.com/numen-network/numen-pool/config"
	"testing"
)

func TestCompromisedAdminCannotChangeProtectedSettings(t *testing.T) {
	old := &Settings{Installation: &InstallationSettings{Wallet: "old", RPC: "http://127.0.0.1:9944", Journal: "/safe", Daily: "10", MaxBatch: "5", Reserve: "1", PoolFee: 100, Minimum: "1", Interval: 600}, API: APISettings{Admin: &config.AdminOptions{Username: "admin"}}}
	for name, change := range map[string]func(*Settings){
		"wallet":   func(n *Settings) { n.Installation.Wallet = "attacker" },
		"journal":  func(n *Settings) { n.Installation.Journal = "/elsewhere" },
		"rpc":      func(n *Settings) { n.Installation.RPC = "http://127.0.0.1:9999" },
		"daily":    func(n *Settings) { n.Installation.Daily = "0" },
		"batch":    func(n *Settings) { n.Installation.MaxBatch = "50" },
		"fee":      func(n *Settings) { n.Installation.PoolFee = 9999 },
		"reserve":  func(n *Settings) { n.Installation.Reserve = "0" },
		"interval": func(n *Settings) { n.Installation.Interval = 300 },
		"auth":     func(n *Settings) { n.API.Admin = &config.AdminOptions{Username: "attacker"} },
	} {
		t.Run(name, func(t *testing.T) {
			n := *old
			i := *old.Installation
			n.Installation = &i
			change(&n)
			if guardWebSettings(old, &n) == nil {
				t.Fatal("protected change accepted")
			}
		})
	}
	n := *old
	i := *old.Installation
	n.Installation = &i
	i.Minimum = "2"
	i.Interval = 600
	if err := guardWebSettings(old, &n); err != nil {
		t.Fatal(err)
	}
}
