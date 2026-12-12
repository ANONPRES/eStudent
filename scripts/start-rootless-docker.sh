#!/bin/sh
set -eu
rootless_bin="$HOME/.local/lib/estudent-docker/docker-rootless-extras"
if [ ! -x "$rootless_bin/dockerd-rootless.sh" ]; then
  printf '%s\n' 'Rootless Docker tools are not installed. Use an existing Docker Engine or install rootless Docker.' >&2
  exit 1
fi
export PATH="$rootless_bin:$PATH"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export DOCKERD_ROOTLESS_ROOTLESSKIT_STATE_DIR="$XDG_RUNTIME_DIR/estudent-docker-rootless"
export DOCKERD_ROOTLESS_ROOTLESSKIT_NET=slirp4netns
exec "$rootless_bin/dockerd-rootless.sh" --data-root="$HOME/.local/share/estudent-docker" --host="unix://$XDG_RUNTIME_DIR/estudent-docker.sock" --storage-driver=overlay2
