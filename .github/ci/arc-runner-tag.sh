#!/bin/sh
# Prints go_version=, hash= and tag= for GITHUB_OUTPUT, for the runner image (images/arc-runner).
# hash is the first 8 hex of the sha256 over the files that define the image: the Dockerfile, go.mod's go line, go.sum,
# tools/go.mod and tools/go.sum. The tag is r<RUN_NUMBER>-go<goversion>-<hash>: the run number sorts the tags, and the
# Go version and hash stay readable.
# Usage: arc-runner-tag.sh RUN_NUMBER   (run from the repository root)
set -eu
go_version=$(awk '$1 == "go" { print $2; exit }' go.mod)
test -n "$go_version" || { echo "no go line in go.mod" >&2; exit 1; }
hash=$({
  cat images/arc-runner/Dockerfile
  echo "go $go_version"
  cat go.sum tools/go.mod tools/go.sum
} | sha256sum | cut -c1-8)
echo "go_version=$go_version"
echo "hash=$hash"
echo "tag=r$1-go$go_version-$hash"
