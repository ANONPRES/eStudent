#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./scripts/compose.sh up -d ollama
./scripts/compose.sh exec -T ollama ollama pull qwen3:4b
./scripts/compose.sh exec -T ollama ollama run qwen3:4b '' </dev/null
