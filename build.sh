#!/usr/bin/env bash
# pi_loc_env_wizard 一键构建 (Linux / macOS / Git Bash)
# 产物: pi-env / pi-env.exe    向导 (本机平台 / Windows x86-64 交叉编译)
#       pi-ui / pi-ui.exe      环境启动器 (本机平台 / Windows x86-64 交叉编译)
set -e

cd "$(dirname "${BASH_SOURCE[0]:-$0}")"

# ---- 定位 go: PATH > ~/sdk/go*/bin > /usr/local/go/bin ----
GO="$(command -v go 2>/dev/null || true)"
if [ -z "$GO" ]; then
    for d in "$HOME"/sdk/go*/bin; do
        if [ -x "$d/go" ]; then
            GO="$d/go"
        fi
    done
fi
if [ -z "$GO" ] && [ -x /usr/local/go/bin/go ]; then
    GO=/usr/local/go/bin/go
fi
if [ -z "$GO" ]; then
    echo "[build] ERROR: not find go toolchain" >&2
    exit 1
fi
echo "[build] go: $GO"

echo "[build] vet ..."
"$GO" vet . ./cmd/pi-ui

echo "[build] pi-env ..."
"$GO" build -o pi-env .
chmod +x pi-env

echo "[build] pi-env.exe ..."
GOOS=windows GOARCH=amd64 "$GO" build -o pi-env.exe .

echo "[build] pi-ui ..."
"$GO" build -o pi-ui ./cmd/pi-ui
chmod +x pi-ui

echo "[build] pi-ui.exe ..."
GOOS=windows GOARCH=amd64 "$GO" build -o pi-ui.exe ./cmd/pi-ui

echo "[build] OK: $(pwd)/pi-env & pi-env.exe & pi-ui & pi-ui.exe"
