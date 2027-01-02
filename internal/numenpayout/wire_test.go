package numenpayout

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
)

func TestSignedMortalBatch(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))
	sender, _ := Address(key.Public().(ed25519.PublicKey))
	to, _ := Address(bytes.Repeat([]byte{9}, 32))
	req := Request{Genesis: "0x" + strings.Repeat("11", 32), Sender: sender, SpecVersion: 10300, TransactionVersion: 1, BirthHash: "0x" + strings.Repeat("22", 32), BirthHeight: 100, Nonce: 7, Recipients: []Recipient{{to, "20000000000000000000"}}}
	if extra := Hex(req.Extra()); extra != "0x45021c0000" {
		t.Fatal(extra)
	} // period 64; phase=36
	raw, err := req.Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	if err = req.Verify(raw); err != nil {
		t.Fatal(err)
	}
	if Hash(raw) == "" {
		t.Fatal("hash")
	}
	raw[len(raw)-1] ^= 1
	if err = req.Verify(raw); err == nil {
		t.Fatal("tampered value accepted")
	}
	raw[len(raw)-1] ^= 1
	req.Nonce++
	if err = req.Verify(raw); err == nil {
		t.Fatal("wrong nonce accepted")
	}
	req.Nonce--
	req.BirthHash = "0x" + strings.Repeat("33", 32)
	if err = req.Verify(raw); err == nil {
		t.Fatal("wrong chain birth accepted")
	}
	// large batches use a hashed SignedPayload (>256 bytes)
	req.BirthHash = "0x" + strings.Repeat("22", 32)
	req.Recipients = nil
	for i := byte(1); i <= 10; i++ {
		a, _ := Address(bytes.Repeat([]byte{i}, 32))
		req.Recipients = append(req.Recipients, Recipient{a, "1"})
	}
	// SS58 lexical ordering, not raw byte ordering.
	sortRecipients(req.Recipients)
	payload, err := req.Payload()
	if err != nil || len(payload) != 32 {
		t.Fatal(len(payload), err)
	}
	raw, err = req.Sign(key)
	if err != nil || req.Verify(raw) != nil {
		t.Fatal("large signed batch failed", err)
	}
}
func sortRecipients(r []Recipient) {
	for i := range r {
		for j := i + 1; j < len(r); j++ {
			if r[j].Address < r[i].Address {
				r[i], r[j] = r[j], r[i]
			}
		}
	}
}
