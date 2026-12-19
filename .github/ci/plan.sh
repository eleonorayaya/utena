#!/bin/sh
# Decides what CI runs from the files a change touches, and prints scope=, image=, plugins= and base= for
# GITHUB_OUTPUT (the log goes to stderr). Used by ci.yml and server.yml.
#   scope    tui when every changed file is under internal/tui/, else all
#   image    true when a file the image is built from changed (Dockerfile, .dockerignore, go.mod, go.sum, .github/)
#   plugins  true when a file under plugins/ changed
#   base     the commit the change is diffed against
# EVENT_NAME is pull_request (the checkout is the merge commit, so HEAD^1 is the base's tip) or merge_group
# (MERGE_BASE_SHA is the queue's base sha, fetched here). Any failure to compute the diff, and an empty diff, print
# scope=all image=true plugins=true: what can't be computed runs everything. Never exits non-zero for those.
# Usage: EVENT_NAME=pull_request plan.sh   (run from the repository root)
set -u

everything() {
  echo "plan: $1; running everything" >&2
  printf 'scope=all\nimage=true\nplugins=true\nbase=%s\n' "$base"
  exit 0
}

base=
case "${EVENT_NAME:-}" in
pull_request)
  base=$(git rev-parse --verify -q HEAD^1) || everything "HEAD has no parent"
  ;;
merge_group)
  sha=${MERGE_BASE_SHA:-}
  case $sha in
  '' | *[!0-9a-f]* | 0000000000000000000000000000000000000000) everything "no usable merge_group base sha '$sha'" ;;
  esac
  git cat-file -e "$sha^{commit}" 2>/dev/null || git fetch --quiet --depth=1 origin "$sha" >&2 || everything "could not fetch $sha"
  base=$sha
  ;;
*) everything "unknown event '${EVENT_NAME:-}'" ;;
esac

files=$(git diff --name-only --no-renames "$base" HEAD) || everything "git diff $base HEAD failed"
[ -n "$files" ] || everything "empty diff"

scope=tui image=false plugins=false
IFS='
'
set -f
for f in $files; do
  case $f in internal/tui/*) ;; *) scope=all ;; esac
  case $f in Dockerfile | .dockerignore | go.mod | go.sum | .github/*) image=true ;; esac
  case $f in plugins/*) plugins=true ;; esac
done
echo "plan: scope=$scope image=$image plugins=$plugins base=$base" >&2
printf 'scope=%s\nimage=%s\nplugins=%s\nbase=%s\n' "$scope" "$image" "$plugins" "$base"
