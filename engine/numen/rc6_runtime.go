package numen

import "github.com/numen-network/numen-pool/internal/numenpayout"

// New runtime versions require signed fixture verification before enabling payouts.
func supportedRuntime(rt runtimeIdentity) bool {
	return rt.SpecName == "numen-runtime" && numenpayout.SupportsSigning(rt.SpecVersion, rt.TransactionVersion)
}

// verifiableRuntime also accepts earlier runtimes whose rewards and payouts are
// already recorded. It must never authorize signing or broadcasting.
func verifiableRuntime(rt runtimeIdentity) bool {
	return rt.SpecName == "numen-runtime" && numenpayout.SupportsVerification(rt.SpecVersion, rt.TransactionVersion)
}

// A transaction is only valid in the runtime whose versions it was signed for.
func executedBy(req numenpayout.Request, rt runtimeIdentity) bool {
	return verifiableRuntime(rt) && req.SpecVersion == rt.SpecVersion && req.TransactionVersion == rt.TransactionVersion
}
