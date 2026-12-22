#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

export GOTOOLCHAIN="${OPENPASTE_GOTOOLCHAIN:-go1.27.4}"
export CGO_ENABLED=0

usage() {
  cat <<'EOF'
Usage: scripts/benchmark.sh [options]

Runs OpenPaste M6 performance and offline gates against a fresh 10,000-item DB
and persists the full stdout report to <out-dir>/report.txt.

Options:
  --out-dir <dir>   Directory for persisted report.txt
                    (default: /tmp/openpaste-verify-artifacts/m6-benchmark)
  -h, --help        Show this help
EOF
}

REPORT_DIR="/tmp/openpaste-verify-artifacts/m6-benchmark"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --out-dir)
      REPORT_DIR="${2:?--out-dir requires a value}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

mkdir -p "$REPORT_DIR"
REPORT_DIR_ABS="$(cd "$REPORT_DIR" && pwd)"
REPORT_FILE="${REPORT_DIR_ABS}/report.txt"

CONTROL="$ROOT_DIR/.cursor/skills/verify-openpaste/scripts/control-openpaste"
TS="$(date +%Y%m%d-%H%M%S)-$$"
BENCH_TMP="/tmp/openpaste-bench-${TS}"
DATA_DIR="${BENCH_TMP}/data"
ARTIFACTS_DIR="${BENCH_TMP}/artifacts"
RUN_ID="bench-10k"
LAUNCHED=0
RELEASE_PID=""

stop_release_pid() {
  if [[ -z "${RELEASE_PID:-}" ]]; then
    return 0
  fi
  if kill -0 "$RELEASE_PID" 2>/dev/null; then
    kill -TERM "$RELEASE_PID" 2>/dev/null || true
    local tries=0
    while (( tries < 50 )); do
      if ! kill -0 "$RELEASE_PID" 2>/dev/null; then
        break
      fi
      sleep 0.1
      tries=$((tries + 1))
    done
    if kill -0 "$RELEASE_PID" 2>/dev/null; then
      kill -KILL "$RELEASE_PID" 2>/dev/null || true
    fi
  fi
  wait "$RELEASE_PID" 2>/dev/null || true
  RELEASE_PID=""
}

cleanup() {
  local rc=$?
  set +e
  stop_release_pid
  if [[ "$LAUNCHED" -eq 1 ]]; then
    "$CONTROL" cleanup --run-id "$RUN_ID" >/dev/null 2>&1 || true
    LAUNCHED=0
  fi
  rm -rf "$BENCH_TMP" "/tmp/openpaste-verify-artifacts/${RUN_ID}" >/dev/null 2>&1 || true
  exit "$rc"
}

