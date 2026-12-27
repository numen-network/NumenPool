package numen

import (
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"testing"
)

func TestHistoricalPayoutFee(t *testing.T) {
	a, _ := numenpayout.Account(address)
	event := cat(phase(1), []byte{4, 0}, a, le128("123"), le128("0"), []byte{0})
	fee, err := historicalPayoutFee(payoutMetadata(), cat(comp(1), event), 1, address)
	if err != nil || fee.String() != "123" {
		t.Fatalf("fee %v: %v", fee, err)
	}
	for _, events := range [][]byte{cat(comp(0)), cat(comp(2), event, event)} {
		if _, err := historicalPayoutFee(payoutMetadata(), events, 1, address); err == nil {
			t.Fatal("accepted missing or duplicate fee")
		}
	}
	if _, err := historicalPayoutFee(payoutMetadata(), cat(comp(1), event), 2, address); err == nil {
		t.Fatal("accepted wrong index")
	}
}
