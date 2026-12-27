package stratum

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/numen-network/numen-pool/bans"
	"github.com/numen-network/numen-pool/config"
	"github.com/numen-network/numen-pool/daemons"
	"github.com/numen-network/numen-pool/engine"
	"github.com/numen-network/numen-pool/storage"
	"github.com/numen-network/numen-pool/vardiff"
)

type Client struct {
	SubscriptionId []byte
	Options        *config.Options
	// Live, when set, holds the current configuration after reloads.
	Live          *config.Live
	RemoteAddress net.Addr
	// Port and PortOptions are captured when the connection is accepted, so a
	// reload never changes (or removes) settings under a connected miner.
	Port        int
	PortOptions *config.PortOptions

	Socket      net.Conn
	SocketBufIO *bufio.ReadWriter
	sendMu      sync.Mutex // serialize share replies with concurrent work notifications
	engineMu    sync.Mutex // session state shared by miner requests and job broadcasts

	LastActivity time.Time
	Shares       *Shares

	IsAuthorized           bool
	SubscriptionBeforeAuth bool

	ExtraNonce1 []byte

	VarDiff         *vardiff.VarDiff
	boundJobs       map[string]float64
	boundOrder      []string
	boundPending    float64
	boundRateStart  time.Time
	boundShares     int
	workPaused      atomic.Bool // current job is suspended; keep socket, discard downtime from rate samples
	difficultyCache *reconnectDifficultyCache

	activeSince  atomic.Int64
	activeWorker atomic.Pointer[string] // published on successful engine authorization
	WorkerName   string
	WorkerPass   string

	PendingDifficulty  *big.Float
	CurrentDifficulty  *big.Float
	PreviousDifficulty *big.Float

	BanningManager    *bans.BanningManager
	SocketClosedEvent chan struct{}
	closeOnce         sync.Once

	Engine engine.Engine
	DB     *storage.DB
}

func NewStratumClient(subscriptionId []byte, socket net.Conn, options *config.Options, bm *bans.BanningManager) *Client {
	port := socket.LocalAddr().(*net.TCPAddr).Port

	client := &Client{
		SubscriptionId:    subscriptionId,
		PendingDifficulty: big.NewFloat(0),
		Options:           options,
		RemoteAddress:     socket.RemoteAddr(),
		Socket:            socket,
		SocketBufIO:       bufio.NewReadWriter(bufio.NewReader(socket), bufio.NewWriter(socket)),
		LastActivity:      time.Now(),
		Shares: &Shares{
			Valid:   0,
			Invalid: 0,
		},
		IsAuthorized:           false,
		SubscriptionBeforeAuth: false,

		Port:              port,
		BanningManager:    bm,
		SocketClosedEvent: make(chan struct{}),
	}
	if options != nil {
		client.setPortOptions(options.Ports[port])
	}
	return client
}

// options returns the configuration currently in force.
func (sc *Client) options() *config.Options {
	if sc.Live != nil {
		return sc.Live.Get()
	}
	return sc.Options
}

// localPort is the port the miner connected to.
func (sc *Client) localPort() int {
	if sc.Port != 0 {
		return sc.Port
	}
	if a, ok := sc.Socket.LocalAddr().(*net.TCPAddr); ok {
		return a.Port
	}
	return 0
}

// setPortOptions records the port settings this connection uses.
func (sc *Client) setPortOptions(p *config.PortOptions) {
	sc.PortOptions = p
	sc.VarDiff = nil
	if p != nil && p.VarDiff != nil {
		sc.VarDiff = vardiff.NewVarDiff(p.VarDiff)
	}
}

func (sc *Client) ShouldBan(shareValid bool) bool {
	if shareValid {
		sc.Shares.Valid++
		return false
	}
	sc.Shares.Invalid++
	banning := sc.BanningManager.Options()
	if banning == nil || sc.Shares.TotalShares() < banning.CheckThreshold {
		return false
	}
	if sc.Shares.BadPercent() < banning.InvalidPercent {
		sc.Shares.Reset()
		return false
	}
	log.Info(strconv.FormatUint(sc.Shares.Invalid, 10) + " out of the last " + strconv.FormatUint(sc.Shares.TotalShares(), 10) + " shares were invalid")
	sc.BanningManager.AddBannedIP(sc.RemoteAddress.String())
	log.Warn("closed socket", sc.WorkerName, " due to shares bad percent reached the banning invalid percent threshold")
	sc.closeSocket()
	_ = sc.Socket.Close()
	return true
}

func (sc *Client) Init() {
	sc.SetupSocket()
}

