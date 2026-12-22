#!/bin/sh
# Runs the app and (optionally) the Probross tunnel as one container.
# The container exits if either process dies; compose's
# restart: unless-stopped policy brings it back — the stack lives
# independently of any SSH session and stops only on `docker stop` /
# `make docker-down`.
set -u

# probross may write its config; the app user has no home directory
export HOME="${HOME:-/tmp}"
PORT="${PORT:-3000}"

echo "starting cards on 0.0.0.0:${PORT}"
cards &
app_pid=$!

tunnel_pid=""
if [ -n "${PROBROSS_TOKEN:-}" ]; then
  echo "starting probross tunnel -> http://127.0.0.1:${PORT}"
  probross tunnel --local "http://127.0.0.1:${PORT}" --token "${PROBROSS_TOKEN}" &
  tunnel_pid=$!
else
  echo "PROBROSS_TOKEN is not set - probross tunnel disabled" >&2
fi

shutdown() {
  echo "signal received, stopping"
  [ -n "$tunnel_pid" ] && kill "$tunnel_pid" 2>/dev/null
  kill "$app_pid" 2>/dev/null
  exit 0
}
trap shutdown TERM INT

# Wait until either process exits, then stop the other and exit so Docker
# restarts the container (crash recovery, token rotation, upgrades).
while kill -0 "$app_pid" 2>/dev/null; do
  if [ -n "$tunnel_pid" ] && ! kill -0 "$tunnel_pid" 2>/dev/null; then
    echo "probross tunnel exited" >&2
    kill "$app_pid" 2>/dev/null
    exit 1
  fi
  sleep 2
done
echo "app exited" >&2
[ -n "$tunnel_pid" ] && kill "$tunnel_pid" 2>/dev/null
exit 1
