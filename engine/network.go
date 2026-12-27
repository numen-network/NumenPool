package engine

// NetworkStats reports a cached chain sample. A stale sample is the last
// successful result, not a claim that the node is currently synchronized.
type NetworkStats struct {
	Status           string  `json:"status"`
	Difficulty       string  `json:"difficulty,omitempty"`
	Hashrate         float64 `json:"hashrate,omitempty"`
	HashrateUnit     string  `json:"hashrateUnit"`
	AverageBlockTime float64 `json:"averageBlockTime,omitempty"`
	FinalizedHeight  uint64  `json:"finalizedHeight,omitempty"`
	SampleBlocks     uint64  `json:"sampleBlocks,omitempty"`
	UpdatedAt        int64   `json:"updatedAt,omitempty"`
}
