#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ ! -f .env ]; then
  umask 077
  secret=$(openssl rand -hex 32)
  printf 'AUTH_SECRET=%s\nDEMO_MODE=true\nPORT=5200\n' "$secret" > .env
  printf '%s\n' 'Created .env'
fi
