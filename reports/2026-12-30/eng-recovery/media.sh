#!/usr/bin/env bash
# Local only. Requires installed frontend dependencies and Playwright Chromium.
set -euo pipefail
: "${LSL_ROUND:?Pass the absolute path of the isolated round}"
D=$(cd "$(dirname "$0")" && pwd)
S=$(mktemp -d "${TMPDIR:-/tmp}/field.XXXXXXXX")
echo "Rendering in $S"
cd "$D/../../../match-engine"
go test -c -o "$S/pitch.test" ./internal/pitch
while read -r name pos full; do
    LSL_MOVIE=$pos LSL_FULL=$full LSL_RESEARCH_DIR="$S" "$S/pitch.test" -test.run '^TestRecoveryMovie$'
    for v in 19 20; do cp "$S/$v.json" "$S/$name$v.json"; done
done <<'EOF'
recheck 1,105,128 1
charge 1,26383,72 1
trip 1,27843,72 1
second 2,12892,81 1
assist 2,23563,80 0
defend 98,53775,80 0
risk 6,12253,80 0
leg 5,41218,80 0
chase 12,60398,80 0
EOF
cd ../frontend
./node_modules/.bin/vite --host 127.0.0.1 --port 28920 --strictPort > "$S/vite.log" 2>&1 & vp=$!
trap 'kill "$vp" 2>/dev/null || true' EXIT
for i in {1..100}; do
    kill -0 "$vp"
    if grep -q '127.0.0.1:28920' "$S/vite.log"; then break; fi
    sleep 0.1
done
grep -q '127.0.0.1:28920' "$S/vite.log"
cd "$S"
for cpu in 0 1; do
    LSL_CPU=$cpu node "$D/watch.mjs" . recheck20 charge20 trip20 second20 assist19 assist20 defend19 defend20 risk19 risk20 leg19 leg20 chase19 chase20
done
ff=${FFMPEG:-ffmpeg}
node "$D/pair.mjs" . assist19 assist20 defend19 defend20 risk19 risk20 leg19 leg20 chase19 chase20
for name in assist defend risk leg chase;do
"$ff" -loglevel error -y -framerate 20 -i "${name}19Video/%04d.png" -framerate 20 -i "${name}20Video/%04d.png" -filter_complex 'vstack=inputs=2' -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 -movflags +faststart "$name.mp4"
"$ff" -loglevel error -xerror -i "$name.mp4" -f null -
echo decoded "$name"
done
node "$D/pair.mjs" . recheck20 charge20 trip20 second20
: > takes.txt
for name in recheck20 charge20 trip20 second20;do
"$ff" -loglevel error -y -framerate 20 -i "${name}Video/%04d.png" -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 "$name.mp4"
echo "file '$name.mp4'" >>takes.txt
done
"$ff" -loglevel error -y -f concat -safe 0 -i takes.txt -c copy -movflags +faststart field.mp4
"$ff" -loglevel error -xerror -i field.mp4 -f null -
echo decoded field
