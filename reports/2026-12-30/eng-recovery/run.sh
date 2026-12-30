#!/usr/bin/env bash
# Isolated fixtures only. Never start or write a manager's world.
set -euo pipefail
: "${LSL_ROUND:?Pass an isolated 128-fixture file as an absolute path}"
[[ "$LSL_ROUND" == /* && -r "$LSL_ROUND" ]] || exit 2
D=$(cd "$(dirname "$0")" && pwd)
R="$D/../eng-defence"
S=$(mktemp -d "${TMPDIR:-/tmp}/recovery.XXXXXXXX")
echo "Research directory $S"
export GOMAXPROCS=4 LSL_CONFIRM=1
unset LSL_NEW_SEEDS LSL_REFERENCE LSL_SAMPLE LSL_PILOT LSL_LOCKED_ONLY LSL_SPACE_CONTESTS LSL_EXTRA LSL_OMIT
cd "$D/../../../match-engine/internal/pitch"
go test -c -o "$S/pitch.test" .
run_round() {
    mkdir -p "$S/$1"
    LSL_QA_OUT="$S/$1" LSL_RESEARCH_DIR="$S/$1" "$S/pitch.test" -test.timeout=30m -test.v -test.run "^Test($2)$"
}
LSL_REFERENCE=pitch/19 run_round before 'DefenceAudit|CarryAudit|BoxReplay|RebuildAudit'
cmp "$R/replay.txt" "$S/before/replay.txt"
for name in carry defence; do gzip -dc "$R/$name.json.gz" | cmp - "$S/before/$name.json"; done
LSL_REFERENCE=pitch/19 LSL_NEW_SEEDS=1 run_round prior 'CarryAudit|DefenceAudit|RebuildAudit'
LSL_NEW_SEEDS=1 run_round holdout 'CarryAudit|DefenceAudit|RebuildAudit'
run_round next 'BoxReplay|CarryAudit|DefenceAudit|RebuildAudit|FinalAudit|KeeperAudit|RoundQualification'
run_round deeper 'BoxReplay|RebuildForks|KeeperAudit|RelayContests|SpaceActions|StyleChoices|FirstShotStyle|SpinFlight|ShotProjection|SweptGeometry|MovingContactAndReach'
cmp "$S/next/replay.txt" "$S/deeper/replay.txt"
cmp "$S/next/traces.json" "$S/deeper/traces.json"
cmp "$D/replay.txt" "$S/next/replay.txt"
cmp "$D/round.json" "$S/next/round.json"
run_round panel 'SpacePanel|FinishPanel|DuelWidth|PressValidation'
go test -count=1 -timeout=15m -v -run '^TestFirstTouchRound$' ../scorecard
# Follow the already awarded spot-kick to the period boundary.
python3 - "$D" "$S" <<'PYCODE'
import json,sys
from pathlib import Path
d,work=map(Path,sys.argv[1:])
(work/'end_test.go').write_bytes((d/'period.go.txt').read_bytes())
(work/'end.json').write_text(json.dumps({'Replace':{str(Path.cwd()/'end_test.go'):str(work/'end_test.go')}}))
PYCODE
go test -overlay "$S/end.json" -count=1 -v -run '^TestLastPenalty$' .
python3 "$D/omit.py" "$S/omit"

python3 "$D/omit.py" "$S/detail" --race
dest="$S/reports/2026-12-30/eng-recovery"
mkdir -p "$dest"
ln -s "$R" "$dest/../eng-defence"
cp "$D/review.py" "$dest/"
python3 "$dest/review.py" "$S"
for csv in "$D"/*.csv; do cmp "$csv" "$dest/$(basename "$csv")"; done
echo "Matched reference CSVs"
