#!/usr/bin/env bash
# Isolated fixtures only. Never start or write a manager's world.
set -euo pipefail
: "${LSL_ROUND:?Pass an isolated 128-fixture file as an absolute path}"
[[ "$LSL_ROUND" == /* && -r "$LSL_ROUND" ]] || exit 2
D=$(cd "$(dirname "$0")" && pwd)
R="$D/../eng-recovery"
S=$(mktemp -d "${TMPDIR:-/tmp}/layers.XXXXXXXX")
echo "Research directory $S"
export GOMAXPROCS=4 LSL_CONFIRM=1
unset LSL_NEW_SEEDS LSL_REFERENCE LSL_SAMPLE LSL_PILOT LSL_LOCKED_ONLY LSL_SPACE_CONTESTS LSL_EXTRA LSL_OMIT
cd "$D/../../../match-engine/internal/pitch"
go test -c -o "$S/pitch.test" .
run_round() {
    mkdir -p "$S/$1"
    LSL_QA_OUT="$S/$1" LSL_RESEARCH_DIR="$S/$1" "$S/pitch.test" -test.timeout=30m -test.v -test.run "^Test($2)$"
}
LSL_REFERENCE=pitch/20 run_round before 'BoxReplay|CarryAudit|LayerAudit|RebuildAudit'
cmp "$R/replay.txt" "$S/before/replay.txt"
for name in carry rebuild; do gzip -dc "$R/$name.json.gz" | cmp - "$S/before/$name.json"; done
LSL_REFERENCE=pitch/20 LSL_NEW_SEEDS=1 run_round prior 'LayerAudit|CarryAudit'
gzip -dc "$R/fresh20carry.json.gz" | cmp - "$S/prior/carry.json"
LSL_NEW_SEEDS=1 run_round fresh 'CarryAudit|DefenceAudit|RebuildAudit|LayerAudit|LayerChains'
run_round next 'BoxReplay|CarryAudit|DefenceAudit|RebuildAudit|FinalAudit|KeeperAudit|RoundQualification|LayerAudit|LayerChains|LayerForks'
run_round repeat 'BoxReplay|KeeperAudit|MovingContactAndReach|SweptGeometry|ShotProjection|StyleChoices|FirstShotStyle|SpinFlight|SpaceActions'
cmp "$S/next/replay.txt" "$S/repeat/replay.txt"
cmp "$S/next/traces.json" "$S/repeat/traces.json"
cmp "$D/replay.txt" "$S/next/replay.txt"
cmp "$D/round.json" "$S/next/round.json"
run_round panel 'SpacePanel|FinishPanel|DuelWidth|PressValidation'
go test -count=1 -timeout=15m -v -run '^TestFirstTouchRound$' ../scorecard
cp "$D/loose.go.txt" "$S/wait_test.go"
python3 - "$S" <<'GOFILE'
import json,sys
from pathlib import Path
s=Path(sys.argv[1])
(s/'wait.json').write_text(json.dumps({'Replace':{str(Path.cwd()/'wait_test.go'):str(s/'wait_test.go')}}))
GOFILE
LSL_RESEARCH_DIR="$S/next" go test -count=1 -overlay "$S/wait.json" -v -run '^TestStillLoose$' .
python3 "$D/omit.py" "$S/omit"
dest="$S/reports/2026-12-30/eng-layers"
mkdir -p "$dest"
ln -s "$R" "$dest/../eng-recovery"
cp "$D/review.py" "$dest/"
python3 "$dest/review.py" "$S"
for csv in "$D"/*.csv; do cmp "$csv" "$dest/$(basename "$csv")"; done
echo "Matched reference CSVs"
