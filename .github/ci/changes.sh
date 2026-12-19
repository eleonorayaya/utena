#!/bin/sh
# Prints image, integration, backend and tui as true|false for GITHUB_OUTPUT, from the files changed between BASE_REF's
# merge base and HEAD. Anything but a pull request, and an empty diff, sets all four true.
#   image        Dockerfile, .dockerignore, go.mod, go.sum or anything under .github/
#   integration  the above, Taskfile.yml, or anything under cmd/ or internal/ outside internal/tui/
#   tui          anything under internal/tui/
#   backend      any changed file outside internal/tui/ (Go, cmd/, go.mod, go.sum, migrations, server code, but also
#                docs, workflows, the Taskfile and plugins: only a diff made of TUI files alone is not backend)
# A TUI-only pull request is therefore the one case where backend is false; the workflow then tests only
# ./internal/tui/... and skips the database, server-check and integration jobs. The merge queue and main run all.
# Usage: changes.sh EVENT BASE_REF
set -eu
event=$1
if [ "$event" != pull_request ]; then
  echo image=true
  echo integration=true
  echo backend=true
  echo tui=true
  exit 0
fi
base=$(git merge-base "$2" HEAD)
files=$(git diff --name-only --no-renames "$base" HEAD)
if [ -z "$files" ]; then
  echo image=true
  echo integration=true
  echo backend=true
  echo tui=true
  exit 0
fi
image=false
integration=false
backend=false
tui=false
for f in $files; do
  case "$f" in
    internal/tui/*) tui=true ;;
    *) backend=true ;;
  esac
  case "$f" in
    Dockerfile | .dockerignore | go.mod | go.sum | .github/*) image=true integration=true ;;
    Taskfile.yml | cmd/* | internal/*) case "$f" in internal/tui/*) ;; *) integration=true ;; esac ;;
  esac
done
echo "image=$image"
echo "integration=$integration"
echo "backend=$backend"
echo "tui=$tui"
