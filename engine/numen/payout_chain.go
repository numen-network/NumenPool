package numen

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/numen-network/numen-pool/internal/numenpayout"
	"golang.org/x/crypto/blake2b"
)

func registryVariant(t portable, name string) (byte, variant, bool) {
	for i, v := range t.variants {
		if v.name == name {
			return i, v, true
		}
	}
	return 0, variant{}, false
}

// Pin the exact supported call encoding against live portable metadata before
// the signer sees a request. Also check the runtime-specified call field types.
func validatePayoutCall(metadata []byte, req numenpayout.Request) error {
	g, err := parseRegistry(metadata)
	if err != nil {
		return err
	}
	var root portable
	var rootID uint32
	n := 0
	for id, t := range g {
		if strings.HasSuffix(t.path, "::RuntimeCall") && strings.HasPrefix(t.path, "numen_runtime::") {
			root = t
			rootID = id
			n++
		}
	}
	if n != 1 || root.kind != 1 {
		return errors.New("unknown RuntimeCall registry")
	}
	ui, uv, ok := registryVariant(root, "Utility")
	if !ok || ui != 2 || len(uv.fields) != 1 {
		return errors.New("unexpected Utility pallet")
	}
	utility := g[uv.fields[0].id]
	bi, bv, ok := registryVariant(utility, "batch_all")
	if !ok || bi != 2 || len(bv.fields) != 1 || bv.fields[0].name != "calls" || !strings.HasPrefix(utility.path, "pallet_utility::") {
		return errors.New("unexpected batch_all call")
	}
	sequence := g[bv.fields[0].id]
	if sequence.kind != 2 || sequence.elem != rootID {
		return errors.New("unexpected batch call sequence")
	}
	pi, pv, ok := registryVariant(root, "Balances")
	if !ok || pi != 3 || len(pv.fields) != 1 {
		return errors.New("unexpected Balances pallet")
	}
	balances := g[pv.fields[0].id]
	ti, tv, ok := registryVariant(balances, "transfer_keep_alive")
	if !ok || ti != 3 || len(tv.fields) != 2 || tv.fields[0].name != "dest" || tv.fields[1].name != "value" || !strings.HasPrefix(balances.path, "pallet_balances::") {
		return errors.New("unexpected native transfer layout")
	}
	dest := g[tv.fields[0].id]
	di, dv, ok := registryVariant(dest, "Id")
	if !ok || di != 0 || len(dv.fields) != 1 || !strings.HasSuffix(dest.path, "::MultiAddress") {
		return errors.New("unexpected MultiAddress::Id")
	}
	value := g[tv.fields[1].id]
	base := g[value.elem]
	if value.kind != 6 || base.kind != 5 || base.primitive != 7 {
		return errors.New("transfer value is not compact u128")
	}
	// The complete call must consume exactly the expected bytes.
	raw, err := req.Call()
	if err != nil {
		return err
	}
	r := scale(raw)
	g.skip(r, rootID, 0)
	if r.err != nil || r.p != len(raw) {
		return errors.New("native call SCALE mismatch")
	}
	return nil
}

type chainPoint struct {
	Hash   string
	Header rpcHeader
	Height uint64
}

func (e *Engine) chainPoint(ctx context.Context, final bool) (chainPoint, error) {
	var out chainPoint
	method := "chain_getBlockHash"
	if final {
		method = "chain_getFinalizedHead"
	}
	if err := e.payoutRPC(ctx).call(ctx, method, []any{}, &out.Hash); err != nil {
		return out, err
	}
	h, err := e.payoutRPC(ctx).header(ctx, out.Hash)
	if err != nil {
		return out, err
	}
	out.Header = h
	out.Height, err = h.height()
	if err != nil || out.Height == 0 {
		return out, errors.New("invalid chain point")
	}
	var canonical string
	if err = e.payoutRPC(ctx).call(ctx, "chain_getBlockHash", []any{out.Height}, &canonical); err != nil {
		return out, err
	}
	if canonical != out.Hash {
		return out, errors.New("chain point not canonical")
	}
	return out, nil
}

