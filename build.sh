#!/usr/bin/env bash
# pi_loc_env_wizard 一键构建 (Linux / macOS / Git Bash)
# 产物: pi-loc-env-wizard         本机平台
#       pi-loc-env-wizard.exe     Windows x86-64 (交叉编译)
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
"$GO" vet .

echo "[build] pi-loc-env-wizard ..."
"$GO" build -o pi-loc-env-wizard .
chmod +x pi-loc-env-wizard

echo "[build] pi-loc-env-wizard.exe ..."
GOOS=windows GOARCH=amd64 "$GO" build -o pi-loc-env-wizard.exe .

echo "[build] OK: $(pwd)/pi-loc-env-wizard & pi-loc-env-wizard.exe"
