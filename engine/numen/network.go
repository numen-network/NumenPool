package numen

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/numen-network/numen-pool/engine"
)

// Runtime storage keys from Numen's Difficulty.CurrentDifficulty and
// Timestamp.Now. Values are SCALE little-endian U256 and u64, respectively.
const difficultyKey = "0x7d15dd66fbf0cbda1d3a651b5e606df259769e16105568cee9f916e870cb6e6f"
const timestampKey = "0xf0c365c3cf59d671eb72da0e7a4113c49f1f0515f462cdcf84e0f1d6045dfcbb"

func scaleBytes(encoded string, n int) ([]byte, error) {
	if !strings.HasPrefix(encoded, "0x") {
		return nil, fmt.Errorf("missing SCALE hex prefix")
	}
	b, err := hex.DecodeString(encoded[2:])
	if err != nil || len(b) != n {
		return nil, fmt.Errorf("invalid SCALE value length")
	}
	return b, nil
}
func scaleDifficulty(encoded string) (*big.Int, error) {
	b, err := scaleBytes(encoded, 32)
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	d := new(big.Int).SetBytes(b)
	if d.Sign() <= 0 {
		return nil, fmt.Errorf("zero difficulty")
	}
	return d, nil
}
func (e *Engine) timestamp(ctx context.Context, hash string) (uint64, error) {
	var raw string
	if err := e.rpc.call(ctx, "state_getStorage", []any{timestampKey, hash}, &raw); err != nil {
		return 0, err
	}
	b, err := scaleBytes(raw, 8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b), nil
}

func (e *Engine) sampleNetwork(ctx context.Context, now time.Time) (engine.NetworkStats, error) {
	var out engine.NetworkStats
	var genesis string
	if err := e.rpc.call(ctx, "chain_getBlockHash", []any{0}, &genesis); err != nil {
		return out, err
	}
	if normalized, ok := decode32(genesis); !ok || normalized != e.genesis {
		return out, fmt.Errorf("wrong chain genesis")
	}
	var head string
	if err := e.rpc.call(ctx, "chain_getFinalizedHead", []any{}, &head); err != nil {
		return out, err
	}
	if _, ok := decode32(head); !ok {
		return out, fmt.Errorf("invalid finalized hash")
	}
	var header struct {
		Number string `json:"number"`
	}
	if err := e.rpc.call(ctx, "chain_getHeader", []any{head}, &header); err != nil {
		return out, err
	}
	height, err := strconv.ParseUint(strings.TrimPrefix(header.Number, "0x"), 16, 64)
	if err != nil || height < 2 {
		return out, fmt.Errorf("invalid or insufficient finalized height")
	}
	old := uint64(1)
	if height > 100 {
		old = height - 100
	}
	var oldHash string
	if err := e.rpc.call(ctx, "chain_getBlockHash", []any{old}, &oldHash); err != nil {
		return out, err
	}
	if _, ok := decode32(oldHash); !ok {
		return out, fmt.Errorf("invalid historical hash")
	}
	var raw string
	if err := e.rpc.call(ctx, "state_getStorage", []any{difficultyKey, head}, &raw); err != nil {
		return out, err
	}
	diff, err := scaleDifficulty(raw)
	if err != nil {
		return out, err
	}
	latest, err := e.timestamp(ctx, head)
	if err != nil {
		return out, err
	}
	previous, err := e.timestamp(ctx, oldHash)
	if err != nil {
		return out, err
	}
	if latest <= previous || previous == 0 || latest > uint64(now.Add(time.Minute).UnixMilli()) || latest < uint64(now.Add(-5*time.Minute).UnixMilli()) {
		return out, fmt.Errorf("invalid or stale block timestamps")
	}
	blocks := height - old
	average := float64(latest-previous) / 1000 / float64(blocks)
	d, _ := new(big.Float).SetInt(diff).Float64()
	rate := d / average
	if average <= 0 || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return out, fmt.Errorf("invalid network estimate")
	}
	return engine.NetworkStats{Status: "available", Difficulty: diff.String(), Hashrate: rate, HashrateUnit: "H/s", AverageBlockTime: average, FinalizedHeight: height, SampleBlocks: blocks, UpdatedAt: now.Unix()}, nil
}

// StartNetworkStats samples independently from mining; RPC failures cannot
// prevent a share submission or block the HTTP API.
func (e *Engine) StartNetworkStats() {
	e.networkOnce.Do(func() {
		go func() {
			for {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				snapshot, err := e.sampleNetwork(ctx, time.Now())
				cancel()
				if err == nil {
					e.networkSnapshot.Store(&snapshot)
				} else {
					stale := e.NetworkStats()
					if stale.UpdatedAt != 0 {
						stale.Status = "stale"
					}
					e.networkSnapshot.Store(&stale)
					log.Debug("network stats unavailable: ", err)
				}
				time.Sleep(15 * time.Second)
			}
		}()
	})
}
func (e *Engine) NetworkStats() engine.NetworkStats {
	if p := e.networkSnapshot.Load(); p != nil {
		snapshot := *p
		if snapshot.UpdatedAt != 0 && time.Now().Unix()-snapshot.UpdatedAt > 45 {
			snapshot.Status = "stale"
		}
		return snapshot
	}
	return engine.NetworkStats{Status: "unavailable", HashrateUnit: "H/s"}
}
