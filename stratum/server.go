package stratum

import (
	"encoding/binary"
	"net"
	"sort"
	"sync"

	logging "github.com/ipfs/go-log/v2"

	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/vardiff"
)

var log = logging.Logger("stratum")

type Server struct {
	// Options is the configuration the server started with; Live (when set)
	// holds the current one after reloads.
	Options *config.Options
	Live    *config.Live
	portState

	VarDiff             *vardiff.VarDiff
	StratumClients      map[uint64]*Client
	clientsMu           sync.RWMutex // guards StratumClients
	difficultyCache     reconnectDifficultyCache
	SubscriptionCounter *SubscriptionCounter
	BanningManager      *bans.BanningManager

	Engine engine.Engine
	DB     *storage.DB

	admissionMu    sync.Mutex
	admissionIPs   map[string]int
	admissionTotal int
}

func NewStratumServer(options *config.Options, bm *bans.BanningManager) *Server {
	return &Server{
		Options:             options,
		BanningManager:      bm,
		SubscriptionCounter: NewSubscriptionCounter(),

		StratumClients: make(map[uint64]*Client),
	}
}

func (ss *Server) Init() (portStarted []int) {
	ss.BanningManager.Init()

	portStarted = ss.startPorts(ss.Options.Ports)
	if len(portStarted) == 0 {
		log.Panic("No port listened")
	}

	if ss.Engine != nil {
		// Engine-driven work: the engine watches the node (events first, polling
		// only as fallback) and calls back on every new-work signal.
		go func() {
			defer log.Warn("engine watcher stopped")
			if err := ss.Engine.Watch(ss.BroadcastEngineWork); err != nil {
				log.Error("engine watch stopped: ", err)
			}
		}()

	}
	return portStarted
}

// HandleNewClient converts the conn to an underlying client instance and finally return its unique subscriptionID
func (ss *Server) HandleNewClient(socket net.Conn) []byte {
	port := socket.LocalAddr().(*net.TCPAddr).Port
	return ss.handleNewClient(socket, port, ss.portOptions(port))
}

// handleNewClient registers a connection accepted on port with the port
// settings in force at that moment.
func (ss *Server) handleNewClient(socket net.Conn, port int, portOpts *config.PortOptions) []byte {
	subscriptionID := ss.SubscriptionCounter.Next()
	client := NewStratumClient(subscriptionID, socket, ss.Options, ss.BanningManager)
	client.Live = ss.Live
	client.Port = port
	client.setPortOptions(portOpts)
	client.Engine = ss.Engine
	if provider, ok := ss.Engine.(interface {
		ClientEngine(int, *config.PortOptions) engine.Engine
	}); ok {
		client.Engine = provider.ClientEngine(port, portOpts)
	}
	client.DB = ss.DB
	client.difficultyCache = &ss.difficultyCache
	ss.clientsMu.Lock()
	ss.StratumClients[binary.LittleEndian.Uint64(subscriptionID)] = client
	ss.clientsMu.Unlock()
	// client.connected

	go func() {
		<-client.SocketClosedEvent
		log.Debug("a client socket closed")
		ss.RemoveStratumClientBySubscriptionId(subscriptionID)
	}()

	client.Init()

	return subscriptionID
}

// snapshotClients returns the current clients under a read lock, so broadcasts
// can iterate (and do network I/O per client) without holding the lock while
// other goroutines add/remove entries.
func (ss *Server) snapshotClients() []*Client {
	ss.clientsMu.RLock()
	defer ss.clientsMu.RUnlock()
	clients := make([]*Client, 0, len(ss.StratumClients))
	for _, c := range ss.StratumClients {
		clients = append(clients, c)
	}
	return clients
}

func (ss *Server) clientBySubscriptionId(subscriptionId []byte) *Client {
	ss.clientsMu.RLock()
	defer ss.clientsMu.RUnlock()
	return ss.StratumClients[binary.LittleEndian.Uint64(subscriptionId)]
}

func (ss *Server) BroadcastEngineWork() {
	if avail, ok := ss.Engine.(interface{ WorkAvailable() bool }); ok && !avail.WorkAvailable() {
		clients := ss.snapshotClients()
		for _, c := range clients {
			c.workPaused.Store(true)
		}
		log.Infof("engine work paused; retaining %d miner connections", len(clients))
		return
	}
	log.Debug("broadcasting engine work")
	clients := ss.snapshotClients()
	if len(clients) < 8 {
		for _, c := range clients {
			c.broadcastEngineWork()
		}
		return
	}
	// Bound concurrent writes so a slow socket cannot stall all peers.
	q := make(chan *Client, len(clients))
	var wg sync.WaitGroup
	for i := 0; i < min(len(clients), 32); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range q {
				c.broadcastEngineWork()
			}
		}()
	}
	for _, c := range clients {
		q <- c
	}
	close(q)
	wg.Wait()
}

func (ss *Server) RemoveStratumClientBySubscriptionId(subscriptionId []byte) {
	ss.clientsMu.Lock()
	delete(ss.StratumClients, binary.LittleEndian.Uint64(subscriptionId))
	ss.clientsMu.Unlock()
}

// ActiveEngineCounts counts authorized, open engine sessions without taking
// their work locks. Distinct wallets and wallet/rig pairs are counted once.
func (ss *Server) ActiveEngineCounts() (miners, workers, connections int) {
	wallets := make(map[string]struct{})
	rigs := make(map[[2]string]struct{})
	for _, c := range ss.snapshotClients() {
		select {
		case <-c.SocketClosedEvent:
			continue
		default:
		}
		worker := c.activeWorker.Load()
		if worker == nil || *worker == "" {
			continue
		}
		miner, rig := splitWorker(*worker)
		if miner == "" {
			continue
		}
		wallets[miner] = struct{}{}
		rigs[[2]string{miner, rig}] = struct{}{}
		connections++
	}
	return len(wallets), len(rigs), connections
}

// ActiveEngineRigs only returns the names for the supplied wallet. This keeps
// the existing public lookup privacy boundary intact.
func (ss *Server) ActiveEngineRigs(wallet string) []string {
	rigs := map[string]struct{}{}
	for _, c := range ss.snapshotClients() {
		select {
		case <-c.SocketClosedEvent:
			continue
		default:
		}
		worker := c.activeWorker.Load()
		if worker == nil || *worker == "" {
			continue
		}
		m, rig := splitWorker(*worker)
		if m == wallet {
			rigs[rig] = struct{}{}
		}
	}
	out := make([]string, 0, len(rigs))
	for rig := range rigs {
		out = append(out, rig)
	}
	sort.Strings(out)
	return out
}

func (ss *Server) ConnectedModes() map[string]map[string]int64 {
	out := map[string]map[string]int64{"pool": {}, "solo": {}}
	for _, c := range ss.snapshotClients() {
		select {
		case <-c.SocketClosedEvent:
			continue
		default:
		}
		w := c.activeWorker.Load()
		if w == nil || c.PortOptions == nil {
			continue
		}
		mode := c.PortOptions.RewardMode
		if mode == "pplns" {
			mode = "pool"
		}
		group := out[mode]
		if group == nil {
			continue
		}
		m, _ := splitWorker(*w)
		if m == "" {
			continue
		}
		since := c.activeSince.Load()
		if old, ok := group[m]; !ok || since < old {
			group[m] = since
		}
	}
	return out
}
