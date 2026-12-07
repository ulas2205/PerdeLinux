# Android counterpart analysis — porting map to Perde

This document summarizes the Android counterpart's submenu/component inventory
and its Linux equivalents. Verdicts: **Added** (present in this release),
**Phase 2** (design ready, implementation pending), **N/A** (Android-only).
Status reflects the initial analysis; see the README for the current state.

## 1. Main modules

| Component | What it does on Android | Status in Perde |
|---|---|---|
| Tor | tor binary + torrc, transparent proxy (9040/9050), pluggable transports | Binary acquired; torrc generator **added** (country exclusion, bridges, IPv6, FascistFirewall) |
| DNSCrypt | dnscrypt-proxy, 5354, server/relay/rule selection | Binary acquired; TOML generator **added** (ignore_system_dns, DNS64, bootstrap/netprobe, force_tcp, blocked types) |
| I2P (i2pd) | i2pd process + HTTP proxy | Binary acquired; config generator **added** (IPv6, reseed/proxy notes) |
| WireGuard | GoBackend tunnel, profiles, app filter, DNS-via-DNSCrypt | Profile parser **added**; kernel application **Phase 2** (wgctrl) |
| Firewall (per-app) | owner-uid iptables: LAN/WiFi/GSM/roaming/VPN allows + final REJECT | Settings model **added**; application **Phase 2** (cgroup + nft) |
| Orchestration | Module states, mutual exclusion (single active VPN), restart/kill chains | CLI skeleton **added**; process lifecycle **Phase 2** |

## 2. Settings inventory

### Tor
- Ports: SOCKS / Trans / DNS / HTTP-tunnel → `settings.Tor` (SocksPort/TransPort/DNSPort) **added**
- Country exclusion: ExcludeNodes / ExitNodes / ExcludeExitNodes / EntryNodes + StrictNodes → **added** (config generator writes them)
- Bridges: defaults (obfs4/webtunnel/snowflake/conjure/dnstt), custom bridges, bridge request (captcha), bridge ping check → text lines + UseBridges **added**; automatic bridge requesting **Phase 2+**
- IPv6: ClientUseIPv6 toggle → **added**
- FascistFirewall (+lock) and allowed ports → **added**
- Snowflake: rendezvous, STUN servers, DormantClientTimeout → fields + config lines **added** (binary Phase 2)
- Outbound SOCKS5 proxy → **added**
- Per-app/IP Tor inclusion/exclusion lists → cgroup/IP mapping on Linux, **Phase 2**

### DNSCrypt
- Server selection (pinged list), relay selection → ServerNames field **added** (list refresh Phase 2)
- Rules: local/remote blacklist, whitelist, cloaking, forwarding → partial in model (blocked query types); rule files **Phase 2**
- block_ipv6 → ipv6_servers=false **added**
- ignore_system_dns → **added**
- force_tcp, fallback_resolvers, bootstrap_resolvers, netprobe_address → **added**
- dns64 + prefix → **added**
- Outbound proxy (enable proxy + port) → field **added**, TOML equivalent to verify in Phase 2 (emitted as a comment)
- http3 (QUIC) → no direct dnscrypt-proxy equivalent; field kept, noted in output

### WireGuard
- Profile import (.conf / ZIP), selected profile → profile parser **added**; ZIP import **Phase 2**
- App filter: All / Only selected / Excluded → fields **added**, app cgroups **Phase 2**
- DNS via DNSCrypt → field **added**; nft REDIRECT application **Phase 2**
- Profile fields (Address/DNS/MTU/Endpoint/AllowedIPs/Keepalive) → **added** in parser

### I2P
- IPv6 use, outbound ntcp proxy, subscriptions (reseed/addressbook URLs) → fields + config notes **added**

### General / quick settings
- Kill switch, always-on → systemd + nft policy drop on Linux (**Phase 2**; generator skeleton exists)
- DNS leak prevention (PreventDnsLeaks): 53→5354 DNAT + known-DoH-IP 443 block → **added** in generator (DRY-RUN)
- HTTP blocking, DoT (853) blocking → **added** in settings + generator
- IPv6 blocking (ip6tables OUTPUT DROP equivalent) → nft ip6 table **added** in generator
- TTL fixing → field **added** (mangle application Phase 2)
- All-through-Tor → field **added** (transparent proxy Phase 2)
- Autostart list + delay → field **added**
- Run as root, iptables wait → Phase 2 root helper design
- Hotspot/tethering sharing → Phase 2 (forward chain)
- ARP spoof detection, fake SNI, remote shell control → **N/A / Phase 3** (separate tools needed; remote shell will not be included for security reasons)

## 3. Firewall rules: iptables -> nft mapping

On Android the rules are applied as root inside `ModulesIptablesRules`.
Summary and Linux equivalents:

| Android rule | What it does | Linux (nft) equivalent / status |
|---|---|---|
| TCP (selected app/IP) REDIRECT -> TransPort (9040); non-TCP REJECT | Puts selected traffic into the Tor transparent proxy, closes UDP | Phase 2: cgroup-matched `redirect to :9040` + `drop` |
| DNS 53 DNAT -> 127.0.0.1:5354 (udp+tcp) | Forces all DNS to DNSCrypt | **Present** in generator (`perde_dns` table) |
| .onion / torproject.org query string-match -> Tor DNSPort | Onion names go to the Tor resolver | Phase 2 research (payload string matching) |
| 80 (HTTP) DNAT->blackhole + REJECT | HTTP blocking (quick setting) | Drop rule **present** in generator (BlockHTTP) |
| 853 (DoT) DNAT->blackhole + REJECT | Closes DNS-over-TLS leaks | Drop **present** (BlockDoT) |
| Known DoH IPs (8.8.8.8, 1.1.1.1...) !53 DNAT->blackhole + REJECT | Prevents bypassing DNSCrypt via DoH | Drop **present** (BlockKnownDoH) |
| I2P: 10.191.0.1 -> 127.0.0.1:i2pdHttpProxyPort DNAT | Routes to the I2P HTTP proxy | Phase 2 (policy-based) |
| Automatic address range (10.192.0.0/10) -> TransPort DNAT | Translates Tor automap addresses | Phase 2 |
| Kill-switch: final DROP + ip6tables OUTPUT DROP | Cuts leaks outside the tunnel | Skeleton **present** in generator; process exemptions (cgroup) are a Phase 2 requirement |
| TTL fixing (mangle) | Hides hop count | Field **present**, application Phase 2 |
| Hotspot FORWARD DROP | Blocks sharing | Phase 2 (forward-chain toggle) |

Important lesson (seen live): if Tor/DNSCrypt rules stay in the chain while
WireGuard mode is active, traffic gets REJECTed at a dead transparent-proxy
address. On Linux, deleting the whole nft table on mode switches
(`nft delete table inet perde`) prevents this class of bug — the orchestrator
does exactly that.

## 4. Phase plan

- **Phase 2:** Process lifecycle (start/supervise tor/dnscrypt/i2p), profile
  application via wgctrl, nft application (root helper + cgroup exemptions),
  .onion DNS special case, bridge binary acquisition (snowflake/obfs4).
- **Phase 3:** GUI, notifications, automatic bridge requesting, fake-SNI tool
  evaluation.
