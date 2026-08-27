#!/usr/bin/env bash
set -euo pipefail

tmpdir=".benzhi-smoke.$$"
mkdir "${tmpdir}"
db="${tmpdir}/archive.db"
port_file="${tmpdir}/port"
log_file="${tmpdir}/server.log"

cleanup() {
  if [[ -n "${server_pid:-}" ]] && kill -0 "${server_pid}" 2>/dev/null; then
    kill "${server_pid}" 2>/dev/null || true
    wait "${server_pid}" 2>/dev/null || true
  fi
  rm -f "${db}" "${db}-shm" "${db}-wal" "${port_file}" "${log_file}" "${tmpdir}/nearshore-archive"
  rmdir "${tmpdir}" 2>/dev/null || true
}
trap cleanup EXIT

go build -o "${tmpdir}/nearshore-archive" ./cmd/server

port="18080"
ADDR="127.0.0.1:${port}" ARCHIVE_DB="${db}" "${tmpdir}/nearshore-archive" >"${log_file}" 2>&1 &
server_pid="$!"
printf '%s' "${port}" >"${port_file}"

for _ in $(seq 1 40); do
  if response="$(curl -fsS "http://127.0.0.1:${port}/api/v1/health" 2>/dev/null)"; then
    if [[ "${response}" == *'"status":"ok"'* ]]; then
      leg='{"id":"leg-smoke","name":"Smoke","epsg":4326,"starts_at":"2026-08-27T00:00:00Z","ends_at":"2026-08-27T02:00:00Z","version":1}'
      create_response="$(curl -fsS -X POST "http://127.0.0.1:${port}/api/v1/legs" -H 'content-type: application/json' -d "${leg}")"
      [[ "${create_response}" == *'"leg_id":"leg-smoke"'* ]]
      exit 0
    fi
  fi
  sleep 0.25
done

echo "service did not become healthy" >&2
cat "${log_file}" >&2 || true
exit 1
