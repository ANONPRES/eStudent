#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./scripts/init-env.sh
set -a
. ./.env
set +a
go build -o bin/estudent ./cmd/estudent
./bin/estudent bootstrap --source instance/estudent.sqlite --data-dir instance/services
export IDENTITY_URL=http://127.0.0.1:5101 DIRECTORY_URL=http://127.0.0.1:5102 SCHEDULE_URL=http://127.0.0.1:5103 GRADES_URL=http://127.0.0.1:5104 CAMPUS_URL=http://127.0.0.1:5105 ASSISTANT_URL=http://127.0.0.1:5106
pids=""
cleanup() { for pid in $pids; do kill "$pid" 2>/dev/null || true; done; }
trap cleanup EXIT INT TERM
for item in identity:5101 directory:5102 schedule:5103 grades:5104 campus:5105 assistant:5106; do
  service=${item%:*}
  service_port=${item#*:}
  SERVICE="$service" LISTEN_ADDR="127.0.0.1:$service_port" ./bin/estudent &
  pids="$pids $!"
done
SERVICE=gateway LISTEN_ADDR="127.0.0.1:${GATEWAY_PORT:-$PORT}" ./bin/estudent &
pids="$pids $!"
wait
