package engine

// BlockView is a sanitized, read-only chain observation. No payout or worker
// attribution is implied by a candidate or even a finalized block.
type BlockView struct {
	EffortPercent   *float64 `json:"effortPercent,omitempty"`
	LuckPercent     *float64 `json:"luckPercent,omitempty"`
	ID              string   `json:"id"`
	Height          uint64   `json:"height,omitempty"`
	Hash            string   `json:"hash,omitempty"`
	Status          string   `json:"status"`
	Submission      string   `json:"submission"`
	FoundAt         int64    `json:"foundAt"`
	UpdatedAt       int64    `json:"updatedAt"`
	FinalizedAt     int64    `json:"finalizedAt,omitempty"`
	Accounting      string   `json:"accounting,omitempty"`
	SubsidyAtomic   string   `json:"subsidyAtomic,omitempty"`
	NativeFeeAtomic string   `json:"nativeFeeAtomic,omitempty"`
	RewardMode      string   `json:"rewardMode,omitempty"`
	RewardAtomic    string   `json:"rewardAtomic,omitempty"`
	Evidence        string   `json:"rewardEvidence,omitempty"`
}

type BlockStats struct {
	Status               string      `json:"status"` // idle, checking, available, degraded
	ChainReady           bool        `json:"chainReady"`
	BestHeight           uint64      `json:"bestHeight,omitempty"`
	FinalizedHeight      uint64      `json:"finalizedHeight,omitempty"`
	UpdatedAt            int64       `json:"updatedAt,omitempty"`
	Candidates           int         `json:"candidates"`
	Pending              int         `json:"pending"`
	Canonical            int         `json:"canonical"`
	Finalized            int         `json:"finalized"`
	NotCanonical         int         `json:"notCanonical"`
	LastFinalizedFoundAt int64       `json:"lastFinalizedFoundAt,omitempty"`
	Blocks               []BlockView `json:"blocks"` // latest 100, no private journal details
}
