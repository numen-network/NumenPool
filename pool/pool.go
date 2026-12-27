package pool

import (
	logging "github.com/ipfs/go-log/v2"
	"github.com/numen-network/numen-pool/api"
	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/stratum"

	"github.com/numen-network/numen-pool/engine/numen"
)

var log = logging.Logger("pool")

type Pool struct {
	StratumServer *stratum.Server
	Options       *config.Options
	Stats         *Stats
	APIServer     *api.Server
	Engine        engine.Engine
	Live          *config.Live
	reload        reloadState
}

func NewEnginePool(options *config.Options) *Pool {
	if err := options.ValidateNetwork(); err != nil {
		log.Panic(err)
	}
	eng := numen.New()
	if err := eng.Init(options); err != nil {
		log.Fatal("engine init failed: ", err)
	}

	db := storage.NewStorage(options.Coin.Name, options.Storage)
	bm := bans.NewBanningManager(options.Banning)
	apiServer := api.NewAPIServer(options, db)
	rate := eng.Hashrate()
	apiServer.SetHashrate(rate.PerDiff, rate.Unit)

	live := config.NewLive(options)
	ss := stratum.NewStratumServer(options, bm)
	ss.Live = live
	ss.Engine = eng
	ss.DB = db // engine-mode share persistence (stats/accounting)
	apiServer.SetActiveCounts(ss.ActiveEngineCounts)
	apiServer.SetActiveRigs(ss.ActiveEngineRigs)
	apiServer.RegisterConnectedModes(ss.ConnectedModes, eng.ModeRewards)

	apiServer.SetNetworkStats(eng.NetworkStats)
	eng.StartNetworkStats()
	apiServer.RegisterBlockStatus(eng.BlockStatus)
	apiServer.RegisterLiveShares(func() interface{} { return eng.LiveShares() })
	eng.StartBlockTracker()
	apiServer.RegisterWalletBalance(eng.WalletBalance)
	apiServer.RegisterAccounting(eng.AccountingStatus, eng.MinerAccounting)
	apiServer.RegisterRecentPayouts(eng.RecentPayouts)
	return &Pool{Options: options, Live: live, Engine: eng, APIServer: apiServer, StratumServer: ss, Stats: NewStats()}
}
func (p *Pool) Init() {
	p.StartStratumServer()
	p.APIServer.Serve()
	log.Infof("Numen Pool started on Stratum ports %v", p.Stats.StratumPorts)
}
func (p *Pool) StartStratumServer() { p.Stats.StratumPorts = p.StratumServer.Init() }
