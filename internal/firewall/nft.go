// Perde - VPN / gizlilik uygulamasi
// Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
//
// Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
// Kapalı kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
// kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
// telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

// Package firewall, Android muadilindeki iptables kurallarinin nftables karsiligini uretir (DRY-RUN).
package firewall

import (
	"fmt"
	"net"
	"os"
	"strings"

	"perde-linux/internal/settings"
)

// KnownDoHIPs, dogrudan DoH baglantisi engellenecek bilinen cozuculerdir.
// Android muadilindeki gibi: DNS disi trafik bu adreslerden engellenir, DNS 5354'e yonlendirilir.
var KnownDoHIPs = []string{"1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4", "9.9.9.9"}

// Script, ayarlara gore nftables betigi metni uretir. Uygulama faz 2'dedir (root + cgroup muafiyeti sart).
func findScopePath(uid int, unit string) (string, int, bool) {
	base := fmt.Sprintf("/user.slice/user-%d.slice/user@%d.service", uid, uid)
	for _, p := range []string{base + "/app.slice/" + unit, base + "/" + unit} {
		if _, err := os.Stat("/sys/fs/cgroup" + p); err == nil {
			lvl := strings.Count(strings.Trim(p, "/"), "/") + 1
			return p, lvl, true
		}
	}
	return "", 0, false
}

type AppScope struct {
	Path  string
	Level int
}

const (
	modeGlobalTor = iota
	modePerApp
	modeGlobalWG
)

func Script(s settings.FirewallSettings, tor settings.TorSettings, uid int) string {
	return build(s, tor, uid, nil, nil, nil, nil, modeGlobalTor, 0, "")
}

func ScriptPerApp(s settings.FirewallSettings, tor settings.TorSettings, uid int, apps []AppScope, blocked []AppScope, i2pApps []AppScope, wgApps []AppScope) string {
	return build(s, tor, uid, apps, blocked, i2pApps, wgApps, modePerApp, 0, "")
}

func ScriptGlobalWG(s settings.FirewallSettings, tor settings.TorSettings, uid int, wgPort int, wgIface string) string {
	return build(s, tor, uid, nil, nil, nil, nil, modeGlobalWG, wgPort, wgIface)
}

