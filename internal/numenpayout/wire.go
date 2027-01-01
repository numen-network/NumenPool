// Package numenpayout implements the small, restricted transaction subset used
// by the Numen payout signer: native, mortal
// Utility.batch_all(Balances.transfer_keep_alive) calls with zero tip. Only
// spec 10400, tx version 2 is signed. Transactions of earlier known runtimes
// can be verified, because ledgers and chain history contain them.
package numenpayout

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/mr-tron/base58"
	"golang.org/x/crypto/blake2b"
)

// Runtime accepted for new payouts.
const SpecVersion = 10400
const TransactionVersion = 2

const EraPeriod = 64
const MaxRecipients = 64

// SupportsSigning reports whether new payouts may be signed for a runtime.
func SupportsSigning(spec, transaction uint32) bool {
	return spec == SpecVersion && transaction == TransactionVersion
}

// SupportsVerification reports whether stored or on-chain payouts of a runtime
// can be verified. Add a version only if it encodes the restricted subset in
// this package identically; the signed payload itself commits to the version.
func SupportsVerification(spec, transaction uint32) bool {
	return SupportsSigning(spec, transaction) || spec == 10300 && transaction == 1
}

type Recipient struct {
	Address      string `json:"address"`
	AmountAtomic string `json:"amountAtomic"`
}
type Request struct {
	Genesis            string      `json:"genesis"`
	Sender             string      `json:"sender"`
	SpecVersion        uint32      `json:"specVersion"`
	TransactionVersion uint32      `json:"transactionVersion"`
	BirthHash          string      `json:"birthHash"`
	BirthHeight        uint64      `json:"birthHeight"`
	Nonce              uint32      `json:"nonce"`
	Recipients         []Recipient `json:"recipients"`
}
type Response struct {
	Extrinsic string `json:"extrinsic"`
}

func Account(address string) ([]byte, error) {
	b, err := base58.Decode(address)
	if err != nil || len(b) != 36 || len(address) > 64 || base58.Encode(b) != address {
		return nil, errors.New("invalid SS58 account")
	}
	const ident = 14240
	if b[0] != byte((ident&252)>>2|64) || b[1] != byte(ident>>8|((ident&3)<<6)) {
		return nil, errors.New("wrong SS58 network")
	}
	h := blake2b.Sum512(append([]byte("SS58PRE"), b[:34]...))
	if !bytes.Equal(h[:2], b[34:]) {
		return nil, errors.New("SS58 checksum mismatch")
	}
	return append([]byte(nil), b[2:34]...), nil
}
func Address(key []byte) (string, error) {
	if len(key) != 32 {
		return "", errors.New("expected public key")
	}
	const ident = 14240
	b := append([]byte{byte((ident&252)>>2 | 64), byte(ident>>8 | ((ident & 3) << 6))}, key...)
	h := blake2b.Sum512(append([]byte("SS58PRE"), b...))
	return base58.Encode(append(b, h[:2]...)), nil
}
func Atomic(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok || n.Sign() < 0 || n.BitLen() > 128 || n.String() != s {
		return nil, errors.New("invalid atomic amount")
	}
	return n, nil
}
func HashBytes(s string) ([]byte, error) {
	if !strings.HasPrefix(s, "0x") || len(s) != 66 || s != strings.ToLower(s) {
		return nil, errors.New("invalid hash")
	}
	return hex.DecodeString(s[2:])
}
func Hash(b []byte) string { v := blake2b.Sum256(b); return "0x" + hex.EncodeToString(v[:]) }
func Hex(b []byte) string  { return "0x" + hex.EncodeToString(b) }
func Compact(n *big.Int) []byte {
	if n.BitLen() <= 6 {
		return []byte{byte(n.Uint64() << 2)}
	}
	if n.BitLen() <= 14 {
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, uint16(n.Uint64()<<2|1))
		return b
	}
	if n.BitLen() <= 30 {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, uint32(n.Uint64()<<2|2))
		return b
	}
	raw := n.Bytes()
	out := []byte{byte((len(raw)-4)<<2 | 3)}
	for i := len(raw) - 1; i >= 0; i-- {
		out = append(out, raw[i])
	}
	return out
}
func compactInt(n uint64) []byte { return Compact(new(big.Int).SetUint64(n)) }

// ValidateNew applies the stricter rules for a payout that is about to be
// signed or broadcast.
func (r Request) ValidateNew() (*big.Int, error) {
	if !SupportsSigning(r.SpecVersion, r.TransactionVersion) {
		return nil, errors.New("runtime not enabled for new payouts")
	}
	return r.Validate()
}

