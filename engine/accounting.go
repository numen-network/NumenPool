package engine

// Accounting is read-only. Atomic amounts are decimal strings (NUMN has 18
// decimals); payment receipts are included only after matching chain finality.
type ProfitPeriod struct {
	Revenue  string `json:"revenueAtomic"`
	Expenses string `json:"expensesAtomic"`
	Net      string `json:"netAtomic,omitempty"`
	Complete bool   `json:"complete"`
}

type AccountingStats struct {
	ProfitLoss               map[string]ProfitPeriod `json:"profitLoss,omitempty"`
	DailyPayoutEnabled       bool                    `json:"dailyPayoutEnabled"`
	DailyMinimumPayoutAtomic string                  `json:"dailyMinimumPayoutAtomic,omitempty"`
	DailyPayoutHourUTC       int                     `json:"dailyPayoutHourUTC"`
	Commission24             string                  `json:"commission24hAtomic,omitempty"`
	Commission7              string                  `json:"commission7dAtomic,omitempty"`
	Commission30             string                  `json:"commission30dAtomic,omitempty"`
	HistoricalDifference     string                  `json:"historicalDifferenceAtomic,omitempty"`
	RemainingFeeReviews      int                     `json:"remainingFeeReviews"`
	RuntimeChangedAt         int64                   `json:"runtimeChangedAt,omitempty"`
	MetadataChangedAt        int64                   `json:"metadataChangedAt,omitempty"`
	ProbeStale               bool                    `json:"probeStale"`
	PayoutActualFeeAtomic    string                  `json:"payoutActualFeeAtomic,omitempty"`
	PayoutFeeKnownBatches    int                     `json:"payoutFeeKnownBatches"`
	PayoutFeeMissingBatches  int                     `json:"payoutFeeMissingBatches"`
	PoolFeeAtomic            string                  `json:"poolFeeAtomic,omitempty"`
	SoloFeeAtomic            string                  `json:"soloFeeAtomic,omitempty"`
	UnclassifiedFeeAtomic    string                  `json:"unclassifiedFeeAtomic,omitempty"`
	RuntimeProbeStage        string                  `json:"runtimeProbeStage,omitempty"`
	PayoutSchemaStatus       string                  `json:"payoutSchemaStatus,omitempty"`
	SampleNativeFeeAtomic    string                  `json:"sampleNativeFeeAtomic,omitempty"`
	SampleFeeReview          int                     `json:"sampleFeeReview"`
	PayoutCallReady          bool                    `json:"payoutCallReady"`
	SubsidyAtomic            string                  `json:"subsidyAtomic"`
	NativeFeeAtomic          string                  `json:"nativeFeeAtomic"`
	FeeReviewEvents          int                     `json:"feeReviewEvents"`
	PayoutStatus             string                  `json:"payoutStatus"`
	PendingPaymentAtomic     string                  `json:"pendingPaymentAtomic"`
	OutstandingAtomic        string                  `json:"outstandingAtomic"`
	SelfCreditAtomic         string                  `json:"selfCreditAtomic"`
	FinalizedPayments        int                     `json:"finalizedPayments"`
	PendingPaymentBatches    int                     `json:"pendingPaymentBatches"`

	Status                    string `json:"status"`
	Mode                      string `json:"mode"`
	FeeBPS                    uint32 `json:"feeBps"`
	POOLMultiplier            uint32 `json:"poolMultiplier"`
	MinimumPayoutAtomic       string `json:"minimumPayoutAtomic"`
	AccountedBlocks           int    `json:"accountedBlocks"`
	ReviewBlocks              int    `json:"reviewBlocks"`
	PendingBlocks             int    `json:"pendingBlocks"`
	RewardAtomic              string `json:"rewardAtomic"`
	FeeAtomic                 string `json:"feeAtomic"`
	AllocatedAtomic           string `json:"allocatedAtomic"`
	EligibleAtomic            string `json:"eligibleAtomic"`
	EligibleMiners            int    `json:"eligibleMiners"`
	PaidAtomic                string `json:"paidAtomic"`
	RuntimeStatus             string `json:"runtimeStatus"`
	RuntimeTransactionVersion uint32 `json:"runtimeTransactionVersion,omitempty"`
	RuntimeSpecVersion        uint32 `json:"runtimeSpecVersion,omitempty"`
	MetadataVersion           byte   `json:"metadataVersion,omitempty"`
	SampleHeight              uint64 `json:"sampleHeight,omitempty"`
	SampleRewardAtomic        string `json:"sampleRewardAtomic,omitempty"`
	RuntimeCheckedAt          int64  `json:"runtimeCheckedAt,omitempty"`
	AutoPaymentEnabled        bool   `json:"autoPaymentEnabled"`
	UpdatedAt                 int64  `json:"updatedAt,omitempty"`
}
type PaymentView struct {
	PaidAt       int64  `json:"paidAt,omitempty"`
	RewardMode   string `json:"rewardMode,omitempty"`
	AmountAtomic string `json:"amountAtomic"`
	TxHash       string `json:"txHash"`
	BlockHash    string `json:"blockHash"`
	Height       uint64 `json:"height"`
}
type MinerAccounting struct {
	DailyPayoutEnabled       bool        `json:"dailyPayoutEnabled"`
	DailyMinimumPayoutAtomic string      `json:"dailyMinimumPayoutAtomic,omitempty"`
	DailyPayoutHourUTC       int         `json:"dailyPayoutHourUTC"`
	PoolUnpaid               string      `json:"poolUnpaidAtomic,omitempty"`
	SoloUnpaid               string      `json:"soloUnpaidAtomic,omitempty"`
	Daily                    []DayIncome `json:"dailyUTC,omitempty"`
	FoundHeights             []uint64    `json:"foundHeights"`
	MinimumPayoutAtomic      string      `json:"minimumPayoutAtomic,omitempty"`
	OutstandingAtomic        string      `json:"outstandingAtomic"`
	PendingAtomic            string      `json:"pendingAtomic"`
	SelfCreditAtomic         string      `json:"selfCreditAtomic"`

	Address         string        `json:"address"`
	Status          string        `json:"status"`
	AccountedAtomic string        `json:"accountedAtomic"`
	EligibleAtomic  string        `json:"eligibleAtomic"`
	PaidAtomic      string        `json:"paidAtomic"`
	Blocks          int           `json:"blocks"`
	Payments        []PaymentView `json:"payments"`
}

// PublicPayout shows chain-finalized transfers without exposing a miner index.
type PublicPayout struct {
	Recipient string `json:"recipient"`
	PaymentView
}

type DayIncome struct {
	Day   string `json:"day"`
	Pool  string `json:"poolAtomic"`
	Solo  string `json:"soloAtomic"`
	Other string `json:"otherAtomic"`
}
