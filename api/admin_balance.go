package api

import (
	"context"
	stdlog "log"
	"net/http"
)

func (s *Server) RegisterWalletBalance(read func(context.Context) (interface{}, error)) {
	s.adminRouter.HandleFunc("/wallet-balance", func(w http.ResponseWriter, r *http.Request) {
		v, err := read(r.Context())
		if err != nil {
			stdlog.Printf("admin wallet balance: %v", err)
			apiError(w, 503, "balance_unavailable", "Finalized wallet balance unavailable.")
			return
		}
		jsonResponse(w, 200, v)
	}).Methods(http.MethodGet)
}
