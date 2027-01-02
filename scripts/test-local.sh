#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
missing=()
for exe in go cargo rustc cc python3 age age-keygen redis-server redis-cli redis-check-rdb;do
 command -v "$exe" >/dev/null || missing+=("$exe")
done
if (("${#missing[@]}"));then
 printf 'Missing: %s\n' "${missing[*]}"
 echo 'See LOCAL-TEST.md for WSL dependencies.'
 exit 1
fi
cargo clippy --version
if [[ $(ulimit -Sn) != unlimited ]] && (( $(ulimit -Sn)<11024 ));then ulimit -Sn 11024;fi
export GOWORK=off
bash test-all.sh
python3 scripts/test_local_launcher.py
if [[ ${NUMEN_UI_TESTS:-0} == 1 ]];then
 for suite in insights activity connected_miners dashboard;do python3 "scripts/test_${suite}_browser.py";done
fi
if [[ ${NUMEN_CHECK_RELEASE:-0} == 1 ]];then python3 scripts/release.py --check;fi
