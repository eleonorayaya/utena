#!/bin/sh
# Runs the built image's real sidecar (utena server bd, real bd) at the image's default UTENA_WORK_DIR next to a
# real Dolt, and checks that bd serve answers an authenticated GET /v0/beads/context with 200.
# Usage: image-sidecar.sh IMAGE   (SIDECAR_WORK_DIR=/path overrides UTENA_WORK_DIR)
# Note: on a fixed image, a SIDECAR_WORK_DIR under /var etc. stops at utena's BDDirRefused guard (exit 2, work.dir
# message) before bd runs. bd's own "unsafe location" refusal only shows on an image built before the guard.
set -u
image=${1:?usage: image-sidecar.sh IMAGE}
# Pinned by digest; change it deliberately
dolt_image=dolthub/dolt-sql-server@sha256:8d064ef15603b1c6ac03adfe8eff0634fb4b9d7e2d81a7c17b30e1d73a5d9d08
dolt=utena-ci-dolt
sidecar=utena-ci-sidecar

cleanup() { docker rm -f "$sidecar" "$dolt" >/dev/null 2>&1; }
trap cleanup EXIT
cleanup

# The sidecar shares Dolt's network, so Dolt is at 127.0.0.1:3306 (the Dolt image's port), as a deployment's pod would
# have it; a deployment sets UTENA_WORK_HOST and UTENA_WORK_PORT the same way. DOLT_ROOT_HOST lets root connect.
docker run -d --name "$dolt" -e DOLT_ROOT_HOST=% "$dolt_image" >/dev/null || exit 1
for _ in $(seq 60); do
  docker exec "$dolt" sh -c 'echo > /dev/tcp/127.0.0.1/3306' >/dev/null 2>&1 && break
  sleep 1
done

set -- -d --name "$sidecar" --network "container:$dolt" -e UTENA_WORK_SERVE_ADDR=127.0.0.1:31412 -e UTENA_WORK_PORT=3306
[ -n "${SIDECAR_WORK_DIR:-}" ] && set -- "$@" -e "UTENA_WORK_DIR=$SIDECAR_WORK_DIR"
docker run "$@" "$image" bd >/dev/null || exit 1

for _ in $(seq 120); do
  if [ "$(docker inspect -f '{{.State.Running}}' "$sidecar")" != true ]; then
    echo "the sidecar exited:" >&2
    docker logs "$sidecar" >&2
    exit 1
  fi
  code=$(docker exec "$sidecar" sh -c 'f="$UTENA_WORK_DIR/.beads/serve-token"; [ -s "$f" ] && wget -S -qO /dev/null --header "Authorization: Bearer $(cat "$f")" http://127.0.0.1:31412/v0/beads/context 2>&1 | head -1' 2>/dev/null)
  case "$code" in *" 200 "*) echo "bd serve answered /v0/beads/context: $code"; exit 0 ;; esac
  sleep 1
done
echo "bd serve did not answer /v0/beads/context with 200 (last: $code)" >&2
docker logs "$sidecar" >&2
exit 1
