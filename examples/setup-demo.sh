#!/usr/bin/env bash
# Generates an age key pair and a SOPS-encrypted sample secret for local testing.
# Requires: age-keygen (from age) and sops on PATH.
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KEY_FILE="$DIR/age.txt"
PLAIN_FILE="$DIR/db.yaml"
ENC_FILE="$DIR/db.enc.yaml"

if ! command -v age-keygen >/dev/null; then echo "age-keygen not found (brew install age)"; exit 1; fi
if ! command -v sops       >/dev/null; then echo "sops not found (brew install sops)";      exit 1; fi

if [ ! -f "$KEY_FILE" ]; then
  age-keygen -o "$KEY_FILE"
fi
RECIPIENT="$(grep '^# public key:' "$KEY_FILE" | awk '{print $4}')"
echo "age recipient: $RECIPIENT"

cat > "$PLAIN_FILE" <<'YAML'
database:
  host: db.internal
  username: app
  password: s3cr3t-do-not-commit
api_token: sk-demo-0123456789
YAML

SOPS_AGE_RECIPIENTS="$RECIPIENT" sops --encrypt --age "$RECIPIENT" "$PLAIN_FILE" > "$ENC_FILE"
rm -f "$PLAIN_FILE"

echo
echo "Encrypted secret written to: $ENC_FILE"
echo "Private key:                 $KEY_FILE"
echo
echo "Install the plugin, then stage the key + secret on the host:"
echo "  docker plugin install --grant-all-permissions ghcr.io/zcube/docker-volume-sops:latest --alias sops"
echo "  sudo mkdir -p /etc/docker-secrets"
echo "  sudo cp $KEY_FILE /etc/docker-secrets/age.txt"
echo "  sudo cp $ENC_FILE /etc/docker-secrets/db.enc.yaml"
echo
echo "Use it:"
echo "  docker volume create -d sops -o source=/etc/docker-secrets/db.enc.yaml dbsecret"
echo "  docker run --rm -v dbsecret:/run/secrets:ro alpine cat /run/secrets/db.yaml"
