package numen

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"strings"
)

// FRAME event iteration, bounded by SCALE traversal limits. Only named pallet
// events requested by the caller are materialized; every other field is skipped.
type chainEvent struct {
	Phase        string
	Extrinsic    uint32
	Pallet, Name string
	Fields       map[string][]byte
}

func readChainEvents(metadata, events []byte, visit func(chainEvent) error) error {
	g, err := parseRegistry(metadata)
	if err != nil {
		return err
	}
	var rec portable
	count := 0
	for _, t := range g {
		if t.path == "frame_system::EventRecord" {
			rec = t
			count++
		}
	}
	if count != 1 || rec.kind != 0 || len(rec.fields) != 3 || rec.fields[0].name != "phase" || rec.fields[1].name != "event" || rec.fields[2].name != "topics" {
		return errors.New("invalid EventRecord")
	}
	r := scale(events)
	n := r.count(100000)
	for i := 0; i < n && r.err == nil; i++ {
		event := chainEvent{}
		_, phase := g.variant(r, rec.fields[0].id)
		event.Phase = phase.name
		if phase.name == "ApplyExtrinsic" {
			if len(phase.fields) != 1 {
				return errors.New("invalid ApplyExtrinsic phase")
			}
			b := g.fieldBytes(r, phase.fields[0])
			if len(b) != 4 {
				return errors.New("invalid extrinsic index")
			}
			event.Extrinsic = binary.LittleEndian.Uint32(b)
		} else {
			for _, f := range phase.fields {
				g.skip(r, f.id, 0)
			}
		}
		_, outer := g.variant(r, rec.fields[1].id)
		if r.err != nil {
			break
		}
		event.Pallet = outer.name
		switch outer.name {
		case "System", "Balances", "Utility", "TransactionPayment":
			if len(outer.fields) != 1 {
				return errors.New("invalid pallet event wrapper")
			}
			typ, inner := g.variant(r, outer.fields[0].id)
			expected := map[string]string{"System": "frame_system::", "Balances": "pallet_balances::", "Utility": "pallet_utility::", "TransactionPayment": "pallet_transaction_payment::"}[outer.name]
			if !strings.HasPrefix(typ.path, expected) {
				return errors.New("unexpected pallet event type")
			}
			event.Name = inner.name
			event.Fields = map[string][]byte{}
			for _, f := range inner.fields {
				b := g.fieldBytes(r, f)
				if f.name != "" {
					if _, ok := event.Fields[f.name]; ok {
						return errors.New("duplicate event field")
					}
					event.Fields[f.name] = b
				}
			}
			if r.err == nil {
				if err := visit(event); err != nil {
					return err
				}
			}
		default:
			for _, f := range outer.fields {
				g.skip(r, f.id, 0)
			}
		}
		g.skip(r, rec.fields[2].id, 0)
	}
	if r.err != nil {
		return r.err
	}
	if r.p != len(r.b) {
		return errors.New("trailing SCALE event bytes")
	}
	return nil
}

type feeGroup struct {
	fee, tip  *big.Int
	deposits  []*big.Int
	feeCount  int
	selfPayer bool
	invalid   bool
}

// Native fee income is credited ONLY where TransactionFeePaid and actual
// Balances.Deposit events in the same extrinsic match the known runtime rule.
// Other income (EVM, ambiguous deposits, self-paid/refund cases) is excluded.
func verifiedNativeFees(metadata, events, account []byte) (*big.Int, int, error) {
	return nativeFeesByRule(metadata, events, account, feeRuleZeroTip)
}

// Records without feeRule must replay exactly as originally committed.
const feeRuleZeroTip uint8 = 1

func nativeFeesByRule(metadata, events, account []byte, rule uint8) (*big.Int, int, error) {
	if rule != 0 && rule != feeRuleZeroTip {
		return nil, 0, errors.New("unsupported fee rule")
	}
	groups := map[uint32]*feeGroup{}
	get := func(i uint32) *feeGroup {
		if groups[i] == nil {
			groups[i] = &feeGroup{}
		}
		return groups[i]
	}
	err := readChainEvents(metadata, events, func(ev chainEvent) error {
		if ev.Phase != "ApplyExtrinsic" {
			return nil
		}
		if ev.Pallet == "TransactionPayment" && ev.Name == "TransactionFeePaid" {
			g := get(ev.Extrinsic)
			g.feeCount++
			who, fee, tip := ev.Fields["who"], ev.Fields["actual_fee"], ev.Fields["tip"]
			if len(who) != 32 || len(fee) != 16 || len(tip) != 16 {
				g.invalid = true
				return nil
			}
			g.selfPayer = bytes.Equal(who, account)
			g.fee = fromLE(fee)
			g.tip = fromLE(tip)
		}
		if ev.Pallet == "Balances" && ev.Name == "Deposit" && bytes.Equal(ev.Fields["who"], account) {
			g := get(ev.Extrinsic)
			if len(ev.Fields["amount"]) != 16 {
				g.invalid = true
				return nil
			}
			g.deposits = append(g.deposits, fromLE(ev.Fields["amount"]))
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	total := new(big.Int)
	unmatched := 0
	for _, g := range groups {
		// No fee event => no fee credit. Unrelated deposits must not count.
		if g.feeCount == 0 {
			continue
		}
		if g.invalid || g.feeCount != 1 || g.selfPayer || g.fee.Cmp(g.tip) < 0 {
			unmatched++
			continue
		}
		base := new(big.Int).Sub(g.fee, g.tip)
		keep, rem := new(big.Int), new(big.Int)
		keep.QuoRem(base, big.NewInt(5), rem)
		// Percent multiplication can round to nearest in FRAME; accept only an
		// observed deposit matching floor or nearest (difference <= one atomic unit).
		candidates := []*big.Int{keep}
		if rem.Int64() >= 3 {
			candidates = append(candidates, new(big.Int).Add(keep, big.NewInt(1)))
		}
		matched := false
		for _, k := range candidates {
			want := []*big.Int{}
			if k.Sign() > 0 {
				want = append(want, k)
			}
			if g.tip.Sign() > 0 {
				want = append(want, g.tip)
			}
			// Allow only [positive author fee, zero] for a zero-tip extrinsic.
			observed := g.deposits
			if rule == feeRuleZeroTip && k.Sign() > 0 && g.tip.Sign() == 0 && len(observed) == 2 && observed[1].Sign() == 0 {
				observed = observed[:1]
			}
			if len(want) != len(observed) {
				continue
			}
			eq := true
			for i, v := range want {
				if v.Cmp(observed[i]) != 0 {
					eq = false
					break
				}
			}
			if eq {
				total.Add(total, k)
				total.Add(total, g.tip)
				matched = true
				break
			}
		}
		if !matched {
			unmatched++
		}
	}
	return total, unmatched, nil
}