// metadataAt requires the runtime accepted for new payouts.
func (e *Engine) metadataAt(ctx context.Context, hash string) (runtimeIdentity, []byte, error) {
	return e.metadataFor(ctx, hash, supportedRuntime)
}

// historicalMetadataAt is for reading finalized state and verifying recorded
// transactions, never for signing or broadcasting.
func (e *Engine) historicalMetadataAt(ctx context.Context, hash string) (runtimeIdentity, []byte, error) {
	return e.metadataFor(ctx, hash, verifiableRuntime)
}
func (e *Engine) metadataFor(ctx context.Context, hash string, accept func(runtimeIdentity) bool) (runtimeIdentity, []byte, error) {
	var rt runtimeIdentity
	if err := e.payoutRPC(ctx).call(ctx, "state_getRuntimeVersion", []any{hash}, &rt); err != nil {
		return rt, nil, err
	}
	if !accept(rt) {
		return rt, nil, errors.New("unsupported payout runtime")
	}
	var raw string
	if err := e.payoutRPC(ctx).callLimited(ctx, "state_getMetadata", []any{hash}, &raw, evidenceRPCBytes); err != nil {
		return rt, nil, err
	}
	b, err := strictHex(raw)
	return rt, b, err
}
func accountStorageKey(account []byte) string {
	h, _ := blake2b.New(16, nil)
	_, _ = h.Write(account)
	return "0x26aa394eea5630e07c48ae0c9558cef7b99d880ec681799c0cf30e8886371da9" + hex.EncodeToString(h.Sum(nil)) + hex.EncodeToString(account)
}
func decodeAccountInfo(metadata, raw []byte, spendable bool) (uint32, *big.Int, error) {
	g, err := parseRegistry(metadata)
	if err != nil {
		return 0, nil, err
	}
	var t portable
	n := 0
	for _, typ := range g {
		if typ.path == "frame_system::AccountInfo" {
			t = typ
			n++
		}
	}
	if n != 1 || t.kind != 0 {
		return 0, nil, errors.New("unknown System.Account type")
	}
	r := scale(raw)
	var nonce *big.Int
	var free, frozen *big.Int
	for _, f := range t.fields {
		switch f.name {
		case "nonce":
			b := g.fieldBytes(r, f)
			if len(b) != 4 {
				return 0, nil, errors.New("unexpected account nonce encoding")
			}
			nonce = fromLE(b)
		case "data":
			dt := g[f.id]
			if dt.kind != 0 || !strings.HasPrefix(dt.path, "pallet_balances::") {
				return 0, nil, errors.New("unknown balance data")
			}
			for _, v := range dt.fields {
				b := g.fieldBytes(r, v)
				if v.name == "frozen" {
					if len(b) != 16 {
						return 0, nil, errors.New("invalid frozen amount")
					}
					frozen = fromLE(b)
				}
				if v.name == "free" {
					if len(b) != 16 {
						return 0, nil, errors.New("invalid free balance")
					}
					free = fromLE(b)
				}
			}
		default:
			g.skip(r, f.id, 0)
		}
	}
	if r.err != nil || r.p != len(raw) || nonce == nil || free == nil || nonce.BitLen() > 32 {
		return 0, nil, errors.New("invalid System.Account encoding")
	}
	if spendable {
		if frozen == nil {
			return 0, nil, errors.New("missing frozen balance")
		}
		free.Sub(free, frozen)
		if free.Sign() < 0 {
			free.SetInt64(0)
		}
	}
	return uint32(nonce.Uint64()), free, nil
}
func (e *Engine) accountAt(ctx context.Context, hash string, metadata []byte) (uint32, *big.Int, error) {
	return e.readBalance(ctx, hash, metadata, true)
}
func (e *Engine) readBalance(ctx context.Context, hash string, metadata []byte, spendable bool) (uint32, *big.Int, error) {
	account, err := numenpayout.Account(e.poolAddress)
	if err != nil {
		return 0, nil, err
	}
	var raw string
	if err = e.payoutRPC(ctx).call(ctx, "state_getStorage", []any{accountStorageKey(account), hash}, &raw); err != nil {
		return 0, nil, err
	}
	b, err := strictHex(raw)
	if err != nil {
		return 0, nil, err
	}
	return decodeAccountInfo(metadata, b, spendable)
}
func rpcInteger(raw json.RawMessage) (*big.Int, error) {
	s := string(raw)
	if len(s) > 0 && s[0] == '"' {
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
	}
	base := 10
	if strings.HasPrefix(s, "0x") {
		s = s[2:]
		base = 16
	}
	v, ok := new(big.Int).SetString(s, base)
	if !ok || v.Sign() < 0 || v.BitLen() > 128 {
		return nil, errors.New("invalid RPC integer")
	}
	return v, nil
}
func (e *Engine) nextNonce(ctx context.Context) (uint32, error) {
	var raw json.RawMessage
	if err := e.payoutRPC(ctx).call(ctx, "system_accountNextIndex", []any{e.poolAddress}, &raw); err != nil {
		return 0, err
	}
	n, err := rpcInteger(raw)
	if err != nil || n.BitLen() > 32 {
		return 0, errors.New("invalid account next nonce")
	}
	return uint32(n.Uint64()), nil
}
func (e *Engine) preflightPayout(ctx context.Context, raw, at string) (*big.Int, error) {
	var info struct {
		PartialFee json.RawMessage `json:"partialFee"`
	}
	if err := e.payoutRPC(ctx).call(ctx, "payment_queryInfo", []any{raw, at}, &info); err != nil {
		return nil, err
	}
	fee, err := rpcInteger(info.PartialFee)
	if err != nil {
		return nil, err
	}
	var result string
	if err = e.payoutRPC(ctx).call(ctx, "system_dryRun", []any{raw, at}, &result); err != nil {
		return nil, fmt.Errorf("dry-run unavailable; payout not submitted: %w", err)
	}
	if result != "0x0000" {
		return nil, fmt.Errorf("payout dry-run failed or unsupported response: %.80q", result)
	}
	return fee, nil
}

