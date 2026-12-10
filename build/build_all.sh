#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

mkdir -p dist/istoreos/init.d

echo "[1/3] Building Windows tray (GUI subsystem, no console window)..."
CGO_ENABLED=0 go build -trimpath -mod=vendor -ldflags "-H windowsgui -s -w" \
  -o "dist/远程启动服务端.exe" ./cmd/tray

echo "[2/3] Building gateway linux/amd64..."
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -mod=vendor -ldflags "-s -w" \
  -o dist/istoreos/remote-gateway-linux-amd64 ./cmd/gateway

echo "[3/3] Building gateway linux/arm64..."
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -mod=vendor -ldflags "-s -w" \
  -o dist/istoreos/remote-gateway-linux-arm64 ./cmd/gateway

cp -f configs/gateway.example.json dist/istoreos/gateway.example.json
cp -f deploy/istoreos/init.d/remote-gateway dist/istoreos/init.d/remote-gateway
chmod +x dist/istoreos/init.d/remote-gateway

if [[ "${1:-}" == "apk" ]]; then
  echo "[extra] Building Android APK..."
  (cd android && flutter pub get && flutter build apk --release)
  cp -f android/build/app/outputs/flutter-apk/app-release.apk dist/remote-launcher.apk
fi

echo
echo "Build OK. Output in dist/"
