// Minimal, bounded SCALE portable-registry decoder for FRAME metadata v14/v15.
// No fixed event discriminants or offsets. Unknown layouts fail closed.
package numen

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

type scaleReader struct {
	b         []byte
	p, budget int
	err       error
}

func scale(b []byte) *scaleReader { return &scaleReader{b: b, budget: 2000000} }
func (r *scaleReader) fail(s string) {
	if r.err == nil {
		r.err = errors.New(s)
	}
}
func (r *scaleReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.b)-r.p {
		r.fail("truncated SCALE")
		return nil
	}
	b := r.b[r.p : r.p+n]
	r.p += n
	return b
}
func (r *scaleReader) u8() byte {
	b := r.take(1)
	if len(b) == 1 {
		return b[0]
	}
	return 0
}
func (r *scaleReader) u32() uint32 {
	b := r.take(4)
	if len(b) == 4 {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}
func (r *scaleReader) compact() *big.Int {
	a := r.u8()
	v := new(big.Int)
	switch a & 3 {
	case 0:
		v.SetUint64(uint64(a >> 2))
	case 1:
		v.SetUint64(uint64((uint16(r.u8())<<8 | uint16(a)) >> 2))
		if v.Uint64() < 64 {
			r.fail("noncanonical SCALE compact")
		}
	case 2:
		b := r.take(3)
		if len(b) == 3 {
			v.SetUint64(uint64(binary.LittleEndian.Uint32([]byte{a, b[0], b[1], b[2]}) >> 2))
			if v.Uint64() < 16384 {
				r.fail("noncanonical SCALE compact")
			}
		}
	case 3:
		n := int(a>>2) + 4
		b := r.take(n)
		if len(b) == n {
			v = fromLE(b)
			if b[n-1] == 0 || v.BitLen() <= 30 {
				r.fail("noncanonical SCALE compact")
			}
		}
	}
	return v
}
func (r *scaleReader) count(max uint64) int {
	n := r.compact()
	if !n.IsUint64() || n.Uint64() > max {
		r.fail("SCALE count exceeds bound")
		return 0
	}
	return int(n.Uint64())
}
func (r *scaleReader) text() string { return string(r.take(r.count(1 << 20))) }
func (r *scaleReader) opt(f func()) {
	switch r.u8() {
	case 0:
	case 1:
		f()
	default:
		r.fail("invalid option")
	}
}
func (r *scaleReader) texts() []string {
	n := r.count(20000)
	out := make([]string, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		out = append(out, r.text())
	}
	return out
}
func (r *scaleReader) id() uint32 { return uint32(r.count(1 << 31)) }
func fromLE(b []byte) *big.Int {
	c := append([]byte(nil), b...)
	for i, j := 0, len(c)-1; i < j; i, j = i+1, j-1 {
		c[i], c[j] = c[j], c[i]
	}
	return new(big.Int).SetBytes(c)
}

type field struct {
	name string
	id   uint32
}
type variant struct {
	name   string
	fields []field
}
type portable struct {
	path        string
	kind        byte
	primitive   byte
	length      uint32
	elem, order uint32
	fields      []field
	variants    map[byte]variant
	tuple       []uint32
}
type registry map[uint32]portable

func readFields(r *scaleReader) []field {
	n := r.count(10000)
	out := make([]field, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		f := field{}
		r.opt(func() { f.name = r.text() })
		f.id = r.id()
		r.opt(func() { _ = r.text() })
		_ = r.texts()
		out = append(out, f)
	}
	return out
}
func parseRegistry(metadata []byte) (registry, error) {
	g, _, err := parseRegistrySize(metadata)
	return g, err
}

// metadataLayoutHash commits to the metadata version and the complete type
// registry, which define every call and event encoding. The rest of the
// metadata contains storage defaults and constants evaluated at the queried
// block (e.g. pallet-revive's EthBlockBuilderIR default embeds the current base
// fee), so a hash of the whole blob changes while the runtime does not.
func metadataLayoutHash(metadata []byte) (string, error) {
	_, n, err := parseRegistrySize(metadata)
	if err != nil {
		return "", err
	}
	return hashHex(metadata[:n]), nil
}
func parseRegistrySize(metadata []byte) (registry, int, error) {
	r := scale(metadata)
	if !bytes.Equal(r.take(4), []byte("meta")) {
		return nil, 0, errors.New("metadata magic mismatch")
	}
	if ver := r.u8(); ver != 14 && ver != 15 {
		return nil, 0, fmt.Errorf("unsupported metadata version %d", ver)
	}
	out := registry{}
	n := r.count(50000)
	for i := 0; i < n && r.err == nil; i++ {
		id := r.id()
		if _, exists := out[id]; exists {
			return nil, 0, errors.New("duplicate portable type")
		}
		t := portable{path: strings.Join(r.texts(), "::")}
		params := r.count(1000)
		for j := 0; j < params && r.err == nil; j++ {
			_ = r.text()
			r.opt(func() { _ = r.id() })
		}
		t.kind = r.u8()
		switch t.kind {
		case 0:
			t.fields = readFields(r)
		case 1:
			t.variants = map[byte]variant{}
			k := r.count(256)
			for j := 0; j < k && r.err == nil; j++ {
				v := variant{name: r.text(), fields: readFields(r)}
				idx := r.u8()
				_ = r.texts()
				if _, ok := t.variants[idx]; ok {
					r.fail("duplicate variant")
				}
				t.variants[idx] = v
			}
		case 2, 6:
			t.elem = r.id()
		case 3:
			t.length = r.u32()
			t.elem = r.id()
		case 4:
			k := r.count(10000)
			for j := 0; j < k && r.err == nil; j++ {
				t.tuple = append(t.tuple, r.id())
			}
		case 5:
			t.primitive = r.u8()
		case 7:
			t.elem = r.id()
			t.order = r.id()
		default:
			r.fail("unknown portable type")
		}
		_ = r.texts()
		out[id] = t
	}
	if r.err != nil {
		return nil, 0, r.err
	}
	return out, r.p, nil
}

func (g registry) get(r *scaleReader, id uint32) portable {
	t, ok := g[id]
	if !ok {
		r.fail("unknown portable type id")
	}
	return t
}
func (g registry) variant(r *scaleReader, id uint32) (portable, variant) {
	t := g.get(r, id)
	if t.kind != 1 {
		r.fail("expected SCALE enum")
		return t, variant{}
	}
	v, ok := t.variants[r.u8()]
	if !ok {
		r.fail("unknown event discriminant")
	}
	return t, v
}
func (g registry) skip(r *scaleReader, id uint32, depth int) {
	if r.err != nil {
		return
	}
	r.budget--
	if depth > 100 || r.budget < 0 {
		r.fail("SCALE traversal limit")
		return
	}
	t := g.get(r, id)
	fields := func(f []field) {
		for _, x := range f {
			g.skip(r, x.id, depth+1)
		}
	}
	repeat := func(n int) {
		if n > 1000000 {
			r.fail("SCALE array too large")
			return
		}
		for i := 0; i < n && r.err == nil; i++ {
			g.skip(r, t.elem, depth+1)
		}
	}
	switch t.kind {
	case 0:
		fields(t.fields)
	case 1:
		_, v := g.variant(r, id)
		fields(v.fields)
	case 2:
		repeat(r.count(1000000))
	case 3:
		repeat(int(t.length))
	case 4:
		for _, x := range t.tuple {
			g.skip(r, x, depth+1)
		}
	case 5:
		switch t.primitive {
		case 0:
			if r.u8() > 1 {
				r.fail("invalid bool")
			}
		case 1:
			r.take(4) // char
		case 2:
			_ = r.text()
		case 3, 9:
			r.take(1)
		case 4, 10:
			r.take(2)
		case 5, 11:
			r.take(4)
		case 6, 12:
			r.take(8)
		case 7, 13:
			r.take(16)
		case 8, 14:
			r.take(32)
		default:
			r.fail("unsupported SCALE primitive")
		}
	case 6:
		_ = r.compact()
	case 7:
		n := r.count(1000000)
		store := g.get(r, t.elem)
		if store.kind != 5 || store.primitive < 3 || store.primitive > 6 {
			r.fail("invalid bit store")
			return
		}
		size := 1 << uint(store.primitive-3)
		r.take(((n + size*8 - 1) / (size * 8)) * size)
	default:
		r.fail("unsupported SCALE type")
	}
}
func (g registry) fieldBytes(r *scaleReader, f field) []byte {
	start := r.p
	g.skip(r, f.id, 0)
	if r.err != nil {
		return nil
	}
	return r.b[start:r.p]
}

type depositEvidence struct {
	nativeFees   *big.Int
	feeReview    int
	metadataHash string
	amount       *big.Int
	index        int
}

// For the explicitly supported runtime, a unique positive finalization
// Balances.Deposit to the PoW author is used as subsidy evidence. The amount
// is read from the event, not an emission schedule. Unknown runtimes remain
// fail-closed: event layout alone cannot establish reward semantics.
func decodeSubsidy(metadata, events, account []byte, runtime runtimeIdentity, _ uint64) (depositEvidence, error) {
	if !supportedRuntime(runtime) {
		return depositEvidence{}, fmt.Errorf("unsupported runtime: name=%q spec=%d transaction=%d", runtime.SpecName, runtime.SpecVersion, runtime.TransactionVersion)
	}
	g, err := parseRegistry(metadata)
	if err != nil {
		return depositEvidence{}, err
	}
	var rec portable
	found := 0
	for _, t := range g {
		if t.path == "frame_system::EventRecord" {
			rec = t
			found++
		}
	}
	if found != 1 || rec.kind != 0 || len(rec.fields) != 3 || rec.fields[0].name != "phase" || rec.fields[1].name != "event" || rec.fields[2].name != "topics" {
		return depositEvidence{}, errors.New("unknown EventRecord layout")
	}
	r := scale(events)
	n := r.count(100000)
	var match depositEvidence
	matches := 0
	for i := 0; i < n && r.err == nil; i++ {
		_, phase := g.variant(r, rec.fields[0].id)
		for _, f := range phase.fields {
			g.skip(r, f.id, 0)
		}
		_, ev := g.variant(r, rec.fields[1].id)
		if ev.name == "Balances" && phase.name == "Finalization" && len(ev.fields) == 1 {
			typ, bal := g.variant(r, ev.fields[0].id)
			if !strings.HasPrefix(typ.path, "pallet_balances::") {
				r.fail("unexpected balances event type")
			}
			if bal.name == "Deposit" {
				if len(bal.fields) != 2 || bal.fields[0].name != "who" || bal.fields[1].name != "amount" {
					r.fail("unknown Balances.Deposit fields")
				}
				if r.err == nil {
					who := g.fieldBytes(r, bal.fields[0])
					amount := g.fieldBytes(r, bal.fields[1])
					if len(who) != 32 || len(amount) != 16 {
						r.fail("unexpected account/balance encoding")
					}
					if bytes.Equal(who, account) {
						matches++
						match = depositEvidence{amount: fromLE(amount), index: i}
					}
				}
			} else {
				for _, f := range bal.fields {
					g.skip(r, f.id, 0)
				}
			}
		} else {
			for _, f := range ev.fields {
				g.skip(r, f.id, 0)
			}
		}
		g.skip(r, rec.fields[2].id, 0)
	}
	if r.err != nil {
		return depositEvidence{}, r.err
	}
	if r.p != len(r.b) {
		return depositEvidence{}, errors.New("trailing event bytes")
	}
	if matches != 1 {
		return depositEvidence{}, fmt.Errorf("expected one finalization deposit to author, found %d", matches)
	}
	if match.amount == nil || match.amount.Sign() <= 0 {
		return depositEvidence{}, errors.New("zero subsidy: manual review")
	}
	return match, nil
}