func (sc *Client) HandleMessage(message *daemons.JsonRpcRequest) {
	if sc.Engine != nil {
		sc.engineMu.Lock()
		defer sc.engineMu.Unlock()
		sc.LastActivity = time.Now()
		sc.handleEngineMessage(message)
		return
	}
}
func (sc *Client) SendJsonRPC(jsonRPCs daemons.JsonRpc) {
	sc.sendMu.Lock()
	defer sc.sendMu.Unlock()
	if sc.Socket != nil {
		if err := sc.Socket.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			sc.closeSocket()
			return
		}
	}
	raw := jsonRPCs.Json()

	message := make([]byte, 0, len(raw)+1)
	message = append(raw, '\n')
	_, err := sc.SocketBufIO.Write(message)
	if err != nil {
		sc.closeSocket()
		return
	}

	err = sc.SocketBufIO.Flush()
	if err != nil {
		sc.closeSocket()
		return
	}

	log.Debug("sent raw bytes: ", string(raw))
}

func (sc *Client) closeSocket() {
	sc.closeOnce.Do(func() {
		_ = sc.Socket.Close()
		if sc.SocketClosedEvent != nil {
			close(sc.SocketClosedEvent)
		}
	})
}

func (sc *Client) SetupSocket() {
	sc.BanningManager.CheckBan(sc.RemoteAddress.String())
	once := true
	var budget requestBudget
	authBy := time.Now().Add(15 * time.Second)
	_, _, rate := limits(sc.Options)

	go func() {
		defer sc.closeSocket()
		for {
			select {
			case <-sc.SocketClosedEvent:
				return
			default:
				timeout := sc.options().ConnectionTimeout
				if timeout < 1 {
					timeout = 120
				}
				deadline := time.Now().Add(time.Duration(timeout) * time.Second)
				if sc.activeWorker.Load() == nil && authBy.Before(deadline) {
					deadline = authBy
				}
				if sc.Socket.SetReadDeadline(deadline) != nil {
					return
				}
				var raw []byte
				var err error
				if strict, ok := sc.Engine.(interface{ StrictStratum() bool }); ok && strict.StrictStratum() {
					// Numen messages fit comfortably within the bufio default 4 KiB.
					raw, err = sc.SocketBufIO.ReadSlice('\n')
					if err == bufio.ErrBufferFull {
						return
					}
				} else {
					raw, err = sc.SocketBufIO.ReadBytes('\n')
				}
				if err != nil {
					if err == io.EOF || errors.Is(err, net.ErrClosed) {
						sc.closeSocket()
						return
					}
					e, ok := err.(net.Error)

					if !ok {
						log.Error("failed to ready bytes from socket due to non-network error:", err)
						return
					}

					if ok && e.Timeout() {
						log.Debug("socket read timeout: ", err)
						return
					}

					if ok && e.Temporary() {
						log.Error("failed to ready bytes from socket due to temporary error:", err)
						continue
					}

					log.Error("failed to ready bytes from socket:", err)
					return
				}

				if !budget.allow(time.Now(), rate) {
					return
				}
				if len(raw) > 10240 {
					// socketFlooded
					log.Warn("Flooding message from", sc.GetLabel(), ":", string(raw))
					_ = sc.Socket.Close()
					sc.closeSocket()
					return
				}

				if len(raw) == 0 {
					continue
				}

				var message daemons.JsonRpcRequest
				err = json.Unmarshal(raw, &message)
				if err != nil {
					if !sc.options().TCPProxyProtocol {
						log.Warn("Malformed message from ", sc.RemoteAddress)
						_ = sc.Socket.Close()
						sc.closeSocket()
					}

					return
				}

				if once && sc.options().TCPProxyProtocol {
					once = false
					if bytes.HasPrefix(raw, []byte("PROXY")) {
						sc.RemoteAddress, err = net.ResolveTCPAddr("tcp", string(bytes.Split(raw, []byte(" "))[2]))
						if err != nil {
							log.Error("failed to resolve tcp addr behind proxy:", err)
						}
					} else {
						log.Error("Client IP detection failed, tcpProxyProtocol is enabled yet did not receive proxy protocol message, instead got data:", raw)
					}
				}

				sc.BanningManager.CheckBan(sc.RemoteAddress.String())

				if &message != nil {
					log.Debug("Stratum method: ", message.Method)
					sc.HandleMessage(&message)
				}
			}
		}
	}()
}

func (sc *Client) GetLabel() string {
	if sc.WorkerName != "" {
		return sc.WorkerName + " [" + sc.RemoteAddress.String() + "]"
	} else {
		return "(unauthorized)" + " [" + sc.RemoteAddress.String() + "]"
	}
}
