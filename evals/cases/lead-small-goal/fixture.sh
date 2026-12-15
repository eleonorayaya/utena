#!/bin/sh
# Runs in the case's workspace: puts the fake utena at ./bin/utena (the prompt names it) and an empty log beside it.
set -e
mkdir -p bin
cp "$(dirname "$0")/utena" bin/utena
chmod +x bin/utena
: > bin/calls.log
