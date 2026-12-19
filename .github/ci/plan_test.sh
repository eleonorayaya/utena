#!/bin/sh
# Table test of plan.sh in a throwaway repository. Usage: plan_test.sh   (run from the repository root)
set -eu
plan=$(pwd)/.github/ci/plan.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/plan-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q .
git config user.email t@t
git config user.name t
mkdir internal internal/tui plugins plugins/p .github
echo 1 >README
git add -A && git commit -qm base
BASE=$(git rev-parse HEAD)
fails=0

# check NAME EVENT MERGE_BASE_SHA 'FILES' EXPECTED   (FILES are changed on top of BASE, as one commit)
check() {
  git reset -q --hard "$BASE"
  for f in $4; do
    mkdir -p "$(dirname "$f")"
    echo "$f" >"$f"
  done
  git add -A && git commit -qm change --allow-empty
  # a pull_request checkout is a merge commit; with a one-commit branch the commit itself stands in for it
  got=$(EVENT_NAME=$2 MERGE_BASE_SHA=$3 sh "$plan" 2>/dev/null | grep -v '^base=' | tr '\n' ' ')
  if [ "$got" = "$5 " ]; then echo "ok   $1"; else echo "FAIL $1: got '$got', want '$5'"; fails=1; fi
}

check 'tui only'            pull_request '' 'internal/tui/a.go'                       'scope=tui image=false plugins=false'
check 'backend'             pull_request '' 'internal/tui/a.go internal/b.go'          'scope=all image=false plugins=false'
check 'image file'          pull_request '' 'go.mod'                                   'scope=all image=true plugins=false'
check 'workflow file'       pull_request '' '.github/workflows/x.yml'                  'scope=all image=true plugins=false'
check 'plugin'              pull_request '' 'plugins/p/x'                              'scope=all image=false plugins=true'
check 'empty diff'          pull_request '' ''                                         'scope=all image=true plugins=true'
check 'merge_group'         merge_group "$BASE" 'internal/tui/a.go'                    'scope=tui image=false plugins=false'
check 'merge_group no sha'  merge_group '' 'internal/tui/a.go'                         'scope=all image=true plugins=true'
check 'merge_group zeros'   merge_group 0000000000000000000000000000000000000000 'internal/tui/a.go' 'scope=all image=true plugins=true'
check 'merge_group missing' merge_group 1111111111111111111111111111111111111111 'internal/tui/a.go' 'scope=all image=true plugins=true'
check 'unknown event'       push '' 'internal/tui/a.go'                                'scope=all image=true plugins=true'
exit $fails
