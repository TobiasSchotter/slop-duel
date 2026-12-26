#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [[ -f secrets.enc.env ]]; then
  echo "Deploying slop-duel with SOPS-encrypted secrets.enc.env..."
  sudo SOPS_AGE_KEY_FILE=/etc/sops/age/keys.txt sops exec-env secrets.enc.env \
    'docker compose up -d --build --remove-orphans'
else
  echo "Deploying slop-duel without secrets.enc.env (local preview mode)..."
  sudo docker compose up -d --build --remove-orphans
fi

sleep 2
curl -sf http://127.0.0.1:8002/api/health && echo