// Validate accepts any verifiable runtime, including historical ones.
func (r Request) Validate() (*big.Int, error) {
	if !SupportsVerification(r.SpecVersion, r.TransactionVersion) || r.BirthHeight == 0 || r.BirthHeight > uint64(^uint32(0))-EraPeriod {
		return nil, errors.New("unsupported runtime or birth height")
	}
	if _, err := HashBytes(r.Genesis); err != nil {
		return nil, err
	}
	if _, err := HashBytes(r.BirthHash); err != nil {
		return nil, err
	}
	if _, err := Account(r.Sender); err != nil {
		return nil, err
	}
	if len(r.Recipients) < 1 || len(r.Recipients) > MaxRecipients {
		return nil, errors.New("invalid batch size")
	}
	sum := new(big.Int)
	prev := ""
	for _, a := range r.Recipients {
		if a.Address <= prev || a.Address == r.Sender {
			return nil, errors.New("unsorted, duplicate or self recipient")
		}
		prev = a.Address
		if _, err := Account(a.Address); err != nil {
			return nil, err
		}
		v, err := Atomic(a.AmountAtomic)
		if err != nil || v.Sign() == 0 {
			return nil, errors.New("invalid recipient amount")
		}
		sum.Add(sum, v)
	}
	if sum.BitLen() > 128 {
		return nil, errors.New("batch amount overflow")
	}
	return sum, nil
}

// Verified against runtime metadata by the caller before signing. The
// independent signer enforces the same fixed spec-specific call subset.
func (r Request) Call() ([]byte, error) {
	if _, err := r.Validate(); err != nil {
		return nil, err
	}
	b := []byte{2, 2} // Utility.batch_all
	b = append(b, compactInt(uint64(len(r.Recipients)))...)
	for _, a := range r.Recipients {
		acc, _ := Account(a.Address)
		n, _ := Atomic(a.AmountAtomic)
		b = append(b, 3, 3, 0) // Balances.transfer_keep_alive, MultiAddress::Id
		b = append(b, acc...)
		b = append(b, Compact(n)...)
	}
	return b, nil
}
func (r Request) Extra() []byte {
	// Era::mortal(64, birthHeight), nonce, compact zero tip, disabled metadata hash
	periodPhase := uint16(5 | ((r.BirthHeight % EraPeriod) << 4))
	b := []byte{byte(periodPhase), byte(periodPhase >> 8)}
	b = append(b, compactInt(uint64(r.Nonce))...)
	b = append(b, 0, 0)
	return b
}
func (r Request) Payload() ([]byte, error) {
	call, err := r.Call()
	if err != nil {
		return nil, err
	}
	b := append(call, r.Extra()...)
	var versions [8]byte
	binary.LittleEndian.PutUint32(versions[:4], r.SpecVersion)
	binary.LittleEndian.PutUint32(versions[4:], r.TransactionVersion)
	genesis, _ := HashBytes(r.Genesis)
	birth, _ := HashBytes(r.BirthHash)
	b = append(b, versions[:]...)
	b = append(b, genesis...)
	b = append(b, birth...)
	b = append(b, 0) // CheckMetadataHash implicit None
	if len(b) > 256 {
		h := blake2b.Sum256(b)
		return h[:], nil
	}
	return b, nil
}
func (r Request) assemble(signature []byte) ([]byte, error) {
	return r.assembleKind(signature, 0)
}
func (r Request) assembleKind(signature []byte, kind byte) ([]byte, error) {
	if kind > 1 || len(signature) != ed25519.SignatureSize {
		return nil, errors.New("invalid signature")
	}
	account, err := Account(r.Sender)
	if err != nil {
		return nil, err
	}
	call, err := r.Call()
	if err != nil {
		return nil, err
	}
	body := []byte{0x84, 0}
	body = append(body, account...)
	body = append(body, kind)
	body = append(body, signature...)
	body = append(body, r.Extra()...)
	body = append(body, call...)
	return append(compactInt(uint64(len(body))), body...), nil
}
func (r Request) Sign(key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid signer key")
	}
	acc, err := Account(r.Sender)
	if err != nil || !bytes.Equal(acc, key.Public().(ed25519.PublicKey)) {
		return nil, errors.New("signer account mismatch")
	}
	if _, err = r.ValidateNew(); err != nil {
		return nil, err
	}
	message, err := r.Payload()
	if err != nil {
		return nil, err
	}
	return r.assemble(ed25519.Sign(key, message))
}
func (r Request) Verify(extrinsic []byte) error {
	if len(extrinsic) > 65536 {
		return errors.New("extrinsic too large")
	}
	// Reconstruct exact canonical encoding, including length prefix; no other
	// native or Ethereum extrinsic format is accepted.
	sample, err := r.assemble(make([]byte, 64))
	if err != nil || len(sample) != len(extrinsic) {
		return errors.New("extrinsic format mismatch")
	}
	call, _ := r.Call()
	prefix := len(compactInt(uint64(99 + len(r.Extra()) + len(call))))
	off := prefix + 35
	if off+64 > len(extrinsic) {
		return errors.New("truncated signature")
	}
	sig := extrinsic[off : off+64]
	kind := extrinsic[off-1]
	expected, err := r.assembleKind(sig, kind)
	if err != nil || !bytes.Equal(expected, extrinsic) {
		return errors.New("signed extrinsic differs from payout intent")
	}
	acc, _ := Account(r.Sender)
	payload, err := r.Payload()
	if err != nil {
		return err
	}
	if kind == 1 {
		if !verifySr(acc, payload, sig) {
			return errors.New("invalid Sr25519 signature")
		}
		return nil
	}
	if !ed25519.Verify(ed25519.PublicKey(acc), payload, sig) {
		return fmt.Errorf("invalid Ed25519 signature")
	}
	return nil
}
