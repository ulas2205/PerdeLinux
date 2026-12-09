# Perde

Draw the curtain on the internet — a privacy suite for Linux desktops:
**Tor + DNSCrypt + WireGuard + I2P** under one roof.

Developer: **Ulaş Çavuşoğlu** ([@ulas2205](https://github.com/ulas2205))

> An original Linux adaptation of an architecture idea from an Android
> counterpart. Name and branding are its own.

## Features

- **Per-app routing:** TOR (transparent via Tor TransPort), WG (transparent
  relay bound to the tunnel interface), I2P (launch proxy), and Block
  (internet off) per application — priority: Block > WG > Tor > I2P.
- **Whole-system modes:** Tor (transparent) and WireGuard (tunnel service
  style routing), switchable from the GUI or CLI.
- **Kill switches** per module (Tor / DNS / WG / I2P), plus IPv4/IPv6 toggles.
  All kill switches are **off by default** on a fresh install; only IPv4 is on.
- **Connection log** with country flags (offline GeoLite2 country database),
  grouping by live/app/country/IP (persisted), blocked lines in red.
  Right-click a line to block the IP or the app.
- **Disconnect notifications** when a marked app's tunnel goes down.
- **Node country exclusion** for Tor, selectable in the GUI
  (saved to `settings.json` → `ExcludeNodes {...}`, strict mode).
- **7-day trial** with multi-mirror HMAC records, clock-rollback protection,
  and coffee-supported ed25519 unlock codes (private key stays with the
  developer, never in this repo).

## DNS resolvers and node countries

- **DNS (default):** unfiltered, no-log, unicast servers **outside the Five
  Eyes**: `dct-de` and `dct-de2` (Germany), `dnsforge.de-nofilter` (Germany),
  `nic.cz` (Czechia), `doh.appliedprivacy.net` (Austria) and
  `uncensoreddns-dk-ipv4` (Denmark). Anycast services such as Cloudflare/Quad9
  appeared as Istanbul (Türkiye) because the nearest PoP answered; they are
  therefore not in the default list.
- DNSCrypt egress goes over **Tor SOCKS (`127.0.0.1:9050`)** only when the Tor
  kill switch is on (direct — via the WG tunnel in whole-system WG mode —
  otherwise), so DNS works independently of Tor; if encrypted servers are
  unreachable it fails closed instead of falling back to plain DNS.
- **Ad/malware blocking without a browser extension:** StevenBlack lists ship
  with the app and can be selected in the DNSCrypt card dropdown
  (Ads, +News, +Gambling, +Adult). All apps' DNS queries are filtered.
- **Tor node countries:** excluded countries are selectable in the GUI
  (Tor card → countries menu; default: Türkiye).
- **I2P** is independent of Tor (works with Tor off). Per-app I2P is not
  transparent: it applies the I2P HTTP proxy (`127.0.0.1:4444`) to apps
  launched from Perde, with direct egress blocked when its kill switch is on.
  Clearnet egress through I2P uses the public `outproxy.acetone.i2p` outproxy
  (the historical `proxy.i2p` name is not present in current addressbooks).
- **OpenCode exception:** running OpenCode processes are always kept outside
  the VPN/Tor routing (direct connection in every mode, including whole-system
  WireGuard via a fwmark policy route), so Perde never breaks the OpenCode
  session itself. Their DNS still goes through DNSCrypt.

## Status

- [x] CLI (`status`, `profiles`, `validate`, `gen-config`, `version`)
- [x] WireGuard profile parser/validator
- [x] Component binaries: Tor, DNSCrypt-Proxy, i2pd, wg (`third_party/`)
- [x] Config generation: torrc / dnscrypt-proxy.toml / i2pd.conf
- [x] nftables firewall + DNS redirection, kill-switch tables
- [x] Per-app Tor routing (cgroup scopes + process migration + health checks)
- [x] Per-app WG relay and I2P launch proxy
- [x] Background `perde watch` (migrates newly started apps, disconnect alerts)
- [x] GTK GUI (modules, apps, global Tor/WG, kill switches, log)
- [ ] wgctrl direct kernel WireGuard (phase 2)
- [ ] Signed binaries / update channel (phase 2)

## Tools

| Tool | Version | Location |
|---|---|---|
| Go | 1.27.4 (portable tarball) | `~/opt/go` |
| Tor | 0.4.9.15 (extracted from Debian package) | `third_party/bin/tor` |
| DNSCrypt-Proxy | 2.1.8 (extracted from Debian package) | `third_party/bin/dnscrypt-proxy` |
| i2pd | 2.56.0 (+ boost library) | `third_party/bin/i2pd`, `third_party/lib/` |
| wireguard-tools | 1.0.20210914 | `third_party/bin/wg` |

Also present on the system: `gcc 14`, `nftables`, `iptables`.

## Build

- Install (also pre-scans app capabilities automatically): `./scripts/install.sh`

```bash
./scripts/build.sh        # or GO=... with another Go
./bin/perde status
./bin/perde profiles      # lists configs/profiles.example
./bin/perde validate configs/profiles.example/example.conf
./bin/perde gen-config tor
```

Real profiles go under `~/.config/perde/profiles/*.conf` (outside the repo,
see `.gitignore`).

## Trial and license

- The 7-day trial starts on first run. Records are kept in config/state/cache
  mirrors plus a directory xattr, HMAC integrity-protected.
- Rolling the system clock back does not extend the trial (earliest first-seen
  wins, latest last-seen is remembered).
- When the trial ends, main commands lock; `perde trial`, `perde coffee` and
  `perde unlock` stay available. Coffee amount is **10 EUR**; the live TL
  equivalent and BTC equivalent are shown by `perde coffee`. **IBAN payments
  must be made in TL.** After coffee support you receive a signed unlock code:
  `perde unlock <code>` (machine-bound; the signing key is never in this repo).
- Honest limit: an offline desktop lock cannot be 100% against a determined
  attacker. The goal is to defeat **simple** bypasses (deleting one file,
  rolling back the clock, wiping config).

### Master key and full-usage key

- **End-user field:** `perde unlock` (prompts when called without arguments),
  `perde unlock <token>` or `perde unlock --file file`. The token is a
  machine-bound, signed, permanent unlock.
- **Developer master key:** `perde unlock --master <key>` — one key you choose
  unlocks every machine permanently. The key itself is never in code/a repo;
  only its SHA-256 hash is embedded in `internal/license/masterkey.go`.
- To set it: run `PERDE_MASTER_KEY='...' ./tools/genunlock -hashmaster`
  (never share the key), put the hash into `masterKeyHashHex`, rebuild.
  Use a long random passphrase (the hash can be attacked offline).

## Language

The UI follows the system language (`LC_ALL`/`LC_MESSAGES`/`LANG`/`LANGUAGE`).
Supported: **Turkish, English, German**; others fall back to English.
Force a language for testing with `PERDE_LANG=de` (or `en`/`tr`).
Repository documentation is in English.

## Coexistence with an existing firewall

- Perde only creates/deletes **its own** nft tables (`inet perde`,
  `inet perde_dns`, `ip6 perde6`). It never touches UFW/firewalld/host tables;
  `perde firewall flush` removes only its own.
- Check existing tables/services with `perde firewall status` first.
- Hook-order note: DNS redirection (dstnat) runs early and rewrites DNS to
  5354 before the host firewall (intended while Perde is active; flush
  removes it). Components are cgroup-exempt so their own traffic should not
  be affected; still keep physical console access for the first apply.
- Re-applying is safe: `apply` deletes and recreates its own tables.
- Rollback timer: `apply` auto-removes tables after **120 seconds** by
  default; make it permanent with `perde firewall confirm`
  (or `--rollback-after 0` from the start).

## Notes

- i2pd needs the boost library under `third_party/lib`; the launcher sets
  `LD_LIBRARY_PATH`.
- Root-requiring operations (nftables rules, WG settings) go through a
  sudoers-limited helper (`perde-helper`) with an argument allowlist.
- Third-party binaries are integrity-checked against
  `third_party/SHA256SUMS` at startup.

## Support / Destek

If Perde is useful to you, you can buy me a coffee:

**Bitcoin (BTC):**

```
bc1qwldk2dzlvxc6xqyvtxqz6ade90srvlxkvxfazs
```

**IBAN (bank transfer):**

```
TR22 0003 2000 0000 0090 2780 07
Ulaş Çavuşoğlu
```

## Licensing

**Dual licensed: GPL-3.0 + Commercial.**

- **GPL-3.0** (see `LICENSE`) — free for personal, educational and
  GPL-compatible use.
- **Commercial** (see `COMMERCIAL-LICENSE.md`) — required for closed-source or
  commercial use without GPL obligations. Contact: github.com/ulas2205/issues

### Legal notice

Copyright © 2026 Ulaş Çavuşoğlu. All rights reserved.

The following constitute **copyright infringement and trade-secret
misappropriation**, and the copyright holder reserves all rights and
remedies available under law (including infringement, trademark,
misappropriation, contract and unfair-competition claims, damages,
account of profits and injunctive relief):

- Using this code in a closed-source or commercial product **without a
  commercial license**.
- Using the **Perde name, logo or UI identity** without a trademark license.
- Using this code — in whole or in part — as **training data** for third-party
  AI models, or retaining it in third-party model training pipelines.
- Distributing this code to third parties without complying with the GPL-3.0
  terms.

Third-party AI services (code assistants, model providers) that receive this
code in a request context **acquire no license, copyright or usage right**
whatsoever. Commercial licensing covers licensing the **software to end
users**; it does **not** extend to using the code as model-training data.

This notice is part of `LICENSE` and `COMMERCIAL-LICENSE.md` and is binding
on every party who accesses, uses or transmits this code.