type payoutReceipt struct {
	Genesis        string          `json:"genesis"`
	ID             string          `json:"id"`
	BlockHash      string          `json:"blockHash"`
	Height         uint64          `json:"height"`
	ExtrinsicIndex uint32          `json:"extrinsicIndex"`
	ExtrinsicHash  string          `json:"extrinsicHash"`
	Runtime        runtimeIdentity `json:"runtime"`
	Metadata       string          `json:"metadata"`
	Events         string          `json:"events"`
}

func verifyPayoutEvents(metadata, events []byte, index uint32, req numenpayout.Request) error {
	sender, _ := numenpayout.Account(req.Sender)
	wants := map[string]string{}
	for _, r := range req.Recipients {
		a, _ := numenpayout.Account(r.Address)
		wants[hex.EncodeToString(a)] = r.AmountAtomic
	}
	success, completed, failed := 0, 0, 0
	seen := map[string]bool{}
	err := readChainEvents(metadata, events, func(ev chainEvent) error {
		if ev.Phase != "ApplyExtrinsic" || ev.Extrinsic != index {
			return nil
		}
		switch ev.Pallet + "." + ev.Name {
		case "System.ExtrinsicSuccess":
			success++
		case "System.ExtrinsicFailed":
			failed++
		case "Utility.BatchCompleted":
			completed++
		case "Utility.BatchInterrupted", "Utility.BatchCompletedWithErrors", "Utility.ItemFailed":
			failed++
		case "Balances.Transfer":
			if !bytes.Equal(ev.Fields["from"], sender) || len(ev.Fields["to"]) != 32 || len(ev.Fields["amount"]) != 16 {
				return errors.New("unexpected payout transfer event")
			}
			dest := hex.EncodeToString(ev.Fields["to"])
			if seen[dest] || wants[dest] != fromLE(ev.Fields["amount"]).String() {
				return errors.New("payout receipt recipient/amount mismatch")
			}
			seen[dest] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if success != 1 || completed != 1 || failed != 0 || len(seen) != len(wants) {
		return errors.New("batch completion / exact transfer evidence missing")
	}
	return nil
}
