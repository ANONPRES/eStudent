#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./scripts/init-env.sh
if [ -z "${DOCKER_HOST:-}" ] && [ -z "${DOCKER_CONTEXT:-}" ] && ! docker info >/dev/null 2>&1; then
  task_socket="/run/user/$(id -u)/estudent-docker.sock"
  if [ -S "$task_socket" ]; then
    export DOCKER_HOST="unix://$task_socket"
  fi
fi
exec docker compose "$@"
