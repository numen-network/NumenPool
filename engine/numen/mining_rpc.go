package numen

import (
	"context"
	"errors"
)

var errHeadChanged = errors.New("head changed during fetch")
var errOldTask = errors.New("waiting for a fresh task on the new chain head")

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
		return "", t, errHeadChanged
	}
	if _, ok := decode32(head); !ok {
		return "", t, errors.New("invalid head")
	}
	return head, t, nil
}
