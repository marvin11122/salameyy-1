#!/usr/bin/env bash
# scripts/screenshots.sh — capture REAL screenshots of the live SALAMEY OMNI TUI.
#
# Pipeline:
#   1. build the TUI into a private binary (/tmp/opencode/salamey-shot-bin)
#   2. create a realistic demo project in a temp dir (issue markers, duplicate
#      files → populated findings / plan) and seed its memory with the binary
#   3. launch xterm on $DISPLAY (256-color SGR, synthetic key
#      events allowed via `XTerm*allowSendEvents`) running the TUI on that demo
#   4. drive the real TUI with xdotool keys and capture the xterm window with
#      ImageMagick `import -window` after each view:
#        dashboard → chat → agent → plan → vm → memory → models → help
#   5. validate each PNG (size, brightness, dimensions, differs from previous)
#   6. close xterm cleanly and print `identify` for every capture
#
# Usage: scripts/screenshots.sh [--no-build] [--out DIR] [--bin PATH]
# Env:   DISPLAY (default :0), SALAMEY_SHOT_GEOMETRY (150x44+30+30),
#        SALAMEY_SHOT_FONTSIZE (12), SALAMEY_SHOT_STEP_WAIT (0.6)

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${SALAMEY_SHOT_BIN:-/tmp/opencode/salamey-shot-bin}"
OUT="$ROOT/docs/screenshots"
DISPLAY="${DISPLAY:-:0}"
export DISPLAY
STEP_WAIT="${SALAMEY_SHOT_STEP_WAIT:-0.6}"
GEOMETRY="${SALAMEY_SHOT_GEOMETRY:-150x44+30+30}"
FONTSIZE="${SALAMEY_SHOT_FONTSIZE:-12}"
TITLE="SALAMEY OMNI"
DO_BUILD=1

while [ $# -gt 0 ]; do
  case "$1" in
    --no-build) DO_BUILD=0 ;;
    --bin) BIN="${2:?--bin needs a path}"; shift ;;
    --out) OUT="${2:?--out needs a directory}"; shift ;;
    -h|--help) sed -n '2,24p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

say()  { printf '==> %s\n' "$*"; }
warn() { printf '!!  %s\n' "$*" >&2; }
die()  { printf 'xx  %s\n' "$*" >&2; exit 1; }

for tool in xterm xdotool import convert identify xprop; do
  command -v "$tool" >/dev/null 2>&1 || die "missing tool: $tool"
done
xdpyinfo -display "$DISPLAY" >/dev/null 2>&1 || die "cannot open X display $DISPLAY"
mkdir -p "$OUT"

TMPBASE="${TMPDIR:-/tmp/opencode}"
mkdir -p "$TMPBASE"
TMP="$(mktemp -d "$TMPBASE/salamey-shot.XXXXXX")"
DEMO="${SALAMEY_SHOT_DEMO:-$TMPBASE/salamey-demo-repo}"
WID=""
XPID=""

cleanup() {
  if [ -n "$WID" ] && xdotool getwindowgeometry "$WID" >/dev/null 2>&1; then
    xdotool windowclose "$WID" >/dev/null 2>&1 || true
  fi
  if [ -n "$XPID" ] && kill -0 "$XPID" 2>/dev/null; then
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 "$XPID" 2>/dev/null || break
      sleep 0.1
    done
    kill "$XPID" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

# ----------------------------------------------------------------------- build
if [ "$DO_BUILD" = 1 ]; then
  say "building TUI -> $BIN"
  (cd "$ROOT" && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$BIN" .)
fi
[ -x "$BIN" ] || die "binary not found: $BIN"
say "binary: $BIN ($(stat -c %s "$BIN") bytes)"

# ------------------------------------------------------------------ demo repo
say "creating demo project at $DEMO"
rm -rf "$DEMO"
mkdir -p "$DEMO/app" "$DEMO/web" "$DEMO/docs"
cat > "$DEMO/README.md" <<'EOF'
# Aurora Notes

A small note-taking service used to demo repo analysis tools.

- `app/` — Go API handlers and storage layer
- `web/` — static frontend assets
- `docs/` — architecture notes
EOF
cat > "$DEMO/docs/architecture.md" <<'EOF'
# Architecture

Requests flow from the HTTP router into the service layer and then into the
in-memory store. The store is intentionally tiny so it can be replaced by a
real database later.

## Next steps

- introduce a proper migration tool
- add request tracing
EOF
cat > "$DEMO/app/main.go" <<'EOF'
package main

import (
	"fmt"
	"net/http"
)

// TODO: add graceful shutdown with context timeout
// TODO: wire structured request logging
func main() {
	http.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		// FIXME: validate the request body before decoding
		fmt.Fprintln(w, `{"notes":[]}`)
	})
	http.ListenAndServe(":8080", nil)
}
EOF
cat > "$DEMO/app/cache.go" <<'EOF'
package main

