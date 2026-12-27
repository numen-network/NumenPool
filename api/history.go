package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/numen-network/numen-pool/storage"
)

type historyResponse struct {
	HashrateUnit  string                 `json:"hashrateUnit"`
	WindowSeconds int64                  `json:"windowSeconds"`
	BucketSeconds int64                  `json:"bucketSeconds"`
	UpdatedAt     int64                  `json:"updatedAt"`
	Points        []storage.HistoryPoint `json:"points"`
}
type historyCache struct {
	mu      sync.Mutex
	entries map[string]historyResponse
}

func (s *Server) poolHistory(w http.ResponseWriter, r *http.Request) {
	window := r.URL.Query().Get("window")
	if window == "" {
		window = "1h"
	}
	steps := map[string]int64{"1h": 60, "6h": 360, "24h": 1440, "7d": 10080, "30d": 43200, "90d": 129600}
	step, ok := steps[window]
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_window", "Choose 1h, 6h, 24h, 7d, 30d or 90d.")
		return
	}
	if s.storage == nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable", "History is unavailable.")
		return
	}
	// Cache completed buckets for the dashboard's polling clients. Serialize
	// refreshes, so a wave of requests cannot trigger duplicate full scans.
	now := time.Now().Unix()
	end := now - now%60
	rates := s.rate.Load()
	key := window
	s.history.mu.Lock()
	defer s.history.mu.Unlock()
	if s.history.entries == nil {
		s.history.entries = make(map[string]historyResponse)
	}
	v, found := s.history.entries[key]
	if !found || v.UpdatedAt != end || v.HashrateUnit != rates.unit || s.historyRate != rates {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		points, err := s.storage.PoolHistory(ctx, end, step, 60)
		cancel()
		if err != nil {
			log.Warn("pool history: ", err)
			apiError(w, http.StatusServiceUnavailable, "history_unavailable", "History is temporarily unavailable.")
			return
		}
		if s.historyRate != rates {
			s.history.entries = make(map[string]historyResponse)
			s.historyRate = rates
		}
		for i := range points {
			points[i].Hashrate *= rates.perDiff
		}
		v = historyResponse{HashrateUnit: rates.unit, WindowSeconds: step * 60, BucketSeconds: step, UpdatedAt: end, Points: points}
		s.history.entries[key] = v
	}
	_ = json.NewEncoder(w).Encode(v)
}
