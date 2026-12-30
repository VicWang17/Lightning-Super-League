#!/usr/bin/env bash
# Use an isolated, read-only 128-fixture round. No services or database required.
set -euo pipefail
: "${LSL_ROUND:?Set LSL_ROUND to the absolute path of an isolated 128-fixture round}"
[[ "$LSL_ROUND" == /* && -r "$LSL_ROUND" ]] || exit 2
D=$(cd "$(dirname "$0")" && pwd)
S=$(mktemp -d "${TMPDIR:-/tmp}/stride.XXXXXXXX")
printf 'Research output in %s\n' "$S"
cd "$D/../../../match-engine"
export GOMAXPROCS=4 LSL_CONFIRM=1
unset LSL_NEW_SEEDS LSL_REFERENCE LSL_SAMPLE LSL_PILOT LSL_LOCKED_ONLY
run_round() {
    mkdir -p "$S/$1"
    LSL_QA_OUT="$S/$1" LSL_RESEARCH_DIR="$S/$1" go test -count=1 -timeout=30m -v -run "^Test($2)$" ./internal/pitch
}
for v in 15 16; do
    LSL_REFERENCE="pitch/$v" run_round "v$v" StrideCensus
done
LSL_NEW_SEEDS=1 LSL_REFERENCE=pitch/16 run_round fresh16 StrideCensus
LSL_NEW_SEEDS=1 run_round fresh17 StrideCensus
LSL_SPACE_CONTESTS=2 run_round audit 'StrideCensus|StrideForks|StrideCounters|SpaceActions|RoundQualification|FinalAudit|LineAudit|RelayContests|KeeperAudit|BoxReplay|FirstShotStyle|StyleChoices|SweptGeometry|MovingContactAndReach'
run_round confirm BoxReplay
cmp "$S/audit/replay.txt" "$S/confirm/replay.txt"
run_round matrix17 'SpacePanel|FinishPanel|DuelWidth|PressValidation'
go test -count=1 -timeout=15m -v -run '^TestFirstTouchRound$' ./internal/scorecard
python3 "$D/isolate.py" "$S/omit"
# Recompute outside the archived evidence, keeping sibling baselines available.
mkdir -p "$S/reports/2026-12-30/eng-stride"
ln -s "$D/../../2026-12-29" "$S/reports/2026-12-29"
dest="$S/reports/2026-12-30/eng-stride"
cp "$D"/{review.py,first.json.gz,preKeeper.json.gz,early.json.gz,earlyWindows.json.gz,earlyForks.json.gz} "$dest/"
python3 "$dest/review.py" "$S"
for csv in "$D"/*.csv; do cmp "$csv" "$dest/$(basename "$csv")"; done
echo "Matched reference CSVs"
