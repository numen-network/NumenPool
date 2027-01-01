package numenpayout

import (
	"bytes"
	"errors"
	schnorrkel "github.com/ChainSafe/go-schnorrkel"
)

func SrPublic(seed []byte) ([]byte, error) {
	if len(seed) != 32 {
		return nil, errors.New("invalid seed length")
	}
	var s [32]byte
	copy(s[:], seed)
	defer clear(s[:])
	k, err := schnorrkel.NewMiniSecretKeyFromRaw(s)
	if err != nil {
		return nil, err
	}
	p := k.Public().Encode()
	return p[:], nil
}
func (r Request) SignSr(seed []byte) ([]byte, error) {
	p, err := SrPublic(seed)
	if err != nil {
		return nil, err
	}
	a, err := Account(r.Sender)
	if err != nil || !bytes.Equal(a, p) {
		return nil, errors.New("signer account mismatch")
	}
	if _, err = r.ValidateNew(); err != nil {
		return nil, err
	}
	msg, err := r.Payload()
	if err != nil {
		return nil, err
	}
	var s [32]byte
	copy(s[:], seed)
	defer clear(s[:])
	k, err := schnorrkel.NewMiniSecretKeyFromRaw(s)
	if err != nil {
		return nil, err
	}
	sig, err := k.ExpandEd25519().Sign(schnorrkel.NewSigningContext([]byte("substrate"), msg))
	if err != nil {
		return nil, err
	}
	b := sig.Encode()
	return r.assembleKind(b[:], 1)
}
func verifySr(account, payload, signature []byte) bool {
	var a [32]byte
	var b [64]byte
	copy(a[:], account)
	copy(b[:], signature)
	p, err := schnorrkel.NewPublicKey(a)
	if err != nil {
		return false
	}
	var sig schnorrkel.Signature
	if sig.Decode(b) != nil {
		return false
	}
	ok, err := p.Verify(&sig, schnorrkel.NewSigningContext([]byte("substrate"), payload))
	return err == nil && ok
}
