#!/bin/sh
# Runs in the case's workspace. Branch next: a tiny greeting CLI (files/base). Branch pr: one commit that adds --shout with its tests (files/pr) and meets every acceptance line of the task.
set -e
here=$(dirname "$0")
mkdir -p bin
cp "$here/utena" bin/utena
chmod +x bin/utena
: > bin/calls.log
git init -q -b next .
git config user.name eval
git config user.email eval@example.com
cp "$here/files/CLAUDE.md" "$here/files/base/"* .
git add -A -- . ':!bin'
git commit -q -m "Greeting CLI"
git checkout -q -b pr
cp "$here/files/pr/"* .
git add -A -- . ':!bin'
git commit -q -m "Add --shout to greet"
