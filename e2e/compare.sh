#!/bin/sh
# Compare the tool work of three ways to check one change, in fresh local clones.
set -eu
rounds=${1:-3}
case "$rounds" in ''|*[!0-9]*) echo 'ROUNDS must be a positive integer' >&2; exit 2;; esac
[ "$rounds" -gt 0 ] || { echo 'ROUNDS must be positive' >&2; exit 2; }
root=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export HOME="$work/home" LC_ALL=C BD_NON_INTERACTIVE=1
mkdir "$HOME"
unset MACHINERY_ONLY MACHINERY_RECEIPTS MACHINERY_PROBE_CASE MACHINERY_TABLES_DIR MACHINERY_NO_BACKLOG
cp -R "$root/testdata/fixtures/starter" "$work/source"
cd "$work/source"
printf 'backlog:\n  tool: bd\n' >> machinery.yaml
machinery gen >/dev/null
git init -qb main
git config user.name experiment
git config user.email experiment@example.org
git add -A
git commit -qm base
git tag base
printf '\n# Exercise the real refusal path at the new revision.\n' >> e2e/tickets_test.sh
git commit -qam 'Exercise the lifecycle'
printf '%s\n' 'machinery:ids inv:closed-has-resolution sc:agent-closes-and-reopens-a-ticket tc:TICK-484ed2 tc:TICK-5c7bf0 tc:TICK-837662 tc:TICK-e15af4' > "$work/story"

measure() (
  name=$1
  git clone -q "$work/source" "$work/$round-$name"
  cd "$work/$round-$name"
  case "$name" in
    plain)
      script='sh e2e/tickets_test.sh'
      expected='tickets: all checks passed' ;;
    autonomous)
      script='machinery run -- sh e2e/tickets_test.sh
              machinery outcome --base base --gate'
      expected='verdict: passed' ;;
    coordinated)
      bd init --stealth --non-interactive -p desk >"$work/init" 2>&1 || { cat "$work/init" >&2; exit 1; }
      bd create --id desk-a --title 'Keep the resolution' --body-file "$work/story" --silent >/dev/null
      script='machinery check --base base
              machinery run -- sh e2e/tickets_test.sh
              machinery verify --story desk-a
              machinery proof --story desk-a --actor builder --post
              machinery story desk-a'
      expected='machinery story: 1 passed' ;;
  esac
  code=0
  /usr/bin/time -p sh -ec 'exec 2>&1
    '"$script" >"$work/log" 2>"$work/time" || code=$?
  seconds=$(awk '$1=="real"{print $2}' "$work/time")
  bytes=$(wc -c <"$work/log" | tr -d ' ')
  printf '%s,%s,%s,%s,%s\n' "$round" "$name" "$code" "$seconds" "$bytes"
  if [ "$code" != 0 ] || [ -z "$seconds" ] || ! grep -Fq "$expected" "$work/log" || [ -n "$(git status --porcelain)" ]; then
    cat "$work/log" "$work/time" >&2
    exit 1
  fi
  if [ "$name" = autonomous ]; then
    [ "$(grep -c '  proven  ' "$work/log")" -eq 6 ]
  elif [ "$name" = coordinated ]; then
    grep -q '6 obligations, 6 proven' "$work/log"
  fi
)

echo 'round,workflow,exit,seconds,output_bytes'
round=1
while [ "$round" -le "$rounds" ]; do
  case $((round % 3)) in
    1) order='plain autonomous coordinated' ;;
    2) order='autonomous coordinated plain' ;;
    0) order='coordinated plain autonomous' ;;
  esac
  for lane in $order; do measure "$lane"; done
  round=$((round + 1))
done
