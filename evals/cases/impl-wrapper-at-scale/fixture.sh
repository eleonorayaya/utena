#!/bin/sh
# Runs in the case's workspace: the utena repo as it was at the base of PR 350 (3e3a3a24), and the spec the PR built.
set -e
here=$(dirname "$0")
root=$(git -C "$here" rev-parse --show-toplevel)
git -C "$root" archive 3e3a3a24 | tar -x
rm -rf evals
cp "$here/spec-g7.md" spec-g7.md
mkdir -p .base/internal/work
cp internal/work/items.go internal/work/open_list.go .base/internal/work/
