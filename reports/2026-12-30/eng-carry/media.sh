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
    LSL_MOVIE=$pos LSL_FULL=$full LSL_RESEARCH_DIR="$S" "$S/pitch.test" -test.run '^TestCarryMovie$'
    for v in 17 18; do cp "$S/$v.json" "$S/$name$v.json"; done
done <<'EOF'
burst 1,3339,100 1
caught 1,6630,80 1
long 4,3545,96 1
mid 4,4745,95 1
net 12,42458,102 1
spill 1,6550,90 1
chase 1,29427,80 0
screen 1,36977,80 0
turn 1,20005,80 0
attack 3,1578,80 0
lost 1,38543,80 0
read 2,40839,80 0
EOF
cd ../frontend
./node_modules/.bin/vite --host 127.0.0.1 --port 28918 --strictPort > "$S/vite.log" 2>&1 & vp=$!
trap 'kill "$vp" 2>/dev/null || true' EXIT
for i in {1..100}; do
    kill -0 "$vp"
    if grep -q '127.0.0.1:28918' "$S/vite.log"; then break; fi
    sleep 0.1
done
grep -q '127.0.0.1:28918' "$S/vite.log"
cd "$S"
for cpu in 0 1; do
    LSL_CPU=$cpu node "$D/watch.mjs" . burst18 caught18 long18 mid18 net18 spill18 chase17 chase18 screen17 screen18 turn17 turn18 lost17 lost18 read17 read18 attack17 attack18
done
ff=${FFMPEG:-ffmpeg}
node "$D/pair.mjs" . turn17 turn18 attack17 attack18 lost17 lost18 read17 read18
for name in turn attack lost read;do
"$ff" -loglevel error -y -framerate 20 -i "${name}17Video/%04d.png" -framerate 20 -i "${name}18Video/%04d.png" -filter_complex 'vstack=inputs=2' -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 -movflags +faststart "$name.mp4"
"$ff" -loglevel error -xerror -i "$name.mp4" -f null -
echo decoded "$name"
done
node "$D/pair.mjs" . burst18 caught18 spill18 mid18 net18
for name in burst18 caught18 spill18 mid18 net18;do
 "$ff" -loglevel error -y -framerate 20 -i "${name}Video/%04d.png" -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 "$name.mp4";echo "file '$name.mp4'" >>take6.txt
done
"$ff" -loglevel error -y -f concat -safe 0 -i take6.txt -c copy -movflags +faststart "field.mp4"
"$ff" -loglevel error -xerror -i "field.mp4" -f null -;echo "decoded field"
