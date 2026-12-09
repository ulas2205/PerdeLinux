#!/usr/bin/env python3
"""Perde - VPN / gizlilik uygulamasi.
Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.

Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
Kapali kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.
"""

"""Perde masaüstü arayüzü (GTK3) — kartlı, sade dilli ana ekran."""
import glob
import ipaddress
import json
import os
import re
import shlex
import shutil
import socket
import subprocess
import sys
import threading
import time

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
from gi.repository import Gdk, GLib, Gtk, Pango  # noqa: E402

CSS_DARK = b"""
window { background-color: #23272f; font-size: 10pt; }
label { color: #eceff4; font-size: 10pt; }
.dim { color: #9aa3b2; font-size: 9.5pt; }
.card { background-color: #2b303b; border-radius: 10px; padding: 6px 10px; }
button { border-radius: 8px; padding: 3px 9px; font-size: 10pt; }
button.accent { background-color: #2f81f7; color: #ffffff; }
button.stop { background-color: #3a3f4b; color: #eceff4; }
entry { border-radius: 6px; padding: 5px 8px; }
button.toggle-on { background-color: #2ea043; color: #ffffff; }
button.toggle-on label { color: #ffffff; }
button.blocked-on { background-color: #b62324; color: #ffffff; }
button.blocked-on label { color: #ffffff; }
.approw { background-color: #2b303b; border-radius: 8px; padding: 3px 8px; }
"""

CSS = CSS_DARK

CSS_LIGHT = b"""
window { background-color: #f2f4f8; font-size: 10pt; }
label { color: #24292f; font-size: 10pt; }
.dim { color: #6a737d; font-size: 9.5pt; }
.card { background-color: #ffffff; border-radius: 10px; padding: 6px 10px; }
button { border-radius: 8px; padding: 3px 9px; font-size: 10pt; }
button.accent { background-color: #2f81f7; color: #ffffff; }
button.stop { background-color: #d0d7de; color: #24292f; }
entry { border-radius: 6px; padding: 5px 8px; }
button.toggle-on { background-color: #2ea043; color: #ffffff; }
button.toggle-on label { color: #ffffff; }
button.blocked-on { background-color: #b62324; color: #ffffff; }
button.blocked-on label { color: #ffffff; }
.approw { background-color: #ffffff; border-radius: 8px; padding: 3px 8px; }
"""


def is_dark_theme():
    override = os.environ.get("PERDE_THEME", "").strip().lower()
    if override == "light":
        return False
    if override == "dark":
        return True
    try:
        settings = Gtk.Settings.get_default()
        if settings is not None:
            if settings.get_property("gtk-application-prefer-dark-theme"):
                return True
            theme_name = settings.get_property("gtk-theme-name") or ""
            return "dark" in str(theme_name).lower()
    except Exception:
        pass
    return True


def find_perde():
    env = os.environ.get("PERDE_BIN")
    if env:
        return env
    w = shutil.which("perde")
    if w:
        return w
    if os.path.exists("/usr/local/bin/perde"):
        return "/usr/local/bin/perde"
    here = os.path.dirname(os.path.abspath(__file__))
    cand = os.path.join(here, "..", "bin", "perde")
    if os.path.exists(cand):
        return cand
    return "perde"


PERDE = find_perde()
TOR_LOG = os.path.expanduser("~/.local/state/perde/logs/tor.log")


def current_lang():
    for key in ("PERDE_LANG", "LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"):
        v = (os.environ.get(key) or "").strip().lower()
        if key == "LANGUAGE":
            v = v.split(":")[0]
        if v.startswith("tr"):
            return "tr"
        if v.startswith("de"):
            return "de"
        if v.startswith("en"):
            return "en"
    return "en"


LANG = current_lang()

