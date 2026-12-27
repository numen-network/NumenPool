package numen

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/mr-tron/base58"
	"golang.org/x/crypto/blake2b"
)

const powID = "pow_"

// Numen's runtime uses generic::Header<u32, BlakeTwo256>. The JSON digest logs
// are already SCALE-encoded DigestItem values, including their variant tag.
// Rebuild the exact header bytes rather than trusting an RPC's claimed hash.
type rpcHeader struct {
	ParentHash     string `json:"parentHash"`
	Number         string `json:"number"`
	StateRoot      string `json:"stateRoot"`
	ExtrinsicsRoot string `json:"extrinsicsRoot"`
	Digest         struct {
		Logs []string `json:"logs"`
	} `json:"digest"`
}

func compactU32(n uint32) []byte {
	switch {
	case n < 1<<6:
		return []byte{byte(n << 2)}
	case n < 1<<14:
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, uint16(n<<2|1))
		return b
	case n < 1<<30:
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, n<<2|2)
		return b
	default:
		b := make([]byte, 5)
		b[0] = 3
		binary.LittleEndian.PutUint32(b[1:], n)
		return b
	}
}
func hex32Bytes(s string) ([]byte, error) {
	n, ok := decode32(s)
	if !ok {
		return nil, errors.New("invalid 32-byte field")
	}
	return hex.DecodeString(n)
}
func hashHex(b []byte) string {
	h := blake2b.Sum256(b)
	return "0x" + hex.EncodeToString(h[:])
}
func (h rpcHeader) height() (uint64, error) {
	if !strings.HasPrefix(h.Number, "0x") {
		return 0, errors.New("invalid header number")
	}
	return strconv.ParseUint(h.Number[2:], 16, 32)
}
func (h rpcHeader) scale(logCount int) ([]byte, error) {
	height, err := h.height()
	if err != nil {
		return nil, err
	}
	if logCount < 0 || logCount > len(h.Digest.Logs) || logCount > 1024 {
		return nil, errors.New("invalid digest count")
	}
	p, err := hex32Bytes(h.ParentHash)
	if err != nil {
		return nil, err
	}
	state, err := hex32Bytes(h.StateRoot)
	if err != nil {
		return nil, err
	}
	extrinsics, err := hex32Bytes(h.ExtrinsicsRoot)
	if err != nil {
		return nil, err
	}
	b := append([]byte{}, p...)
	b = append(b, compactU32(uint32(height))...)
	b = append(b, state...)
	b = append(b, extrinsics...)
	b = append(b, compactU32(uint32(logCount))...)
	for _, raw := range h.Digest.Logs[:logCount] {
		if !strings.HasPrefix(raw, "0x") {
			return nil, errors.New("invalid digest hex")
		}
		d, err := hex.DecodeString(raw[2:])
		if err != nil || len(d) == 0 {
			return nil, errors.New("invalid digest")
		}
		b = append(b, d...)
	}
	return b, nil
}
func (h rpcHeader) hash() (string, error) {
	b, err := h.scale(len(h.Digest.Logs))
	if err != nil {
		return "", err
	}
	return hashHex(b), nil
}
func accountBytes(address string) ([]byte, error) {
	if !addressValid(address) {
		return nil, errors.New("invalid Numen reward address")
	}
	b, err := base58.Decode(address)
	if err != nil || len(b) != 36 {
		return nil, errors.New("invalid account bytes")
	}
	return b[2:34], nil
}
func digestItem(tag byte, payload []byte) []byte {
	b := append([]byte{tag}, []byte(powID)...)
	b = append(b, compactU32(uint32(len(payload)))...)
	return append(b, payload...)
}

// matchCandidate checks the full expected seal, pre-runtime author, parent and
// unsealed header hash. A matching nonce or wallet alone cannot claim a block.
func matchCandidate(h rpcHeader, c blockRecord, account []byte) (bool, error) {
	count := len(h.Digest.Logs)
	parent, ok := decode32(h.ParentHash)
	expectedParent, valid := decode32(c.Parent)
	if !ok || !valid {
		return false, errors.New("invalid candidate parent")
	}
	if count < 2 {
		return false, errors.New("unsupported PoScan digest layout")
	}
	seal, err := hex.DecodeString(c.Seal)
	if err != nil || len(seal) != 64 {
		return false, errors.New("invalid candidate seal")
	}
	last, err := hex.DecodeString(strings.TrimPrefix(h.Digest.Logs[count-1], "0x"))
	if err != nil {
		return false, err
	}
	if len(last) != 71 || !bytes.Equal(last[:7], digestItem(5, make([]byte, 64))[:7]) {
		return false, errors.New("unsupported PoScan seal encoding")
	}
	if parent != expectedParent || !bytes.Equal(last, digestItem(5, seal)) {
		return false, nil
	}
	var authors int
	for _, raw := range h.Digest.Logs[:count-1] {
		d, err := hex.DecodeString(strings.TrimPrefix(raw, "0x"))
		if err != nil {
			return false, err
		}
		if len(d) >= 5 && d[0] == 6 && string(d[1:5]) == powID {
			if !bytes.Equal(d, digestItem(6, account)) {
				return false, nil
			}
			authors++
		}
	}
	if authors != 1 {
		return false, nil
	}
	unsealed, err := h.scale(count - 1)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(hashHex(unsealed), c.PreHash), nil
}
func (r rpcClient) header(ctx context.Context, hash string) (rpcHeader, error) {
	var h rpcHeader
	x, ok := decode32(hash)
	if !ok {
		return h, errors.New("invalid requested header hash")
	}
	if err := r.call(ctx, "chain_getHeader", []any{"0x" + x}, &h); err != nil {
		return h, err
	}
	got, err := h.hash()
	if err != nil || got != "0x"+x {
		return h, fmt.Errorf("header hash mismatch")
	}
	return h, nil
}

// Probe ordinary Numen chain headers even before a pool block is found.
// Unsupported header/digest formats are an explicit error, not a rejection.
func validatePowLayout(h rpcHeader) error {
	height, err := h.height()
	if err != nil {
		return err
	}
	if height == 0 {
		return nil
	}
	n := len(h.Digest.Logs)
	if n < 2 {
		return errors.New("PoScan digest missing")
	}
	last, err := strictHex(h.Digest.Logs[n-1])
	if err != nil || len(last) != 71 || !bytes.Equal(last[:7], digestItem(5, make([]byte, 64))[:7]) {
		return errors.New("unsupported PoScan seal encoding")
	}
	prefix := digestItem(6, make([]byte, 32))[:6]
	authors := 0
	for _, raw := range h.Digest.Logs[:n-1] {
		d, err := strictHex(raw)
		if err != nil {
			return err
		}
		if len(d) >= 5 && d[0] == 6 && string(d[1:5]) == powID {
			if len(d) != 38 || !bytes.Equal(d[:6], prefix) {
				return errors.New("unsupported PoScan author encoding")
			}
			authors++
		}
	}
	if authors != 1 {
		return errors.New("missing or ambiguous PoScan author")
	}
	return nil
}
