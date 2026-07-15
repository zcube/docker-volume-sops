#!/usr/bin/env bash
# Assemble a managed-plugin rootfs by cross-compiling the static binary — no
# Docker build required. Layout matches config.json (bind dest, propagatedMount,
# socket dir). Usage: build-rootfs.sh [GOARCH] [OUTDIR]
set -euo pipefail

ARCH="${1:-$(go env GOARCH)}"
OUT="${2:-plugin}"
VERSION="${VERSION:-dev}"
TAG="${TAG:-$ARCH}"
ROOT="$OUT/rootfs"

cd "$(dirname "${BASH_SOURCE[0]}")/.."

rm -rf "$OUT"
mkdir -p "$ROOT/etc/ssl/certs" "$ROOT/etc/docker-secrets" \
         "$ROOT/run/docker/plugins" "$ROOT/var/lib/docker-secrets/volumes" "$ROOT/tmp"

echo "building binary for linux/$ARCH (version=$VERSION)..."
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
  go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o "$ROOT/docker-secrets" .

# CA bundle: only needed for cloud-KMS backends (arch-independent PEM). Optional.
for c in /etc/ssl/certs/ca-certificates.crt /etc/ssl/cert.pem; do
  if [ -f "$c" ]; then cp "$c" "$ROOT/etc/ssl/certs/ca-certificates.crt"; break; fi
done

# Per-tag build marker: keeps the rootfs digest unique per tag so pushing several
# tags from one daemon does not hit Docker's "content already exists" collision.
printf 'name=docker-volume-sops\nversion=%s\narch=%s\ntag=%s\n' \
  "$VERSION" "$ARCH" "$TAG" > "$ROOT/etc/docker-volume-sops.build"

cp config.json "$OUT/config.json"
echo "rootfs ready: $OUT (arch=$ARCH tag=$TAG)"