STRINGS = {
    "tr": {
        "subtitle": "İnternete perde çek — gizlilik araçların tek yerden",
        "mod_tor": "Trafiğini Tor ağından geçirir — izini kaybettirir",
        "mod_dnscrypt": "Alan adı sorgularını şifreler",
        "mod_i2p": "Gizli ağ içi servislere erişim",
        "start": "▶  Başlat",
        "stop": "■  Durdur",
        "working": "Çalışıyor…",
        "connecting": "● Bağlanıyor… %{pct}",
        "connected_tor": "● Bağlı — Tor devrede",
        "running": "● Çalışıyor",
        "closed": "○ Kapalı",
        "log_empty": "(günlük boş)",
        "log_not_found": "(Tor günlüğü bulunamadı)",
        "log_title": "Bağlantı günlüğü (Tor)",
        "trial_licensed": "✅ <b>Lisanslı</b> — kahven için teşekkürler!",
        "trial_days": "⏳ <b>Deneme süresi:</b> {days} gün kaldı",
        "trial_expired": "⚠ <b>Deneme süresi doldu</b> — kahve ile açmak için aşağıdan devam et",
        "refresh": "↻  Yenile",
        "coffee_support": "☕  Kahve ile destekle",
        "unlock_open": "🔑  Lisansı aç…",
        "coffee_dialog_title": "☕ Kahve ile destek ol",
        "node_countries_title": "<b>Düğüm ülkeleri</b>",
        "excluded_prefix": "Dışlananlar: ",
        "choose_countries": "Ülkeleri seç…",
        "no_countries": "yok (tüm ülkeler kullanılabilir)",
        "countries_dialog_title": "Dışlanacak düğüm ülkeleri",
        "countries_hint": "İşaretli ülkelerin Tor düğümleri kullanılmaz (katı dışlama). Değişiklik Tor yeniden başlatılınca uygulanır.",
        "five_add": "5 Göz'ü ekle",
        "turkey_add": "Türkiye'yi ekle",
        "clear": "Temizle",
        "cancel": "İptal",
        "save": "Kaydet",
        "countries_saved": "Düğüm ülkeleri kaydedildi: {countries} — Tor'u yeniden başlatınca uygulanır.",
        "countries_save_error": "Ülkeler kaydedilemedi: {error}",
        "mode_save_error": "Mod kaydedilemedi: {error}",
        "save_error": "Kaydedilemedi: {error}",
        "routing_done": "routing apply bitti",
        "apps_title": "<b>Uygulamalar</b>",
        "apps_hint": "Kapalıyken yalnız yeşil TOR'lu uygulamalar Tor'dan geçer. Seçim kaydedilir.",
        "global_title": "<b>Tüm sistem Tor</b>",
        "global_desc": "Açıkken bütün sistem Tor'dan geçer; uygulama seçimleri bekler. Kapalıyken yalnız seçili uygulamalar Tor'a gider.",
        "global_wg_title": "<b>Tüm sistem WG</b>",
        "global_wg_desc": "Açıkken bütün sistem seçili WireGuard profilinden geçer; DNS de WG üzerinden gider.",
        "global_wg_on_msg": "Tüm sistem WG açılıyor…",
        "global_wg_done": "Tüm sistem WG: {last}",
        "wg_add_profile": "Profil ekle…",
        "wg_profile": "WireGuard Profili",
        "global_on_msg": "Tüm sistem Tor açılıyor…",
        "global_on_done": "Tüm sistem Tor: {last}",
        "global_off_msg": "Yalnız seçili uygulamalar Tor'a gidiyor — uygulanıyor…",
        "global_off_done": "Seçili uygulamalar modu: {last}",
        "app_not_found": "Uygulama komutu bulunamadı: {app_id}",
        "browser_open": "Tarayıcı zaten açık — önce tamamen kapatıp sonra ▶ ile başlat (yoksa proxy bayrağı işlemez)",
        "with_proxy": " (Tor proxy bayrağıyla)",
        "app_started": "{app} başlatıldı{note}",
        "app_start_failed": "Başlatılamadı: {error}",
        "on": "açık",
        "off": "kapalı",
        "applying": "uygulanıyor…",
        "app_tor_state": "{app}: TOR {state} — uygulanıyor…",
        "wg_on_priority": "{app}: WG açık — Tor bu uygulama için devre dışı (WG öncelikli)",
        "wg_off": "{app}: WG kapalı",
        "with_i2p_proxy": " (I2P proxy ile)",
        "i2p_on_priority": "{app}: I2P açık — proxy yalnız Perde ▶ ile başlatılanlarda uygulanır",
        "i2p_off": "{app}: I2P kapalı",
        "block_internet": "İnterneti kapat/aç",
        "bulk_all_tooltip": "Alttaki tüm uygulamalar için aç/kapat",
        "bulk_applied": "{channel}: tüm uygulamalar {state} — uygulanıyor…",
        "update_btn": "Güncelle",
        "update_available": "Yeni sürüm var — Güncelle’ye basın",
        "update_none": "Güncel sürüm kullanılıyor",
        "update_check_failed": "Kontrol yapılamadı (ağ?)",
        "update_no_repo": "Repo yolu bulunamadı (kurulum repodan yapılmalı)",
        "update_dirty": "Repo kirli — önce değişiklikleri temizleyin",
        "update_failed": "Güncelleme başarısız: {error}",
        "update_done": "Güncelleme kuruldu, başlatılıyor…",
        "update_confirm": "Son değişiklikler repodan çekilip kurulacak ve uygulama yeniden başlayacak. Sürdür?",
        "update_interval": "Kontrol:",
        "interval_off": "Kapalı",
        "interval_daily": "Günlük",
        "interval_weekly": "Haftalık",
        "interval_monthly": "Aylık",
        "killswitch": "Kill switch",
        "internet_blocked": "{app}: internet kapatıldı — dış bağlantılar engelli",
        "internet_allowed": "{app}: internet açık",
        "module_stopped": "{mod} durduruldu: {last}",
        "unlock_title": "Lisansı Aç",
        "open": "Aç",
        "unlock_label": "Full kullanım anahtarı (veya master key):",
        "unlock_placeholder": "Anahtarı buraya yapıştır…",
        "unlock_master": "Bu bir master key (geliştirici)",
        "unlock_hint": "Anahtar, kahve desteği sonrası geliştiriciden alınır. Makine kimliğin: {mid}",
        "no_result": "sonuç yok",
        "block_ip_menu": "IP'yi engelle: {ip}",
        "block_app_menu": "Uygulamayı engelle: {app}",
        "blocked_ips_title": "Engelli IP'ler",
        "bl_off": "Kapalı", "bl_unified": "Reklam", "bl_fakenews": "+Haber", "bl_gambling": "+Kumar", "bl_porn": "+Yetişkin",
        "group_live": "Canlı", "group_app": "Uyg.", "group_country": "Ülke", "group_ip": "IP", "search_app": "ara…",
        "connections_empty": "(aktif bağlantı yok)",
        "tor_log_sep": "--- Tor günlüğü ---",
    },
    "en": {
        "subtitle": "Draw the curtain on the internet — privacy tools in one place",
        "mod_tor": "Routes your traffic through Tor — leave no trace",
        "mod_dnscrypt": "Encrypts domain name queries",
        "mod_i2p": "Access services inside the I2P network",
        "start": "▶  Start",
        "stop": "■  Stop",
        "working": "Working…",
        "connecting": "● Connecting… {pct}%",
        "connected_tor": "● Connected — Tor active",
        "running": "● Running",
        "closed": "○ Off",
        "log_empty": "(log empty)",
        "log_not_found": "(Tor log not found)",
        "log_title": "Connection log (Tor)",
        "trial_licensed": "✅ <b>Licensed</b> — thanks for the coffee!",
        "trial_days": "⏳ <b>Trial:</b> {days} day(s) left",
        "trial_expired": "⚠ <b>Trial ended</b> — continue below to unlock with a coffee",
        "refresh": "↻  Refresh",
        "coffee_support": "☕  Support with a coffee",
        "unlock_open": "🔑  Open license…",
        "coffee_dialog_title": "☕ Support with a coffee",
        "node_countries_title": "<b>Node countries</b>",
        "excluded_prefix": "Excluded: ",
        "choose_countries": "Choose countries…",
        "no_countries": "none (all countries may be used)",
        "countries_dialog_title": "Countries to exclude",
        "countries_hint": "Tor nodes in checked countries will not be used (strict exclusion). Changes apply after Tor restarts.",
        "five_add": "Add Five Eyes",
        "turkey_add": "Add Türkiye",
        "clear": "Clear",
        "cancel": "Cancel",
        "save": "Save",
        "countries_saved": "Node countries saved: {countries} — applies after Tor restarts.",
        "countries_save_error": "Could not save countries: {error}",
        "mode_save_error": "Could not save mode: {error}",
        "save_error": "Could not save: {error}",
        "routing_done": "routing apply finished",
        "apps_title": "<b>Applications</b>",
        "apps_hint": "When off, only apps with green TOR go through Tor. Selection is saved.",
        "global_title": "<b>Whole-system Tor</b>",
        "global_desc": "When on, the whole system goes through Tor and app selections wait. When off, only selected apps go through Tor.",
        "global_wg_title": "<b>Whole-system WG</b>",
        "global_wg_desc": "When on, the whole system goes through the selected WireGuard profile; DNS also goes via WG.",
        "global_wg_on_msg": "Enabling whole-system WG…",
        "global_wg_done": "Whole-system WG: {last}",
        "wg_add_profile": "Add profile…",
        "wg_profile": "WireGuard Profile",
        "global_on_msg": "Enabling whole-system Tor…",
        "global_on_done": "Whole-system Tor: {last}",
        "global_off_msg": "Only selected apps go through Tor — applying…",
        "global_off_done": "Selected-apps mode: {last}",
        "app_not_found": "Application command not found: {app_id}",
        "browser_open": "Browser is already open — close it fully first, then start with ▶ (otherwise the proxy flag won't apply)",
        "with_proxy": " (with Tor proxy flag)",
        "app_started": "{app} started{note}",
        "app_start_failed": "Could not start: {error}",
        "on": "on",
        "off": "off",
        "applying": "applying…",
        "app_tor_state": "{app}: TOR {state} — applying…",
        "wg_on_priority": "{app}: WG on — Tor disabled for this app (WG priority)",
        "wg_off": "{app}: WG off",
        "with_i2p_proxy": " (with I2P proxy)",
        "i2p_on_priority": "{app}: I2P on — proxy applies only when launched via Perde ▶",
        "i2p_off": "{app}: I2P off",
        "block_internet": "Block/unblock internet",
        "bulk_all_tooltip": "Toggle for all apps below",
        "bulk_applied": "{channel}: all apps {state} — applying…",
        "update_btn": "Update",
        "update_available": "Update available — press Update",
        "update_none": "Up to date",
        "update_check_failed": "Check failed (network?)",
        "update_no_repo": "Repo path not found (install must be from the repo)",
        "update_dirty": "Repo dirty — clean changes first",
        "update_failed": "Update failed: {error}",
        "update_done": "Update installed, restarting…",
        "update_confirm": "Latest changes will be pulled from the repo, installed, and the app restarted. Continue?",
        "update_interval": "Check:",
        "interval_off": "Off",
        "interval_daily": "Daily",
        "interval_weekly": "Weekly",
        "interval_monthly": "Monthly",
        "killswitch": "Kill switch",
        "internet_blocked": "{app}: internet blocked — external connections denied",
        "internet_allowed": "{app}: internet allowed",
        "module_stopped": "{mod} stopped: {last}",
        "unlock_title": "Open License",
        "open": "Open",
        "unlock_label": "Full-usage key (or master key):",
        "unlock_placeholder": "Paste the key here…",
        "unlock_master": "This is a master key (developer)",
        "unlock_hint": "The key is given by the developer after coffee support. Your machine ID: {mid}",
        "no_result": "no result",
        "block_ip_menu": "Block IP: {ip}",
        "block_app_menu": "Block app: {app}",
        "blocked_ips_title": "Blocked IPs",
        "bl_off": "Off", "bl_unified": "Ads", "bl_fakenews": "+News", "bl_gambling": "+Gambling", "bl_porn": "+Adult",
        "group_live": "Live", "group_app": "App", "group_country": "Country", "group_ip": "IP", "search_app": "search…",
        "connections_empty": "(no active connections)",
        "tor_log_sep": "--- Tor log ---",
    },
    "de": {
        "subtitle": "Vorhang vor das Internet — Privatsphäre-Tools an einem Ort",
        "mod_tor": "Leitet deinen Verkehr durch das Tor-Netz — keine Spur",
        "mod_dnscrypt": "Verschlüsselt DNS-Anfragen",
        "mod_i2p": "Zugang zu Diensten im I2P-Netz",
        "start": "▶  Starten",
        "stop": "■  Stoppen",
        "working": "Läuft…",
        "connecting": "● Verbinde… %{pct}",
        "connected_tor": "● Verbunden — Tor aktiv",
        "running": "● Läuft",
        "closed": "○ Aus",
        "log_empty": "(Protokoll leer)",
        "log_not_found": "(Tor-Protokoll nicht gefunden)",
        "log_title": "Verbindungsprotokoll (Tor)",
        "trial_licensed": "✅ <b>Lizenziert</b> — danke für den Kaffee!",
        "trial_days": "⏳ <b>Testzeitraum:</b> noch {days} Tage",
        "trial_expired": "⚠ <b>Testzeitraum beendet</b> — fahre unten fort, um mit einem Kaffee freizuschalten",
        "refresh": "↻  Aktualisieren",
        "coffee_support": "☕  Mit einem Kaffee unterstützen",
        "unlock_open": "🔑  Lizenz öffnen…",
        "coffee_dialog_title": "☕ Mit einem Kaffee unterstützen",
        "node_countries_title": "<b>Knotenländer</b>",
        "excluded_prefix": "Ausgeschlossen: ",
        "choose_countries": "Länder auswählen…",
        "no_countries": "keine (alle Länder nutzbar)",
        "countries_dialog_title": "Auszuschließende Knotenländer",
        "countries_hint": "Tor-Knoten in markierten Ländern werden nicht verwendet (strenge Sperrung). Änderungen wirken nach einem Neustart von Tor.",
        "five_add": "5 Augen hinzufügen",
        "turkey_add": "Türkei hinzufügen",
        "clear": "Löschen",
        "cancel": "Abbrechen",
        "save": "Speichern",
        "countries_saved": "Knotenländer gespeichert: {countries} — wirkt nach einem Neustart von Tor.",
        "countries_save_error": "Länder konnten nicht gespeichert werden: {error}",
        "mode_save_error": "Modus konnte nicht gespeichert werden: {error}",
        "save_error": "Speichern fehlgeschlagen: {error}",
        "routing_done": "routing apply abgeschlossen",
        "apps_title": "<b>Anwendungen</b>",
        "apps_hint": "Wenn aus, geht nur Verkehr von Apps mit grünem TOR durch Tor. Die Auswahl wird gespeichert.",
        "global_title": "<b>Gesamtsystem-Tor</b>",
        "global_desc": "Wenn aktiv, geht das gesamte System durch Tor; die App-Auswahl wartet. Wenn aus, gehen nur ausgewählte Apps durch Tor.",
        "global_wg_title": "<b>Gesamtsystem-WG</b>",
        "global_wg_desc": "Wenn aktiv, geht das gesamte System über das ausgewählte WireGuard-Profil; DNS läuft ebenfalls über WG.",
        "global_wg_on_msg": "Gesamtsystem-WG wird aktiviert…",
        "global_wg_done": "Gesamtsystem-WG: {last}",
        "wg_add_profile": "Profil hinzufügen…",
        "wg_profile": "WireGuard-Profil",
        "global_on_msg": "Gesamtsystem-Tor wird aktiviert…",
        "global_on_done": "Gesamtsystem-Tor: {last}",
        "global_off_msg": "Nur ausgewählte Apps gehen durch Tor — wird angewendet…",
        "global_off_done": "Modus für ausgewählte Apps: {last}",
        "app_not_found": "Anwendungskommando nicht gefunden: {app_id}",
        "browser_open": "Browser ist bereits geöffnet — erst vollständig schließen, dann mit ▶ starten (sonst wirkt die Proxy-Flagge nicht)",
        "with_proxy": " (mit Tor-Proxy-Flagge)",
        "app_started": "{app} gestartet{note}",
        "app_start_failed": "Start fehlgeschlagen: {error}",
        "on": "an",
        "off": "aus",
        "applying": "wird angewendet…",
        "app_tor_state": "{app}: TOR {state} — wird angewendet…",
        "wg_on_priority": "{app}: WG an — Tor für diese App deaktiviert (WG-Vorrang)",
        "wg_off": "{app}: WG aus",
        "with_i2p_proxy": " (mit I2P-Proxy)",
        "i2p_on_priority": "{app}: I2P an — Proxy wirkt nur beim Start über Perde ▶",
        "i2p_off": "{app}: I2P aus",
        "block_internet": "Internet sperren/freigeben",
        "bulk_all_tooltip": "Für alle Apps unten ein/aus",
        "bulk_applied": "{channel}: alle Apps {state} — wird angewendet…",
        "update_btn": "Aktualisieren",
        "update_available": "Update verfügbar — Aktualisieren drücken",
        "update_none": "Aktuell",
        "update_check_failed": "Prüfung fehlgeschlagen (Netzwerk?)",
        "update_no_repo": "Repo-Pfad nicht gefunden (Installation aus dem Repo nötig)",
        "update_dirty": "Repo schmutzig — zuerst Änderungen bereinigen",
        "update_failed": "Update fehlgeschlagen: {error}",
        "update_done": "Update installiert, Start neu…",
        "update_confirm": "Neuste Änderungen werden aus dem Repo geholt, installiert, die App neu gestartet. Fortfahren?",
        "update_interval": "Prüfung:",
        "interval_off": "Aus",
        "interval_daily": "Täglich",
        "interval_weekly": "Wöchentlich",
        "interval_monthly": "Monatlich",
        "killswitch": "Kill-Switch",
        "internet_blocked": "{app}: Internet gesperrt — externe Verbindungen blockiert",
        "internet_allowed": "{app}: Internet erlaubt",
        "module_stopped": "{mod} gestoppt: {last}",
        "unlock_title": "Lizenz öffnen",
        "open": "Öffnen",
        "unlock_label": "Schlüssel für die Vollnutzung (oder Master-Key):",
        "unlock_placeholder": "Schlüssel hier einfügen…",
        "unlock_master": "Dies ist ein Master-Key (Entwickler)",
        "unlock_hint": "Der Schlüssel wird nach der Kaffee-Unterstützung vom Entwickler gegeben. Deine Maschinen-ID: {mid}",
        "no_result": "kein Ergebnis",
        "block_ip_menu": "IP blockieren: {ip}",
        "block_app_menu": "App blockieren: {app}",
        "blocked_ips_title": "Blockierte IPs",
        "bl_off": "Aus", "bl_unified": "Werbung", "bl_fakenews": "+News", "bl_gambling": "+Glücksspiel", "bl_porn": "+Erwachsene",
        "group_live": "Live", "group_app": "App", "group_country": "Land", "group_ip": "IP", "search_app": "suche…",
        "connections_empty": "(keine aktiven Verbindungen)",
        "tor_log_sep": "--- Tor-Protokoll ---",
    },
}


def t(key, **kw):
    s = STRINGS.get(LANG, {}).get(key) or STRINGS["en"].get(key) or key
    return s.format(**kw) if kw else s


MODULES = [
    ("tor", "Tor", t("mod_tor"), 9050),
    ("dnscrypt", "DNSCrypt", t("mod_dnscrypt"), 5354),
    ("i2p", "I2P", t("mod_i2p"), 7070),
]


def run_perde(args, timeout=180):
    try:
        p = subprocess.run(
            [PERDE] + list(args), capture_output=True, text=True, timeout=timeout
        )
        return p.returncode, ((p.stdout or "") + (p.stderr or "")).strip()
    except Exception as e:  # noqa: BLE001
        return 1, str(e)


def port_open(port):
    try:
        with socket.create_connection(("127.0.0.1", port), timeout=0.25):
            return True
    except OSError:
        return False


def tor_percent():
    try:
        with open(TOR_LOG, "r", errors="replace") as f:
            lines = f.readlines()[-80:]
    except OSError:
        return None
    pct = None
    for line in lines:
        m = re.search(r"Bootstrapped (\d+)%", line)
        if m:
            pct = int(m.group(1))
    return pct


APP_ROUTING_FILE = os.path.expanduser("~/.config/perde/app-routing.json")
ROUTING_MODE_FILE = os.path.expanduser("~/.config/perde/routing-mode.json")
SETTINGS_FILE = os.path.expanduser("~/.config/perde/settings.json")
UPDATE_STATE_FILE = os.path.expanduser("~/.config/perde/update-check.json")
REPO_PATH_FILE = os.path.expanduser("~/.config/perde/repo-path")
INSTALLED_COMMIT_USER_FILE = os.path.expanduser("~/.local/state/perde/installed-commit")
UPDATE_REMOTE_URL = "https://github.com/ulas2205/Perde-Linux.git"
UPDATE_HELPER = "/usr/local/lib/perde/perde-helper"
UPDATE_PREFIX = "/usr/local/lib/perde"

