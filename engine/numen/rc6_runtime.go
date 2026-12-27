package numen

import "github.com/numen-network/numen-pool/internal/numenpayout"

// New runtime versions require signed fixture verification before enabling payouts.
func supportedRuntime(rt runtimeIdentity) bool {
	return rt.SpecName == "numen-runtime" && rt.SpecVersion == numenpayout.SpecVersion && rt.TransactionVersion == numenpayout.TransactionVersion
}
