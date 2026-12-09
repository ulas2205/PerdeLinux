#!/usr/bin/env bash
#!/bin/sh
# Perde - VPN / gizlilik uygulamasi
# Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
#
# Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
# Kapali kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
# kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
# telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

# Install Perde (Linux) system-wide and pre-scan app capabilities.
#
# VARSAYILAN: PASIF kurulum. Sistem acilista hicbir kanal BASLATILMAZ;
# kullanici her kanali kendi kill switch'inden acar. Otomatik baslatma
# istenirse:  sudo ./scripts/install.sh --with-autostart
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PREFIX="${PREFIX:-/usr/local/lib/perde}"

# ONEMLI: Bu betik "sudo" ile calistiginda $HOME ve $(whoami) root'a doner.
# Kurulumun GERCEK kullanicinin hesabina yapilmasi icin SUDO_USER kullanilir;
# aksi halde sudoers kurali root'a yazilir ve kullanici parolasiz yetki kaybeder,
# ayar dosyalari da /root altinda kalir.
TARGET_USER="${SUDO_USER:-}"
if [ -z "$TARGET_USER" ] || [ "$TARGET_USER" = "root" ]; then
  TARGET_USER="$(logname 2>/dev/null || echo "${USER:-root}")"
fi
TARGET_HOME="$(getent passwd "$TARGET_USER" | cut -d: -f6)"
if [ -z "$TARGET_HOME" ]; then
  echo "Kullanici home dizini bulunamadi: $TARGET_USER" >&2
  exit 1
fi
export HOME="$TARGET_HOME"
echo "Kurulum hedefi: kullanici=$TARGET_USER home=$TARGET_HOME"

WITH_AUTOSTART=0
for a in "$@"; do
  case "$a" in
    --with-autostart) WITH_AUTOSTART=1 ;;
    -h|--help)
      echo "kullanim: sudo $0 [--with-autostart]"
      echo "  --with-autostart  oturum acilinda kill switch'a gore kanallari baslatir (varsayilan: KAPALI)"
      exit 0 ;;
    *) echo "bilinmeyen arguman: $a" >&2; exit 2 ;;
  esac
done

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
# Kural SADECE gercek kullaniciya yazilir (root'a degil).
printf '%s ALL=(root) NOPASSWD: %s/perde-helper\n' "$TARGET_USER" "$PREFIX" | sudo tee /etc/sudoers.d/perde-helper >/dev/null
sudo visudo -cf /etc/sudoers.d/perde-helper >/dev/null
sudo chmod 0440 /etc/sudoers.d/perde-helper
echo "Parolasiz yetki kurali yazildi: $TARGET_USER"

sudo ln -sf "$PREFIX/bin/perde" /usr/local/bin/perde
sudo ln -sf "$PREFIX/perde_gui.py" /usr/local/bin/perde-gui

# Installed-commit stamp + repo path (for GUI updater / update checks)
COMMIT_HASH="$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || echo unknown)"
printf '%s\n' "$COMMIT_HASH" | sudo tee "$PREFIX/COMMIT" >/dev/null
mkdir -p "$TARGET_HOME/.config/perde" "$TARGET_HOME/.local/state/perde"
chown -R "$TARGET_USER" "$TARGET_HOME/.config/perde" "$TARGET_HOME/.local/state/perde"
printf '%s\n' "$ROOT" >"$TARGET_HOME/.config/perde/repo-path"
printf '%s\n' "$COMMIT_HASH" >"$TARGET_HOME/.local/state/perde/installed-commit"

# Ilk kurulum: TUM kanallar kapali (kill switch'lar off). Kullanici her kanali
# kendi anahtariyla acar. Var olan ayar dosyasi ASLA ezilmez.
SETTINGS_FILE="$TARGET_HOME/.config/perde/settings.json"
if [ ! -f "$SETTINGS_FILE" ]; then
  cat >"$SETTINGS_FILE" <<'JSON'
{
  "dnscrypt": {
    "blocklist": "unified"
  },
  "firewall": {
    "allow_ipv4": true,
    "allow_ipv6": false,
    "block_http": false,
    "kill_switch_dns": false,
    "kill_switch_i2p": false,
    "kill_switch_tor": false,
    "kill_switch_wg": false
  },
  "wg": {
    "selected_profile": ""
  }
}
JSON
  chmod 0600 "$SETTINGS_FILE"
  echo "Ilk kurulum ayarlari yazildi (tum kanallar kapali)."
fi

# Otomatik baslatma: PASIF varsayilan. --with-autostart verildiginde servisler
# kurulur ve etkinlestirilir; "perde start enabled" yalnizca kill switch'i
# ACIK olan kanallari baslatir (kapali kanallar hicbir zaman otomatik acilmaz).
TARGET_UID="$(id -u "$TARGET_USER")"
TARGET_RUN="/run/user/$TARGET_UID"
# systemctl --user da hedef kullaniciyi hedeflemeli (root oturumu degil).
user_systemctl() {
  if [ "$(id -u)" -eq 0 ]; then
    sudo -u "$TARGET_USER" env XDG_RUNTIME_DIR="$TARGET_RUN" DBUS_SESSION_BUS_ADDRESS="unix:path=$TARGET_RUN/bus" systemctl --user "$@"
  else
    systemctl --user "$@"
  fi
}

if [ "$WITH_AUTOSTART" -eq 1 ]; then
  sudo -u "$TARGET_USER" install -d -m 0755 "$TARGET_HOME/.config/systemd/user"
  sudo -u "$TARGET_USER" install -m 0644 "$ROOT/scripts/systemd/perde.service" "$TARGET_HOME/.config/systemd/user/perde.service"
  sudo -u "$TARGET_USER" install -m 0644 "$ROOT/scripts/systemd/perde-watch.service" "$TARGET_HOME/.config/systemd/user/perde-watch.service"
  user_systemctl daemon-reload
  user_systemctl enable --now perde.service perde-watch.service
  echo "Otomatik baslatma etkin (yalnizca kill switch'i acik kanallar)."
else
  # Pasif kurulum: varolan servisleri de temizle (eski surumden kalma olabilir).
  user_systemctl disable --now perde.service 2>/dev/null || true
  user_systemctl disable --now perde-watch.service 2>/dev/null || true
  rm -f "$TARGET_HOME/.config/systemd/user/perde.service" \
        "$TARGET_HOME/.config/systemd/user/perde-watch.service" \
        "$TARGET_HOME/.config/systemd/user/default.target.wants/perde.service" \
        "$TARGET_HOME/.config/systemd/user/default.target.wants/perde-watch.service"
  user_systemctl daemon-reload 2>/dev/null || true
  echo "Otomatik baslatma KAPALI (pasif kurulum)."
fi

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
