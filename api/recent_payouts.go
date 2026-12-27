package api

import (
	"github.com/numen-network/numen-pool/engine"
	"net/http"
	"strconv"
)

func (s *Server) RegisterRecentPayouts(fetch func(int) ([]engine.PublicPayout, bool, error)) {
	s.RegisterFunc("/recent-payouts", func(w http.ResponseWriter, r *http.Request) {
		page := 0
		if v := r.URL.Query().Get("page"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 100000 {
				apiError(w, 400, "invalid_page", "Invalid page number.")
				return
			}
			page = n
		}
		rows, next, err := fetch(page)
		if err != nil {
			apiError(w, 503, "unavailable", "Finalized payouts unavailable.")
			return
		}
		jsonResponse(w, 200, map[string]interface{}{"rows": rows, "hasNext": next})
	})
}