func build(s settings.FirewallSettings, tor settings.TorSettings, uid int, apps []AppScope, blocked []AppScope, i2pApps []AppScope, wgApps []AppScope, mode int, wgPort int, wgIface string) string {
	perApp := mode == modePerApp
	effectivePreventDNS := s.PreventDNSLeaks && s.KillSwitchDNS
	torDNATNeeded := s.KillSwitchTor && ((mode == modePerApp && len(apps) > 0) || mode == modeGlobalTor)
	var b strings.Builder
	b.WriteString("# Perde nftables (DRY-RUN - henuz uygulanmiyor)\n")
	b.WriteString("# Faz 2 kosulu: tor/dnscrypt-proxy/i2pd/wg surecleri cgroup ile muaf tutulacak.\n")
	b.WriteString("# Muafiyet olmadan kill-switch, bilesenlerin kendi cikisini da bloklar.\n\n")

	// DNS yonlendirme (nat)
	if effectivePreventDNS || torDNATNeeded || (mode == modePerApp && (len(wgApps) > 0 || len(i2pApps) > 0)) {
		b.WriteString("table inet perde_dns {\n")
		b.WriteString("  chain output {\n")
		b.WriteString("    type nat hook output priority dstnat; policy accept;\n")
		// Bilesen scope'lari DNS yonlendirmesinden de muaf (kendi DNS upstream'i karisimi olmasin)
		for _, unit := range []string{"perde-dnscrypt.scope", "perde-tor.scope", "perde-i2p.scope", "perde-relay-wg.scope", "perde-relay-i2p.scope"} {
			if p, lvl, ok := findScopePath(uid, unit); ok {
				fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", lvl, p)
			}
		}
		if effectivePreventDNS {
			b.WriteString("    udp dport 53 dnat ip to 127.0.0.1:5354\n")
			b.WriteString("    tcp dport 53 dnat ip to 127.0.0.1:5354\n")
		}
		b.WriteString("    ip daddr { 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 } accept\n")
		tp := tor.TransPort
		if tp == 0 {
			tp = 9040
		}
		// OpenCode istisnasi: DNS yukaridaki kuralla dnscrypt'e gider,
		// diger trafik DNAT'a girmeden dogrudan cikar (her modda gecerli).
		if p, lvl, ok := findScopePath(uid, "perde-app-opencode.scope"); ok {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", lvl, p)
		}
		if mode == modePerApp {
			if s.KillSwitchTor {
				for _, a := range apps {
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta l4proto tcp dnat ip to 127.0.0.1:%d\n", a.Level, a.Path, tp)
				fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" ip6 nexthdr tcp drop\n", a.Level, a.Path)
				}
				for _, a := range apps {
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta l4proto udp drop\n", a.Level, a.Path)
				}
			}
			if s.KillSwitchWG {
				for _, a := range wgApps {
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta l4proto tcp dnat ip to 127.0.0.1:4449\n", a.Level, a.Path)
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" ip6 nexthdr tcp dnat ip6 to ::1:4449\n", a.Level, a.Path)
				}
			}
			if s.KillSwitchI2P {
				for _, a := range i2pApps {
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta l4proto tcp dnat ip to 127.0.0.1:4450\n", a.Level, a.Path)
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" ip6 nexthdr tcp dnat ip6 to ::1:4450\n", a.Level, a.Path)
					fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta l4proto udp drop\n", a.Level, a.Path)
				}
			}
		} else if mode == modeGlobalWG {
			// WG global: TCP NAT yok; trafik WG varsayilan rotasindan gider, DNS 5354'e doner.
			b.WriteString("    # global WG: Tor DNAT yok\n")
		} else if s.KillSwitchTor {
			fmt.Fprintf(&b, "    meta l4proto tcp dnat ip to 127.0.0.1:%d\n", tp)
		}
		b.WriteString("  }\n}\n\n")
	}

	// Ana cikti zinciri
	b.WriteString("table inet perde {\n")
	b.WriteString("  chain output_killswitch {\n")
	b.WriteString("    type filter hook output priority mangle; policy accept;\n")
	b.WriteString("    oifname \"lo\" accept\n")
	b.WriteString("    # Bilesen scope'lari muaf (drop'lardan ONCE olmali: DNSCrypt upstream'i dusmesin)\n")
	for _, unit := range []string{"perde-dnscrypt.scope", "perde-tor.scope", "perde-i2p.scope", "perde-relay-wg.scope", "perde-relay-i2p.scope"} {
		if p, lvl, ok := findScopePath(uid, unit); ok {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", lvl, p)
		} else {
			fmt.Fprintf(&b, "    # %s scope yok, muafiyet atlandi\n", unit)
		}
	}
	// OpenCode istisnasi: her zaman dogrudan baglanti (VPN/Tor disi).
	// Global WG'de fwmark 3 ile table 100'deki ana varsayilan rotaya yonlendirilir.
	if p, lvl, ok := findScopePath(uid, "perde-app-opencode.scope"); ok {
		if mode == modeGlobalWG {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta mark set 0x00000003 accept\n", lvl, p)
		} else {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", lvl, p)
		}
	}
	// Internete kapatilan uygulamalar: established de dahil her seyi dusur (loopback haric)
	for _, a := range blocked {
		fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" drop\n", a.Level, a.Path)
	}
	// I2P kill-switch relay DNAT ile uygulanir (nat zinciri); burada drop yok.
	// Baglanti gunlugunden engellenen IP'ler
	for _, ipStr := range s.BlockedIPs {
		ip := net.ParseIP(strings.TrimSpace(strings.Trim(ipStr, "[]")))
		if ip == nil {
			continue
		}
		if ip.To4() != nil {
			fmt.Fprintf(&b, "    ip daddr %s drop\n", ip.String())
		} else {
			fmt.Fprintf(&b, "    ip6 daddr %s drop\n", ip.String())
		}
	}
	// Uygulama bazli WG relay DNAT ile uygulanir (nat zinciri, 4449).
	if s.KillSwitchTor && mode == modePerApp {
		for _, a := range apps {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta mark set 0x00000002 accept\n", a.Level, a.Path)
		}
	}
	for _, a := range wgApps {
		fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" meta mark set 0x00000001 accept\n", a.Level, a.Path)
	}
	if !s.AllowIPv4 && mode != modeGlobalTor {
		if mode == modeGlobalWG && wgIface != "" {
			fmt.Fprintf(&b, "    oifname \"%s\" accept\n", wgIface)
		}
		b.WriteString("    ip version 4 drop\n")
	}
	b.WriteString("    ct state established,related accept\n")
	if effectivePreventDNS && s.BlockKnownDoH {
		b.WriteString("    # Bilinen DoH cozuculerine dogrudan (53 disi) baglanti yok\n")
		for _, ip := range KnownDoHIPs {
			fmt.Fprintf(&b, "    ip daddr %s tcp dport != 53 drop\n", ip)
			fmt.Fprintf(&b, "    ip daddr %s udp dport != 53 drop\n", ip)
		}
	}
	if effectivePreventDNS && s.BlockDoT {
		b.WriteString("    tcp dport 853 drop\n")
		b.WriteString("    udp dport 853 drop\n")
	}
	if s.BlockHTTP {
		b.WriteString("    tcp dport 80 drop\n")
	}
	if s.KillSwitch {
		b.WriteString("    # Uygulama scope'lari (perde run --scope) faz2b: socket cgroupv2 level <derinlik> \"<tam yol>\"\n")
		if s.BypassLAN {
			b.WriteString("    ip daddr { 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 } accept\n")
		}
		if perApp {
			b.WriteString("    # per-app mod: secili olmayan uygulama dogrudan gider (drop yok)\n")
		} else if mode == modeGlobalWG {
			if wgPort > 0 {
				fmt.Fprintf(&b, "    udp dport %d accept\n", wgPort)
			}
			if s.KillSwitchWG && wgIface != "" {
				fmt.Fprintf(&b, "    oifname \"%s\" accept\n", wgIface)
				b.WriteString("    drop\n")
			} else {
				b.WriteString("    meta l4proto tcp accept\n")
				b.WriteString("    udp dport 53 accept\n")
			}
		} else if s.KillSwitchTor {
			// Global Tor: TCP once NAT'ta Tor'a cevrilir; filter'da gecir, kalan UDP'yi dusur.
			b.WriteString("    meta l4proto tcp accept\n")
			if effectivePreventDNS {
				b.WriteString("    udp dport 53 accept\n")
			}
			b.WriteString("    drop\n")
		} else {
			// Tor kill-switch kapaliyken dusme yok (dogrudan baglanti).
			b.WriteString("    # tor kill-switch kapali: son drop yok\n")
		}
	}
	b.WriteString("  }\n}\n")

	// IPv6 bloklama (ayri ip6 tablosu; Android muadilindeki ip6tables OUTPUT DROP karsiligi)
	if s.BlockIPv6 {
		b.WriteString("\ntable ip6 perde6 {\n")
		b.WriteString("  chain output6 {\n")
		b.WriteString("    type filter hook output priority mangle; policy drop;\n")
		b.WriteString("    oifname \"lo\" accept\n")
		for _, unit := range []string{"perde-dnscrypt.scope", "perde-tor.scope", "perde-i2p.scope", "perde-relay-wg.scope", "perde-relay-i2p.scope", "perde-app-opencode.scope"} {
			if p, lvl, ok := findScopePath(uid, unit); ok {
				fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", lvl, p)
			}
		}
		for _, a := range wgApps {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", a.Level, a.Path)
		}
		for _, a := range i2pApps {
			fmt.Fprintf(&b, "    socket cgroupv2 level %d \"%s\" accept\n", a.Level, a.Path)
		}
		if mode == modeGlobalWG && wgIface != "" {
			fmt.Fprintf(&b, "    oifname \"%s\" accept\n", wgIface)
		}
		b.WriteString("    ct state established,related accept\n")
		b.WriteString("  }\n}\n")
	}
	return b.String()
}
