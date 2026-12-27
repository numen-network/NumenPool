package numen

import (
	"context"
	"errors"
)

// fetchMiningTask keeps the entire task snapshot on a single endpoint.
// Endpoint selection and submission affinity are deliberately separate work.
func (r rpcClient) fetchMiningTask(ctx context.Context) (string, task, error) {
	var head, after string
	var t task
	if err := r.callOnce(ctx, "chain_getBlockHash", []any{}, &head, 65536); err != nil {
		return "", t, err
	}
	if err := r.callOnce(ctx, "mining_getTask", []any{}, &t, 65536); err != nil {
		return "", t, err
	}
	if err := r.callOnce(ctx, "chain_getBlockHash", []any{}, &after, 65536); err != nil {
		return "", t, err
	}
	if head != after {
		return "", t, errors.New("head changed during fetch")
	}
	if _, ok := decode32(head); !ok {
		return "", t, errors.New("invalid head")
	}
	return head, t, nil
}
