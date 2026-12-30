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
    LSL_MOVIE=$pos LSL_FULL=$full LSL_RESEARCH_DIR="$S" "$S/pitch.test" -test.run '^TestLayerMovie$'
    for v in 20 21; do cp "$S/$v.json" "$S/$name$v.json"; done
done <<'EOF'
twice 17,15694,99 1
quick 5,1975,82 1
recover 1,1630,76 1
busy 13,62941,80 0
shield 25,58991,80 0
risk 18,53883,80 0
line 3,28193,80 0
turnb 1,62137,80 0
lega 99,30621,80 0
EOF
cd ../frontend
./node_modules/.bin/vite --host 127.0.0.1 --port 28921 --strictPort > "$S/vite.log" 2>&1 & vp=$!
trap 'kill "$vp" 2>/dev/null || true' EXIT
for i in {1..600}; do
    kill -0 "$vp"
    if curl -sf --max-time 1 http://127.0.0.1:28921/@vite/client >/dev/null; then break; fi
    sleep 0.1
done
curl -sf --max-time 1 http://127.0.0.1:28921/@vite/client >/dev/null
cd "$S"
for cpu in 0 1; do
    LSL_CPU=$cpu node "$D/watch.mjs" . twice21 quick21 recover21 busy20 busy21 shield20 shield21 risk20 risk21 line20 line21 turnb20 turnb21 lega20 lega21
done
ff=${FFMPEG:-ffmpeg}
node "$D/pair.mjs" . busy20 busy21 shield20 shield21 risk20 risk21 line20 line21 turnb20 turnb21 lega20 lega21
for name in busy shield risk line turnb lega;do
"$ff" -loglevel error -y -framerate 20 -i "${name}20Video/%04d.png" -framerate 20 -i "${name}21Video/%04d.png" -filter_complex 'vstack=inputs=2' -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 -movflags +faststart "$name.mp4"
"$ff" -loglevel error -xerror -i "$name.mp4" -f null -
echo decoded "$name"
done
node "$D/pair.mjs" . twice21 quick21 recover21
: > takes.txt
for name in twice21 quick21 recover21;do
"$ff" -loglevel error -y -framerate 20 -i "${name}Video/%04d.png" -c:v libx264 -pix_fmt yuv420p -threads 3 -crf 16 "$name.mp4"
echo "file '$name.mp4'" >>takes.txt
done
"$ff" -loglevel error -y -f concat -safe 0 -i takes.txt -c copy -movflags +faststart field.mp4
"$ff" -loglevel error -xerror -i field.mp4 -f null -
echo decoded field
