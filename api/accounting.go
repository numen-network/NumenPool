package api

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/numen-network/numen-pool/engine"
)

// Read-only statistics. Never publish the operator's batch payout plan,
// private shares, file paths, evidence bytes, or other miners' reward addresses.
func (s *Server) RegisterAccounting(status func() engine.AccountingStats, miner func(string) (engine.MinerAccounting, error)) {
	s.RegisterFunc("/accounting", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(status())
	})
	s.RegisterFunc("/accounting/miner/{wallet}", func(w http.ResponseWriter, r *http.Request) {
		item, err := miner(mux.Vars(r)["wallet"])
		if err != nil {
			apiError(w, http.StatusBadRequest, "invalid_or_unavailable", "Invalid address or unavailable accounting.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(item)
	})
}