# Tor dugumlerinde dislanabilecek ulkeler (ISO 3166-1 alpha-2).
COUNTRY_CODES = [
    "tr", "us", "gb", "ca", "au", "nz", "de", "fr", "nl", "ch", "se", "no",
    "dk", "fi", "at", "cz", "pl", "es", "it", "jp", "sg", "ru", "cn", "in",
    "br", "za", "is", "ie", "be", "lu", "hu", "gr", "pt", "kr", "mx", "ar",
]
COUNTRY_LABELS = {
    "tr": {
        "tr": "Türkiye", "us": "ABD", "gb": "Birleşik Krallık", "ca": "Kanada",
        "au": "Avustralya", "nz": "Yeni Zelanda", "de": "Almanya", "fr": "Fransa",
        "nl": "Hollanda", "ch": "İsviçre", "se": "İsveç", "no": "Norveç",
        "dk": "Danimarka", "fi": "Finlandiya", "at": "Avusturya", "cz": "Çekya",
        "pl": "Polonya", "es": "İspanya", "it": "İtalya", "jp": "Japonya",
        "sg": "Singapur", "ru": "Rusya", "cn": "Çin", "in": "Hindistan",
        "br": "Brezilya", "za": "Güney Afrika", "is": "İzlanda", "ie": "İrlanda",
        "be": "Belçika", "lu": "Lüksemburg", "hu": "Macaristan", "gr": "Yunanistan",
        "pt": "Portekiz", "kr": "Güney Kore", "mx": "Meksika", "ar": "Arjantin",
    },
    "en": {
        "tr": "Türkiye", "us": "United States", "gb": "United Kingdom", "ca": "Canada",
        "au": "Australia", "nz": "New Zealand", "de": "Germany", "fr": "France",
        "nl": "Netherlands", "ch": "Switzerland", "se": "Sweden", "no": "Norway",
        "dk": "Denmark", "fi": "Finland", "at": "Austria", "cz": "Czechia",
        "pl": "Poland", "es": "Spain", "it": "Italy", "jp": "Japan",
        "sg": "Singapore", "ru": "Russia", "cn": "China", "in": "India",
        "br": "Brazil", "za": "South Africa", "is": "Iceland", "ie": "Ireland",
        "be": "Belgium", "lu": "Luxembourg", "hu": "Hungary", "gr": "Greece",
        "pt": "Portugal", "kr": "South Korea", "mx": "Mexico", "ar": "Argentina",
    },
    "de": {
        "tr": "Türkei", "us": "USA", "gb": "Vereinigtes Königreich", "ca": "Kanada",
        "au": "Australien", "nz": "Neuseeland", "de": "Deutschland", "fr": "Frankreich",
        "nl": "Niederlande", "ch": "Schweiz", "se": "Schweden", "no": "Norwegen",
        "dk": "Dänemark", "fi": "Finnland", "at": "Österreich", "cz": "Tschechien",
        "pl": "Polen", "es": "Spanien", "it": "Italien", "jp": "Japan",
        "sg": "Singapur", "ru": "Russland", "cn": "China", "in": "Indien",
        "br": "Brasilien", "za": "Südafrika", "is": "Island", "ie": "Irland",
        "be": "Belgien", "lu": "Luxemburg", "hu": "Ungarn", "gr": "Griechenland",
        "pt": "Portugal", "kr": "Südkorea", "mx": "Mexiko", "ar": "Argentinien",
    },
}
FIVE_EYES = ("us", "gb", "ca", "au", "nz")


def load_update_state(path=None):
    st = {"interval_hours": 168, "last_check_unix": 0, "last_remote_sha": "", "notified_sha": ""}
    p = path or UPDATE_STATE_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        if isinstance(data, dict):
            for k in st:
                if k in data:
                    st[k] = data[k]
    except Exception:
        pass
    return st


