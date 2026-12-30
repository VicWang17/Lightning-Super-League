#!/usr/bin/env bash
# Isolated fixtures only. Never start or write a manager's world.
set -euo pipefail
: "${LSL_ROUND:?Pass an isolated 128-fixture file as an absolute path}"
[[ "$LSL_ROUND" == /* && -r "$LSL_ROUND" ]] || exit 2
D=$(cd "$(dirname "$0")" && pwd)
R="$D/../eng-carry"
S=$(mktemp -d "${TMPDIR:-/tmp}/defence.XXXXXXXX")
echo "Research directory $S"
export GOMAXPROCS=4 LSL_CONFIRM=1
unset LSL_NEW_SEEDS LSL_REFERENCE LSL_SAMPLE LSL_PILOT LSL_LOCKED_ONLY LSL_SPACE_CONTESTS LSL_EXTRA LSL_OMIT
cd "$D/../../../match-engine/internal/pitch"
go test -c -o "$S/pitch.test" .
run_round() {
    mkdir -p "$S/$1"
    LSL_QA_OUT="$S/$1" LSL_RESEARCH_DIR="$S/$1" "$S/pitch.test" -test.timeout=30m -test.v -test.run "^Test($2)$"
}
LSL_REFERENCE=pitch/18 run_round pre 'DefenceAudit|CarryAudit|BoxReplay|FinalAudit'
cmp "$R/replay.txt" "$S/pre/replay.txt"
gzip -dc "$R/new.json.gz" | cmp - "$S/pre/carry.json"
gzip -dc "$R/zones.json.gz" | cmp - "$S/pre/zones.json"
LSL_REFERENCE=pitch/18 LSL_NEW_SEEDS=1 run_round fresh18 'CarryAudit|DefenceAudit'
LSL_NEW_SEEDS=1 run_round extraFinal 'CarryAudit|DefenceAudit'
LSL_SPACE_CONTESTS=4 run_round done 'CarryAudit|DefenceAudit|DefenceForks|RoundQualification|KeeperAudit|FinalAudit|BoxReplay|RelayContests|SpaceActions|StyleChoices|FirstShotStyle|SpinFlight|ShotProjection|SweptGeometry|MovingContactAndReach'
run_round repeatFinal 'BoxReplay|KeeperAudit'
cmp "$S/done/replay.txt" "$S/repeatFinal/replay.txt"
cmp "$S/done/traces.json" "$S/repeatFinal/traces.json"
cmp "$D/replay.txt" "$S/done/replay.txt"
cmp "$D/round.json" "$S/done/round.json"
run_round panelFinal 'SpacePanel|FinishPanel|DuelWidth|PressValidation'
go test -count=1 -timeout=15m -v -run '^TestFirstTouchRound$' ../scorecard
python3 "$D/decisions.py" "$S/choiceFinal"
python3 "$D/omit.py" "$S/cuts19"
python3 "$D/cycles.py" "$S"
python3 "$D/route.py" "$S/route"
python3 "$D/risk.py" "$S/risk"
dest="$S/reports/2026-12-30/eng-defence"
mkdir -p "$dest"
ln -s "$R" "$dest/../eng-carry"
cp "$D/review.py" "$dest/"
cp "$S/route/route.csv" "$S/risk/risk.csv" "$dest/"
python3 "$dest/review.py" "$S"
for csv in "$D"/*.csv; do cmp "$csv" "$dest/$(basename "$csv")"; done
echo "Matched reference CSVs"