import "sync"

// HACK: unbounded in-memory cache, evict least-recently-used entries
type cache struct {
	mu sync.Mutex
	m  map[string]string
}

// TODO: cap cache size and expose hit/miss metrics
func newCache() *cache { return &cache{m: map[string]string{}} }

func (c *cache) Get(k string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *cache) Set(k, v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = v
}
EOF
cat > "$DEMO/app/store.go" <<'EOF'
package main

import "errors"

type Note struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// TODO: return a typed error when the note does not exist
// TODO: add pagination to List
func List() []Note {
	// FIXME: data race when called while Save mutates the slice
	return []Note{{ID: "welcome", Text: "hello"}}
}

func Save(n Note) error {
	if n.ID == "" {
		return errors.New("missing id")
	}
	return nil
}
EOF
cat > "$DEMO/app/format.go" <<'EOF'
package main

import "strings"

// Slugify turns a title into a URL friendly identifier.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	fields := strings.Fields(s)
	return strings.Join(fields, "-")
}
EOF
cat > "$DEMO/web/format.js" <<'EOF'
export function slugify(s) {
  return s.trim().toLowerCase().split(/\s+/).join("-");
}
EOF
cat > "$DEMO/web/app.js" <<'EOF'
const notes = [];

// TODO: debounce the search input before filtering notes
// TODO: persist drafts to localStorage
function render(list) {
  const el = document.querySelector("#notes");
  // FIXME: escape HTML before inserting user content
  el.innerHTML = list.map((n) => `<li>${n.text}</li>`).join("");
}

document.querySelector("#new").addEventListener("submit", (e) => {
  e.preventDefault();
  notes.push({ text: new FormData(e.target).get("text") });
  render(notes);
});

render(notes);
EOF
cat > "$DEMO/app/cache_copy.go" <<'EOF'
package main

import "sync"

// HACK: unbounded in-memory cache, evict least-recently-used entries
type cache struct {
	mu sync.Mutex
	m  map[string]string
}

// TODO: cap cache size and expose hit/miss metrics
func newCache() *cache { return &cache{m: map[string]string{}} }

func (c *cache) Get(k string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *cache) Set(k, v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = v
}
EOF

say "seeding demo memory through the binary"
(
  cd "$DEMO"
  "$BIN" memory add "Aurora Notes is a small Go + static web demo project" --kind note >/dev/null
  "$BIN" memory add "The planner ranks fixes by value, cost and risk with Monte-Carlo verification" --kind decision >/dev/null
  "$BIN" memory add "SALAMEY VM has 64 KiB memory, 8 registers and runs fib(10) in 184 steps" --kind fact >/dev/null
)

# ----------------------------------------------------------------- launch xterm
say "launching xterm on $DISPLAY ($GEOMETRY, font $FONTSIZE) running the TUI on $DEMO"
(
  cd "$DEMO"
  exec env -u NO_COLOR xterm \
    -tn xterm-256color \
    -title "$TITLE" \
    -xrm 'XTerm*allowSendEvents: true' \
    -fa "DejaVu Sans Mono" -fs "$FONTSIZE" \
    -bg '#0b0b12' -fg '#eeeeee' \
    -geometry "$GEOMETRY" \
    -e "$BIN" "$DEMO"
) >"$TMP/xterm.log" 2>&1 &
XPID=$!

find_window() {
  local i w cls
  for i in $(seq 1 75); do
    w="$(xdotool search --onlyvisible --pid "$XPID" 2>/dev/null | head -n 1 || true)"
    if [ -n "$w" ]; then
      cls="$(xprop -id "$w" WM_CLASS 2>/dev/null || true)"
      case "$cls" in
        *xterm*|*XTerm*) WID="$w"; return 0 ;;
      esac
    fi
    if ! kill -0 "$XPID" 2>/dev/null; then
      warn "xterm exited early; log:"; sed 's/^/    /' "$TMP/xterm.log" >&2 || true
      return 1
    fi
    sleep 0.2
  done
  return 1
}

find_window || die "xterm window for pid $XPID did not appear within 15s"
say "window id $WID"

# ------------------------------------------------------------------- primitives
snap() { import -window "$WID" "$1"; }
send_key() { xdotool key --window "$WID" "$1"; }
send_text() { xdotool type --window "$WID" --delay 45 "$1"; }
img_diff() { convert "$1" "$2" -metric AE -compare -format '%[distortion]' info: 2>/dev/null | tr -dc '0-9' || true; }