def save_update_state(st, path=None):
    p = path or UPDATE_STATE_FILE
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(st, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_repo_path():
    try:
        with open(REPO_PATH_FILE, encoding="utf-8") as f:
            txt = f.read().strip()
    except Exception:
        return ""
    if txt and os.path.isdir(os.path.join(txt, ".git")):
        return txt
    return ""


def load_installed_commit():
    for p in (INSTALLED_COMMIT_USER_FILE, os.path.join(os.path.dirname(os.path.abspath(__file__)), "COMMIT")):
        try:
            with open(p, encoding="utf-8") as f:
                s = f.read().strip()
            if len(s) >= 7 and s != "unknown":
                return s
        except Exception:
            continue
    repo = load_repo_path()
    git = shutil.which("git")
    if repo and git:
        try:
            out = subprocess.run([git, "-C", repo, "rev-parse", "HEAD"], capture_output=True, text=True, timeout=10)
            s = (out.stdout or "").strip()
            if len(s) >= 7:
                return s
        except Exception:
            pass
    return ""


def fetch_remote_head(url=UPDATE_REMOTE_URL):
    git = shutil.which("git")
    if not git:
        return ""
    try:
        out = subprocess.run([git, "ls-remote", url, "HEAD"], capture_output=True, text=True, timeout=30)
        parts = (out.stdout or "").split()
        return parts[0] if parts and len(parts[0]) >= 7 else ""
    except Exception:
        return ""


def load_routing(path=None):
    p = path or APP_ROUTING_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        return data if isinstance(data, dict) else {}
    except Exception:
        return {}


def save_routing(data, path=None):
    p = path or APP_ROUTING_FILE
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_routing_mode(path=None):
    p = path or ROUTING_MODE_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        mode = data.get("mode")
        if mode == "global-wg":
            return "global-wg"
        if mode in ("global", "global-tor"):
            return "global-tor"
    except Exception:
        pass
    return "per-app"


def save_routing_mode(mode, path=None):
    if mode == "global":
        mode = "global-tor"
    if mode not in ("global-tor", "global-wg"):
        mode = "per-app"
    p = path or ROUTING_MODE_FILE
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump({"mode": mode}, f, ensure_ascii=False, indent=2)
    os.replace(tmp, p)


def _norm_country_codes(xs):
    out = []
    seen = set()
    for x in xs or []:
        v = str(x).strip().lower()
        if len(v) == 2 and v not in seen:
            seen.add(v)
            out.append(v)
    return out


def load_tor_exclude_countries(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        tor = data.get("tor", {}) if isinstance(data, dict) else {}
        xs = tor.get("exclude_countries") if isinstance(tor, dict) else None
        if isinstance(xs, list):
            return _norm_country_codes(xs)
    except Exception:
        pass
    return ["tr"]


def save_tor_exclude_countries(codes, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    tor = data.get("tor") if isinstance(data.get("tor"), dict) else {}
    tor["exclude_countries"] = _norm_country_codes(codes)
    tor["strict_nodes"] = True
    data["tor"] = tor
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)
    return tor["exclude_countries"]


def format_excluded_countries(codes):
    codes = _norm_country_codes(codes)
    if not codes:
        return t("no_countries")
    return ", ".join(c.upper() for c in codes)


KILLSWITCH_KEYS = {
    "tor": "kill_switch_tor",
    "dnscrypt": "kill_switch_dns",
    "wg": "kill_switch_wg",
    "i2p": "kill_switch_i2p",
}


def load_killswitches(path=None):
    out = {"tor": False, "dnscrypt": False, "wg": False, "i2p": False}
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        fw = data.get("firewall", {}) if isinstance(data, dict) else {}
        if isinstance(fw, dict):
            for mod, key in KILLSWITCH_KEYS.items():
                if isinstance(fw.get(key), bool):
                    out[mod] = fw[key]
    except Exception:
        pass
    return out


def save_killswitch(mod, on, path=None):
    key = KILLSWITCH_KEYS[mod]
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    fw = data.get("firewall") if isinstance(data.get("firewall"), dict) else {}
    fw[key] = bool(on)
    data["firewall"] = fw
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


WG_PROFILE_DIR = os.path.expanduser("~/.config/perde/profiles")


def load_ip_switches(path=None):
    out = {"v4": True, "v6": False}
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        fw = data.get("firewall", {}) if isinstance(data, dict) else {}
        if isinstance(fw, dict):
            if isinstance(fw.get("allow_ipv4"), bool):
                out["v4"] = fw["allow_ipv4"]
            if isinstance(fw.get("allow_ipv6"), bool):
                out["v6"] = fw["allow_ipv6"]
    except Exception:
        pass
    return out


def save_ip_switches(v4, v6, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    fw = data.get("firewall") if isinstance(data.get("firewall"), dict) else {}
    fw["allow_ipv4"] = bool(v4)
    fw["allow_ipv6"] = bool(v6)
    data["firewall"] = fw
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_blocklist(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        dns = data.get("dnscrypt", {}) if isinstance(data, dict) else {}
        val = dns.get("blocklist") if isinstance(dns, dict) else None
        if isinstance(val, str):
            return val
    except Exception:
        pass
    return ""


def save_blocklist(name, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    dns = data.get("dnscrypt") if isinstance(data.get("dnscrypt"), dict) else {}
    dns["blocklist"] = name
    data["dnscrypt"] = dns
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_log_group(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        val = data.get("log_group") if isinstance(data, dict) else None
        if val in ("live", "app", "country", "ip"):
            return val
    except Exception:
        pass
    return "live"


def save_log_group(name, path=None):
    if name not in ("live", "app", "country", "ip"):
        name = "live"
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    data["log_group"] = name
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_port80_allowed(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        fw = data.get("firewall", {}) if isinstance(data, dict) else {}
        if isinstance(fw, dict) and isinstance(fw.get("block_http"), bool):
            return not fw["block_http"]
    except Exception:
        pass
    return True


def save_port80_allowed(on, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    fw = data.get("firewall") if isinstance(data.get("firewall"), dict) else {}
    fw["block_http"] = not bool(on)
    data["firewall"] = fw
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def load_blocked_ips(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        fw = data.get("firewall", {}) if isinstance(data, dict) else {}
        ips = fw.get("blocked_ips") if isinstance(fw, dict) else None
        if isinstance(ips, list):
            return [str(x) for x in ips]
    except Exception:
        pass
    return []


def save_blocked_ips(ips, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    fw = data.get("firewall") if isinstance(data.get("firewall"), dict) else {}
    fw["blocked_ips"] = list(ips)
    data["firewall"] = fw
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


def add_blocked_ip(ip, path=None):
    ip = str(ip).strip().strip("[]")
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    fw = data.get("firewall") if isinstance(data.get("firewall"), dict) else {}
    ips = fw.get("blocked_ips") if isinstance(fw.get("blocked_ips"), list) else []
    if ip not in ips:
        ips.append(ip)
    fw["blocked_ips"] = ips
    data["firewall"] = fw
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)
    return ips


GEOIP_FILE = os.path.expanduser("~/.local/state/perde/geo/GeoLite2-Country.mmdb")


class _MMDBReader:
    """Kucuk saf-Python MMDB okuyucu (yalnizca ulke kodu icin yeterli)."""

    def __init__(self, path):
        with open(path, "rb") as f:
            self.data = f.read()
        marker = b"\xab\xcd\xefMaxMind.com"
        start = self.data.rfind(marker)
        if start < 0:
            raise ValueError("metadata yok")
        meta, _ = self._decode(start + len(marker), start + len(marker))
        self.node_count = int(meta.get("node_count", 0))
        self.record_size = int(meta.get("record_size", 28))
        self.ip_version = int(meta.get("ip_version", 6))
        self.search_tree_size = self.node_count * self.record_size // 4

    def _decode(self, offset, base=0):
        ctrl = self.data[offset]
        offset += 1
        typ = ctrl >> 5
        size = ctrl & 31
        if typ == 0:
            typ = self.data[offset] + 7
            offset += 1
        if typ == 1:
            psize = (ctrl >> 3) & 3
            if psize == 0:
                ptr = ((ctrl & 7) << 8) | self.data[offset]
                offset += 1
            elif psize == 1:
                ptr = 2048 + (((ctrl & 7) << 16) | (self.data[offset] << 8) | self.data[offset + 1])
                offset += 2
            elif psize == 2:
                ptr = 526336 + (((ctrl & 7) << 24) | (self.data[offset] << 16) | (self.data[offset + 1] << 8) | self.data[offset + 2])
                offset += 3
            else:
                ptr = int.from_bytes(self.data[offset:offset + 4], "big")
                offset += 4
            val, _ = self._decode(base + ptr, base)
            return val, offset
        if size == 29:
            size = 29 + self.data[offset]
            offset += 1
        elif size == 30:
            size = 285 + int.from_bytes(self.data[offset:offset + 2], "big")
            offset += 2
        elif size == 31:
            size = 65821 + int.from_bytes(self.data[offset:offset + 3], "big")
            offset += 3
        if typ == 2:
            return self.data[offset:offset + size].decode("utf-8", "replace"), offset + size
        if typ in (5, 6, 9, 10):
            return int.from_bytes(self.data[offset:offset + size], "big"), offset + size
        if typ == 8:
            return int.from_bytes(self.data[offset:offset + size], "big", signed=True), offset + size
        if typ == 3:
            return 0.0, offset + size
        if typ == 4:
            return self.data[offset:offset + size], offset + size
        if typ == 7:
            out = {}
            for _ in range(size):
                k, offset = self._decode(offset, base)
                v, offset = self._decode(offset, base)
                out[k] = v
            return out, offset
        if typ == 11:
            out = []
            for _ in range(size):
                v, offset = self._decode(offset, base)
                out.append(v)
            return out, offset
        if typ == 14:
            return bool(size), offset
        if typ == 15:
            return 0.0, offset + size
        return None, offset + size

    def _record(self, node, bit):
        bits = self.record_size
        bitpos = (node * 2 + bit) * bits
        bytepos = bitpos // 8
        chunk = int.from_bytes(self.data[bytepos:bytepos + 8], "big")
        shift = 64 - (bitpos % 8) - bits
        return (chunk >> shift) & ((1 << bits) - 1)

    def country(self, ip_str):
        try:
            ip = ipaddress.ip_address(ip_str)
        except ValueError:
            return "??"
        if self.ip_version == 6:
            addr = int(ip) if ip.version == 6 else ((0xFFFF << 32) | int(ip))
            total = 128
        else:
            addr = int(ip)
            total = 32
        node = 0
        for i in range(total):
            bit = (addr >> (total - 1 - i)) & 1
            node = self._record(node, bit)
            if node > self.node_count:
                ptr = node - self.node_count + self.search_tree_size
                try:
                    rec, _ = self._decode(ptr, self.search_tree_size + 16)
                except Exception:
                    return "??"
                if isinstance(rec, dict):
                    c = rec.get("country") or {}
                    if isinstance(c, dict) and c.get("iso_code"):
                        return str(c["iso_code"]).upper()
                return "??"
            if node == self.node_count:
                return "??"
        return "??"


_geo_reader = None
_geo_tried = False


def country_of(ip_str):
    global _geo_reader, _geo_tried
    if not _geo_tried:
        _geo_tried = True
        try:
            _geo_reader = _MMDBReader(GEOIP_FILE)
        except Exception:
            _geo_reader = None
    if _geo_reader is None:
        return "??"
    return _geo_reader.country(ip_str)


def flag_emoji(code):
    code = (code or "").upper()
    if len(code) == 2 and code.isalpha():
        return "".join(chr(0x1F1E6 + ord(c) - 65) for c in code)
    return "🏳"


def list_wg_profile_names():
    names = []
    try:
        for path in sorted(glob.glob(os.path.join(WG_PROFILE_DIR, "*.conf"))):
            names.append(os.path.basename(path)[:-len(".conf")])
    except Exception:
        pass
    return names


def load_wg_selected_profile(path=None):
    p = path or SETTINGS_FILE
    try:
        with open(p, encoding="utf-8") as f:
            data = json.load(f)
        wg = data.get("wg", {}) if isinstance(data, dict) else {}
        sel = wg.get("selected_profile") if isinstance(wg, dict) else None
        if isinstance(sel, str) and sel.strip():
            return sel.strip()
    except Exception:
        pass
    names = list_wg_profile_names()
    return names[0] if names else ""


def save_wg_selected_profile(name, path=None):
    p = path or SETTINGS_FILE
    data = {}
    try:
        with open(p, encoding="utf-8") as f:
            loaded = json.load(f)
        if isinstance(loaded, dict):
            data = loaded
    except Exception:
        pass
    wg = data.get("wg") if isinstance(data.get("wg"), dict) else {}
    wg["selected_profile"] = name
    data["wg"] = wg
    d = os.path.dirname(p)
    if d:
        os.makedirs(d, exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
    os.replace(tmp, p)


_APPS_CACHE = None


_INTERNET_CATS = {
    "network", "webbrowser", "browser", "chat", "email", "filetransfer",
    "remoteaccess", "p2p", "instantmessaging", "irc", "news", "feed",
    "social", "telephony", "videoconference", "webrtc",
}
_INTERNET_PATTERNS = [
    "brave", "firefox", "chrom", "telegram", "whatsapp", "discord", "signal",
    "slack", "teams", "zoom", "thunderbird", "evolution", "steam", "spotify",
    "youtube", "netflix", "twitch", "qbittorrent", "transmission", "deluge",
    "filezilla", "putty", "winscp", "cyberduck", "postman", "insomnia",
    "vscode", "jetbrains", "android studio", "element", "skype",
    "opera", "vivaldi", "edge", "proton", "mullvad", "nordvpn", "surfshark",
    "expressvpn", "nextcloud", "syncthing", "localsend", "kdeconnect",
    "teamspeak", "mumble", "obsidian", "notion", "torbrowser", "i2pd",
    "vlc", "mpv", "smplayer", "totem", "kodi", "plex", "jellyfin",
]


_NET_LIBS = [
    "libcurl", "libssl", "libgnutls", "libsoup", "libssh2", "libssh.so",
    "libnss3", "libevent_openssl", "libuv.so", "libgit2", "qt6network",
    "qt5network", "libnghttp2", "libnghttp3", "libquiche",
]
_CAP_CACHE = None
_CAP_DIRTY = False


def _cap_cache_path():
    return os.path.join(os.path.dirname(SETTINGS_FILE), "capability-cache.json")


def _load_cap_cache():
    global _CAP_CACHE
    if _CAP_CACHE is None:
        _CAP_CACHE = {}
        try:
            with open(_cap_cache_path(), encoding="utf-8") as f:
                data = json.load(f)
            if isinstance(data, dict):
                _CAP_CACHE = data
        except Exception:
            pass
    return _CAP_CACHE


def _save_cap_cache_if_dirty():
    global _CAP_DIRTY
    if _CAP_DIRTY:
        try:
            path = _cap_cache_path()
            os.makedirs(os.path.dirname(path), exist_ok=True)
            tmp = path + ".tmp"
            with open(tmp, "w", encoding="utf-8") as f:
                json.dump(_CAP_CACHE or {}, f, ensure_ascii=False, indent=2, sort_keys=True)
            os.replace(tmp, path)
        except Exception:
            pass
        _CAP_DIRTY = False


def _app_binary(app):
    try:
        toks = shlex.split(app.get("exec", "") or "")
    except Exception:
        return ""
    toks = [t for t in toks if not t.startswith("%")]
    while toks and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", toks[0]):
        toks.pop(0)
    if not toks:
        return ""
    wrappers = {"env", "nice", "ionice", "x-terminal-emulator", "systemd-run", "flatpak"}
    while toks and os.path.basename(toks[0]).lower() in wrappers:
        head = os.path.basename(toks[0]).lower()
        toks.pop(0)
        if head == "flatpak":
            return "flatpak"
        while toks and toks[0].startswith("-"):
            flag = toks.pop(0)
            if flag in ("-e", "--appimage-extract"):
                pass
            if flag == "-e":
                break
        while toks and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", toks[0]):
            toks.pop(0)
    if not toks:
        return ""
    tok = toks[0]
    if "/" in tok:
        return tok
    return shutil.which(tok) or tok


def _binary_can_connect(path):
    global _CAP_DIRTY
    if path == "flatpak":
        return True
    try:
        st = os.stat(path)
    except OSError:
        return False
    cache = _load_cap_cache()
    key = os.path.realpath(path)
    hit = cache.get(key)
    if isinstance(hit, list) and len(hit) == 3 and hit[0] == st.st_mtime_ns and hit[1] == st.st_size:
        return bool(hit[2])
    capable = True
    try:
        with open(path, "rb") as f:
            head = f.read(4)
        if head.startswith(b"#!"):
            capable = True
        else:
            out = subprocess.run(["ldd", path], capture_output=True, text=True, timeout=5).stdout.lower()
            if "not a dynamic executable" in out or "statically linked" in out:
                capable = False
            else:
                capable = any(lib in out for lib in _NET_LIBS)
    except Exception:
        capable = True
    cache[key] = [st.st_mtime_ns, st.st_size, capable]
    _CAP_DIRTY = True
    return capable


_ICON_PIXBUF_CACHE = {}


def _icon_image(name):
    if name in _ICON_PIXBUF_CACHE:
        return Gtk.Image.new_from_pixbuf(_ICON_PIXBUF_CACHE[name])
    try:
        pixbuf = Gtk.IconTheme.get_default().load_icon(name, 24, 0)
        _ICON_PIXBUF_CACHE[name] = pixbuf
        return Gtk.Image.new_from_pixbuf(pixbuf)
    except Exception:
        return Gtk.Image.new_from_icon_name(name, Gtk.IconSize.BUTTON)


def _is_internet_app(app):
    """Sistemde baglanti kurabilen uygulama mi? (anlik baglanti degil, yeti)"""
    cats = {c.strip().lower() for c in (app.get("categories") or "").split(";") if c.strip()}
    if cats & _INTERNET_CATS or "filemanager" in cats:
        return True
    text = (app.get("id", "") + " " + app.get("name", "") + " " + app.get("exec", "")).lower()
    if any(p in text for p in _INTERNET_PATTERNS):
        return True
    path = _app_binary(app)
    if not path:
        return False
    return _binary_can_connect(path)


def list_applications():
    global _APPS_CACHE
    if _APPS_CACHE is not None:
        return [dict(a) for a in _APPS_CACHE]
    apps = []
    seen = set()
    dirs = [
        os.path.expanduser("~/.local/share/applications"),
        "/usr/share/applications",
    ]
    for base in dirs:
        if not os.path.isdir(base):
            continue
        for name in sorted(os.listdir(base)):
            if not name.endswith(".desktop"):
                continue
            app_id = name[: -len(".desktop")]
            if app_id in seen:
                continue
            path = os.path.join(base, name)
            try:
                lines = open(path, encoding="utf-8", errors="replace").read().splitlines()
            except OSError:
                continue
            fields = {}
            localized = {}
            current_name = ""
            in_entry = False
            for line in lines:
                line = line.strip()
                if line.startswith("["):
                    in_entry = line.strip("[]") == "Desktop Entry"
                    continue
                if not in_entry or "=" not in line:
                    continue
                k, v = line.split("=", 1)
                k = k.strip()
                v = v.strip()
                if k == "Name":
                    current_name = v
                elif k.startswith("Name["):
                    localized[k] = v
                elif k in ("Exec", "Icon", "Type", "NoDisplay", "Hidden", "Categories"):
                    fields[k] = v
            if fields.get("Type", "Application") != "Application":
                continue
            if fields.get("NoDisplay", "").lower() == "true" or fields.get("Hidden", "").lower() == "true":
                continue
            display = localized.get("Name[tr]", "") or localized.get("Name[en]", "") or current_name or app_id
            seen.add(app_id)
            apps.append({"id": app_id, "name": display, "icon": fields.get("Icon", ""), "exec": fields.get("Exec", ""), "categories": fields.get("Categories", "")})
    apps.sort(key=lambda a: a["name"].lower())
    _APPS_CACHE = [dict(a) for a in apps]
    return apps


class PerdeWindow(Gtk.Window):
    def __init__(self):
        super().__init__(title="Perde")
        self.set_default_size(1200, 700)
        self.set_decorated(True)
        self.set_resizable(True)
        self.set_position(Gtk.WindowPosition.CENTER)
        try:
            self.set_icon_name("security-high")
        except Exception:  # noqa: BLE001
            pass
        self._busy = False
        self.cards = {}
        self.routing = load_routing()
        for _id, _e in list(self.routing.items()):
            if _e.get("blocked"):
                _e["tor"] = False
                _e["wg"] = False
                _e["i2p"] = False
            elif _e.get("wg"):
                _e["tor"] = False
                _e["i2p"] = False
            elif _e.get("tor"):
                _e["i2p"] = False
            self.routing[_id] = _e
        self.routing_mode = load_routing_mode()
        self.killswitches = load_killswitches()
        self.ip_switches = load_ip_switches()
        self.ip_switch_widgets = {}
        self.port80_allowed = load_port80_allowed()
        self.app_search = ""
        self._global_switch_updating = False
        self.tor_excluded_countries = load_tor_exclude_countries()

        self._theme_provider = None
        self._apply_theme()
        try:
            _gs = Gtk.Settings.get_default()
            if _gs is not None:
                _gs.connect("notify::gtk-application-prefer-dark-theme", lambda *_: self._apply_theme())
                _gs.connect("notify::gtk-theme-name", lambda *_: self._apply_theme())
        except Exception:
            pass

        root = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        root.set_margin_top(10)
        root.set_margin_bottom(10)
        root.set_margin_start(12)
        root.set_margin_end(12)
        self.add(root)

        header = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        title = Gtk.Label()
        title.set_markup("<b>Perde</b>")
        title.set_xalign(0)
        header.pack_start(title, False, False, 0)
        subtitle = Gtk.Label(label=t("subtitle"))
        subtitle.get_style_context().add_class("dim")
        subtitle.set_xalign(0)
        subtitle.set_ellipsize(Pango.EllipsizeMode.END)
        subtitle.set_max_width_chars(42)
        header.pack_start(subtitle, True, True, 0)
        for fam, key in (("IPv4", "v4"), ("IPv6", "v6")):
            fam_lab = Gtk.Label(label=fam)
            fam_lab.get_style_context().add_class("dim")
            header.pack_start(fam_lab, False, False, 0)
            fam_sw = Gtk.Switch()
            fam_sw.set_active(bool(self.ip_switches.get(key, key == "v4")))
            fam_sw.connect("notify::active", self._on_ip_switch, key)
            self.ip_switch_widgets[key] = fam_sw
            header.pack_start(fam_sw, False, False, 0)
        root.pack_start(header, False, False, 0)

        # Deneme / lisans bandı
        trial_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        trial_box.get_style_context().add_class("card")
        self.trial_label = Gtk.Label()
        self.trial_label.set_xalign(0)
        trial_box.pack_start(self.trial_label, True, True, 0)
        self.trial_bar = Gtk.ProgressBar()
        self.trial_bar.set_show_text(False)
        self.trial_bar.set_size_request(220, -1)
        trial_box.pack_start(self.trial_bar, False, False, 0)
        root.pack_start(trial_box, False, False, 0)

        # Modül kartları (yan yana; liste alanına yer kalsın)
        modules_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        for mod, name, desc, port in MODULES:
            card = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            card.get_style_context().add_class("card")

            left = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            name_lab = Gtk.Label()
            name_lab.set_markup(f"<b>{name}</b>")
            name_lab.set_xalign(0)
            desc_lab = Gtk.Label(label=desc)
            desc_lab.get_style_context().add_class("dim")
            desc_lab.set_xalign(0)
            desc_lab.set_line_wrap(False)
            desc_lab.set_ellipsize(Pango.EllipsizeMode.END)
            desc_lab.set_max_width_chars(12)
            left.pack_start(name_lab, False, False, 0)
            left.pack_start(desc_lab, False, False, 0)
            ks_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            ks_lab = Gtk.Label(label=t("killswitch"))
            ks_lab.get_style_context().add_class("dim")
            ks_lab.set_xalign(0)
            ks_row.pack_start(ks_lab, False, False, 0)
            ks_switch = Gtk.Switch()
            ks_switch.set_active(bool(self.killswitches.get(mod, True)))
            ks_switch.connect("notify::active", self._on_killswitch, mod)
            ks_row.pack_start(ks_switch, False, False, 0)
            left.pack_start(ks_row, False, False, 0)
            if mod == "dnscrypt":
                bl_values = ["", "unified", "fakenews", "gambling", "porn"]
                bl_labels = [t("bl_off"), t("bl_unified"), t("bl_fakenews"), t("bl_gambling"), t("bl_porn")]
                bl_combo = Gtk.ComboBoxText()
                for _lab in bl_labels:
                    bl_combo.append_text(_lab)
                _cur = load_blocklist()
                bl_combo.set_active(bl_values.index(_cur) if _cur in bl_values else 0)
                bl_combo.connect("changed", self._on_blocklist_changed, bl_values)
                bl_combo.set_tooltip_text("StevenBlack")
                left.pack_start(bl_combo, False, False, 0)
            if mod == "tor":
                countries_menu = Gtk.Menu()
                countries_item = Gtk.MenuItem(label=t("choose_countries"))
                countries_item.connect("activate", lambda *_: self._on_countries_dialog())
                countries_menu.append(countries_item)
                countries_menu.show_all()
                self.countries_menu_btn = Gtk.MenuButton()
                self.countries_menu_btn.set_label(
                    t("excluded_prefix") + format_excluded_countries(self.tor_excluded_countries)
                )
                self.countries_menu_btn.set_tooltip_text(t("node_countries_title"))
                self.countries_menu_btn.set_popup(countries_menu)
                left.pack_start(self.countries_menu_btn, False, False, 0)
            card.pack_start(left, True, True, 0)

            right = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            pill = Gtk.Label()
            pill.set_xalign(1)
            pill.set_ellipsize(Pango.EllipsizeMode.END)
            pill.set_max_width_chars(10)
            right.pack_start(pill, False, False, 0)
            btn = Gtk.Button(label=t("start"))
            btn.set_size_request(88, -1)
            btn.get_style_context().add_class("accent")
            btn.connect("clicked", self._on_toggle, mod)
            right.pack_start(btn, False, False, 0)
            card.pack_start(right, False, False, 0)

            modules_row.pack_start(card, True, True, 0)
            self.cards[mod] = {"pill": pill, "btn": btn, "port": port}
        root.pack_start(modules_row, False, False, 0)

        # Uygulamalar (Tor / WG / I2P seçimi)
        apps_header = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        apps_title = Gtk.Label()
        apps_title.set_markup(t("apps_title"))
        apps_title.set_xalign(0)
        apps_header.pack_start(apps_title, False, False, 0)
        apps_hint = Gtk.Label(label=t("apps_hint"))
        apps_hint.get_style_context().add_class("dim")
        apps_hint.set_xalign(0)
        apps_hint.set_line_wrap(False)
        apps_hint.set_ellipsize(Pango.EllipsizeMode.END)
        apps_hint.set_max_width_chars(20)
        apps_header.pack_start(apps_hint, True, True, 0)
        app_search_entry = Gtk.Entry()
        app_search_entry.set_placeholder_text(t("search_app"))
        app_search_entry.set_max_width_chars(14)
        app_search_entry.set_size_request(130, -1)
        app_search_entry.connect("changed", self._on_app_search_changed)
        apps_header.pack_start(app_search_entry, False, False, 0)
        root.pack_start(apps_header, False, False, 0)

        global_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        global_row.get_style_context().add_class("card")
        wg_profile_lab = Gtk.Label()
        wg_profile_lab.set_markup("<b>" + GLib.markup_escape_text(t("wg_profile")) + "</b>")
        wg_profile_lab.set_xalign(0)
        global_row.pack_start(wg_profile_lab, False, False, 0)
        self.wg_profile_combo = Gtk.ComboBoxText()
        self.wg_profile_combo.set_size_request(120, -1)
        self.wg_profile_combo.set_tooltip_text(t("wg_profile"))
        self._refresh_wg_profiles()
        self.wg_profile_combo.connect("changed", self._on_wg_profile_changed)
        global_row.pack_start(self.wg_profile_combo, False, False, 0)
        wg_add_btn = Gtk.Button(label="+")
        wg_add_btn.set_tooltip_text(t("wg_add_profile"))
        wg_add_btn.connect("clicked", self._on_add_wg_profile)
        global_row.pack_start(wg_add_btn, False, False, 0)
        wg_ks_lab = Gtk.Label(label=t("killswitch"))
        wg_ks_lab.get_style_context().add_class("dim")
        wg_ks_lab.set_tooltip_text(t("killswitch"))
        global_row.pack_start(wg_ks_lab, False, False, 0)
        wg_ks_switch = Gtk.Switch()
        wg_ks_switch.set_active(bool(self.killswitches.get("wg", True)))
        wg_ks_switch.connect("notify::active", self._on_killswitch, "wg")
        global_row.pack_start(wg_ks_switch, False, False, 0)
        port80_lab = Gtk.Label(label="Port 80")
        port80_lab.set_tooltip_text("80")
        global_row.pack_start(port80_lab, False, False, 0)
        self.port80_switch = Gtk.Switch()
        self.port80_switch.set_active(bool(self.port80_allowed))
        self.port80_switch.connect("notify::active", self._on_port80_switch)
        global_row.pack_start(self.port80_switch, False, False, 0)
        # Toplu aç/kapa düğmeleri (AFWall tarzı) Kill switch satırının sağında,
        # alttaki uygulama düğmeleriyle aynı genişlik/aralıkta hizalı durur.
        # Tıklanınca alttaki tüm uygulamalar topluca açılır/kapanır.
        global_row.pack_start(Gtk.Label(label=""), True, True, 0)
        self._bulk_btns = {}
        for channel, text in (("tor", "TOR"), ("wg", "WG"), ("i2p", "I2P"), ("blocked", "")):
            if channel == "blocked":
                bbtn = Gtk.Button()
                bbtn.set_image(_icon_image("network-wireless"))
            else:
                bbtn = Gtk.Button(label=text)
            bbtn.set_size_request(56, -1)
            bbtn.set_tooltip_text(t("bulk_all_tooltip"))
            bbtn.connect("clicked", self._on_bulk_toggle, channel)
            global_row.pack_start(bbtn, False, False, 0)
            self._bulk_btns[channel] = bbtn
        root.pack_start(global_row, False, False, 0)

        self.apps_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        apps_scroll = Gtk.ScrolledWindow()
        apps_scroll.set_min_content_height(260)
        apps_scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        apps_scroll.add(self.apps_box)
        root.pack_start(apps_scroll, True, True, 0)
        self._build_app_rows()

        # Alt eylemler
        actions = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        b_refresh = Gtk.Button(label=t("refresh"))
        b_refresh.connect("clicked", lambda *_: self.refresh())
        b_coffee = Gtk.Button(label=t("coffee_support"))
        b_coffee.connect("clicked", self._on_coffee)
        b_unlock = Gtk.Button(label=t("unlock_open"))
        b_unlock.connect("clicked", self._on_unlock_dialog)
        b_update = Gtk.Button(label=t("update_btn"))
        b_update.set_tooltip_text(t("update_available"))
        b_update.connect("clicked", self._on_update)
        for b in (b_refresh, b_coffee, b_unlock, b_update):
            actions.pack_start(b, False, False, 0)
        root.pack_start(actions, False, False, 0)

        # Günlük (açılır)
        expander = Gtk.Expander(label=t("log_title"))
        expander.set_expanded(False)
        self.log_expander = expander
        self.log_tv = Gtk.TextView()
        self.log_tv.set_editable(False)
        self.log_tv.set_wrap_mode(Gtk.WrapMode.WORD_CHAR)
        self.log_tv.override_font(Pango.FontDescription("Monospace 9"))
        self.log_tv.get_buffer().create_tag("blocked", foreground="#ff6b6b")
        self.log_tv.connect("button-press-event", self._on_log_button_press)
        self.log_group = load_log_group()
        self.log_group_combo = Gtk.ComboBoxText()
        for _lab in (t("group_live"), t("group_app"), t("group_country"), t("group_ip")):
            self.log_group_combo.append_text(_lab)
        self.log_group_combo.set_active(("live", "app", "country", "ip").index(self.log_group))
        self.log_group_combo.connect("changed", self._on_log_group_changed)
        actions.pack_start(self.log_group_combo, False, False, 0)
        blocked_ips_btn = Gtk.Button(label="🚫 IP")
        blocked_ips_btn.set_tooltip_text(t("blocked_ips_title"))
        blocked_ips_btn.connect("clicked", self._on_blocked_ips_dialog)
        actions.pack_start(blocked_ips_btn, False, False, 0)
        _iv_lab = Gtk.Label(label=t("update_interval"))
        _iv_lab.get_style_context().add_class("dim")
        actions.pack_start(_iv_lab, False, False, 0)
        self.update_interval_combo = Gtk.ComboBoxText()
        for _lab in (t("interval_off"), t("interval_daily"), t("interval_weekly"), t("interval_monthly")):
            self.update_interval_combo.append_text(_lab)
        _iv = load_update_state().get("interval_hours", 168)
        try:
            _iv = float(_iv)
        except Exception:
            _iv = 168
        self.update_interval_combo.set_active({0: 0, 24: 1, 168: 2, 720: 3}.get(_iv, 2))
        self.update_interval_combo.connect("changed", self._on_update_interval_changed)
        actions.pack_start(self.update_interval_combo, False, False, 0)
        scroll = Gtk.ScrolledWindow()
        self.log_scroll = scroll
        scroll.set_min_content_height(50)
        scroll.add(self.log_tv)
        expander.add(scroll)
        expander.connect("notify::expanded", self._on_log_toggled)
        root.pack_start(expander, False, False, 0)

        self.msg_label = Gtk.Label()
        self.msg_label.get_style_context().add_class("dim")
        self.msg_label.set_xalign(0)
        self.msg_label.set_line_wrap(True)
        root.pack_start(self.msg_label, False, False, 0)

        self.connect("destroy", Gtk.main_quit)
        self.refresh()
        GLib.timeout_add_seconds(5, self._periodic_refresh)
        self._check_for_update()

    def _on_app_search_changed(self, entry=None):
        self.app_search = entry.get_text().strip().lower() if entry is not None else ""
        self._build_app_rows()

    def _apply_theme(self):
        screen = Gdk.Screen.get_default()
        if screen is None:
            return
        if self._theme_provider is not None:
            Gtk.StyleContext.remove_provider_for_screen(screen, self._theme_provider)
        provider = Gtk.CssProvider()
        provider.load_from_data(CSS_DARK if is_dark_theme() else CSS_LIGHT)
        Gtk.StyleContext.add_provider_for_screen(
            screen, provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
        )
        self._theme_provider = provider

    def _effective_active(self, app_id, channel):
        individual = bool(self.routing.get(app_id, {}).get(channel, False))
        mode = getattr(self, "routing_mode", "per-app")
        if mode == "global-tor" and channel == "tor":
            return True
        if mode == "global-wg" and channel == "wg":
            return True
        if mode != "per-app" and channel in ("tor", "wg", "i2p"):
            return False
        return individual

    def _style_row(self, app_id):
        widgets = getattr(self, "_row_widgets", {}).get(app_id)
        if widgets is None:
            self._build_app_rows()
            return
        entry = self.routing.get(app_id, {})
        blocked = bool(entry.get("blocked", False))
        name_lab = widgets["name"]
        id_lab = widgets["id"]
        if blocked:
            name_lab.set_markup('<span foreground="#ff6b6b"><b>' + GLib.markup_escape_text(widgets["app_name"]) + "</b></span>")
            id_lab.set_markup('<span foreground="#ff6b6b">' + GLib.markup_escape_text(app_id) + "</span>")
        else:
            name_lab.set_markup("<b>" + GLib.markup_escape_text(widgets["app_name"]) + "</b>")
            id_lab.set_text(app_id)
            id_lab.get_style_context().add_class("dim")
        global_mode = getattr(self, "routing_mode", "per-app") != "per-app"
        for channel, btn in widgets["btns"].items():
            active = self._effective_active(app_id, channel)
            ctx = btn.get_style_context()
            ctx.remove_class("toggle-on")
            ctx.remove_class("blocked-on")
            if active:
                ctx.add_class("blocked-on" if channel == "blocked" else "toggle-on")
            btn.set_sensitive(not global_mode and not (blocked and channel != "blocked"))
            if channel == "blocked":
                btn.set_image(_icon_image("network-wireless-offline" if blocked else "network-wireless"))

    def _build_app_rows(self):
        for child in list(self.apps_box.get_children()):
            self.apps_box.remove(child)
        self._row_widgets = {}
        visible = []
        _q = getattr(self, "app_search", "")
        for app in list_applications():
            if not _is_internet_app(app) and not any(self.routing.get(app["id"], {}).values()):
                continue
            if _q and _q not in app["name"].lower() and _q not in app["id"].lower():
                continue
            visible.append(app)
        # Yasaklanan uygulamalar listenin en üstünde (kararlı sıralama:
        # grup içi mevcut sıra korunur).
        visible.sort(key=lambda a: 0 if self.routing.get(a["id"], {}).get("blocked", False) else 1)
        for app in visible:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            row.get_style_context().add_class("approw")

            icon_name = app.get("icon") or "application-x-executable"
            img = _icon_image(icon_name)
            row.pack_start(img, False, False, 0)

            left = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            is_blocked = bool(self.routing.get(app["id"], {}).get("blocked", False))
            name_lab = Gtk.Label()
            if is_blocked:
                name_lab.set_markup(
                    '<span foreground="#ff6b6b"><b>' + GLib.markup_escape_text(app["name"]) + "</b></span>"
                )
            else:
                name_lab.set_markup("<b>" + GLib.markup_escape_text(app["name"]) + "</b>")
            name_lab.set_xalign(0)
            name_lab.set_ellipsize(Pango.EllipsizeMode.END)
            name_lab.set_max_width_chars(24)
            id_lab = Gtk.Label()
            if is_blocked:
                id_lab.set_markup(
                    '<span foreground="#ff6b6b">' + GLib.markup_escape_text(app["id"]) + "</span>"
                )
            else:
                id_lab.set_text(app["id"])
                id_lab.get_style_context().add_class("dim")
            id_lab.set_xalign(0)
            id_lab.set_ellipsize(Pango.EllipsizeMode.END)
            id_lab.set_max_width_chars(28)
            left.pack_start(name_lab, False, False, 0)
            left.pack_start(id_lab, False, False, 0)
            row.pack_start(left, True, True, 0)

            entry_blocked = bool(self.routing.get(app["id"], {}).get("blocked", False))
            btns = {}
            for channel, text in (("tor", "TOR"), ("wg", "WG"), ("i2p", "I2P"), ("blocked", "")):
                active = bool(self.routing.get(app["id"], {}).get(channel, False))
                _mode = getattr(self, "routing_mode", "per-app")
                if _mode == "global-tor" and channel == "tor":
                    active = True
                elif _mode == "global-wg" and channel == "wg":
                    active = True
                elif _mode != "per-app" and channel in ("tor", "wg", "i2p"):
                    active = False
                if channel == "blocked":
                    btn = Gtk.Button()
                    btn.set_image(_icon_image("network-wireless-offline" if active else "network-wireless"))
                    btn.set_tooltip_text(t("block_internet"))
                else:
                    btn = Gtk.Button(label=text)
                btn.set_size_request(56, -1)
                if active:
                    btn.get_style_context().add_class("blocked-on" if channel == "blocked" else "toggle-on")
                if getattr(self, "routing_mode", "per-app") != "per-app" or (entry_blocked and channel != "blocked"):
                    btn.set_sensitive(False)
                btn.connect("clicked", self._on_app_toggle, app["id"], channel)
                row.pack_start(btn, False, False, 0)
                btns[channel] = btn

            self._row_widgets[app["id"]] = {"name": name_lab, "id": id_lab, "app_name": app["name"], "btns": btns}
            self.apps_box.pack_start(row, False, False, 0)
        _save_cap_cache_if_dirty()
        self._refresh_bulk_states()
        self.apps_box.show_all()

    def _refresh_wg_profiles(self, select_name=None):
        combo = getattr(self, "wg_profile_combo", None)
        if combo is None:
            return
        self._wg_profile_updating = True
        try:
            try:
                combo.remove_all()
            except Exception:
                for i in range(combo.get_active() + 1, 0, -1):
                    combo.remove(i - 1)
            names = list_wg_profile_names()
            for name in names:
                combo.append_text(name)
            want = select_name or load_wg_selected_profile()
            for i, name in enumerate(names):
                if name == want:
                    combo.set_active(i)
                    break
            else:
                if names:
                    combo.set_active(0)
        finally:
            self._wg_profile_updating = False

    def _on_wg_profile_changed(self, combo):
        if getattr(self, "_wg_profile_updating", False):
            return
        name = combo.get_active_text()
        if not name:
            return
        try:
            save_wg_selected_profile(name)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        if getattr(self, "routing_mode", "per-app") == "global-wg":
            def job():
                _rc, out = run_perde(["routing", "apply", "--global-wg"], timeout=300)
                last = out.splitlines()[-1] if out else t("global_wg_done", last="").rstrip(": ")
                return t("global_wg_done", last=last)

            self._bg(job)

    def _on_add_wg_profile(self, _btn=None):
        dlg = Gtk.FileChooserDialog(
            title=t("wg_add_profile"),
            transient_for=self,
            action=Gtk.FileChooserAction.OPEN,
        )
        dlg.add_buttons(t("cancel"), Gtk.ResponseType.CANCEL, t("open"), Gtk.ResponseType.ACCEPT)
        filt = Gtk.FileFilter()
        filt.set_name("*.conf")
        filt.add_pattern("*.conf")
        dlg.add_filter(filt)
        resp = dlg.run()
        path = dlg.get_filename() if resp == Gtk.ResponseType.ACCEPT else None
        dlg.destroy()
        if not path:
            return
        try:
            os.makedirs(WG_PROFILE_DIR, exist_ok=True)
            base = os.path.basename(path)
            if not base.endswith(".conf"):
                base += ".conf"
            dest = os.path.join(WG_PROFILE_DIR, base)
            shutil.copyfile(path, dest)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        name = base[:-len(".conf")]
        try:
            save_wg_selected_profile(name)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        self._refresh_wg_profiles(select_name=name)
        if getattr(self, "routing_mode", "per-app") == "global-wg":
            def job():
                _rc, out = run_perde(["routing", "apply", "--global-wg"], timeout=300)
                last = out.splitlines()[-1] if out else t("global_wg_done", last="").rstrip(": ")
                return t("global_wg_done", last=last)

            self._bg(job)

    def _on_ip_switch(self, switch, _param, fam):
        if getattr(self, "_global_switch_updating", False):
            return
        v4 = bool(self.ip_switch_widgets["v4"].get_active())
        v6 = bool(self.ip_switch_widgets["v6"].get_active())
        try:
            save_ip_switches(v4, v6)
        except OSError as e:
            self._global_switch_updating = True
            try:
                switch.set_active(bool(self.ip_switches.get(fam, fam == "v4")))
            finally:
                self._global_switch_updating = False
            self.msg_label.set_text(t("save_error", error=e))
            return
        self.ip_switches = {"v4": v4, "v6": v6}

        def job():
            _rc, out = run_perde(["routing", "apply"], timeout=300)
            return out.splitlines()[-1] if out else t("routing_done")

        self._bg(job)

    def _on_blocklist_changed(self, combo, values):
        idx = combo.get_active()
        if idx < 0 or idx >= len(values):
            return
        name = values[idx]
        try:
            save_blocklist(name)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return

        def job():
            env = dict(os.environ)
            env["PERDE_USE_SCOPES"] = "1"
            subprocess.run([PERDE, "stop", "dnscrypt"], env=env, capture_output=True, timeout=60)
            subprocess.run([PERDE, "start", "dnscrypt"], env=env, capture_output=True, timeout=120)
            _rc, out = run_perde(["routing", "apply"], timeout=300)
            return out.splitlines()[-1] if out else t("routing_done")

        self._bg(job)

    def _on_port80_switch(self, switch, _param):
        if getattr(self, "_global_switch_updating", False):
            return
        on = bool(switch.get_active())
        try:
            save_port80_allowed(on)
        except OSError as e:
            self._global_switch_updating = True
            try:
                switch.set_active(bool(self.port80_allowed))
            finally:
                self._global_switch_updating = False
            self.msg_label.set_text(t("save_error", error=e))
            return
        self.port80_allowed = on

        def job():
            _rc, out = run_perde(["routing", "apply"], timeout=300)
            return out.splitlines()[-1] if out else t("routing_done")

        self._bg(job)

    def _on_killswitch(self, switch, _param, mod):
        if getattr(self, "_global_switch_updating", False):
            return
        on = bool(switch.get_active())
        try:
            save_killswitch(mod, on)
        except OSError as e:
            self._global_switch_updating = True
            try:
                switch.set_active(bool(self.killswitches.get(mod, False)))
            finally:
                self._global_switch_updating = False
            self.msg_label.set_text(t("save_error", error=e))
            return
        self.killswitches[mod] = on

        def job():
            env = dict(os.environ)
            env["PERDE_USE_SCOPES"] = "1"
            # Her kanalin kendi kill switch'i vardir:
            #   acik  -> kanal baslar
            #   kapali-> kanal ANINDA durur ve ag artiklari temizlenir (duzme olmaz).
            if on:
                if mod == "tor":
                    subprocess.run([PERDE, "start", "tor"], env=env, capture_output=True, timeout=180)
                elif mod == "dnscrypt":
                    subprocess.run([PERDE, "start", "dnscrypt"], env=env, capture_output=True, timeout=180)
                elif mod == "i2p":
                    subprocess.run([PERDE, "routing", "apply"], env=env, capture_output=True, timeout=300)
                elif mod == "wg":
                    subprocess.run([PERDE, "start", "wg"], env=env, capture_output=True, timeout=180)
            else:
                if mod == "tor":
                    # Tor kapandi: surec durur. DNSCrypt acik kalsiyorsa Tor'suz
                    # (dogrudan sifreli DNS) yeniden baslatilir.
                    subprocess.run([PERDE, "stop", "tor"], env=env, capture_output=True, timeout=120)
                    subprocess.run([PERDE, "stop", "dnscrypt"], env=env, capture_output=True, timeout=120)
                    if load_killswitches().get("dnscrypt", False):
                        subprocess.run([PERDE, "start", "dnscrypt"], env=env, capture_output=True, timeout=180)
                elif mod == "dnscrypt":
                    subprocess.run([PERDE, "stop", "dnscrypt"], env=env, capture_output=True, timeout=120)
                elif mod == "i2p":
                    subprocess.run([PERDE, "stop", "i2p"], env=env, capture_output=True, timeout=120)
                elif mod == "wg":
                    subprocess.run([PERDE, "stop", "wg"], env=env, capture_output=True, timeout=120)
            _rc, out = run_perde(["routing", "apply"], timeout=300)
            return out.splitlines()[-1] if out else t("routing_done")

        self._bg(job)

    def _on_countries_dialog(self, _btn=None):
        dlg = Gtk.Dialog(title=t("countries_dialog_title"), transient_for=self, flags=Gtk.DialogFlags.MODAL)
        dlg.set_default_size(620, 520)
        dlg.add_buttons(t("cancel"), Gtk.ResponseType.REJECT, t("save"), Gtk.ResponseType.ACCEPT)
        box = dlg.get_content_area()
        box.set_spacing(10)
        box.set_margin_top(12)
        box.set_margin_bottom(12)
        box.set_margin_start(12)
        box.set_margin_end(12)

        hint = Gtk.Label(label=t("countries_hint"))
        hint.get_style_context().add_class("dim")
        hint.set_line_wrap(True)
        hint.set_xalign(0)
        box.pack_start(hint, False, False, 0)

        current = set(self.tor_excluded_countries)
        checks = {}
        grid = Gtk.Grid()
        grid.set_column_spacing(18)
        grid.set_row_spacing(6)
        cols = 3
        for i, code in enumerate(COUNTRY_CODES):
            name = COUNTRY_LABELS.get(LANG, {}).get(code) or COUNTRY_LABELS["en"].get(code, code.upper())
            chk = Gtk.CheckButton(label=f"{name} ({code.upper()})")
            chk.set_active(code in current)
            checks[code] = chk
            grid.attach(chk, i % cols, i // cols, 1, 1)
        grid_scroll = Gtk.ScrolledWindow()
        grid_scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        grid_scroll.set_min_content_height(330)
        grid_scroll.add(grid)
        box.pack_start(grid_scroll, True, True, 0)

        def set_codes(codes):
            wanted = set(codes)
            for code, chk in checks.items():
                chk.set_active(code in wanted)

        def add_five(_b=None):
            set_codes({c for c, ch in checks.items() if ch.get_active()} | set(FIVE_EYES))

        def add_tr(_b=None):
            set_codes({c for c, ch in checks.items() if ch.get_active()} | {"tr"})

        def clear_all(_b=None):
            set_codes(set())

        presets = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        b_five = Gtk.Button(label=t("five_add"))
        b_five.connect("clicked", add_five)
        b_tr = Gtk.Button(label=t("turkey_add"))
        b_tr.connect("clicked", add_tr)
        b_clear = Gtk.Button(label=t("clear"))
        b_clear.connect("clicked", clear_all)
        for b in (b_five, b_tr, b_clear):
            presets.pack_start(b, False, False, 0)
        box.pack_start(presets, False, False, 0)
        box.show_all()

        resp = dlg.run()
        if resp == Gtk.ResponseType.ACCEPT:
            codes = [code for code in COUNTRY_CODES if checks[code].get_active()]
            try:
                self.tor_excluded_countries = save_tor_exclude_countries(codes)
                if hasattr(self, "countries_menu_btn"):
                    self.countries_menu_btn.set_label(
                        t("excluded_prefix") + format_excluded_countries(self.tor_excluded_countries)
                    )
                self.msg_label.set_text(
                    t("countries_saved", countries=format_excluded_countries(self.tor_excluded_countries))
                )
            except OSError as e:
                self.msg_label.set_text(t("countries_save_error", error=e))
        dlg.destroy()

    def _on_app_launch(self, _btn, app):
        try:
            argv = [t for t in shlex.split(app.get("exec", "")) if not t.startswith("%")]
        except Exception:
            argv = []
        if not argv:
            self.msg_label.set_text(t("app_not_found", app_id=app["id"]))
            return
        entry = self.routing.get(app["id"], {})
        tor_on = bool(entry.get("tor", False))
        i2p_on = bool(entry.get("i2p", False))
        blocked_on = bool(entry.get("blocked", False))
        base = os.path.basename(argv[0]).lower()
        is_browser = ("brave" in base) or ("chrom" in base)
        env = None
        if (tor_on or i2p_on) and is_browser:
            if shutil.which("pgrep"):
                running = False
                for pat in ("brave", "chromium", "google-chrome"):
                    r = subprocess.run(["pgrep", "-f", pat], capture_output=True)
                    if r.returncode == 0:
                        running = True
                        break
                if running:
                    self.msg_label.set_text(t("browser_open"))
                    return
            if tor_on:
                argv = [argv[0], "--proxy-server=socks5://127.0.0.1:9050"] + argv[1:]
            else:
                argv = [argv[0], "--proxy-server=http://127.0.0.1:4444"] + argv[1:]
        elif i2p_on:
            # Tor'dan bagimsiz: I2P HTTP proxy ortam degiskenleriyle (proxy'yi destekleyen uygulamalar icin)
            env = dict(os.environ)
            for k in ("http_proxy", "https_proxy", "all_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"):
                env[k] = "http://127.0.0.1:4444"
        scope = "app-" + app["id"]
        try:
            subprocess.Popen(
                [PERDE, "run", "--scope", scope, "--"] + argv,
                start_new_session=True,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                env=env,
            )
            if blocked_on:
                self.msg_label.set_text(t("internet_blocked", app=app["id"]))
                return
            if tor_on and is_browser:
                note = t("with_proxy")
            elif i2p_on:
                note = t("with_i2p_proxy")
            else:
                note = ""
            self.msg_label.set_text(t("app_started", app=app["id"], note=note))
        except Exception as e:  # noqa: BLE001
            self.msg_label.set_text(t("app_start_failed", error=e))

    def _on_app_toggle(self, _btn, app_id, channel):
        cur = dict(self.routing.get(app_id, {}))
        cur[channel] = not bool(cur.get(channel, False))
        if cur[channel]:
            # Oncelik: Engel > WG > Tor > I2P; ayni anda yalniz biri secilebilir
            for other in ("tor", "wg", "i2p", "blocked"):
                if other != channel:
                    cur[other] = False
        self.routing[app_id] = cur
        try:
            save_routing(self.routing)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        if channel == "blocked":
            # Yasaklanan/serbest bırakılan uygulama doğru sıraya taşınsın.
            self._build_app_rows()
        else:
            self._style_row(app_id)
            self._refresh_bulk_states()
        if channel == "tor":
            state = t("on") if cur[channel] else t("off")
            self.msg_label.set_text(t("app_tor_state", app=app_id, state=state))

            def job():
                _rc, out = run_perde(["routing", "apply"], timeout=300)
                return out.splitlines()[-1] if out else t("routing_done")

            self._bg(job)
        elif channel == "blocked":
            if cur[channel]:
                self.msg_label.set_text(t("internet_blocked", app=app_id))
            else:
                self.msg_label.set_text(t("internet_allowed", app=app_id))

            def job_blocked():
                _rc, out = run_perde(["routing", "apply"], timeout=300)
                return out.splitlines()[-1] if out else t("routing_done")

            self._bg(job_blocked)
        elif channel == "i2p":
            if cur[channel]:
                self.msg_label.set_text(t("i2p_on_priority", app=app_id))
            else:
                self.msg_label.set_text(t("i2p_off", app=app_id))

            def job_i2p():
                _rc, out = run_perde(["routing", "apply"], timeout=300)
                return out.splitlines()[-1] if out else t("routing_done")

            self._bg(job_i2p)
        elif cur[channel]:
            self.msg_label.set_text(t("wg_on_priority", app=app_id))

            def job_wg():
                # Per-app WG: yalnizca BU uygulama yonlendirilir.
                # Sistem varsayilan rotasi DEGISTIRILMEZ (per-app modda
                # sistem geneli VPN acilmaz).
                _rc, out = run_perde(["routing", "apply"], timeout=300)
                return out.splitlines()[-1] if out else t("routing_done")

            self._bg(job_wg)
        else:
            self.msg_label.set_text(t("wg_off", app=app_id))

            def job_wg_off():
                # WG kapandi: uygulamanin tuneli aninda kalkar.
                _rc, out = run_perde(["routing", "apply"], timeout=300)
                return out.splitlines()[-1] if out else t("routing_done")

            self._bg(job_wg_off)

    # ---- durum güncelleme ----
    def _on_blocked_ips_dialog(self, _btn=None):
        ips = load_blocked_ips()
        dlg = Gtk.Dialog(title=t("blocked_ips_title"), transient_for=self, flags=Gtk.DialogFlags.MODAL)
        dlg.add_button("OK", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(6)
        box.set_margin_top(10)
        box.set_margin_bottom(10)
        box.set_margin_start(10)
        box.set_margin_end(10)
        if not ips:
            box.pack_start(Gtk.Label(label=t("connections_empty")), False, False, 0)
        for ip in ips:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            row.pack_start(Gtk.Label(label=ip), True, True, 0)

            def _remove(_b, _ip=ip):
                rest = [x for x in load_blocked_ips() if x != _ip]
                try:
                    save_blocked_ips(rest)
                except OSError as e:
                    self.msg_label.set_text(t("save_error", error=e))
                    return
                dlg.destroy()
                self._run_routing_apply_bg()
                self._on_blocked_ips_dialog()

            rm_btn = Gtk.Button(label="✕")
            rm_btn.set_tooltip_text(t("clear"))
            rm_btn.connect("clicked", _remove)
            row.pack_start(rm_btn, False, False, 0)
            box.pack_start(row, False, False, 0)
        box.show_all()
        dlg.run()
        dlg.destroy()

    def _on_log_toggled(self, expander, _param):
        if expander.get_expanded():
            h = self.get_allocated_height() or 768
            self.log_scroll.set_min_content_height(max(200, h // 2))
            self.refresh()
        else:
            self.log_scroll.set_min_content_height(50)

    def _on_log_group_changed(self, _combo=None):
        idx = self.log_group_combo.get_active()
        self.log_group = ("live", "app", "country", "ip")[idx] if 0 <= idx < 4 else "live"
        try:
            save_log_group(self.log_group)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        self.refresh()

    def _connection_lines(self):
        try:
            out = subprocess.run(
                ["ss", "-tunp", "-n"], capture_output=True, text=True, timeout=5
            ).stdout
        except Exception:
            return []
        lines = []
        for raw in out.splitlines()[1:]:
            m = re.search(r'users:\(\("([^"]+)",pid=(\d+)', raw)
            if not m:
                continue
            parts = raw.split()
            if len(parts) < 6:
                continue
            peer = parts[5]
            if peer in ("0.0.0.0:*", "[::]:*", "*:*"):
                continue
            if peer.startswith("127.") or peer.startswith("[::1]:"):
                continue
            comm = m.group(1)
            if peer.startswith("["):
                ip_str = peer[1:peer.rfind("]")]
            else:
                ip_str = peer.rsplit(":", 1)[0]
            country = country_of(ip_str)
            line = f"{flag_emoji(country)} {comm} ({m.group(2)}) -> {peer} [{parts[1]}] {country}"
            lines.append((comm, ip_str, country, line))
        group = getattr(self, "log_group", "live")
        if group == "live":
            uniq = sorted(set(lines), key=lambda x: (x[0].lower(), x[1], x[3]))
            return [x[3] for x in uniq][:80]
        groups = {}
        for comm, ip_str, country, line in lines:
            if group == "app":
                key = comm
                header = f"{comm}"
            elif group == "country":
                key = country
                header = f"{flag_emoji(country)} {country}"
            else:
                key = ip_str
                header = ip_str
            groups.setdefault(key, (header, []))[1].append((comm, ip_str, line))
        out = []
        for key in sorted(groups, key=lambda k: (k == "??", k.lower())):
            header, glines = groups[key]
            if group == "app":
                uniq = sorted(set(glines), key=lambda x: (x[1], x[2]))
            elif group == "country":
                uniq = sorted(set(glines), key=lambda x: (x[0].lower(), x[1], x[2]))
            else:
                uniq = sorted(set(glines), key=lambda x: (x[0].lower(), x[2]))
            out.append(f"{header} ({len(uniq)})")
            out.extend("  " + x[2] for x in uniq)
        return out[:120]

    def _refresh_bulk_states(self):
        btns = getattr(self, "_bulk_btns", None)
        if not btns:
            return
        widgets = getattr(self, "_row_widgets", {}) or {}
        global_mode = getattr(self, "routing_mode", "per-app") != "per-app"
        ids = list(widgets)
        for channel, btn in btns.items():
            ctx = btn.get_style_context()
            ctx.remove_class("toggle-on")
            ctx.remove_class("blocked-on")
            if ids and all(bool(self.routing.get(i, {}).get(channel, False)) for i in ids):
                ctx.add_class("blocked-on" if channel == "blocked" else "toggle-on")
            btn.set_sensitive(not global_mode)

    def _on_bulk_toggle(self, _btn, channel):
        widgets = getattr(self, "_row_widgets", {}) or {}
        ids = list(widgets)
        if not ids:
            return
        # Herhangi biri kapalıysa tümünü aç; hepsi açıksa tümünü kapat.
        turn_on = any(not bool(self.routing.get(i, {}).get(channel, False)) for i in ids)
        backup = {i: dict(self.routing.get(i, {})) for i in ids}
        for app_id in ids:
            cur = dict(self.routing.get(app_id, {}))
            if turn_on:
                # Öncelik: Engel > WG > Tor > I2P; aynı anda yalnız biri.
                for other in ("tor", "wg", "i2p", "blocked"):
                    cur[other] = other == channel
            else:
                cur[channel] = False
            self.routing[app_id] = cur
        try:
            save_routing(self.routing)
        except OSError as e:
            self.routing.update(backup)
            self.msg_label.set_text(t("save_error", error=e))
            return
        for app_id in ids:
            self._style_row(app_id)
        self._refresh_bulk_states()
        names = {"tor": "TOR", "wg": "WG", "i2p": "I2P", "blocked": "Block"}
        state = t("on") if turn_on else t("off")
        self.msg_label.set_text(t("bulk_applied", channel=names.get(channel, channel.upper()), state=state))
        self._run_routing_apply_bg()

    def _on_update_interval_changed(self, combo):
        idx = combo.get_active()
        hours = (0, 24, 168, 720)[idx] if 0 <= idx <= 3 else 168
        st = load_update_state()
        st["interval_hours"] = hours
        try:
            save_update_state(st)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))

    def _check_for_update(self, force=False):
        st = load_update_state()
        try:
            interval = float(st.get("interval_hours", 168) or 0)
        except Exception:
            interval = 168
        now = int(time.time())
        last = int(st.get("last_check_unix", 0) or 0)
        if not force and (interval <= 0 or now - last < interval * 3600):
            return

        def job():
            remote = fetch_remote_head()
            if not remote:
                return t("update_check_failed")
            st2 = load_update_state()
            st2["last_check_unix"] = int(time.time())
            st2["last_remote_sha"] = remote
            try:
                save_update_state(st2)
            except Exception:
                pass
            installed = load_installed_commit()
            if installed and remote != installed and not remote.startswith(installed) and not installed.startswith(remote):
                return t("update_available")
            return t("update_none")

        self._bg(job)

    def _on_update(self, _btn=None):
        dlg = Gtk.MessageDialog(
            transient_for=self,
            flags=0,
            message_type=Gtk.MessageType.QUESTION,
            buttons=Gtk.ButtonsType.OK_CANCEL,
            text=t("update_confirm"),
        )
        resp = dlg.run()
        dlg.destroy()
        if resp != Gtk.ResponseType.OK:
            return
        self._bg(self._do_update)

    def _restart_self(self):
        if os.environ.get("PERDE_NO_RESTART"):
            return False
        try:
            subprocess.Popen([sys.executable, os.path.abspath(__file__)], start_new_session=True)
        except Exception:
            return False
        os._exit(0)
        return False

    def _do_update(self):
        def fail(e):
            return t("update_failed", error=str(e)[:160])

        repo = load_repo_path()
        if not repo:
            return t("update_no_repo")
        git = shutil.which("git")
        if not git:
            return fail("git yok")
        helper = UPDATE_HELPER
        if not os.path.exists(helper):
            return fail("perde-helper yok: " + helper)

        def run(args, timeout=180, cwd=None):
            p = subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=timeout)
            return p.returncode, ((p.stdout or "") + (p.stderr or "")).strip()

        def hcp(src, dest):
            return run(["sudo", "-n", helper, "run", "/usr/bin/cp", "-p", src, dest], timeout=120)

        def hmv(src, dest):
            return run(["sudo", "-n", helper, "run", "/usr/bin/mv", src, dest], timeout=120)

        try:
            rc, out = run([git, "-C", repo, "status", "--porcelain", "--untracked-files=no"], timeout=30)
            if rc != 0:
                return fail(out or "git status")
            dirty = [ln for ln in out.splitlines() if "__pycache__" not in ln]
            if dirty:
                return t("update_dirty")
            rc, out = run([git, "-C", repo, "pull", "--ff-only"], timeout=180)
            if rc != 0:
                return fail(out.splitlines()[-1] if out else "git pull")
            rc, out = run(["bash", os.path.join(repo, "scripts", "build.sh")], timeout=600, cwd=repo)
            if rc != 0:
                return fail(out.splitlines()[-1] if out else "build")
            for src_rel, dest_new, dest in (
                ("bin/perde", "/bin/perde.new", "/bin/perde"),
                ("ui/perde_gui.py", "/perde_gui.py.new", "/perde_gui.py"),
            ):
                rc, out = hcp(os.path.join(repo, src_rel), UPDATE_PREFIX + dest_new)
                if rc != 0:
                    return fail(out or "cp " + src_rel)
                rc, out = hmv(UPDATE_PREFIX + dest_new, UPDATE_PREFIX + dest)
                if rc != 0:
                    return fail(out or "mv " + dest)
            lists_src = os.path.join(repo, "third_party", "lists")
            for lf in sorted(glob.glob(os.path.join(lists_src, "*.txt"))):
                rc, out = hcp(lf, UPDATE_PREFIX + "/third_party/lists/" + os.path.basename(lf))
                if rc != 0:
                    return fail(out or "cp liste")
            rc, out = hcp(os.path.join(repo, "third_party", "SHA256SUMS"), UPDATE_PREFIX + "/third_party/SHA256SUMS")
            if rc != 0:
                return fail(out or "cp SHA256SUMS")
            rc, head = run([git, "-C", repo, "rev-parse", "HEAD"], timeout=30)
            if rc == 0 and head.strip():
                d = os.path.dirname(INSTALLED_COMMIT_USER_FILE)
                os.makedirs(d, exist_ok=True)
                with open(INSTALLED_COMMIT_USER_FILE, "w", encoding="utf-8") as f:
                    f.write(head.strip() + "\n")
            try:
                subprocess.run(["systemctl", "--user", "restart", "perde-watch.service"], capture_output=True, timeout=60)
            except Exception:
                pass
            GLib.idle_add(self._restart_self)
            return t("update_done")
        except Exception as e:  # noqa: BLE001
            return fail(e)

    def _run_routing_apply_bg(self):
        def job():
            _rc, out = run_perde(["routing", "apply"], timeout=300)
            return out.splitlines()[-1] if out else t("routing_done")

        self._bg(job)

    def _block_ip_from_log(self, ip):
        try:
            add_blocked_ip(ip)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        self.msg_label.set_text(t("block_ip_menu", ip=ip))
        self._run_routing_apply_bg()

    def _app_id_for_comm(self, comm):
        for app in list_applications():
            exec_base = ""
            try:
                toks = shlex.split(app.get("exec", ""))
                if toks:
                    exec_base = os.path.basename(toks[0]).lower()
            except Exception:
                pass
            if app["id"] == comm or comm.lower() in exec_base or comm.lower() in app["id"].lower():
                return app["id"]
        return comm

    def _is_blocked_comm(self, comm):
        if bool(self.routing.get(comm, {}).get("blocked", False)):
            return True
        patterns = {
            "brave-browser": "brave",
            "firefox": "firefox",
            "org.mozilla.firefox": "firefox",
            "chromium": "chromium",
            "google-chrome": "google-chrome",
        }
        for rid, entry in self.routing.items():
            if not bool(entry.get("blocked", False)):
                continue
            pat = patterns.get(rid, rid.rsplit(".", 1)[-1])
            if comm == pat or comm == rid or comm in rid:
                return True
        target = self._app_id_for_comm(comm)
        return bool(self.routing.get(target, {}).get("blocked", False))

    def _block_app_from_log(self, comm):
        target = self._app_id_for_comm(comm)
        self.routing[target] = {"blocked": True}
        try:
            save_routing(self.routing)
        except OSError as e:
            self.msg_label.set_text(t("save_error", error=e))
            return
        self._build_app_rows()
        self.msg_label.set_text(t("internet_blocked", app=target))
        self._run_routing_apply_bg()

    def _on_log_button_press(self, tv, event):
        if event.button != 3:
            return False
        try:
            res = tv.get_iter_at_location(int(event.x), int(event.y))
            it = res[1] if isinstance(res, tuple) else res
            buf = tv.get_buffer()
            start = buf.get_iter_at_line(it.get_line())
            end = start.copy()
            end.forward_to_line_end()
            text = buf.get_text(start, end, False).strip()
        except Exception:
            return False
        m = re.match(r"(?:\S+ ){0,2}(\S+) \((\d+)\) -> (\[?[0-9a-fA-F:.]+\]?):(\d+)", text)
        if not m:
            return False
        comm = m.group(1)
        ip = m.group(3).strip("[]")
        menu = Gtk.Menu()
        item_ip = Gtk.MenuItem(label=t("block_ip_menu", ip=ip))
        item_ip.connect("activate", lambda *_: self._block_ip_from_log(ip))
        menu.append(item_ip)
        item_app = Gtk.MenuItem(label=t("block_app_menu", app=comm))
        item_app.connect("activate", lambda *_: self._block_app_from_log(comm))
        menu.append(item_app)
        menu.show_all()
        try:
            menu.popup_at_pointer(event)
        except Exception:
            menu.popup(None, None, None, None, event.button, event.time)
        return True

    def refresh(self):
        _cached = getattr(self, "_trial_cache", None)
        if _cached is not None and time.time() - _cached[0] < 30:
            trial_out = _cached[1]
        else:
            _rc, trial_out = run_perde(["trial"], timeout=30)
            self._trial_cache = (time.time(), trial_out)
        self._update_trial(trial_out)
        for mod, card in self.cards.items():
            running = port_open(card["port"])
            if mod == "tor" and running:
                pct = tor_percent()
                if pct is not None and pct < 100:
                    text = f'<span foreground="#e3b341">{t("connecting", pct=pct)}</span>'
                else:
                    text = f'<span foreground="#7ee787">{t("connected_tor")}</span>'
            elif running:
                text = f'<span foreground="#7ee787">{t("running")}</span>'
            else:
                text = f'<span foreground="#9aa3b2">{t("closed")}</span>'
            card["pill"].set_markup(text)
            if running:
                card["btn"].set_label(t("stop"))
                card["btn"].get_style_context().remove_class("accent")
                card["btn"].get_style_context().add_class("stop")
            else:
                card["btn"].set_label(t("start"))
                card["btn"].get_style_context().remove_class("stop")
                card["btn"].get_style_context().add_class("accent")
        if getattr(self, "log_expander", None) is not None and not self.log_expander.get_expanded():
            return True
        conn_lines = self._connection_lines()
        blocked_ips = set(load_blocked_ips())

        def _line_blocked(line):
            try:
                m = re.match(r"(?:\S+ ){0,2}(\S+) \((\d+)\) -> (\[?[0-9a-fA-F:.]+\]?):(\d+)", line.lstrip())
                return bool(
                    m
                    and (
                        m.group(3).strip("[]") in blocked_ips
                        or self._is_blocked_comm(m.group(1))
                    )
                )
            except Exception:
                return False

        disp_lines = [("⛔ " + line if _line_blocked(line) else line) for line in conn_lines]
        text = ("\n".join(disp_lines) if disp_lines else t("connections_empty"))
        try:
            with open(TOR_LOG, "r", errors="replace") as f:
                tor_lines = f.readlines()
            text += "\n\n" + t("tor_log_sep") + "\n" + ("".join(tor_lines[-15:]) or t("log_empty"))
        except OSError:
            text += "\n\n" + t("tor_log_sep") + "\n" + t("log_not_found")
        buf = self.log_tv.get_buffer()
        buf.set_text(text)
        for idx, line in enumerate(text.splitlines()):
            try:
                if _line_blocked(line):
                    start = buf.get_iter_at_line(idx)
                    end = start.copy()
                    end.forward_to_line_end()
                    buf.apply_tag_by_name("blocked", start, end)
            except Exception:
                continue
        return True

    def _update_trial(self, out):
        if any(word in out for word in ("Lisanslı", "Lisansli", "Licensed", "Lizenziert")):
            self.trial_label.set_markup(t("trial_licensed"))
            self.trial_bar.set_fraction(1.0)
            self.trial_bar.set_visible(False)
            return
        self.trial_bar.set_visible(True)
        m = re.search(r"(\d+)\s*(?:gün kaldı|gun kaldi|day\(s\) left|Tage)", out)
        if m:
            days = int(m.group(1))
            self.trial_label.set_markup(t("trial_days", days=days))
            self.trial_bar.set_fraction(max(0.0, min(1.0, days / 7.0)))
        else:
            self.trial_label.set_markup(t("trial_expired"))
            self.trial_bar.set_fraction(0.0)

    def _periodic_refresh(self):
        if not self._busy:
            self.refresh()
        return True

    # ---- arka plan eylemleri ----
    def _bg(self, fn):
        if self._busy:
            return
        self._busy = True
        self.msg_label.set_text(t("working"))

        def worker():
            try:
                msg = fn()
            except Exception as e:  # noqa: BLE001
                msg = str(e)
            GLib.idle_add(self._bg_done, msg)

        threading.Thread(target=worker, daemon=True).start()

    def _bg_done(self, msg):
        self._busy = False
        if msg:
            self.msg_label.set_text(msg.replace("\n", " ")[:200])
        self.refresh()
        return False

    def _on_toggle(self, _btn, mod):
        running = port_open(self.cards[mod]["port"])

        def job():
            if running:
                _rc, out = run_perde(["stop", mod])
                return t("module_stopped", mod=mod, last=out.splitlines()[-1] if out else "")
            _rc, out = run_perde(["start", mod])
            return f"{mod}: {out.splitlines()[-1] if out else ''}"

        self._bg(job)

    def _on_coffee(self, _btn):
        _rc, out = run_perde(["coffee"], timeout=30)
        dlg = Gtk.MessageDialog(
            transient_for=self,
            flags=0,
            message_type=Gtk.MessageType.INFO,
            buttons=Gtk.ButtonsType.OK,
            text=t("coffee_dialog_title"),
        )
        dlg.format_secondary_text(out)
        dlg.run()
        dlg.destroy()

    def _on_unlock_dialog(self, _btn):
        dlg = Gtk.Dialog(title=t("unlock_title"), transient_for=self, flags=0)
        dlg.add_button(t("cancel"), Gtk.ResponseType.CANCEL)
        dlg.add_button(t("open"), Gtk.ResponseType.OK)
        content = dlg.get_content_area()
        content.set_spacing(8)
        label = Gtk.Label(label=t("unlock_label"))
        label.set_xalign(0)
        content.pack_start(label, False, False, 0)
        entry = Gtk.Entry()
        entry.set_placeholder_text(t("unlock_placeholder"))
        content.pack_start(entry, False, False, 0)
        master_cb = Gtk.CheckButton(label=t("unlock_master"))
        content.pack_start(master_cb, False, False, 0)
        hint = Gtk.Label(label=t("unlock_hint", mid=run_perde(["trial", "--machine-id"], timeout=30)[1]))
        hint.get_style_context().add_class("dim")
        hint.set_xalign(0)
        content.pack_start(hint, False, False, 0)
        content.show_all()

        response = dlg.run()
        key = entry.get_text().strip()
        use_master = master_cb.get_active()
        dlg.destroy()
        if response != Gtk.ResponseType.OK or not key:
            return

        def job():
            if use_master:
                _rc, out = run_perde(["unlock", "--master", key], timeout=60)
            else:
                _rc, out = run_perde(["unlock", key], timeout=60)
            return out.splitlines()[-1] if out else t("no_result")

        self._bg(job)


def main():
    win = PerdeWindow()
    win.show_all()
    GLib.idle_add(lambda: (win.maximize(), False)[1])
    Gtk.main()


if __name__ == "__main__":
    main()
