> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

Beta 24: accounting API and admin display expose actual finalized payout fees from receipt events. Includes recovered payouts, excludes estimates and pending batches. Missing evidence is counted separately. No balance or commission mutation. Receipt files are scanned on each accounting request; large histories may need caching/indexing. Full Go build and live tests not performed.
