package config

// POOL payment rounds are fixed at ten minutes from service startup.
const NumenPoolPayoutIntervalSeconds = 600

// NumenOptions configures PoScan and the native payout service.
type NumenOptions struct {
	MaxConnections    int                     `json:"maxConnections,omitempty"`
	MaxPerIP          int                     `json:"maxPerIP,omitempty"`
	RequestsPerSecond int                     `json:"requestsPerSecond,omitempty"`
	ListenHost        string                  `json:"listenHost"`
	NodeRPC           string                  `json:"nodeRpc"`
	GenesisHash       string                  `json:"genesisHash"`
	Verifier          string                  `json:"verifier"`
	Journal           string                  `json:"journal"`
	VerifierWorkers   int                     `json:"verifierWorkers"`
	Payouts           *NumenPayoutOptions     `json:"payouts,omitempty"`
	Accounting        *NumenAccountingOptions `json:"accounting,omitempty"`
}

// NumenAccountingOptions controls the preview ledger, not coin transfers.
// Each journal has a fixed distribution policy, so a restart cannot silently
// change how previously accepted shares are allocated.
type NumenAccountingOptions struct {
	VersionedFees       bool              `json:"versionedFees,omitempty"`
	MinerMinimums       map[string]string `json:"minerMinimums,omitempty"`
	Mode                string            `json:"mode"`
	SoloFeeBPS          *uint32           `json:"soloFeeBps,omitempty"`
	FeeBPS              uint32            `json:"feeBps"`
	POOLMultiplier      uint32            `json:"poolMultiplier"`
	MinimumPayoutAtomic string            `json:"minimumPayoutAtomic"`
}

// Native Numen payout configuration.
// Activation is explicit; the signer key is never part of pool configuration.
type NumenPayoutOptions struct {
	DailyPayoutEnabled       bool   `json:"dailyPayoutEnabled,omitempty"`
	DailyMinimumPayoutAtomic string `json:"dailyMinimumPayoutAtomic,omitempty"`
	Enabled                  bool   `json:"enabled"`
	ConfirmGenesis           string `json:"confirmGenesis"`
	SignerSocket             string `json:"signerSocket"`
	MaxBatchRecipients       int    `json:"maxBatchRecipients"`
	MaxBatchAtomic           string `json:"maxBatchAtomic"`
	DailySignAtomic          string `json:"dailySignAtomic,omitempty"`
	MaxFeeAtomic             string `json:"maxFeeAtomic"`
	ReserveAtomic            string `json:"reserveAtomic"`
	IntervalSeconds          int    `json:"intervalSeconds"` // legacy setting; effective interval is fixed
}
