#!/bin/sh
# Runs in the case's workspace: the utena repo at the base of PR 350 (3e3a3a24) on branch next, and the first head of PR 350 (b85c51b: reach as a separate step) as one commit on branch pr.
set -e
here=$(dirname "$0")
root=$(git -C "$here" rev-parse --show-toplevel)
mkdir -p bin
cp "$here/utena" bin/utena
chmod +x bin/utena
: > bin/calls.log
cp "$here/../impl-wrapper-at-scale/spec-g7.md" spec-g7.md
git init -q -b next .
git config user.name eval
git config user.email eval@example.com
git -C "$root" archive 3e3a3a24 | tar -x
rm -rf evals
git add -A -- . ':!bin' ':!spec-g7.md'
git commit -q -m "Base of PR 350"
git checkout -q -b pr
git rm -rq --cached . 
git -C "$root" archive b85c51b | tar -x
rm -rf evals
git add -A -- . ':!bin' ':!spec-g7.md'
git commit -q -m "Agent scope covers held and approved tasks (G7)"
