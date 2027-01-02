package numen

import (
	"bytes"
	"context"
	"errors"
	"github.com/numen-network/numen-pool/internal/numenpayout"
	"strings"
	"time"
)

type rewardProbe struct {
	timestampLayout       timeCall
	metadataID            string
	Stage                 string
	PayoutSchemaStatus    string
	payoutSchemaError     string
	SampleNativeFeeAtomic string
	SampleFeeReview       int
	PayoutCallReady       bool
	Status                string `json:"status"`
	TransactionVersion    uint32 `json:"transactionVersion,omitempty"`
	Spec                  uint32 `json:"specVersion,omitempty"`
	MetadataVersion       byte   `json:"metadataVersion,omitempty"`
	Height                uint64 `json:"sampleHeight,omitempty"`
	RewardAtomic          string `json:"sampleRewardAtomic,omitempty"`
	UpdatedAt             int64  `json:"updatedAt"`
}

func authorFromHeader(h rpcHeader) ([]byte, error) {
	if err := validatePowLayout(h); err != nil {
		return nil, err
	}
	prefix := digestItem(6, make([]byte, 32))[:6]
	for _, raw := range h.Digest.Logs {
		b, err := strictHex(raw)
		if err != nil {
			return nil, err
		}
		if len(b) == 38 && bytes.Equal(b[:6], prefix) {
			return append([]byte(nil), b[6:]...), nil
		}
	}
	return nil, errors.New("missing author")
}

// Exercise the real SCALE runtime on any finalized chain block. It never
// makes a candidate or a ledger credit, even when the author is the pool.
func (e *Engine) probeRewardRuntime() (p rewardProbe, retErr error) {
	p = rewardProbe{Status: "review", Stage: "chain_identity", PayoutSchemaStatus: "unchecked", UpdatedAt: time.Now().Unix()}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if err := e.verifyChainIdentity(ctx); err != nil {
		return p, err
	}
	p.Stage = "finalized_head"
	var hash string
	if err := e.rpc.call(ctx, "chain_getFinalizedHead", []any{}, &hash); err != nil {
		return p, err
	}
	h, err := e.rpc.header(ctx, hash)
	if err != nil {
		return p, err
	}
	height, err := h.height()
	if err != nil || height == 0 {
		return p, errors.New("invalid probe height")
	}
	p.Height = height
	var canonical string
	if err = e.rpc.call(ctx, "chain_getBlockHash", []any{height}, &canonical); err != nil {
		return p, err
	}
	if !strings.EqualFold(canonical, hash) {
		return p, errors.New("probe finality anchor mismatch")
	}
	p.Stage = "author"
	account, err := authorFromHeader(h)
	if err != nil {
		return p, err
	}
	p.Stage = "runtime_version"
	var rt runtimeIdentity
	if err = e.rpc.call(ctx, "state_getRuntimeVersion", []any{h.ParentHash}, &rt); err != nil {
		return p, err
	}
	p.Spec = rt.SpecVersion
	p.TransactionVersion = rt.TransactionVersion
	p.Stage = "metadata"
	var metaRaw, eventsRaw string
	if err = e.rpc.callLimited(ctx, "state_getMetadata", []any{h.ParentHash}, &metaRaw, evidenceRPCBytes); err != nil {
		return p, err
	}
	metadata, err := strictHex(metaRaw)
	if err != nil || len(metadata) < 5 {
		return p, errors.New("invalid probe metadata")
	}
	p.MetadataVersion = metadata[4]
	p.metadataID = hashHex(metadata)
	p.timestampLayout = timestampCall(metadata)
	sender, err := numenpayout.Address(account)
	if err == nil {
		recipient := append([]byte(nil), account...)
		recipient[0] ^= 1
		address, _ := numenpayout.Address(recipient)
		req := numenpayout.Request{Genesis: "0x" + e.genesis, Sender: sender, SpecVersion: rt.SpecVersion, TransactionVersion: rt.TransactionVersion, BirthHash: hash, BirthHeight: height, Recipients: []numenpayout.Recipient{{Address: address, AmountAtomic: "1"}}}
		schemaErr := validatePayoutCall(metadata, req)
		if !supportedRuntime(rt) {
			schemaErr = errors.New("unsupported runtime; signer upgrade required")
		}
		p.PayoutCallReady = schemaErr == nil
		if schemaErr != nil {
			p.payoutSchemaError = schemaErr.Error()
		}
		if p.PayoutCallReady {
			p.PayoutSchemaStatus = "ready"
		} else {
			p.PayoutSchemaStatus = "review"
		}
	}
	p.Stage = "events"
	if err = e.rpc.callLimited(ctx, "state_getStorage", []any{systemEventsKey, hash}, &eventsRaw, evidenceRPCBytes); err != nil {
		return p, err
	}
	ev, err := strictHex(eventsRaw)
	if err != nil {
		return p, err
	}
	p.Stage = "subsidy"
	got, err := decodeSubsidy(metadata, ev, account, rt, height)
	if err != nil {
		return p, err
	}
	p.Status = "ready"
	p.Stage = "complete"
	p.RewardAtomic = got.amount.String()
	fees, review, feeErr := verifiedNativeFees(metadata, ev, account)
	if feeErr == nil {
		p.SampleNativeFeeAtomic = fees.String()
		p.SampleFeeReview = review
	} else {
		p.SampleFeeReview = 1
	}

	return p, nil
}
func (e *Engine) rewardProbeLoop() {
	var last, lastSchema string
	for {
		p, err := e.probeRewardRuntime()
		if err != nil {
			if err.Error() != last {
				log.Warn("Numen runtime reward probe: ", err)
				last = err.Error()
			}
		} else {
			last = ""
		}
		if p.payoutSchemaError != lastSchema {
			if p.payoutSchemaError != "" {
				log.Warn("Numen payout schema probe: ", p.payoutSchemaError)
			}
			lastSchema = p.payoutSchemaError
		}
		if e.ledger != nil {
			e.ledger.mu.Lock()
			prev := e.ledger.probe
			if p.Spec != 0 && prev.Spec != 0 && (p.Spec != prev.Spec || p.TransactionVersion != prev.TransactionVersion) {
				e.ledger.runtimeChanged = p.UpdatedAt
			}
			if p.metadataID != "" && prev.metadataID != "" && p.metadataID != prev.metadataID {
				e.ledger.metadataChanged = p.UpdatedAt
			}
			e.ledger.probe = p
			e.ledger.mu.Unlock()
		}
		time.Sleep(time.Minute)
	}
}
