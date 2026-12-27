package main

import (
	"bytes"
	"testing"
)

func TestEncryptedSignerKeyAuthentication(t *testing.T) {
	pass := []byte("test-only-passphrase")
	salt := bytes.Repeat([]byte{17}, 32)
	seed := bytes.Repeat([]byte{42}, 32)
	addr := []byte("test-address")
	a, err := aead(pass, salt)
	if err != nil {
		t.Fatal(err)
	}
	nonce := bytes.Repeat([]byte{23}, a.NonceSize())
	ciphertext := a.Seal(nil, nonce, seed, addr)
	b, err := aead(pass, salt)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := b.Open(nil, nonce, ciphertext, addr)
	if err != nil || !bytes.Equal(plain, seed) {
		t.Fatal("key authentication failed", err)
	}
	wrong, err := aead([]byte("wrong-password"), salt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = wrong.Open(nil, nonce, ciphertext, addr); err == nil {
		t.Fatal("wrong password accepted")
	}
	if _, err = b.Open(nil, nonce, ciphertext, []byte("other-address")); err == nil {
		t.Fatal("wrong identity accepted")
	}
	ciphertext[0] ^= 1
	if _, err = b.Open(nil, nonce, ciphertext, addr); err == nil {
		t.Fatal("tampered key accepted")
	}
}