run_benchmark() {
trap cleanup EXIT INT TERM

mkdir -p "$DATA_DIR" "$ARTIFACTS_DIR"

OS_NAME="$(uname -s)"
ARCH_NAME="$(uname -m)"
if [[ "$OS_NAME" == "Darwin" ]]; then
  OS_VERSION="$(sw_vers -productName) $(sw_vers -productVersion) ($(uname -r))"
  CPU_CORES="$(sysctl -n hw.ncpu)"
else
  OS_VERSION="$(uname -srm)"
  CPU_CORES="$(nproc 2>/dev/null || echo unknown)"
fi
UPTIME_LINE="$(uptime)"
GO_VER="$(go version)"
GIT_SHA="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
GIT_DIRTY="$(git status --porcelain 2>/dev/null | wc -l | tr -d ' ')"

echo "================================================================"
echo "OpenPaste M6 Benchmark & Verification Gate"
echo "================================================================"
echo "Timestamp     : $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "OS            : ${OS_VERSION}"
echo "Arch / Cores  : ${ARCH_NAME} / ${CPU_CORES} cores"
echo "Load average  : ${UPTIME_LINE}"
echo "Go toolchain  : ${GO_VER} (CGO_ENABLED=${CGO_ENABLED})"
echo "Git revision  : ${GIT_SHA} (uncommitted paths: ${GIT_DIRTY})"
echo "Report file   : ${REPORT_FILE}"
echo "Gates         : FTS5 10k p50 <= 100 ms | Summon 10k p50 <= 150 ms (7 runs) | Idle RSS <= 150 MB (e2e + release) | Offline HTTP & sockets = 0"
echo "================================================================"

echo ""
echo "[Step 1/4] 10,000-item CJK+EN FTS5 search latency gate (internal/storage)"
go test -count=1 -v -run '^TestSearchClips10kPerformanceGate$' ./internal/storage

echo ""
echo "[Step 2/4] Seeding fresh isolated 10,000-item database into ${DATA_DIR}"
SEED_OUT="$(go run ./scripts/seed_10k.go --data-dir "$DATA_DIR" --count 10000)"
echo "$SEED_OUT"

echo ""
echo "[Step 3/4] Live 10,000-item panel summon latency (1 warmup + 7 runs), rendered card check & idle RSS"
if [[ ! -x "$CONTROL" ]]; then
  echo "error: verification harness not found or not executable: $CONTROL" >&2
  exit 1
fi

"$CONTROL" cleanup --run-id "$RUN_ID" >/dev/null 2>&1 || true

LAUNCH_JSON="$("$CONTROL" launch --run-id "$RUN_ID" --data-dir "$DATA_DIR" --artifacts-dir "$ARTIFACTS_DIR")"
LAUNCHED=1
echo "$LAUNCH_JSON" | python3 -c '
import json, sys
d = json.load(sys.stdin)
pid, build_ms, data_dir = d["pid"], d["buildMs"], d["dataDir"]
print(f"launched pid={pid} build_ms={build_ms} data_dir={data_dir}")
'

DOCTOR_INIT="$("$CONTROL" doctor --run-id "$RUN_ID")"
echo "$DOCTOR_INIT" | python3 -c '
import json, sys
d = json.load(sys.stdin)
ok = d.get("ok")
no_dock = d.get("macosPolicy", {}).get("noDockIcon")
rss = d.get("rssMB")
print(f"doctor(initial): ok={ok} noDockIcon={no_dock} rss_mb={rss}")
if not ok:
    sys.exit("error: doctor check failed")
if d.get("macosPolicy", {}).get("supported") and not no_dock:
    sys.exit("error: macOS noDockIcon check failed")
'

wait_hidden() {
  local tries=0
  while (( tries < 40 )); do
    local vis
    vis="$("$CONTROL" windows --run-id "$RUN_ID" | python3 -c '
import json, sys
d = json.load(sys.stdin)
wins = d.get("result", {}).get("windows", [])
print("1" if (wins and wins[0].get("visible")) else "0")
')"
    if [[ "$vis" == "0" ]]; then
      return 0
    fi
    sleep 0.05
    tries=$((tries + 1))
  done
  echo "error: panel did not hide within timeout after Escape" >&2
  return 1
}

# Warmup cycle (excluded from measured 7 runs) + rendered card count verification on 10k DB.
WARMUP_SUMMON="$("$CONTROL" summon --run-id "$RUN_ID")"
"$CONTROL" idle --run-id "$RUN_ID" >/dev/null
TREE_JSON="$("$CONTROL" tree --run-id "$RUN_ID")"
TREE_STATS="$(printf '%s' "$TREE_JSON" | python3 -c '
import json, sys
d = json.load(sys.stdin)
nodes = d.get("result", {}).get("nodes", [])
stream = next((n for n in nodes if n.get("key") == "card-stream"), None)
if not stream:
    print("0 0 0")
    sys.exit(0)
stream_id = stream.get("id")
children = [n for n in nodes if n.get("parent") == stream_id]
# Each rendered card occupies a 252px slot (240px width + 12px gap) along X.
# Header title nodes sit at the top of each card (smallest Y inside card-stream).
xs = sorted({int(round(n["bounds"]["x"])) for n in children if isinstance(n.get("bounds"), dict)})
card_slots = set()
for n in children:
    b = n.get("bounds")
    if isinstance(b, dict) and b.get("y", 9999) <= 70:
        card_slots.add(int(round(b["x"] / 252.0)))
seeded_hits = sum(
    1 for n in children
    if isinstance(n.get("label"), str) and ("-099" in n["label"] or "[099" in n["label"])
)
print(f"{len(card_slots)} {len(children)} {seeded_hits}")
')"
read -r RENDERED_CARDS STREAM_NODES SEEDED_HITS <<< "$TREE_STATS"
WARMUP_MS="$(printf '%s' "$WARMUP_SUMMON" | python3 -c 'import json, sys; print(json.load(sys.stdin)["elapsedMs"])')"
echo "warmup: summon_ms=${WARMUP_MS} rendered_cards_in_tree=${RENDERED_CARDS} card_stream_nodes=${STREAM_NODES} seeded_10k_hits=${SEEDED_HITS} (10k DB paginated window)"
if [[ "$RENDERED_CARDS" -le 0 || "$SEEDED_HITS" -le 0 ]]; then
  echo "error: expected rendered_cards_in_tree > 0 and seeded_10k_hits > 0 on 10k DB, got cards=${RENDERED_CARDS} hits=${SEEDED_HITS}" >&2
  exit 1
fi
"$CONTROL" key --run-id "$RUN_ID" --key Escape >/dev/null
wait_hidden

RUNS_FILE="${BENCH_TMP}/summon_runs.jsonl"
: > "$RUNS_FILE"
ERRORS=0

for run in 1 2 3 4 5 6 7; do
  if SUMMON_JSON="$("$CONTROL" summon --run-id "$RUN_ID")" && IDLE_JSON="$("$CONTROL" idle --run-id "$RUN_ID")"; then
    printf '%s\n' "$SUMMON_JSON" | python3 -c '
import json, sys
d = json.load(sys.stdin)
run_num = int(sys.argv[1])
ok = bool(d.get("visible")) and d.get("secondInstanceExitCode") == 0
rec = {
    "run": run_num,
    "elapsedMs": float(d["elapsedMs"]),
    "visible": bool(d.get("visible")),
    "preservedFrontmostApp": d.get("preservedFrontmostApp"),
    "secondInstanceExitCode": d.get("secondInstanceExitCode"),
    "ok": ok,
}
print(json.dumps(rec))
' "$run" >> "$RUNS_FILE"
    "$CONTROL" key --run-id "$RUN_ID" --key Escape >/dev/null
    wait_hidden
  else
    ERRORS=$((ERRORS + 1))
    printf '{"run":%d,"ok":false}\n' "$run" >> "$RUNS_FILE"
  fi
done

sleep 0.5
DOCTOR_POST="$("$CONTROL" doctor --run-id "$RUN_ID")"
IDLE_RSS_MB="$(printf '%s' "$DOCTOR_POST" | python3 -c 'import json, sys; print(json.load(sys.stdin)["rssMB"])')"

python3 - "$RUNS_FILE" "$IDLE_RSS_MB" "$RENDERED_CARDS" "$ERRORS" <<'PY'
import json, statistics, sys

runs_path, rss_str, cards_str, err_str = sys.argv[1:5]
idle_rss_mb = float(rss_str)
rendered_cards = int(cards_str)
shell_errors = int(err_str)

rows = [json.loads(line) for line in open(runs_path, encoding="utf-8") if line.strip()]
failed = shell_errors + sum(1 for r in rows if not r.get("ok"))
samples = [r["elapsedMs"] for r in rows if r.get("ok")]

for r in rows:
    print(
        f"  run {r['run']}/7: summon_ms={r.get('elapsedMs', -1):.2f} "
        f"visible={r.get('visible')} preservedFrontmost={r.get('preservedFrontmostApp')} "
        f"exit={r.get('secondInstanceExitCode')}"
    )

if len(samples) != 7 or failed > 0:
    sys.exit(f"FAIL: summon benchmark had {failed} errors (completed={len(samples)}/7)")

samples_sorted = sorted(samples)
p50 = statistics.median(samples_sorted)
lo, hi = samples_sorted[0], samples_sorted[-1]

print(
    f"summon_10k: p50={p50:.2f} ms range=[{lo:.2f}..{hi:.2f} ms] runs=7 errors={failed} "
    f"rendered_cards={rendered_cards} (note: includes second-instance process launch + IPC + 50ms poll granularity)"
)
print(f"idle_rss_10k_e2e: {idle_rss_mb:.2f} MB (budget <= 150.00 MB, -tags e2e)")

gate_failed = False
if p50 > 150.0:
    print(f"FAIL: summon p50 {p50:.2f} ms > 150.00 ms budget", file=sys.stderr)
    gate_failed = True
if idle_rss_mb > 150.0:
    print(f"FAIL: e2e idle RSS {idle_rss_mb:.2f} MB > 150.00 MB budget", file=sys.stderr)
    gate_failed = True
if rendered_cards <= 0:
    print(f"FAIL: rendered_cards {rendered_cards} <= 0", file=sys.stderr)
    gate_failed = True
if gate_failed:
    sys.exit(1)
PY

# Stop the -tags e2e instance before launching the release binary so the single-instance lock is free.
"$CONTROL" cleanup --run-id "$RUN_ID" >/dev/null 2>&1 || true
LAUNCHED=0

echo ""
echo "[Step 4/4] Release binary size, release-build idle RSS (10k DB) & live offline zero-network audit"
RELEASE_BIN="${BENCH_TMP}/openpaste-release"
python3 - "$RELEASE_BIN" <<'PY'
import os, subprocess, sys, time
path = sys.argv[1]
t0 = time.monotonic_ns()
subprocess.check_call(
    ["go", "build", "-tags", "mygo_noinspector", "-ldflags=-s -w", "-o", path, "./cmd/openpaste"]
)
t1 = time.monotonic_ns()
size_bytes = os.path.getsize(path)
size_mb = size_bytes / (1024 * 1024)
build_ms = (t1 - t0) / 1e6
print(f"release_binary: size={size_mb:.2f} MiB ({size_bytes} bytes) build_ms={build_ms:.2f}")
PY

# Confirm isolated 10k settings.json is in offline mode before launching release binary.
python3 - "${DATA_DIR}/settings.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    cfg = json.load(f)
if cfg.get("fetch_link_previews") is not False:
    sys.exit(f"error: expected fetch_link_previews=false in {sys.argv[1]}, got {cfg.get('fetch_link_previews')!r}")
if cfg.get("auto_check_updates") is not False:
    sys.exit(f"error: expected auto_check_updates=false in {sys.argv[1]}, got {cfg.get('auto_check_updates')!r}")
PY

RELEASE_LOG="${BENCH_TMP}/release.log"
OPENPASTE_DATA_DIR="$DATA_DIR" "$RELEASE_BIN" >"$RELEASE_LOG" 2>&1 &
RELEASE_PID=$!

# Wait for release build to open the 10k DB and settle into idle state.
for _ in $(seq 1 20); do
  if ! kill -0 "$RELEASE_PID" 2>/dev/null; then
    echo "error: release binary exited prematurely (pid=${RELEASE_PID})" >&2
    cat "$RELEASE_LOG" >&2 || true
    exit 1
  fi
  sleep 0.1
done

RELEASE_RSS_KB="$(ps -o rss= -p "$RELEASE_PID" | tr -d '[:space:]')"
if [[ -z "$RELEASE_RSS_KB" ]]; then
  echo "error: failed to read RSS for release binary pid=${RELEASE_PID}" >&2
  exit 1
fi

LSOF_BIN="$(command -v lsof || true)"
if [[ -z "$LSOF_BIN" && -x /usr/sbin/lsof ]]; then
  LSOF_BIN="/usr/sbin/lsof"
fi
if [[ -z "$LSOF_BIN" ]]; then
  echo "error: lsof not found; cannot verify live offline TCP/UDP sockets" >&2
  exit 1
fi

if ! kill -0 "$RELEASE_PID" 2>/dev/null; then
  echo "error: release binary exited before lsof check (pid=${RELEASE_PID})" >&2
  cat "$RELEASE_LOG" >&2 || true
  exit 1
fi
LSOF_OUT="$("$LSOF_BIN" -nP -i -a -p "$RELEASE_PID" 2>/dev/null || true)"
if ! kill -0 "$RELEASE_PID" 2>/dev/null; then
  echo "error: release binary exited during lsof check (pid=${RELEASE_PID})" >&2
  cat "$RELEASE_LOG" >&2 || true
  exit 1
fi

python3 - "$RELEASE_PID" "$RELEASE_RSS_KB" "$LSOF_OUT" <<'PY'
import sys

pid = int(sys.argv[1])
rss_kb = int(sys.argv[2])
lsof_out = sys.argv[3]
rss_mb = rss_kb / 1024.0

sock_lines = [
    line for line in lsof_out.splitlines()
    if line.strip() and not line.startswith("COMMAND ")
]

print(f"idle_rss_10k_release: {rss_mb:.2f} MB (budget <= 150.00 MB, -tags mygo_noinspector, pid={pid})")
print(f"release_offline_sockets: {len(sock_lines)} (lsof -nP -i -a -p {pid}, fetch_link_previews=false)")

failed = False
if rss_mb > 150.0:
    print(f"FAIL: release idle RSS {rss_mb:.2f} MB > 150.00 MB budget", file=sys.stderr)
    failed = True
if sock_lines:
    print("FAIL: live TCP/UDP sockets detected in offline mode:", file=sys.stderr)
    for line in sock_lines:
        print(f"  {line}", file=sys.stderr)
    failed = True
if failed:
    sys.exit(1)
PY

stop_release_pid

go test -count=1 -v -run '^TestLinkMetaFetcherOfflineMakesZeroRequests$' ./internal/app

echo ""
echo "================================================================"
echo "ALL M6 BENCHMARK & OFFLINE GATES PASSED"
echo "Persisted report: ${REPORT_FILE}"
echo "================================================================"
}

run_benchmark 2>&1 | tee "$REPORT_FILE"
