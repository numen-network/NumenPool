package api

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	logging "github.com/ipfs/go-log/v2"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/storage"
)

var log = logging.Logger("api")

type Server struct {
	*mux.Router
	adminRouter *mux.Router

	storage *storage.DB

	availablePaths []string
	coinName       string
	activeCounts   func() (int, int, int)
	networkStats   func() engine.NetworkStats
	activeRigs     func(string) []string
	history        historyCache
	historyRate    *hashrate

	// Settings a configuration reload can replace (see reload.go). Shares
	// are stored as difficulty; rates are reported as rate.perDiff ×
	// difficulty per second in rate.unit.
	reloadState
}

// NewAPIServer creates a Server which follows [standard api](https://github.com/mining-pool/mining-pool-api)
func NewAPIServer(options *config.Options, storage *storage.DB) *Server {
	s, err := NewServer(options, storage)
	if err != nil {
		log.Panic("API configuration: ", err)
	}
	return s
}

// NewServer validates API authentication, CORS and TLS before serving.
func NewServer(options *config.Options, storage *storage.DB) (*Server, error) {
	if options == nil || options.API == nil {
		return nil, errors.New("api configuration is required")
	}
	origins, err := parseOrigins(options.API.AllowedOrigins)
	if err != nil {
		return nil, err
	}
	originSet := newOriginSet(origins)
	admin, err := newAdminAuth(options.API.Admin, originSet)
	if err != nil {
		return nil, err
	}
	var certs *config.CertificateHolder
	if options.API.TLS != nil {
		if certs, err = config.NewCertificateHolder(options.API.TLS); err != nil {
			return nil, fmt.Errorf("api TLS certificate: %w", err)
		}
	}
	s := &Server{
		Router:  mux.NewRouter(),
		storage: storage,

		availablePaths: make([]string, 0),
	}
	s.origins = originSet
	s.adminPtr.Store(admin)
	s.adminOpts = options.API.Admin
	s.apiConf.Store(options.API)
	s.certs = certs
	s.basePerDiff, s.baseUnit = 1, "H/s"
	s.applyHashrate()

	s.ConvertConf(options)

	// Admin-only routes; everything else falls through to the public API.
	s.adminRouter = mux.NewRouter()
	s.adminRouter.HandleFunc("/reload", s.reloadFunc).Methods(http.MethodGet, http.MethodHead, http.MethodPost)
	s.adminRouter.HandleFunc("/settings", s.settingsFunc).Methods(http.MethodGet, http.MethodHead, http.MethodPut)
	s.adminRouter.HandleFunc("/settings/discard", s.discardSettingsFunc).Methods(http.MethodPost)
	s.adminRouter.NotFoundHandler = s.Router
	s.adminRouter.MethodNotAllowedHandler = s.Router

	s.RegisterFunc("/", s.indexFunc)

	s.RegisterFunc("/pool", s.poolFunc)
	s.RegisterFunc("/pool/history", s.poolHistory)

	s.RegisterFunc("/config", s.configIndexFunc)
	s.RegisterFunc("/config/{key}", s.configFunc)

	s.RegisterFunc("/miner/{miner}", s.minerFunc)
	s.RegisterFunc("/miner/{miner}/rig/{rig}", s.rigFunc)
	s.Use(mux.CORSMethodMiddleware(s.Router))

	return s, nil
}

func (s *Server) ConvertConf(options *config.Options) {
	conf := map[string]interface{}{
		"ports":     publicPorts(options.Ports),
		"algorithm": options.Algorithm,
		"coin":      options.Coin,
		// Never serialize APIOptions: it contains private authentication settings.
		"api": map[string]interface{}{"host": options.API.Host, "port": options.API.Port},
	}
	if options.Numen != nil && options.Numen.Payouts != nil {
		conf["payoutIntervalSeconds"] = config.NumenPoolPayoutIntervalSeconds
	}
	if options.Numen != nil && options.Numen.Accounting != nil {
		a := options.Numen.Accounting
		solo := a.FeeBPS
		if a.SoloFeeBPS != nil {
			solo = *a.SoloFeeBPS
		}
		conf["feeRates"] = map[string]uint32{"poolBps": a.FeeBPS, "soloBps": solo}
	}
	if options.Coin != nil {
		s.coinName = options.Coin.Name
	}
	s.conf.Store(&conf)
}

