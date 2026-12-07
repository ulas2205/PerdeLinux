#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
GO="${GO:-$HOME/opt/go/bin/go}"
"$GO" build -trimpath -o bin/perde ./cmd/perde
echo "Bitti: bin/perde"
