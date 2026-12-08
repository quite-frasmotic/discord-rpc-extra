#!/usr/bin/env bash
# Builds the share service image for arm64 and loads it on a test VM over SSH.
#
#   ./dev-deploy.sh [compose dir on the VM]
#
# With a compose directory (the one holding compose.yaml, or a central compose.yaml that includes
# it), also recreates only the discord-rpc-sharing service there with the dev image, which
# compose.yaml picks up through SHARING_IMAGE.
set -euo pipefail

if [[ -z "${HOST:-}" ]]; then
  read -rp "SSH host: " HOST
fi
[[ -n "$HOST" ]] || { echo "No SSH host given" >&2; exit 1; }
IMAGE=discord-rpc-sharing:dev
cd "$(dirname "$0")"

echo "Building $IMAGE for linux/arm64"
docker build --platform linux/arm64 -t "$IMAGE" .

echo "Loading it on $HOST"
docker save "$IMAGE" | gzip | ssh "$HOST" 'gunzip | docker load'

if [[ $# -ge 1 ]]; then
  echo "Restarting the service in $1 on $HOST"
  ssh "$HOST" "cd $(printf %q "$1") && SHARING_IMAGE=$IMAGE docker compose up -d discord-rpc-sharing && docker compose ps discord-rpc-sharing"
else
  echo "Loaded. To run it: SHARING_IMAGE=$IMAGE docker compose up -d discord-rpc-sharing (in the compose directory on $HOST)"
fi
