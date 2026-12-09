#!/usr/bin/env bash
#!/bin/sh
# Perde - VPN / gizlilik uygulamasi
# Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
#
# Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
# Kapali kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
# kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
# telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

set -euo pipefail
cd "$(dirname "$0")/.."
GO="${GO:-$HOME/opt/go/bin/go}"
"$GO" build -trimpath -o bin/perde ./cmd/perde
echo "Bitti: bin/perde"
