# RC7 development candidate

Based on the supplied RC6 source. Existing PoScan, payout protocol and bound job difficulty semantics retained. RC6 test report is historical, not evidence of RC7 success.

Changes: local TCP preflight, configurable 100–25,000 local sessions, descriptor and ephemeral range checks, repeated notify rounds, observed completion percentiles (not network RTT), Go heap/goroutine snapshots, canonical subprocess pressure test with 1/2/4/8 workers, legacy VarDiff seconds correction and tests, signer budget invalid input/persistence tests.

Run on WSL NAT or native Linux: `ulimit -n 65535; bash test-all.sh`. Default load sizes include 25,000. To run a smaller diagnostic use `NUMEN_LOAD_SIZES=100,500,1000,5000 bash scripts/load-test.sh`. For repeated broadcasts use `NUMEN_LOAD_SIZES=5000 NUMEN_LOAD_ROUNDS=100 NUMEN_LOAD_TIMEOUT=30m bash scripts/load-test.sh`. This is not a timed 24-hour soak. No kernel settings are changed. Port capacity check is necessary but not sufficient (reserved ports, TIME_WAIT and other users can reduce availability).

Remaining: full RC7 execution with Go 1.24.1 and Rust dependencies, real share throughput including accounting, production CPU/RAM measurements, reconnect and long-duration soak, miner compatibility and mainnet block/payout tests. No production readiness claim. Build environment lacked Go dependencies and network access; shell syntax and local TCP preflight checked.
