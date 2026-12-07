#!/usr/bin/env bash
# Install Perde (Linux) system-wide and pre-scan app capabilities.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PREFIX="${PREFIX:-/usr/local/lib/perde}"

bash "$ROOT/scripts/build.sh"

sudo install -d -m 0755 "$PREFIX/bin" "$PREFIX/third_party/lists"
sudo install -m 0755 "$ROOT/bin/perde" "$PREFIX/bin/perde"
sudo install -m 0755 "$ROOT/ui/perde_gui.py" "$PREFIX/perde_gui.py"
sudo install -m 0755 "$ROOT/scripts/perde-helper.sh" "$PREFIX/perde-helper"
for f in "$ROOT"/third_party/lists/*.txt; do
  sudo install -m 0644 "$f" "$PREFIX/third_party/lists/"
done
sudo install -m 0644 "$ROOT/third_party/SHA256SUMS" "$PREFIX/third_party/SHA256SUMS"

# Passwordless helper (only the fixed helper binary, argument-allowlisted inside)
printf '%s ALL=(root) NOPASSWD: %s/perde-helper\n' "$(whoami)" "$PREFIX" | sudo tee /etc/sudoers.d/perde-helper >/dev/null
sudo visudo -cf /etc/sudoers.d/perde-helper >/dev/null
sudo chmod 0440 /etc/sudoers.d/perde-helper

sudo ln -sf "$PREFIX/bin/perde" /usr/local/bin/perde
sudo ln -sf "$PREFIX/perde_gui.py" /usr/local/bin/perde-gui

# Automatic capability scan at install time: fills ~/.config/perde/capability-cache.json
python3 - <<'PY'
import importlib.util
spec = importlib.util.spec_from_file_location("perde_gui", "/usr/local/lib/perde/perde_gui.py")
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
apps = m.list_applications()
kept = sum(1 for a in apps if m._is_internet_app(a))
m._save_cap_cache_if_dirty()
print(f"Capability scan: {kept}/{len(apps)} apps can connect")
PY

echo "Perde installed to $PREFIX (scan cache ready)."
