package pool

import (
	"encoding/json"
	"os"
	"testing"
)

func TestNumenOnly(t *testing.T) {
	b, err := os.ReadFile("../config.numen.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = DecodeConfig(b); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"engine", "coin", "algorithm", "numen", "disablePayment", "payment", "coin.name", "coin.symbol", "algorithm.name", "engine.empty", "rewardRecipients"} {
		t.Run(key, func(t *testing.T) {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			switch key {
			case "engine":
				m[key] = "unknown"
			case "engine.empty":
				m["engine"] = ""
			case "coin.name":
				m["coin"].(map[string]any)["name"] = "Other"
			case "coin.symbol":
				m["coin"].(map[string]any)["symbol"] = "OTHER"
			case "algorithm.name":
				m["algorithm"].(map[string]any)["name"] = "other"
			case "rewardRecipients":
				m[key] = []any{map[string]any{"percent": 1}}
			case "payment":
				m[key] = map[string]any{}
			default:
				delete(m, key)
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeConfig(raw); err == nil {
				t.Fatalf("accepted invalid %s", key)
			}
		})
	}
}
