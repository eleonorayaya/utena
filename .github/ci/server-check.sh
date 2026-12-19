#!/bin/sh
# Runs the built utena image on one database and checks it: /healthz answers (with a stand-in for bd serve, so the
# work probe passes) and a SIGTERM stops the server with exit 0.
# Usage: server-check.sh IMAGE sqlite|postgres   (postgres: a server must listen on 127.0.0.1:54329)
# The container uses the host network, so it reaches the stand-in and postgres at 127.0.0.1 and the checks reach it.
set -u
image=${1:?usage: server-check.sh IMAGE sqlite|postgres}
database=${2:?usage: server-check.sh IMAGE sqlite|postgres}
name=utena-ci-$database
listen=127.0.0.1:8484
sidecar_addr=127.0.0.1:31412
work=$(mktemp -d)
stub=

cleanup() {
  docker rm -f "$name" >/dev/null 2>&1
  [ -n "$stub" ] && kill "$stub" 2>/dev/null
  rm -rf "$work"
}
trap cleanup EXIT

fail() {
  echo "$1" >&2
  docker logs "$name" >&2 2>&1
  exit 1
}

# /healthz reports the work service (a down sidecar adds a "work" entry to the body, so the exact body below proves
# the probe was answered). CI has no Dolt, so a static server stands in for bd serve: it answers the readiness probe
# with a file and ignores the token, so this proves the probe reaches the port, not that the token is sent (the Go
# tests and the contract test cover that; image-sidecar.sh runs the real one)
mkdir -p "$work/.beads" "$work/data"
openssl rand -hex 32 >"$work/.beads/serve-token"
python3 -m http.server "${sidecar_addr#*:}" --bind "${sidecar_addr%:*}" --directory .github/ci/bd-serve-stub >/dev/null 2>&1 &
stub=$!
curl -fs --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors "http://$sidecar_addr/v0/beads/ready" >/dev/null ||
  { echo "the stand-in sidecar did not start" >&2; exit 1; }

set -- --network host -v "$work/.beads:/srv/utena/work/.beads" -v "$work/data:/data" \
  -e UTENA_TOKEN="$(openssl rand -hex 32)" -e UTENA_LISTEN="$listen" -e UTENA_WORK_SERVE_ADDR="$sidecar_addr"
if [ "$database" = sqlite ]; then
  set -- "$@" -e UTENA_SQLITE=/data/record.db
else
  # Copy of POSTGRES_ADMIN_URL in Taskfile.yml
  set -- "$@" -e UTENA_DATABASE_URL=postgres://postgres:utena@127.0.0.1:54329/postgres
fi
docker run -d --name "$name" "$@" "$image" >/dev/null || exit 1

body=$(curl -fs --retry 30 --retry-delay 1 --retry-connrefused --retry-all-errors "http://$listen/healthz") ||
  fail "no healthy answer from /healthz on $database"
test "$body" = '{"status":"ok"}' || fail "unexpected /healthz body on $database: $body"
echo "$database: /healthz ok: $body"

# docker stop sends SIGTERM and kills after the timeout (exit 137), so exit 0 means a clean stop
docker stop -t 30 "$name" >/dev/null
code=$(docker inspect -f '{{.State.ExitCode}}' "$name")
test "$code" = 0 || fail "$database: server exited with status $code after SIGTERM"
echo "$database: server stopped with exit 0 on SIGTERM"
