package api

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type connectedRow struct {
	Miner        string  `json:"miner"`
	Hashrate     float64 `json:"hashrate"`
	Since        int64   `json:"since"`
	Reward       string  `json:"rewardAtomic,omitempty"`
	wallet       string
	rewardNumber *big.Int
}

type connectedSummary struct {
	Count    int     `json:"count"`
	Hashrate float64 `json:"hashrate"`
	Unit     string  `json:"unit"`
}

type connectedGroup struct {
	connectedSummary
	rows []connectedRow
}

type connectedSnapshot struct {
	groups map[string]connectedGroup
	at     time.Time
}

type connectedResponse struct {
	Mode      string                      `json:"mode"`
	Modes     map[string]connectedSummary `json:"modes"`
	Rows      []connectedRow              `json:"rows"`
	Total     int                         `json:"total"`
	Page      int                         `json:"page"`
	Limit     int                         `json:"limit"`
	UpdatedAt int64                       `json:"updatedAt"`
}

func (s *Server) RegisterConnectedModes(active func() map[string]map[string]int64, rewards func() map[string]map[string]string) {
	// A single immutable snapshot is shared by all dashboard clients. Only one
	// refresh may query Redis at a time; pagination never re-reads each wallet.
	var mu sync.Mutex
	var cached *connectedSnapshot
	var retryAfter time.Time
	snapshot := func() *connectedSnapshot {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		if cached != nil && now.Sub(cached.at) < 10*time.Second {
			return cached
		}
		if now.Before(retryAfter) {
			return nil
		}
		if s.storage == nil || active == nil {
			return nil
		}
		a := active()
		var earned map[string]map[string]string
		if rewards != nil {
			earned = rewards()
		}
		h := s.rate.Load()
		result := &connectedSnapshot{at: now, groups: make(map[string]connectedGroup, 2)}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, mode := range []string{"pool", "solo"} {
			wallets := make([]string, 0, len(a[mode]))
			for wallet := range a[mode] {
				wallets = append(wallets, wallet)
			}
			rates, err := s.storage.ModeHashrates(ctx, mode, wallets, now.Unix()-300, now.Unix())
			if err != nil {
				retryAfter = time.Now().Add(2 * time.Second)
				return nil
			}
			g := connectedGroup{
				connectedSummary: connectedSummary{Count: len(wallets), Hashrate: rates[""] * h.perDiff, Unit: h.unit},
				rows:             make([]connectedRow, 0, len(wallets)),
			}
			for _, wallet := range wallets {
				label := wallet
				if len(label) > 14 {
					label = label[:7] + "…" + label[len(label)-6:]
				}
				reward := ""
				if earned != nil {
					reward = earned[mode][wallet]
					if reward == "" {
						reward = "0"
					}
				}
				rewardNumber, _ := new(big.Int).SetString(reward, 10)
				g.rows = append(g.rows, connectedRow{Miner: label, Hashrate: rates[wallet] * h.perDiff, Since: a[mode][wallet], Reward: reward, wallet: wallet, rewardNumber: rewardNumber})
			}
			result.groups[mode] = g
		}
		cached = result
		return result
	}
	s.RegisterFunc("/connected-miners", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mode, order, field := q.Get("mode"), q.Get("order"), q.Get("sort")
		if mode == "" {
			mode = "pool"
		}
		if order == "" {
			order = "desc"
		}
		if field == "" {
			field = "hashrate"
		}
		page, limit := 1, 10
		var err error
		if q.Get("page") != "" {
			page, err = strconv.Atoi(q.Get("page"))
			if err != nil || page < 1 {
				http.Error(w, "invalid page", 400)
				return
			}
		}
		if q.Get("limit") != "" {
			limit, err = strconv.Atoi(q.Get("limit"))
			if err != nil || (limit != 10 && limit != 25 && limit != 50) {
				http.Error(w, "invalid limit", 400)
				return
			}
		}
		search := strings.TrimSpace(q.Get("q"))
		if (mode != "pool" && mode != "solo") || (order != "asc" && order != "desc") ||
			(field != "hashrate" && field != "connected" && field != "reward") || len(search) > 128 {
			http.Error(w, "invalid miner list query", 400)
			return
		}
		snap := snapshot()
		if snap == nil {
			http.Error(w, "statistics unavailable", 503)
			return
		}
		out := connectedPage(snap, mode, field, order, search, page, limit)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(out)
	})
}

func connectedPage(snap *connectedSnapshot, mode, field, order, search string, page, limit int) connectedResponse {
	g := snap.groups[mode]
	rows := make([]connectedRow, 0, len(g.rows))
	for _, row := range g.rows {
		// Search the visible masked address, or an exact complete wallet.
		// Never match an unexposed substring of the complete wallet.
		if search == "" || row.wallet == search || strings.Contains(row.Miner, search) {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		cmp := 0
		switch field {
		case "connected":
			// Earlier authorization means a longer connection.
			if a.Since > b.Since {
				cmp = -1
			} else if a.Since < b.Since {
				cmp = 1
			}
		case "reward":
			if a.rewardNumber == nil && b.rewardNumber != nil {
				return false
			}
			if b.rewardNumber == nil && a.rewardNumber != nil {
				return true
			}
			if a.rewardNumber != nil && b.rewardNumber != nil {
				cmp = a.rewardNumber.Cmp(b.rewardNumber)
			}
		default:
			if a.Hashrate < b.Hashrate {
				cmp = -1
			} else if a.Hashrate > b.Hashrate {
				cmp = 1
			}
		}
		if cmp == 0 {
			return a.wallet < b.wallet
		}
		if order == "asc" {
			return cmp < 0
		}
		return cmp > 0
	})
	total := len(rows)
	last := (total + limit - 1) / limit
	if last < 1 {
		last = 1
	}
	if page > last {
		page = last
	}
	start := (page - 1) * limit
	end := start + limit
	if end > total {
		end = total
	}
	modes := make(map[string]connectedSummary, 2)
	for k, v := range snap.groups {
		modes[k] = v.connectedSummary
	}
	return connectedResponse{Mode: mode, Modes: modes, Rows: rows[start:end], Total: total, Page: page, Limit: limit, UpdatedAt: snap.at.Unix()}
}
