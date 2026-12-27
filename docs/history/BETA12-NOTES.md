# Beta 12 — Block Luck

Finalized blocks with measured effort expose `luckPercent` via the existing blocks API and the dashboard. Luck = 10000 / effortPercent. Unknown or invalid effort yields no luck field. This is inverse realized effort, not a probability or prediction. POOL and SOLO inherit the existing effort round separation. No payment logic changes. Beta 11 journal limits and first-round exclusions remain.
