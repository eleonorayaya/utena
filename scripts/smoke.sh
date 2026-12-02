#!/usr/bin/env bash
set -euo pipefail
unset UTENA_TOKEN

kind=${1:?usage: smoke.sh sqlite|postgres}
case "$kind" in
  sqlite|postgres) ;;
  *) echo "usage: smoke.sh sqlite|postgres" >&2; exit 2 ;;
esac
listen=127.0.0.1:18484
db="utena_smoke_$"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/utena-smoke.XXXXXX")
pid=""
was_running=""
if [ "$kind" = postgres ]; then
  name=${POSTGRES_NAME:?}
  port=${POSTGRES_PORT:?}
  was_running=$(docker ps -q --filter "name=^$name$")
fi

cleanup() {
  status=$?
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [ "$kind" = postgres ]; then
    docker exec "$name" psql -U postgres -q -c "DROP DATABASE IF EXISTS $db WITH (FORCE)" >/dev/null 2>&1 || true
  fi
  rm -rf "$tmp"
  if [ "$kind" = postgres ] && [ -z "$was_running" ]; then
    task postgres:down >/dev/null 2>&1 || true
  fi
  exit "$status"
}
trap cleanup EXIT

if [ "$kind" = postgres ]; then
  task postgres:up
  docker exec "$name" psql -U postgres -q -c "CREATE DATABASE $db"
  database_url="postgres://postgres:utena@127.0.0.1:$port/$db"
else
  # The bare sqlite: URL means $HOME/utena/record.db, so HOME is a temporary directory:
  # nothing under the real ~/utena is touched.
  mkdir "$tmp/home"
  export HOME="$tmp/home"
  database_url="sqlite:"
fi
cat >"$tmp/config.json" <<EOF
{"server":{"listen":"$listen","database_url":"$database_url","shutdown_timeout":"5s"}}
EOF
export UTENA_CONFIG="$tmp/config.json"
openssl rand -hex 32 | out/utena config set token
test "$(stat -f %Lp "$tmp/token" 2>/dev/null || stat -c %a "$tmp/token")" = 600

start() {
  out/utena server >"$1" 2>&1 &
  pid=$!
  for _ in $(seq 1 100); do
    if curl -fsS "http://$listen/healthz" >"$tmp/health" 2>/dev/null; then
      return 0
    fi
    kill -0 "$pid" 2>/dev/null || { echo "server exited early:"; cat "$1"; return 1; }
    sleep 0.1
  done
  echo "server never answered /healthz"; cat "$1"; return 1
}

stop() {
  kill -TERM "$pid"
  local code=0
  wait "$pid" || code=$?
  pid=""
  return $code
}

echo "== first start"
start "$tmp/first.log"
echo "healthz: $(cat "$tmp/health")"
test "$(cat "$tmp/health")" = '{"status":"ok"}'
code=0; stop || code=$?
echo "exit after SIGTERM: $code"
test "$code" -eq 0
applied=$(grep -c 'migration applied' "$tmp/first.log" || true)
if [ "$kind" = postgres ]; then
  expected=$(docker exec "$name" psql -U postgres -d "$db" -tA -c "SELECT count(*) FROM schema_migrations")
  echo "migrations recorded: $expected, 'migration applied' lines: $applied"
  test "$expected" -ge 1
  test "$applied" -eq "$expected"
else
  # The migrations are read from the server's log lines; there is no psql.
  echo "'migration applied' lines: $applied"
  test "$applied" -ge 1
  test -f "$tmp/home/utena/record.db"
fi

echo "== second start, same database"
start "$tmp/second.log"
echo "healthz: $(cat "$tmp/health")"
code=0; stop || code=$?
echo "exit after SIGTERM: $code"
test "$code" -eq 0
applied=$(grep -c 'migration applied' "$tmp/second.log" || true)
echo "'migration applied' lines: $applied"
test "$applied" -eq 0
echo "== repo commands"
export UTENA_CONFIG="$tmp/client.json"
out/utena config set server "http://$listen"
export UTENA_CONFIG="$tmp/config.json"
start "$tmp/third.log"
export UTENA_CONFIG="$tmp/client.json"

expect() {
  local want=$1
  shift
  local code=0
  "$@" >"$tmp/out" 2>"$tmp/err" || code=$?
  echo "$* -> exit $code, stdout: $(cat "$tmp/out"), stderr: $(cat "$tmp/err")"
  test "$code" -eq "$want"
}

expect 0 out/utena repo add smoke https://example.com/o/smoke.git
expect 0 out/utena repo ls
test "$(cat "$tmp/out")" = "$(printf 'smoke\thttps://example.com/o/smoke.git')"
expect 1 out/utena repo add smoke https://example.com/o/other.git
expect 0 out/utena repo rm smoke
expect 3 out/utena repo rm smoke
expect 0 out/utena repo ls
test ! -s "$tmp/out"

echo "== a record survives a restart"
expect 0 out/utena repo add kept https://example.com/o/kept.git
export UTENA_CONFIG="$tmp/config.json"
code=0; stop || code=$?
test "$code" -eq 0
start "$tmp/fourth.log"
export UTENA_CONFIG="$tmp/client.json"
expect 0 out/utena repo ls
test "$(cat "$tmp/out")" = "$(printf 'kept\thttps://example.com/o/kept.git')"
test "$(grep -c 'migration applied' "$tmp/fourth.log" || true)" -eq 0

echo "== authentication"
mkdir "$tmp/notoken"
export UTENA_CONFIG="$tmp/notoken/client.json"
out/utena config set server "http://$listen"
expect 2 out/utena repo ls
test ! -s "$tmp/out"
unauth=$(curl -s -o /dev/null -w '%{http_code}' "http://$listen/hosts")
echo "GET /hosts without a token: $unauth"
test "$unauth" = 401
unauth=$(curl -s -o /dev/null -w '%{http_code}' "http://$listen/no/such/route")
echo "GET /no/such/route without a token: $unauth"
test "$unauth" = 401
open=$(curl -s -o /dev/null -w '%{http_code}' "http://$listen/healthz")
echo "GET /healthz without a token: $open"
test "$open" = 200
cp "$tmp/config.json" "$tmp/notoken/config.json"
export UTENA_CONFIG="$tmp/notoken/config.json"
expect 2 out/utena server
grep -q UTENA_TOKEN "$tmp/err"

export UTENA_CONFIG="$tmp/config.json"
code=0; stop || code=$?
echo "exit after SIGTERM: $code"
test "$code" -eq 0
echo "smoke ok"
