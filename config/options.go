package config

import "encoding/json"
import "errors"
import logging "github.com/ipfs/go-log/v2"

var log = logging.Logger("config")

type Options struct {
	DisablePayment bool         `json:"disablePayment"`
	Coin           *CoinOptions `json:"coin"`

	Engine string        `json:"engine"`
	Numen  *NumenOptions `json:"numen,omitempty"`

	PoolAddress      *Recipient        `json:"poolAddress"`
	RewardRecipients []json.RawMessage `json:"rewardRecipients"`

	ConnectionTimeout int  `json:"connectionTimeout"`
	TCPProxyProtocol  bool `json:"tcpProxyProtocol"` // http://www.haproxy.org/download/1.8/doc/proxy-protocol.txt

	API            *APIOptions          `json:"api"`
	Banning        *BanningOptions      `json:"banning"`
	Ports          map[int]*PortOptions `json:"ports"`
	Storage        *RedisOptions        `json:"storage"`
	Algorithm      *AlgorithmOptions    `json:"algorithm"`
	PaymentOptions *json.RawMessage     `json:"payment"`
}

func (o *Options) ValidateNetwork() error {
	if len(o.RewardRecipients) > 0 {
		return errors.New("configure fees in numen.accounting, remove rewardRecipients")
	}
	if o.Engine != "numen" {
		return errors.New("engine must be numen")
	}
	if o.Coin == nil || o.Coin.Name != "Numen" || o.Coin.Symbol != "NUMN" {
		return errors.New("coin must be Numen (NUMN)")
	}
	if o.Algorithm == nil || o.Algorithm.Name != "poscan-v1" {
		return errors.New("algorithm must be poscan-v1")
	}
	if o.Numen == nil {
		return errors.New("numen configuration required")
	}
	n := o.Numen
	if o.ConnectionTimeout < 0 || o.ConnectionTimeout > 86400 || n.MaxConnections < 0 || n.MaxConnections > 100000 || n.MaxPerIP < 0 || n.MaxPerIP > 100000 || n.RequestsPerSecond < 0 || n.RequestsPerSecond > 10000 {
		return errors.New("invalid connection or Stratum rate limit")
	}
	if !o.DisablePayment || o.PaymentOptions != nil {
		return errors.New("set disablePayment=true and configure only numen.payouts")
	}
	return nil
}
