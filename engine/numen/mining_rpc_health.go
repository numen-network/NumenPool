package numen

import (
	"context"
	"errors"
	"strings"
)

// validateMiningEndpoint is a preflight only. It does not switch job or seal routing.
// minimumHeight must come from the last trusted primary observation.
func (r rpcClient) validateMiningEndpoint(ctx context.Context, expectedGenesis string, minimumHeight uint64) (uint64, error) {
	if !validRPCHash(expectedGenesis) {
		return 0, errors.New("invalid expected genesis")
	}
	var genesis string
	if err := r.callOnce(ctx, "chain_getBlockHash", []any{0}, &genesis, 65536); err != nil {
		return 0, err
	}
	if !strings.EqualFold(genesis, expectedGenesis) {
		return 0, errors.New("backup genesis mismatch")
	}
	var health struct {
		IsSyncing *bool `json:"isSyncing"`
	}
	if err := r.callOnce(ctx, "system_health", []any{}, &health, 65536); err != nil {
		return 0, err
	}
	if health.IsSyncing == nil || *health.IsSyncing {
		return 0, errors.New("backup syncing or unknown health")
	}
	var head string
	if err := r.callOnce(ctx, "chain_getBlockHash", []any{}, &head, 65536); err != nil {
		return 0, err
	}
	if !validRPCHash(head) {
		return 0, errors.New("invalid backup head")
	}
	var header rpcHeader
	if err := r.callOnce(ctx, "chain_getHeader", []any{head}, &header, 65536); err != nil {
		return 0, err
	}
	actual, err := header.hash()
	if err != nil || !strings.EqualFold(actual, head) {
		return 0, errors.New("backup header hash mismatch")
	}
	height, err := header.height()
	if err != nil || height < minimumHeight {
		return 0, errors.New("backup behind trusted height")
	}
	return height, nil
}