// SetHashrate sets how much work one unit of share difficulty represents (see
// engine.HashrateUnit). api.hashesPerDifficulty in the config takes precedence.
func (s *Server) SetHashrate(perDiff float64, unit string) {
	s.basePerDiff, s.baseUnit = perDiff, unit
	s.applyHashrate()
}

// rates converts difficulty-per-second windows into hashrates and returns the
// unit they are in.
func (s *Server) rates(v ...*float64) string {
	h := s.rate.Load()
	for _, p := range v {
		*p *= h.perDiff
	}
	return h.unit
}

// SetActiveCounts and SetNetworkStats are called before the API starts.
func (s *Server) SetActiveRigs(rigs func(string) []string) { s.activeRigs = rigs }

func (s *Server) SetActiveCounts(counts func() (int, int, int)) { s.activeCounts = counts }
func (s *Server) SetNetworkStats(stats func() engine.NetworkStats) {
	s.networkStats = stats
	s.RegisterFunc("/network", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats())
	})
}

func (s *Server) RegisterFunc(path string, fn func(http.ResponseWriter, *http.Request)) {
	s.HandleFunc(path, fn).Methods(http.MethodGet, http.MethodHead)
	s.availablePaths = append(s.availablePaths, path)
}

func (s *Server) RegisterPaymentStatus(status func() (interface{}, error)) {
	s.RegisterFunc("/payments", func(w http.ResponseWriter, r *http.Request) {
		v, err := status()
		if err != nil {
			http.Error(w, "payment status unavailable", http.StatusServiceUnavailable)
			return
		}
		// Normalise through the shared contract so public callers only see
		// their own address (?address=...), never the whole payout ledger.
		var full paymentStatus
		raw, err := json.Marshal(v)
		if err == nil {
			err = json.Unmarshal(raw, &full)
		}
		if err != nil {
			log.Error("payment status: ", err)
			http.Error(w, "payment status unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(full.view(isAdmin(r), r.URL.Query().Get("address")))
	})
}

func (s *Server) Serve() {
	conf := s.apiConfig()
	addr := conf.Addr()
	log.Warn("API server listening on ", addr)
	go func() {
		server := &http.Server{
			Addr: addr, Handler: s, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
			IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10,
			TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		}
		var err error
		if s.certs != nil {
			// The certificate is served from a holder so a reload can swap in a
			// renewed one without restarting the listener.
			server.TLSConfig.GetCertificate = s.certs.GetCertificate
			err = server.ListenAndServeTLS("", "")
		} else {
			err = server.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			panic(err)
		}
	}()
}

func (s *Server) indexFunc(writer http.ResponseWriter, _ *http.Request) {
	raw, _ := json.Marshal(s.availablePaths)
	_, _ = writer.Write(raw)
}

func (s *Server) configIndexFunc(writer http.ResponseWriter, _ *http.Request) {
	keys := make([]string, 0)
	for k := range s.publicConfig() {
		keys = append(keys, "/config/"+k)
	}

	raw, _ := json.Marshal(keys)
	_, _ = writer.Write(raw)
}

func (s *Server) configFunc(writer http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	raw, _ := json.Marshal(s.publicConfig()[vars["key"]])
	_, _ = writer.Write(raw)
}

type PoolInfo struct {
	CoinName     string `json:"coinName"`
	HashrateUnit string `json:"hashrateUnit"`

	Hashrate1Min  float64 `json:"hashrate1min"`
	Hashrate5Min  float64 `json:"hashrate5min"`
	Hashrate10Min float64 `json:"hashrate10min"`
	Hashrate30Min float64 `json:"hashrate30min"`
	Hashrate1H    float64 `json:"hashrate1h"`
	Hashrate6H    float64 `json:"hashrate6h"`
	Hashrate1D    float64 `json:"hashrate1d"`

	MinerCount            int                  `json:"minerCount"`
	ActiveMinerCount      *int                 `json:"activeMinerCount,omitempty"`
	ActiveWorkerCount     *int                 `json:"activeWorkerCount,omitempty"`
	ActiveConnectionCount *int                 `json:"activeConnectionCount,omitempty"`
	ShareStats            *storage.ShareStats  `json:"shareStats,omitempty"`
	ShareStats10Min       *storage.ShareStats  `json:"shareStats10min,omitempty"`
	Network               *engine.NetworkStats `json:"network,omitempty"`
	// Only returned to authenticated administrators.
	Miners []string `json:"miners,omitempty"`
}

func (s *Server) poolFunc(w http.ResponseWriter, r *http.Request) {
	if s.storage == nil {
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	now := time.Now().Unix() // unit: sec

	hs1M, err := s.storage.GetPoolHashrate(now-60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs5M, err := s.storage.GetPoolHashrate(now-5*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs10M, err := s.storage.GetPoolHashrate(now-10*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs30M, err := s.storage.GetPoolHashrate(now-30*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1H, err := s.storage.GetPoolHashrate(now-60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs6H, err := s.storage.GetPoolHashrate(now-6*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1D, err := s.storage.GetPoolHashrate(now-24*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	miners, err := s.storage.GetMinerIndex()
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	unit := s.rates(&hs1M, &hs5M, &hs10M, &hs30M, &hs1H, &hs6H, &hs1D)
	miner := PoolInfo{
		CoinName:     s.coinName,
		HashrateUnit: unit,

		Hashrate1Min:  hs1M,
		Hashrate5Min:  hs5M,
		Hashrate10Min: hs10M,
		Hashrate30Min: hs30M,
		Hashrate1H:    hs1H,
		Hashrate6H:    hs6H,
		Hashrate1D:    hs1D,

		Miners: miners,
	}

	if s.activeCounts != nil {
		m, workers, connections := s.activeCounts()
		miner.ActiveMinerCount, miner.ActiveWorkerCount, miner.ActiveConnectionCount = &m, &workers, &connections
	}
	if stats, recent, err := s.storage.GetPoolShareStats(now); err != nil {
		log.Error("share stats: ", err)
	} else {
		miner.ShareStats, miner.ShareStats10Min = &stats, &recent
	}
	if s.networkStats != nil {
		snapshot := s.networkStats()
		miner.Network = &snapshot
	}
	w.Header().Set("Content-Type", "application/json")
	raw, err := json.Marshal(miner.view(isAdmin(r)))
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	_, _ = w.Write(raw)
}

type MinerInfo struct {
	Name         string `json:"name"`
	HashrateUnit string `json:"hashrateUnit"`

	Hashrate1Min  float64 `json:"hashrate1min"`
	Hashrate5Min  float64 `json:"hashrate5min"`
	Hashrate10Min float64 `json:"hashrate10min"`
	Hashrate30Min float64 `json:"hashrate30min"`
	Hashrate1H    float64 `json:"hashrate1h"`
	Hashrate6H    float64 `json:"hashrate6h"`
	Hashrate1D    float64 `json:"hashrate1d"`

	RoundContrib float64   `json:"roundContrib"`
	Rigs         []string  `json:"rigs"`
	ActiveRigs   *[]string `json:"activeRigs,omitempty"`
}

func (s *Server) minerFunc(w http.ResponseWriter, r *http.Request) {
	if s.storage == nil {
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	vars := mux.Vars(r)
	minerName := vars["miner"]

	contrib, err := s.storage.GetMinerCurrentRoundContrib(minerName)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	now := time.Now().Unix() // unit: sec

	hs1M, err := s.storage.GetMinerHashrate(minerName, now-60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs5M, err := s.storage.GetMinerHashrate(minerName, now-5*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs10M, err := s.storage.GetMinerHashrate(minerName, now-10*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs30M, err := s.storage.GetMinerHashrate(minerName, now-30*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1H, err := s.storage.GetMinerHashrate(minerName, now-60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs6H, err := s.storage.GetMinerHashrate(minerName, now-6*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1D, err := s.storage.GetMinerHashrate(minerName, now-24*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	rigs, err := s.storage.GetRigIndex(minerName)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	unit := s.rates(&hs1M, &hs5M, &hs10M, &hs30M, &hs1H, &hs6H, &hs1D)
	miner := MinerInfo{
		Name:         minerName,
		HashrateUnit: unit,

		Hashrate1Min:  hs1M,
		Hashrate5Min:  hs5M,
		Hashrate10Min: hs10M,
		Hashrate30Min: hs30M,
		Hashrate1H:    hs1H,
		Hashrate6H:    hs6H,
		Hashrate1D:    hs1D,

		RoundContrib: contrib,
		Rigs:         rigs,
	}

	if s.activeRigs != nil {
		active := s.activeRigs(minerName)
		if active == nil {
			active = []string{}
		}
		miner.ActiveRigs = &active
	}
	raw, err := json.Marshal(&miner)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	_, _ = w.Write(raw)
}

type RigInfo struct {
	Name          string  `json:"name"`
	HashrateUnit  string  `json:"hashrateUnit"`
	MinerName     string  `json:"minerName"`
	Hashrate1Min  float64 `json:"hashrate1min"`
	Hashrate5Min  float64 `json:"hashrate5min"`
	Hashrate10Min float64 `json:"hashrate10min"`
	Hashrate30Min float64 `json:"hashrate30min"`
	Hashrate1H    float64 `json:"hashrate1h"`
	Hashrate6H    float64 `json:"hashrate6h"`
	Hashrate1D    float64 `json:"hashrate1d"`
}

func (s *Server) rigFunc(w http.ResponseWriter, r *http.Request) {
	if s.storage == nil {
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	vars := mux.Vars(r)
	minerName := vars["miner"]
	rigName := vars["rig"]

	now := time.Now().Unix() // unit: sec

	hs1M, err := s.storage.GetRigHashrate(minerName, rigName, now-60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs5M, err := s.storage.GetRigHashrate(minerName, rigName, now-5*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs10M, err := s.storage.GetRigHashrate(minerName, rigName, now-10*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs30M, err := s.storage.GetRigHashrate(minerName, rigName, now-30*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1H, err := s.storage.GetRigHashrate(minerName, rigName, now-60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs6H, err := s.storage.GetRigHashrate(minerName, rigName, now-6*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}
	hs1D, err := s.storage.GetRigHashrate(minerName, rigName, now-24*60*60, now)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	unit := s.rates(&hs1M, &hs5M, &hs10M, &hs30M, &hs1H, &hs6H, &hs1D)
	miner := RigInfo{
		Name:         rigName,
		MinerName:    minerName,
		HashrateUnit: unit,

		Hashrate1Min:  hs1M,
		Hashrate5Min:  hs5M,
		Hashrate10Min: hs10M,
		Hashrate30Min: hs30M,
		Hashrate1H:    hs1H,
		Hashrate6H:    hs6H,
		Hashrate1D:    hs1D,
	}

	raw, err := json.Marshal(&miner)
	if err != nil {
		log.Error(err)
		apiError(w, http.StatusServiceUnavailable, "stats_unavailable", "Statistics are temporarily unavailable.")
		return
	}

	_, _ = w.Write(raw)
}

// RegisterBlockStatus serves only the engine's sanitized read-only view.
func (s *Server) RegisterBlockStatus(status func() engine.BlockStats) {
	s.RegisterFunc("/blocks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status())
	})
}

// RegisterLiveShares exposes only anonymous, bounded, verified share telemetry.
func (s *Server) RegisterLiveShares(snapshot func() interface{}) {
	s.RegisterFunc("/live/shares", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(snapshot())
	})
	slots := make(chan struct{}, 32)
	s.RegisterFunc("/live/events", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "stream capacity reached", http.StatusServiceUnavailable)
			return
		}
		rc := http.NewResponseController(w)
		if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			http.Error(w, "stream unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			if r.Context().Err() != nil {
				return
			}
			raw, err := json.Marshal(snapshot())
			if err != nil {
				return
			}
			if rc.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
				return
			}
			if _, err = w.Write(append(append([]byte("data: "), raw...), '\n', '\n')); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
		}
	})
}
