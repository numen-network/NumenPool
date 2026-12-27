package config

type PortOptions struct {
	// Numen accepts Stratum over TCP or TLS.
	Protocol   string            `json:"protocol,omitempty"`
	RewardMode string            `json:"rewardMode,omitempty"`
	Diff       float64           `json:"diff"`
	VarDiff    *VarDiffOptions   `json:"varDiff"`
	TLS        *TLSServerOptions `json:"tls"`
}
