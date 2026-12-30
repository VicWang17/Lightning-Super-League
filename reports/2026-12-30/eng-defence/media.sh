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
    LSL_MOVIE=$pos LSL_FULL=$full LSL_RESEARCH_DIR="$S" "$S/pitch.test" -test.run '^TestDefenceMovie$'
    for v in 18 19; do cp "$S/$v.json" "$S/$name$v.json"; done
done <<'EOF'
rebound 1,1390,154 1
sliding 1,8860,108 1
safe 1,5390,135 1
relief 1,5547,125 1
stand 1,1485,88 1
cycle 7,37610,235 1
duo 9,42815,80 0
defend 1,6587,80 0
assist 17,58163,80 0
rescue 1,1467,80 0
open 1,30844,80 0
EOF
cd ../frontend
./node_modules/.bin/vite --host 127.0.0.1 --port 28919 --strictPort > "$S/vite.log" 2>&1 & vp=$!
trap 'kill "$vp" 2>/dev/null || true' EXIT
for i in {1..100}; do
    kill -0 "$vp"
    if grep -q '127.0.0.1:28919' "$S/vite.log"; then break; fi
    sleep 0.1
done
grep -q '127.0.0.1:28919' "$S/vite.log"
cd "$S"
for cpu in 0 1; do
    LSL_CPU=$cpu node "$D/watch.mjs" . rebound19 sliding19 safe19 relief19 stand19 duo18 duo19 defend18 defend19 assist18 assist19 rescue18 rescue19 open18 open19 cycle19
done
ff=${FFMPEG:-ffmpeg}
node "$D/pair.mjs" . duo18 duo19 defend18 defend19 assist18 assist19 rescue18 rescue19
for name in duo defend assist rescue;do
"$ff" -loglevel error -y -framerate 20 -i "${name}18Video/%04d.png" -framerate 20 -i "${name}19Video/%04d.png" -filter_complex 'vstack=inputs=2' -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 -movflags +faststart "$name.mp4"
"$ff" -loglevel error -xerror -i "$name.mp4" -f null -
echo decoded "$name"
done
node "$D/pair.mjs" . rebound19 sliding19 safe19 relief19
for name in rebound19 sliding19 safe19 relief19;do
"$ff" -loglevel error -y -framerate 20 -i "${name}Video/%04d.png" -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 "$name.mp4"
echo "file '$name.mp4'" >>takes.txt
done
"$ff" -loglevel error -y -f concat -safe 0 -i takes.txt -c copy -movflags +faststart field.mp4
"$ff" -loglevel error -xerror -i field.mp4 -f null -
echo decoded field
node "$D/pair.mjs" . cycle19
"$ff" -loglevel error -y -framerate 20 -i cycle19Video/%04d.png -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 -movflags +faststart cycle.mp4
"$ff" -loglevel error -xerror -i cycle.mp4 -f null -
echo decoded cycle
