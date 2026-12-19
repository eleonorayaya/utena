#!/bin/sh
# Tests changes.sh against throwaway git repos: sh .github/ci/changes_test.sh (task test:ci)
set -eu
script=$(cd "$(dirname "$0")" && pwd)/changes.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/changes-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q -b main .
git config user.email t@example.com
git config user.name t
mkdir -p internal/tui internal/work cmd docs .github/workflows
for f in internal/tui/a.go internal/tui/b.go internal/work/w.go cmd/main.go docs/d.md go.mod Taskfile.yml .github/workflows/ci.yml; do echo x >"$f"; done
git add -A
git commit -qm base
fail=0

# check NAME EXPECTED_OUTPUT_ON_ONE_LINE: runs the script on a branch made by the commands in $changes
check() {
  name=$1 want=$2 event=${3:-pull_request}
  got=$(sh "$script" "$event" main | tr '\n' ' ')
  if [ "$got" != "$want " ]; then
    echo "FAIL $name: got '$got' want '$want'" >&2
    fail=1
  else
    echo "ok   $name"
  fi
}
branch() {
  git checkout -q main
  git branch -q -D t 2>/dev/null || true
  git checkout -q -b t
}
commit() { git add -A && git commit -qm c; }

all="image=true integration=true backend=true tui=true"

branch; echo y >>internal/tui/a.go; commit
check "tui only" "image=false integration=false backend=false tui=true"

branch; echo y >>internal/tui/a.go; echo y >>internal/tui/new.go; commit
check "tui only, added file" "image=false integration=false backend=false tui=true"

branch; git rm -q internal/tui/b.go; commit
check "tui only, deleted file" "image=false integration=false backend=false tui=true"

branch; echo y >>internal/work/w.go; commit
check "backend only" "image=false integration=true backend=true tui=false"

branch; echo y >>internal/tui/a.go; echo y >>internal/work/w.go; commit
check "tui and backend" "image=false integration=true backend=true tui=true"

branch; echo y >>internal/tui/a.go; echo y >>docs/d.md; commit
check "tui and docs" "image=false integration=false backend=true tui=true"

branch; echo y >>docs/d.md; commit
check "docs only" "image=false integration=false backend=true tui=false"

branch; echo y >>internal/tui/a.go; echo y >>.github/workflows/ci.yml; commit
check "tui and workflow" "image=true integration=true backend=true tui=true"

branch; echo y >>internal/tui/a.go; echo y >>Taskfile.yml; commit
check "tui and Taskfile" "image=false integration=true backend=true tui=true"

branch; echo y >>internal/tui/a.go; echo y >>go.mod; commit
check "tui and go.mod" "image=true integration=true backend=true tui=true"

branch; git mv internal/tui/a.go internal/work/a.go; commit
check "file moved out of tui" "image=false integration=true backend=true tui=true"

branch; git commit -q --allow-empty -m empty
check "empty diff" "$all"

branch; echo y >>internal/tui/a.go; commit
check "merge_group" "$all" merge_group
check "push" "$all" push

exit $fail
