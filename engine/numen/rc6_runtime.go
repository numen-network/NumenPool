package numen

import "github.com/numen-network/numen-pool/internal/numenpayout"

func matchesPayoutRuntime(rt runtimeIdentity, req numenpayout.Request) bool {
	return supportedRuntime(rt) && rt.SpecVersion == req.SpecVersion && rt.TransactionVersion == req.TransactionVersion
}

func supportedRuntime(rt runtimeIdentity) bool {
	return rt.SpecName == "numen-runtime" && numenpayout.SupportedPair(rt.SpecVersion, rt.TransactionVersion)
}
