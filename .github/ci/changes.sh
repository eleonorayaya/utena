#!/bin/sh
# Prints image=true|false and integration=true|false for GITHUB_OUTPUT: whether the files changed from BASE_REF's merge
# base to HEAD need the image job and the integration job. Anything but a pull request runs both.
# Usage: changes.sh EVENT BASE_REF
set -eu
event=$1
if [ "$event" != pull_request ]; then
  echo image=true
  echo integration=true
  exit 0
fi
base=$(git merge-base "$2" HEAD)
files=$(git diff --name-only "$base" HEAD)
image=false
integration=false
for f in $files; do
  case "$f" in
    Dockerfile | .dockerignore | go.mod | go.sum | .github/*) image=true integration=true ;;
    Taskfile.yml | cmd/* | internal/*) case "$f" in internal/tui/*) ;; *) integration=true ;; esac ;;
  esac
done
echo "image=$image"
echo "integration=$integration"
