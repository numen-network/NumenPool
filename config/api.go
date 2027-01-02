package config

import (
	"net"
	"strconv"
)

type APIOptions struct {
	OperatorContact string            `json:"operatorContact,omitempty"`
	NoticeText      string            `json:"noticeText,omitempty"`
	PrivacyText     string            `json:"privacyText,omitempty"`
	MiningText      string            `json:"miningText,omitempty"`
	DisclaimerText  string            `json:"disclaimerText,omitempty"`
	PublicHost      string            `json:"publicHost,omitempty"`
	PoolName        string            `json:"poolName,omitempty"`
	PoolLogo        string            `json:"poolLogo,omitempty"`
	Host            string            `json:"host"`
	Port            int               `json:"port"`
	TLS             *TLSServerOptions `json:"tls,omitempty"`

	AllowedOrigins []string `json:"allowedOrigins,omitempty"`
	// HashesPerDifficulty overrides the work one unit of share difficulty
	// represents when reporting hashrates. Leave unset to use the engine's
	// own definition.
	HashesPerDifficulty float64 `json:"hashesPerDifficulty,omitempty"`
}

func (api *APIOptions) Addr() string {
	return net.JoinHostPort(api.Host, strconv.Itoa(api.Port))
}
