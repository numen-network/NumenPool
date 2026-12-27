package types

type ErrorWrap int

const (
	ErrJobNotFound              ErrorWrap = 20
	ErrIncorrectExtraNonce2Size ErrorWrap = 21
	ErrIncorrectNTimeSize       ErrorWrap = 22
	ErrNTimeOutOfRange          ErrorWrap = 23
	ErrIncorrectNonceSize       ErrorWrap = 24
	ErrDuplicateShare           ErrorWrap = 25
	ErrLowDiffShare             ErrorWrap = 26
	ErrInvalidWork              ErrorWrap = 27
	ErrVerifierUnavailable      ErrorWrap = 28
	ErrWorkerMismatch           ErrorWrap = 29
	ErrStaleJob                 ErrorWrap = 30
	ErrNodeUnavailable          ErrorWrap = 31
)

var codeToErrMap = map[int]string{
	10: "you are banned by pool",
	20: "job not found",
	21: "incorrect size of extranonce2",
	22: "incorrect size of ntime",
	23: "ntime out of range",
	24: "incorrect size of nonce",
	25: "duplicate share",
	26: "low difficulty share",
	27: "invalid PoScan work",
	28: "verification temporarily unavailable",
	29: "worker mismatch",
	30: "stale job (chain head changed)",
	31: "node mining RPC temporarily unavailable",
}

func (err ErrorWrap) String() string {
	return codeToErrMap[int(err)]
}
