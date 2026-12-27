package numen

import "testing"

func TestSystemAccountStorageKeyKnownVector(t *testing.T) {
	account := make([]byte, 32)
	for i := range account {
		account[i] = byte(i)
	}
	const want = "0x26aa394eea5630e07c48ae0c9558cef7b99d880ec681799c0cf30e8886371da9f39a2cad58411cd49f577e5086b8031f000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	if got := accountStorageKey(account); got != want {
		t.Fatalf("storage key = %s, want %s", got, want)
	}
}
