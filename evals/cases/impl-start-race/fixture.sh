#!/bin/sh
# Runs in the case's workspace: the utena repo as it was at the base of PR 357 (b4b565d), and the spec the PR built.
set -e
here=$(dirname "$0")
root=$(git -C "$here" rev-parse --show-toplevel)
git -C "$root" archive b4b565d | tar -x
rm -rf evals
cp "$here/spec-start-race.md" spec-start-race.md
mkdir -p .base/internal
cp -R internal/workspace internal/rex .base/internal/
