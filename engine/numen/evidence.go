package numen

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// System.Events (Twox128("System") ++ Twox128("Events")); metadata and runtime
// version are fetched at the parent whose runtime executed the block. This
// saves evidence, not a reward amount or a spendable miner balance.
const systemEventsKey = "0x26aa394eea5630e07c48ae0c9558cef780d41e5e16056765bc8461851072c9d7"
const evidenceRPCBytes int64 = 8 << 20

type runtimeIdentity struct {
	SpecName           string `json:"specName"`
	SpecVersion        uint32 `json:"specVersion"`
	TransactionVersion uint32 `json:"transactionVersion"`
}
type rewardEvidence struct {
	Genesis       string          `json:"genesis"`
	BlockHash     string          `json:"blockHash"`
	Height        uint64          `json:"height"`
	ParentHash    string          `json:"parentHash"`
	CandidateID   string          `json:"candidateId"`
	RewardAddress string          `json:"rewardAddress"`
	Runtime       runtimeIdentity `json:"runtime"`
	MetadataHash  string          `json:"metadataHash"`
	EventsScale   string          `json:"eventsScale"`
}

func strictHex(raw string) ([]byte, error) {
	if !strings.HasPrefix(raw, "0x") {
		return nil, errors.New("invalid SCALE hex")
	}
	return hex.DecodeString(raw[2:])
}

// Write a complete evidence file durably; an existing record must match
// exactly. A crash before the journal marks it captured is safe to retry.
func writeEvidence(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	fpath := filepath.Join(dir, name)
	if existing, err := os.ReadFile(fpath); err == nil {
		if !bytes.Equal(existing, data) {
			return errors.New("existing reward evidence differs")
		}
		return syncEvidenceDirs(dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(dir, ".evidence-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, fpath); err != nil {
		return err
	}
	return syncEvidenceDirs(dir)
}

func (e *Engine) captureRewardEvidence() (retErr error) {
	if e.blocks == nil || e.evidenceDirectory == "" {
		return nil
	}
	todo := e.blocks.evidenceBatch(2)
	if len(todo) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if err := e.verifyChainIdentity(ctx); err != nil {
		return err
	}
	for _, c := range todo {
		if err := e.captureOne(ctx, c); err != nil {
			retErr = err
		}
	}
	return retErr
}
func (e *Engine) captureOne(ctx context.Context, c blockRecord) error {
	if c.Status != "finalized" || c.Height == 0 {
		return errors.New("evidence candidate not finalized")
	}
	// Do not record an unconfirmed competing block even if the node has been
	// restarted against another database. Verify canonical identity again.
	var hash string
	if err := e.rpc.call(ctx, "chain_getBlockHash", []any{c.Height}, &hash); err != nil {
		return err
	}
	if !strings.EqualFold(hash, c.Hash) {
		return errors.New("finalized evidence hash mismatch")
	}
	h, err := e.rpc.header(ctx, c.Hash)
	if err != nil {
		return err
	}
	ok, err := matchCandidate(h, c, e.blocks.account)
	if err != nil || !ok {
		return errors.New("evidence header does not match candidate")
	}
	var runtime runtimeIdentity
	if err = e.rpc.call(ctx, "state_getRuntimeVersion", []any{c.Parent}, &runtime); err != nil {
		return err
	}
	if runtime.SpecName == "" || runtime.SpecVersion == 0 {
		return errors.New("runtime identity missing")
	}
	var rawMetadata, rawEvents string
	if err = e.rpc.callLimited(ctx, "state_getMetadata", []any{c.Parent}, &rawMetadata, evidenceRPCBytes); err != nil {
		return err
	}
	metadata, err := strictHex(rawMetadata)
	if err != nil || len(metadata) < 5 || !bytes.Equal(metadata[:4], []byte("meta")) {
		return errors.New("invalid runtime metadata")
	}
	if err = e.rpc.callLimited(ctx, "state_getStorage", []any{systemEventsKey, c.Hash}, &rawEvents, evidenceRPCBytes); err != nil {
		return err
	}
	events, err := strictHex(rawEvents)
	if err != nil || len(events) == 0 {
		return errors.New("invalid event storage")
	}
	metadataHash := hashHex(metadata)
	if err = writeEvidence(e.evidenceDirectory, "metadata-"+metadataHash[2:]+".scale", metadata); err != nil {
		return err
	}
	item := rewardEvidence{Genesis: e.genesis, BlockHash: c.Hash, Height: c.Height, ParentHash: c.Parent, CandidateID: c.ID, RewardAddress: e.poolAddress, Runtime: runtime, MetadataHash: metadataHash, EventsScale: "0x" + hex.EncodeToString(events)}
	out, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return err
	}
	hashName, ok := decode32(c.Hash)
	if !ok {
		return fmt.Errorf("invalid evidence filename")
	}
	if err = writeEvidence(e.evidenceDirectory, "block-"+hashName+".json", append(out, '\n')); err != nil {
		return err
	}
	return e.blocks.evidenceCaptured(c.ID)
}

func syncEvidenceDirs(dir string) error {
	for _, path := range []string{dir, filepath.Dir(dir)} {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		err = f.Sync()
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
