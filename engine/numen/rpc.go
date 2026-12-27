package numen

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type rpcClient struct {
	url    string
	client *http.Client
}

func (r rpcClient) call(ctx context.Context, method string, params []any, result any) error {
	return r.callLimited(ctx, method, params, result, 65536)
}
func (r rpcClient) callLimited(ctx context.Context, method string, params []any, result any, maxBytes int64) error {
	if _, pinned := ctx.Value(payoutRPCKey{}).(rpcClient); pinned {
		return r.callOnce(ctx, method, params, result, maxBytes)
	}
	// Only immutable, hash-pinned reads may be retried across nodes.
	endpoints := readFallbacks(method, params)
	if len(endpoints) == 0 {
		return r.callOnce(ctx, method, params, result, maxBytes)
	}
	primaryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := r.callOnce(primaryCtx, method, params, result, maxBytes)
	cancel()
	if err == nil || ctx.Err() != nil {
		return err
	}
	expected := os.Getenv("NUMEN_EXPECTED_GENESIS")
	for _, endpoint := range endpoints {
		if ctx.Err() != nil {
			break
		}
		backup := newRPC(endpoint)
		attempt, stop := context.WithTimeout(ctx, 2*time.Second)
		var genesis string
		check := backup.callOnce(attempt, "chain_getBlockHash", []any{0}, &genesis, 65536)
		if check == nil && strings.EqualFold(genesis, expected) {
			check = backup.callOnce(attempt, method, params, result, maxBytes)
			stop()
			if check == nil {
				return nil
			}
		} else {
			stop()
		}
	}
	return err
}
func readFallbacks(method string, params []any) []string {
	switch method {
	case "chain_getHeader", "chain_getBlock", "state_getStorage", "state_getMetadata", "state_getRuntimeVersion":
	default:
		return nil
	}
	if len(params) == 0 {
		return nil
	}
	hash, ok := params[len(params)-1].(string)
	if !ok || !validRPCHash(hash) || !validRPCHash(os.Getenv("NUMEN_EXPECTED_GENESIS")) {
		return nil
	}
	return parseFallbackEndpoints(os.Getenv("NUMEN_READ_RPC_FALLBACKS"))
}
func miningFallbacks() []string {
	return parseFallbackEndpoints(os.Getenv("NUMEN_MINING_RPC_FALLBACKS"))
}
func parseFallbackEndpoints(raw string) []string {
	var endpoints []string
	seen := map[string]bool{}
	for _, endpoint := range strings.Split(raw, ",") {
		u, e := url.Parse(strings.TrimSpace(endpoint))
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || seen[u.String()] {
			continue
		}
		seen[u.String()] = true
		endpoints = append(endpoints, u.String())
	}
	return endpoints
}
func validRPCHash(s string) bool {
	if len(s) != 66 || !strings.HasPrefix(s, "0x") {
		return false
	}
	_, err := hex.DecodeString(s[2:])
	return err == nil
}

func (r rpcClient) callOnce(ctx context.Context, method string, params []any, result any, maxBytes int64) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("RPC HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || int64(len(raw)) > maxBytes {
		return fmt.Errorf("RPC response too large or unreadable")
	}
	var reply struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err = json.Unmarshal(raw, &reply); err != nil {
		return err
	}
	if reply.ID != 1 || (len(reply.Error) > 0 && string(reply.Error) != "null") || len(reply.Result) == 0 || string(reply.Result) == "null" {
		return fmt.Errorf("%s: missing result or RPC error %s", method, reply.Error)
	}
	return json.Unmarshal(reply.Result, result)
}
func newRPC(url string) rpcClient {
	return rpcClient{url, &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type task struct {
	PreHash    string `json:"preHash"`
	Difficulty string `json:"difficulty"`
	Miner      string `json:"miner"`
	Protocol   string `json:"protocol"`
}
