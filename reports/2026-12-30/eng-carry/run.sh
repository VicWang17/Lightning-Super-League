#!/usr/bin/env bash
# Requires an isolated locked fixture list. No DB or game world startup.
set -euo pipefail
: "${LSL_ROUND:?Set LSL_ROUND to the absolute path of an isolated 128-fixture round}"
[[ "$LSL_ROUND" == /* && -r "$LSL_ROUND" ]] || exit 2
D=$(cd "$(dirname "$0")" && pwd)
S=$(mktemp -d "${TMPDIR:-/tmp}/carry.XXXXXXXX")
echo "Research directory $S"
cd "$D/../../../match-engine"
export GOMAXPROCS=4 LSL_CONFIRM=1
unset LSL_NEW_SEEDS LSL_REFERENCE LSL_SAMPLE LSL_PILOT LSL_LOCKED_ONLY LSL_SPACE_CONTESTS LSL_EXTRA
run_round() {
    mkdir -p "$S/$1"
    LSL_QA_OUT="$S/$1" LSL_RESEARCH_DIR="$S/$1" go test -count=1 -timeout=30m -v -run "^Test($2)$" ./internal/pitch
}
LSL_REFERENCE=pitch/17 run_round pre 'CarryAudit|FinalAudit|BoxReplay'
LSL_REFERENCE=pitch/17 LSL_NEW_SEEDS=1 run_round fresh17 CarryAudit
LSL_NEW_SEEDS=1 run_round fresh18 'CarryAudit|StrideCensus'
LSL_SPACE_CONTESTS=3 run_round final 'CarryAudit|RoundQualification|StrideCensus|BoxReplay|SpaceActions|FinalAudit|KeeperAudit|LineAudit|RelayContests|StyleChoices|FirstShotStyle|SweptGeometry|MovingContactAndReach|SpinFlight|ShotProjection|CarryForks'
run_round fix 'KeeperAudit|BoxReplay'
cmp "$S/final/replay.txt" "$S/fix/replay.txt"
cmp "$S/final/traces.json" "$S/fix/traces.json"
run_round matrix5 'SpacePanel|FinishPanel|DuelWidth|PressValidation'
go test -count=1 -v -timeout=15m -run '^TestFirstTouchRound$' ./internal/scorecard
python3 "$D/omit.py" "$S/parts"
python3 "$D/decisions.py" "$S/probe"
python3 "$D/origin.py" "$S/split"
dest="$S/reports/2026-12-30/eng-carry"
mkdir -p "$dest"
ln -s "$D/../eng-stride" "$dest/../eng-stride"
cp "$D"/{review.py,full.json.gz,pilot1.json.gz,plant.json.gz,leg.json.gz,both.json.gz} "$dest/"
python3 "$dest/review.py" "$S"
for csv in "$D"/*.csv; do cmp "$csv" "$dest/$(basename "$csv")"; done
echo "Matched reference CSVs"