FAILS=0
LAST_SHOT=""
CAPTURED=()
capture() {
  local name="$1" desc="$2" file="$OUT/$1.png" size=0 mean=0 diff="-" dims="?" ok=1 why=""
  if ! snap "$file"; then ok=0; why="import failed"; fi
  if [ "$ok" = 1 ]; then
    size="$(stat -c %s "$file" 2>/dev/null || echo 0)"
    mean="$(convert "$file" -format '%[fx:mean]' info: 2>/dev/null || echo 0)"
    dims="$(identify -format '%wx%h' "$file" 2>/dev/null || echo '?')"
    if [ -n "$LAST_SHOT" ]; then
      diff="$(img_diff "$LAST_SHOT" "$file")"; diff="${diff:--}"
      if [ "$diff" -lt 5000 ] 2>/dev/null; then ok=0; why="frame nearly identical to previous view (AE=$diff)"; fi
    fi
    if [ "$ok" = 1 ] && [ "$size" -le 10240 ]; then ok=0; why="file is only $size bytes"; fi
    if [ "$ok" = 1 ] && ! awk -v m="$mean" 'BEGIN { exit !(m + 0 > 0.02) }'; then ok=0; why="image too dark (mean=$mean)"; fi
    if [ "$ok" = 0 ]; then cp "$file" "$TMP/failed-$name.png" 2>/dev/null || true; rm -f "$file"; fi
  fi
  if [ "$ok" = 1 ]; then
    printf '  [ok]   %-10s %-10s %7s bytes  mean=%s  diff-vs-prev=%s  %s\n' "$name" "$dims" "$size" "$mean" "$diff" "$desc"
    CAPTURED+=("$file")
    LAST_SHOT="$file"
  else
    printf '  [FAIL] %-10s %s (kept in %s)\n' "$name" "$why" "$TMP/failed-$name.png"
    FAILS=$((FAILS + 1))
  fi
}

# ---------------------------------------------------------------- walk the views
say "waiting for the first scan"
sleep 2.0

# run the deterministic agent once so the dashboard activity feed has content
send_key g
sleep 1.0
send_key Escape
sleep 0.5
capture dashboard "dashboard: animated OMNI face, identity block, workspace stats, findings, activity feed"

say "chat"
send_key c
sleep 0.5
send_text "explain the VM and the planner"
sleep 0.4
capture chat "chat: AI coding agent view with a typed question (not sent, no API call)"
send_key Escape
sleep "$STEP_WAIT"

say "agent"
send_key g
sleep 1.0
capture agent "agent: offline deterministic agent log — scan, beam+MC plan, grep, VM self-test, answer"
send_key Escape
sleep "$STEP_WAIT"

say "plan"
send_key p
sleep "$STEP_WAIT"
capture plan "plan: beam search + Monte-Carlo verified fix ordering for the demo repo"
send_key Escape
sleep "$STEP_WAIT"

say "vm"
send_key v
sleep "$STEP_WAIT"
capture vm "vm: SALAMEY VM running fib(10) — disassembly, live trace, registers, stack"
send_key Escape
sleep "$STEP_WAIT"

say "memory"
send_key b
sleep "$STEP_WAIT"
capture memory "memory: persistent associative memory entries (fact / decision / note)"
send_key Escape
sleep "$STEP_WAIT"

say "models"
send_key m
sleep "$STEP_WAIT"
capture models "models: provider picker with key status and active selection"
send_key Escape
sleep "$STEP_WAIT"

say "help"
send_key question
sleep "$STEP_WAIT"
capture help "help: keymap, components, CLI reference"
send_key Escape
sleep "$STEP_WAIT"

# ------------------------------------------------------------------ close xterm
say "closing xterm window $WID"
xdotool windowclose "$WID" >/dev/null 2>&1 || true
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
  kill -0 "$XPID" 2>/dev/null || break
  sleep 0.1
done
if kill -0 "$XPID" 2>/dev/null; then kill "$XPID" 2>/dev/null || true; sleep 0.2; kill -9 "$XPID" 2>/dev/null || true; fi
WID=""; XPID=""
say "xterm closed"

echo
say "captured files (identify):"
if [ "${#CAPTURED[@]}" -gt 0 ]; then identify "${CAPTURED[@]}"; else warn "no files were captured"; fi
echo
if [ "$FAILS" -gt 0 ]; then
  warn "$FAILS capture(s) failed — inspect with: ls -la $TMP"
  exit 1
fi
say "all ${#CAPTURED[@]} screenshots captured and validated"
