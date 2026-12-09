// Perde - VPN / gizlilik uygulamasi
// Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
//
// Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
// Kapalı kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
// kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
// telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

// Perde — Linux gizlilik paketi (Tor + DNSCrypt + WireGuard + I2P).
package main

import (
	"bufio"
	"context"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"perde-linux/internal/firewall"
	"perde-linux/internal/genconfig"
	"perde-linux/internal/i18n"
	"perde-linux/internal/license"
	"perde-linux/internal/modules"
	"perde-linux/internal/procman"
	"perde-linux/internal/profile"
	"perde-linux/internal/settings"
)

const version = "0.2.0-dev"

// Destek bilgileri (gelistiricinin herkese acik bagis bilgileri)
const (
	btcAddress = "bc1qwldk2dzlvxc6xqyvtxqz6ade90srvlxkvxfazs"
	ibanNo     = "TR22 0003 2000 0000 0090 2780 07"
)

var trialState license.State

func usage() {
	fmt.Print(`Perde - Linux gizlilik paketi (iskelet)

Kullanim:
  perde status                      bilesen ve port durumlari
  perde profiles [dizin]            WireGuard profillerini listele
  perde validate <dosya.conf>       tek profili dogrula
  perde settings                     varsayilan ayar ozeti
  perde trial [--machine-id]         deneme durumu / makine kimligi
  perde coffee                       destek (kahve) bilgileri
  perde unlock <full-anahtar|--file dosya|--master key>  full kullanim anahtari girisi
  perde start <tor|dnscrypt|i2p|all>       bileseni baslat
  perde stop <tor|dnscrypt|i2p|all>        bileseni durdur
  perde wg up|down [--dry-run] <profil>    WireGuard uygula/kaldir
  perde routing apply [--global-tor|--global-wg|--per-app]  secimleri uygula (veya tum sistemi Tor/WG'ye al)
  perde watch                        uygulama sureclerini scope'lara tasima izleyicisi
  perde firewall status|check|apply|flush|confirm [--dry-run|--yes|--rollback-after <sn>]  nft tablolari (root)
  perde run --scope <ad> <komut...>        uygulamayi cgroup scope'unda calistir
  perde gen-config tor|dnscrypt|i2p|firewall ornek yapilandirma uret
  perde version                     surum bilgisi
`)
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	st := license.Ensure()
	trialState = st
	switch args[0] {
	case "version", "-version", "--version", "-h", "--help", "help", "trial", "coffee", "unlock":
		// kilit ekranindan da erisilebilir komutlar
	default:
		if st.Expired && !st.Unlocked {
			printExpiredGate(st)
			return 3
		}
	}
	switch args[0] {
	case "version", "-version", "--version":
		fmt.Printf("Perde %s linux/%s go %s\n", version, runtime.GOARCH, runtime.Version())
		return 0
	case "status":
		return cmdStatus()
	case "settings":
		return cmdSettings()
	case "trial":
		return cmdTrial(args[1:])
	case "coffee":
		return cmdCoffee()
	case "unlock":
		return cmdUnlock(args[1:])
	case "start":
		return cmdStart(args[1:])
	case "stop":
		return cmdStop(args[1:])
	case "wg":
		return cmdWG(args[1:])
	case "routing":
		return cmdRouting(args[1:])
	case "watch":
		return cmdWatch(args[1:])
	case "relay":
		return cmdRelay(args[1:])
	case "firewall":
		return cmdFirewall(args[1:])
	case "run":
		return cmdRun(args[1:])
	case "profiles":
		return cmdProfiles(args[1:])
	case "validate":
		return cmdValidate(args[1:])
	case "gen-config":
		return cmdGenConfig(args[1:])
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "bilinmeyen komut: %s\n", args[0])
		usage()
		return 2
	}
}

func cmdSettings() int {
	fmt.Print(settings.Load().Summary())
	return 0
}

func coffeeAmounts() (string, string) {
	tlStr, btcStr := "—", "—"
	client := &http.Client{Timeout: 5 * time.Second}
	if resp, err := client.Get("https://api.frankfurter.app/latest?from=EUR&to=TRY"); err == nil {
		defer resp.Body.Close()
		var fx struct {
			Rates map[string]float64 `json:"rates"`
		}
		if json.NewDecoder(resp.Body).Decode(&fx) == nil && fx.Rates["TRY"] > 0 {
			tlStr = strings.Replace(fmt.Sprintf("%.2f", 10*fx.Rates["TRY"]), ".", ",", 1)
		}
	}
	if resp, err := client.Get("https://api.coinbase.com/v2/prices/BTC-EUR/buy"); err == nil {
		defer resp.Body.Close()
		var cb struct {
			Data struct {
				Amount string `json:"amount"`
			} `json:"data"`
		}
		if json.NewDecoder(resp.Body).Decode(&cb) == nil {
			if price, err := strconv.ParseFloat(cb.Data.Amount, 64); err == nil && price > 0 {
				btcStr = fmt.Sprintf("%.8f", 10/price)
			}
		}
	}
	return tlStr, btcStr
}

func coffeeText() string {
	tl, btc := coffeeAmounts()
	return fmt.Sprintf(i18n.T("coffee_body"), tl, btc, btcAddress, ibanNo)
}

func printExpiredGate(st license.State) {
	fmt.Print(i18n.T("expired_gate"))
	fmt.Printf(i18n.T("machine_id")+"\n", st.MachineID)
	fmt.Println(i18n.T("coffee_title"))
	fmt.Println(coffeeText())
}

func cmdTrial(args []string) int {
	st := license.Ensure()
	if len(args) > 0 && args[0] == "--machine-id" {
		fmt.Println(st.MachineID)
		return 0
	}
	fmt.Println(i18n.T("trial_title"))
	fmt.Printf(i18n.T("machine_id")+"\n", st.MachineID)
	fmt.Printf(i18n.T("first_seen")+"\n", time.Unix(st.FirstSeen, 0).Format("2006-01-02"))
	if st.Unlocked {
		fmt.Println(i18n.T("unlocked"))
	} else if st.Expired {
		fmt.Println(i18n.T("trial_expired_title"))
		fmt.Println(coffeeText())
	} else {
		fmt.Printf(i18n.T("trial_days_left")+"\n", st.DaysLeft)
	}
	return 0
}

func cmdCoffee() int {
	fmt.Println(i18n.T("coffee_title"))
	fmt.Println(coffeeText())
	return 0
}

func cmdUnlock(args []string) int {
	// Master key (gelistiriciye ozel): perde unlock --master <key>
	if len(args) >= 2 && args[0] == "--master" {
		ok, err := license.MasterUnlock(args[1])
		if err != nil || !ok {
			fmt.Fprintln(os.Stderr, i18n.T("unlock_invalid"), err)
			return 1
		}
		fmt.Println(i18n.T("unlock_ok"))
		return 0
	}
	var token string
	if len(args) >= 2 && args[0] == "--file" {
		data, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("unlock_invalid"), err)
			return 1
		}
		token = strings.TrimSpace(string(data))
	} else if len(args) >= 1 {
		token = args[0]
	} else {
		// Son kullanici full kullanim anahtari giris alani (yapistirilebilir)
		fmt.Print(i18n.T("unlock_prompt"))
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			fmt.Fprintln(os.Stderr, i18n.T("unlock_invalid"))
			return 2
		}
		token = strings.TrimSpace(line)
	}
	if token == "" {
		fmt.Fprintln(os.Stderr, i18n.T("unlock_invalid"))
		return 2
	}
	if _, err := license.SaveUnlock(token); err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("unlock_invalid"), err)
		return 1
	}
	fmt.Println(i18n.T("unlock_ok"))
	return 0
}

func expandModules(arg string) ([]string, bool) {
	switch strings.ToLower(arg) {
	case "all":
		return []string{"tor", "dnscrypt", "i2p"}, true
	case "tor", "dnscrypt", "i2p", "wg":
		return []string{strings.ToLower(arg)}, true
	}
	return nil, false
}

// expandEnabled, kill switch'i acik olan kanallari dondurur.
// "perde start enabled" yalnizca kullaniciya ait acik kanallari baslatir;
// hicbir kanal kapaliysa hicbiri baslatilmaz (sistem acaraga tamamen pasif kalir).
func expandEnabled() []string {
	return settings.Load().EnabledChannels()
}

func cmdStart(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde start <tor|dnscrypt|i2p|all|enabled>")
		return 2
	}
	names, ok := expandModules(args[0])
	if !ok {
		if strings.EqualFold(args[0], "enabled") {
			names = expandEnabled()
			ok = true
			if len(names) == 0 {
				fmt.Println("Acik kanal yok (kill switch'lar kapali) - hicbir modul baslatilmadi.")
				return 0
			}
			fmt.Println("Kill switch'lara gore baslatilan kanallar:", strings.Join(names, ", "))
		}
	}
	if !ok {
		fmt.Fprintln(os.Stderr, "bilinmeyen modul:", args[0])
		return 2
	}
	mgr := procman.New()
	// DNSCrypt cikisi Tor SOCKS'tan gidiyorsa once Tor'u hazirla (yoksa sunucu secimi bos duser).
	hasDnscrypt := false
	hasTor := false
	for _, n := range names {
		hasDnscrypt = hasDnscrypt || n == "dnscrypt"
		hasTor = hasTor || n == "tor"
	}
	if hasDnscrypt && !hasTor && settings.Load().DNSCrypt.OutboundProxy != "" {
		if _, alive := mgr.AliveName("tor"); !alive {
			if pid, err := mgr.Start("tor"); err == nil {
				fmt.Printf(i18n.T("tor_for_dnscrypt")+"\n", pid)
			} else if pid > 0 {
				fmt.Printf(i18n.T("already_running")+"\n", "tor", pid)
			}
		}
	}
	rc := 0
	for _, n := range names {
		if n == "wg" {
			// WireGuard bir modul degil; profil arayuzu + relay ile acilir.
			if _, err := ensureWGUpPerApp(); err != nil {
				fmt.Fprintf(os.Stderr, "wg acilamadi: %v\n", err)
				rc = 1
			} else {
				fmt.Println("WireGuard acildi (per-app)")
			}
			continue
		}
		pid, err := mgr.Start(n)
		if err != nil {
			if pid > 0 {
				fmt.Printf(i18n.T("already_running")+"\n", n, pid)
				continue
			}
			fmt.Fprintf(os.Stderr, "%s baslatilamadi: %v\n", n, err)
			rc = 1
			continue
		}
		fmt.Printf(i18n.T("module_started")+"\n", n, pid)
	}
	return rc
}

func cmdStop(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde stop <tor|dnscrypt|i2p|wg|all>")
		return 2
	}
	names, ok := expandModules(args[0])
	if !ok {
		fmt.Fprintln(os.Stderr, "bilinmeyen modul:", args[0])
		return 2
	}
	mgr := procman.New()
	rc := 0
	stopAll := strings.EqualFold(args[0], "all")
	for _, n := range names {
		if n == "wg" {
			// WireGuard: arayuz + policy routing + varsayilan rota geri alinir.
			deleteWGPolicyRouting()
			wgDownAllRestoring()
			stopRelay("wg")
			fmt.Println("WireGuard kapatildi (arayuz, policy routing ve varsayilan rota temizlendi)")
			continue
		}
		if err := mgr.Stop(n); err != nil {
			fmt.Printf("%s: %v\n", n, err)
			rc = 1
			continue
		}
		fmt.Printf(i18n.T("module_stopped")+"\n", n)
		// Kanal kapandi: o kanala ait ag artiklari ANINDA temizlenir.
		switch n {
		case "tor":
			stopRelay("tor")
		case "dnscrypt":
			// Perde'nin yazdigi resolv.conf geri alinir (sistem DNS'i geri gelir).
			restoreResolvConf()
		case "i2p":
			stopRelay("i2p")
		}
	}
	if stopAll {
		// Tam kapama: firewall tablolari, policy routing, DNS ve tum relay'ler temizlenir.
		deleteWGPolicyRouting()
		wgDownAllRestoring()
		stopRelay("wg")
		restoreResolvConf()
		_ = cmdFirewall([]string{"flush"})
		fmt.Println("Perde tamamen kapandi (firewall, routing, DNS ve relay'ler temizlendi)")
	}
	return rc
}

func resolveProfileFile(arg string) string {
	if strings.Contains(arg, "/") || strings.HasSuffix(arg, ".conf") {
		return arg
	}
	dir := profileDir(nil)
	cand := filepath.Join(dir, arg+".conf")
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	cand2 := filepath.Join("configs", "profiles.example", arg+".conf")
	if _, err := os.Stat(cand2); err == nil {
		return cand2
	}
	return cand
}

// sudoCmd, sudo'yu calistirir; PERDE_SUDO_PASSWORD tanimliysa parolayi stdin'den besler (-S).
const helperPath = "/usr/local/lib/perde/perde-helper"

func helperExists() bool {
	fi, err := os.Stat(helperPath)
	return err == nil && fi.Mode()&0o111 != 0
}

func resolveAbs(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"} {
		cand := filepath.Join(dir, name)
		if fi, err := os.Stat(cand); err == nil && fi.Mode()&0o111 != 0 {
			return cand
		}
	}
	return name
}

func sudoCmd(args ...string) *exec.Cmd {
	if pw := os.Getenv("PERDE_SUDO_PASSWORD"); pw != "" {
		c := exec.Command("sudo", append([]string{"-S"}, args...)...)
		c.Stdin = strings.NewReader(pw + "\n")
		return c
	}
	if helperExists() {
		abs := resolveAbs(args[0])
		full := append([]string{helperPath, "run", abs}, args[1:]...)
		return exec.Command("sudo", full...)
	}
	// Grafik oturumda pkexec: parola penceresi GUI ile sorulur (GUI kullanimi icin).
	if os.Getenv("DISPLAY") != "" {
		if pk, err := exec.LookPath("pkexec"); err == nil {
			abs := resolveAbs(args[0])
			full := append([]string{abs}, args[1:]...)
			return exec.Command(pk, full...)
		}
	}
	c := exec.Command("sudo", args...)
	c.Stdin = os.Stdin
	return c
}

type wgStep struct {
	argv      []string
	ignoreErr bool
}

func runWGSteps(steps []wgStep, dry bool) int {
	for _, st := range steps {
		label := "sudo " + strings.Join(st.argv, " ")
		if dry {
			fmt.Println("DRY-RUN:", label)
			continue
		}
		cmd := sudoCmd(st.argv...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if st.ignoreErr {
				fmt.Fprintf(os.Stderr, "uyari: %s basarisiz: %v\n", label, err)
				continue
			}
			fmt.Fprintf(os.Stderr, "hata: %s: %v\n", label, err)
			return 1
		}
	}
	return 0
}

func withPrefix(addr string) string {
	if strings.Contains(addr, "/") {
		return addr
	}
	if strings.Contains(addr, ":") {
		return addr + "/128"
	}
	return addr + "/32"
}

func endpointRouteStep(ipBin, endpoint, iface string) *wgStep {
	host := endpoint
	if h, _, err := net.SplitHostPort(endpoint); err == nil {
		host = h
	}
	ipStr := host
	if net.ParseIP(host) == nil {
		ips, err := net.LookupIP(host)
		if err != nil || len(ips) == 0 {
			return nil
		}
		ipStr = ips[0].String()
		for _, cand := range ips {
			if cand.To4() != nil {
				ipStr = cand.String()
				break
			}
		}
	}
	out, err := exec.Command(ipBin, "route", "get", ipStr).CombinedOutput()
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(out))
	var via, dev string
	for i, f := range fields {
		if f == "via" && i+1 < len(fields) {
			via = fields[i+1]
		}
		if f == "dev" && i+1 < len(fields) {
			dev = fields[i+1]
		}
	}
	if dev == "" || dev == iface {
		return nil
	}
	argv := []string{ipBin, "route", "replace", ipStr + "/32", "dev", dev}
	if via != "" {
		argv = []string{ipBin, "route", "replace", ipStr + "/32", "via", via, "dev", dev}
	}
	return &wgStep{argv: argv, ignoreErr: true}
}

func buildWGUpSteps(p *profile.Profile, file, iface string, applyDNS bool, replaceDefault bool) ([]wgStep, string) {
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	steps := []wgStep{
		{argv: []string{ipBin, "link", "add", iface, "type", "wireguard"}},
		{argv: []string{wgBin, "setconf", iface, file}},
	}
	for _, a := range p.Interface.Addresses {
		steps = append(steps, wgStep{argv: []string{ipBin, "address", "add", withPrefix(a), "dev", iface}})
	}
	if p.Interface.MTU > 0 {
		steps = append(steps, wgStep{argv: []string{ipBin, "link", "set", "mtu", fmt.Sprint(p.Interface.MTU), "dev", iface}})
	}
	steps = append(steps, wgStep{argv: []string{ipBin, "link", "set", "up", "dev", iface}})
	for _, peer := range p.Peers {
		if peer.Endpoint != "" {
			if st := endpointRouteStep(ipBin, peer.Endpoint, iface); st != nil {
				steps = append(steps, *st)
			}
			break
		}
	}
	for _, peer := range p.Peers {
		for _, cidr := range peer.AllowedIPs {
			switch {
			case cidr == "0.0.0.0/0":
				if replaceDefault {
					steps = append(steps, wgStep{argv: []string{ipBin, "route", "replace", "default", "dev", iface}})
				}
			case cidr == "::/0":
				if replaceDefault {
					steps = append(steps, wgStep{argv: []string{ipBin, "-6", "route", "replace", "default", "dev", iface}, ignoreErr: true})
				}
			case strings.Contains(cidr, ":"):
				steps = append(steps, wgStep{argv: []string{ipBin, "-6", "route", "replace", cidr, "dev", iface}, ignoreErr: true})
			default:
				steps = append(steps, wgStep{argv: []string{ipBin, "route", "replace", cidr, "dev", iface}})
			}
		}
	}
	dnsMode := "none"
	if applyDNS && len(p.Interface.DNS) > 0 {
		if rc, err := exec.LookPath("resolvectl"); err == nil {
			dnsMode = "resolvectl"
			seq := []string{rc, "dns", iface}
			seq = append(seq, p.Interface.DNS...)
			steps = append(steps, wgStep{argv: seq, ignoreErr: true})
			steps = append(steps, wgStep{argv: []string{rc, "domain", iface, "~."}, ignoreErr: true})
		} else {
			dnsMode = "resolvconf-backup"
		}
	}
	return steps, dnsMode
}

func applyResolvConfBackup(dnsList []string) error {
	bak := "/etc/resolv.conf.perde-bak"
	if _, err := os.Stat(bak); os.IsNotExist(err) {
		cmd := sudoCmd("cp", "-a", "/etc/resolv.conf", bak)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	cur, _ := os.ReadFile("/etc/resolv.conf")
	var b strings.Builder
	for _, d := range dnsList {
		fmt.Fprintf(&b, "nameserver %s\n", d)
	}
	b.Write(cur)
	content := b.String()
	// Icerik once gecici dosyaya yazilir; sudo cp ile yerlestirilir.
	// (sudo stdin'ine parola+icerik birlikte verilemez: onbellekli sudo parolayi
	// tuketmezse icerige karisir.)
	cfgDir, _ := os.UserConfigDir()
	tmpPath := filepath.Join(cfgDir, "perde", "generated", "resolv.conf.new")
	if err := os.MkdirAll(filepath.Dir(tmpPath), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(tmpPath, []byte(content), 0o600); err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	cmd := sudoCmd("cp", tmpPath, "/etc/resolv.conf")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func restoreResolvConf() {
	bak := "/etc/resolv.conf.perde-bak"
	if _, err := os.Stat(bak); err == nil {
		cmd := sudoCmd("mv", bak, "/etc/resolv.conf")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		_ = cmd.Run()
		return
	}
	if rc, err := exec.LookPath("resolvectl"); err == nil {
		_ = sudoCmd(rc, "revert").Run()
	}
}

func wgDownInternal(iface string) int {
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	steps := []wgStep{{argv: []string{ipBin, "link", "delete", "dev", iface}, ignoreErr: true}}
	_ = runWGSteps(steps, false)
	restoreResolvConf()
	return 0
}

func wgDown(iface string, dry bool) int {
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	if dry {
		fmt.Printf("DRY-RUN: sudo %s link delete dev %s\n", ipBin, iface)
		if _, err := os.Stat("/etc/resolv.conf.perde-bak"); err == nil {
			fmt.Println("DRY-RUN: sudo mv /etc/resolv.conf.perde-bak /etc/resolv.conf")
		} else if rc, err := exec.LookPath("resolvectl"); err == nil {
			fmt.Printf("DRY-RUN: sudo %s revert %s\n", rc, iface)
		}
		return 0
	}
	wgDownInternal(iface)
	deleteWGPolicyRouting()
	fmt.Printf("WireGuard down uygulandi (arayuz %s)\n", iface)
	return 0
}

func writeCleanWGConf(p *profile.Profile, path string) error {
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", p.Interface.PrivateKey)
	if p.Interface.ListenPort > 0 {
		fmt.Fprintf(&b, "ListenPort = %d\n", p.Interface.ListenPort)
	}
	for _, peer := range p.Peers {
		b.WriteString("\n[Peer]\n")
		fmt.Fprintf(&b, "PublicKey = %s\n", peer.PublicKey)
		if peer.PresharedKey != "" {
			fmt.Fprintf(&b, "PresharedKey = %s\n", peer.PresharedKey)
		}
		if peer.Endpoint != "" {
			fmt.Fprintf(&b, "Endpoint = %s\n", peer.Endpoint)
		}
		if len(peer.AllowedIPs) > 0 {
			fmt.Fprintf(&b, "AllowedIPs = %s\n", strings.Join(peer.AllowedIPs, ", "))
		}
		if peer.PersistentKeepalive > 0 {
			fmt.Fprintf(&b, "PersistentKeepalive = %d\n", peer.PersistentKeepalive)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func wgUp(p *profile.Profile, file, iface string, dry bool) int {
	return wgUpMode(p, file, iface, dry, true, true)
}

func wgUpRouting(p *profile.Profile, file, iface string) int {
	rc := wgUpMode(p, file, iface, false, false, true)
	if rc == 0 {
		restoreResolvConf()
	}
	return rc
}

func wgUpPerApp(p *profile.Profile, file, iface string) int {
	rc := wgUpMode(p, file, iface, false, false, false)
	if rc == 0 {
		restoreResolvConf()
	}
	return rc
}

func wgUpMode(p *profile.Profile, file, iface string, dry bool, applyDNS bool, replaceDefault bool) int {
	cfgDir, _ := os.UserConfigDir()
	cleanPath := filepath.Join(cfgDir, "perde", "generated", iface+".wgconf")
	if !dry {
		if err := writeCleanWGConf(p, cleanPath); err != nil {
			fmt.Fprintln(os.Stderr, "wg config yazilamadi:", err)
			return 1
		}
	}
	steps, dnsMode := buildWGUpSteps(p, cleanPath, iface, applyDNS, replaceDefault)
	if dry {
		rc := runWGSteps(steps, true)
		switch dnsMode {
		case "none":
			fmt.Printf("arayuz: %s endpoint: %s (DNS yok)\n", iface, p.Peers[0].Endpoint)
		case "resolvectl":
			fmt.Printf("arayuz: %s endpoint: %s (DNS resolvectl ile)\n", iface, p.Peers[0].Endpoint)
		case "resolvconf-backup":
			fmt.Println("DRY-RUN: sudo cp -a /etc/resolv.conf /etc/resolv.conf.perde-bak")
			fmt.Println("DRY-RUN: sudo cp <generated>/resolv.conf.new /etc/resolv.conf (nameserver <profil DNS> + mevcut icerik)")
		}
		return rc
	}
	if rc := runWGSteps(steps, false); rc != 0 {
		fmt.Fprintln(os.Stderr, "kurulum basarisiz, geri aliniyor...")
		wgDownInternal(iface)
		return 1
	}
	if dnsMode == "resolvconf-backup" {
		if err := applyResolvConfBackup(p.Interface.DNS); err != nil {
			fmt.Fprintf(os.Stderr, "uyari: DNS uygulanamadi: %v\n", err)
		}
	}
	fmt.Printf("WireGuard up uygulandi (arayuz %s)\n", iface)
	return 0
}

func cmdWG(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "kullanim: perde wg up|down [--dry-run] <profil>")
		return 2
	}
	action := args[0]
	if action != "up" && action != "down" {
		fmt.Fprintln(os.Stderr, "bilinmeyen wg eylemi:", action)
		return 2
	}
	dry := false
	var profArg string
	for _, a := range args[1:] {
		if a == "--dry-run" {
			dry = true
		} else {
			profArg = a
		}
	}
	if profArg == "" {
		fmt.Fprintln(os.Stderr, "kullanim: perde wg up|down [--dry-run] <profil>")
		return 2
	}
	file := resolveProfileFile(profArg)
	p, err := profile.ParseFile(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "profil okunamadi:", err)
		return 1
	}
	if errs := p.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Println("HATA:", e)
		}
		return 1
	}
	iface := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if action == "down" {
		return wgDown(iface, dry)
	}
	return wgUp(p, file, iface, dry)
	// (manuel adimlar wgUp/wgDown icinde)
}

func cmdFirewallStatus() int {
	fmt.Println("== nft tablolari ==")
	out, err := exec.Command("nft", "list", "tables").CombinedOutput()
	if err != nil {
		fmt.Println("(okunamadi:", strings.TrimSpace(string(out)), ")")
	} else if strings.TrimSpace(string(out)) == "" {
		fmt.Println("(bos)")
	} else {
		fmt.Print(string(out))
	}
	fmt.Println("== firewall servisleri ==")
	for _, unit := range []string{"ufw", "firewalld", "nftables"} {
		o, _ := exec.Command("systemctl", "is-active", unit).CombinedOutput()
		fmt.Printf("%s: %s\n", unit, strings.TrimSpace(string(o)))
	}
	fmt.Println("== Perde tablolari ==")
	for _, t := range []string{"inet perde", "inet perde_dns", "ip6 perde6"} {
		fields := strings.Fields(t)
		cmdArgs := append([]string{"list", "table"}, fields...)
		if err := exec.Command("nft", cmdArgs...).Run(); err != nil {
			fmt.Printf("%s: yok\n", t)
		} else {
			fmt.Printf("%s: VAR\n", t)
		}
	}
	fmt.Println("Not: Perde yalniz kendi tablolarini siler (flush); diger tablolara dokunmaz.")
	return 0
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// snapshotRuleset, mevcut nft ruleset'ini yedekler.
func snapshotRuleset(stateDir string) (string, error) {
	dir := filepath.Join(stateDir, "generated")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("firewall-before-%d.nft", time.Now().Unix()))
	var buf bytes.Buffer
	cmd := sudoCmd("nft", "list", "ruleset")
	cmd.Stdout = &buf
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func stopRollbackTimers() int {
	_ = exec.Command("systemctl", "--user", "stop", "perde-fw-rollback.timer").Run()
	out, err := exec.Command("systemctl", "--user", "list-units", "--type=timer", "--no-legend", "perde-fw-rollback-*").CombinedOutput()
	if err != nil {
		return 0
	}
	stopped := 0
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if strings.HasPrefix(name, "perde-fw-rollback-") && strings.HasSuffix(name, ".timer") {
			_ = exec.Command("systemctl", "--user", "stop", name).Run()
			stopped++
		}
	}
	return stopped
}

// ---- Uygulama bazli yonlendirme (routing) ----

type routingEntry struct {
	Tor     bool `json:"tor"`
	WG      bool `json:"wg"`
	I2P     bool `json:"i2p"`
	Blocked bool `json:"blocked"`
}

func loadRouting() (map[string]routingEntry, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(cfgDir, "perde", "app-routing.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]routingEntry{}, nil
		}
		return nil, err
	}
	var m map[string]routingEntry
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]routingEntry{}
	}
	return m, nil
}

type routingModeFile struct {
	Mode string `json:"mode"`
}

func routingModePath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "perde", "routing-mode.json"), nil
}

func loadRoutingMode() string {
	path, err := routingModePath()
	if err != nil {
		return "per-app"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "per-app"
	}
	var mf routingModeFile
	if err := json.Unmarshal(data, &mf); err == nil {
		if mf.Mode == "global-wg" {
			return "global-wg"
		}
		if mf.Mode == "global" || mf.Mode == "global-tor" {
			return "global-tor"
		}
	}
	return "per-app"
}

func saveRoutingMode(mode string) error {
	if mode == "global" {
		mode = "global-tor"
	}
	if mode != "global-tor" && mode != "global-wg" {
		mode = "per-app"
	}
	path, err := routingModePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(routingModeFile{Mode: mode}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

var appBinaryPatterns = map[string][]string{
	"brave-browser":         {"brave"},
	"firefox":               {"firefox"},
	"org.mozilla.firefox":   {"firefox"},
	"chromium":              {"chromium"},
	"google-chrome":         {"google-chrome"},
	"org.telegram.messenger": {"telegram"},
	"com.whatsapp":          {"whatsapp"},
}

func appPatterns(id string) []string {
	if p, ok := appBinaryPatterns[id]; ok {
		return p
	}
	base := id
	if idx := strings.LastIndex(id, "."); idx >= 0 {
		base = id[idx+1:]
	}
	return []string{base, id}
}

func ancestorPIDs() map[int]bool {
	set := map[int]bool{}
	pid := os.Getpid()
	for pid > 1 {
		set[pid] = true
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			break
		}
		s := string(data)
		idx := strings.LastIndex(s, ")")
		if idx < 0 {
			break
		}
		fields := strings.Fields(s[idx+1:])
		if len(fields) < 2 {
			break
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil || ppid <= 0 || ppid == pid {
			break
		}
		pid = ppid
	}
	return set
}

func sanitizeUnitPart(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, s)
}

func scopePathOf(unit string) string {
	out, err := exec.Command("systemctl", "--user", "show", unit, "-p", "ControlGroup", "--value").CombinedOutput()
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(out))
	if p == "" || p == "-" {
		return ""
	}
	return p
}

func ensureAppScope(id string) (firewall.AppScope, error) {
	unit := "perde-app-" + sanitizeUnitPart(id) + ".scope"
	if p := scopePathOf(unit); p != "" {
		lvl := strings.Count(strings.Trim(p, "/"), "/") + 1
		return firewall.AppScope{Path: p, Level: lvl}, nil
	}
	sr, err := exec.LookPath("systemd-run")
	if err != nil {
		return firewall.AppScope{}, fmt.Errorf("systemd-run bulunamadi")
	}
	mgr := procman.New()
	if err := os.MkdirAll(filepath.Join(mgr.StateDir, "pids"), 0o700); err != nil {
		return firewall.AppScope{}, err
	}
	if err := os.MkdirAll(filepath.Join(mgr.StateDir, "logs"), 0o700); err != nil {
		return firewall.AppScope{}, err
	}
	logFile, err := os.OpenFile(filepath.Join(mgr.StateDir, "logs", "app-"+sanitizeUnitPart(id)+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return firewall.AppScope{}, err
	}
	defer logFile.Close()
	cmd := exec.Command(sr, "--user", "--scope", "--unit="+unit, "sleep", "infinity")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return firewall.AppScope{}, err
	}
	_ = os.WriteFile(filepath.Join(mgr.StateDir, "pids", "app-"+sanitizeUnitPart(id)+".pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	time.Sleep(700 * time.Millisecond)
	p := scopePathOf(unit)
	if p == "" {
		return firewall.AppScope{}, fmt.Errorf("scope olusturulamadi: %s", unit)
	}
	lvl := strings.Count(strings.Trim(p, "/"), "/") + 1
	return firewall.AppScope{Path: p, Level: lvl}, nil
}

// procBelongsToApp, pgrep -f adaylarini argv0/exe/comm ile dogrular.
// Boylece komut satirinda uygulama adini geciren masum surecler (ornegin
// betigi "brave" kelimesi gecen bir kabuk, editor, grep) kapsama alinmaz.
func procBelongsToApp(pid int, patterns []string) bool {
	candidates := []string{}
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil && len(data) > 0 {
		if parts := strings.Split(string(data), "\x00"); len(parts) > 0 && parts[0] != "" {
			candidates = append(candidates, filepath.Base(parts[0]))
		}
	}
	if exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil && exe != "" {
		candidates = append(candidates, filepath.Base(exe))
	}
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
		candidates = append(candidates, strings.TrimSpace(string(data)))
	}
	for _, c := range candidates {
		lc := strings.ToLower(c)
		for _, pat := range patterns {
			if strings.Contains(lc, strings.ToLower(pat)) {
				return true
			}
		}
	}
	return false
}

func appProcessPIDs(id string) []int {
	excl := ancestorPIDs()
	patterns := appPatterns(id)
	seen := map[int]bool{}
	var candidates []int
	for _, pat := range patterns {
		o, err := exec.Command("pgrep", "-f", pat).CombinedOutput()
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(o), "\n") {
			pid, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || pid <= 1 || excl[pid] || seen[pid] {
				continue
			}
			seen[pid] = true
			candidates = append(candidates, pid)
		}
	}
	var out []int
	for _, pid := range candidates {
		if procBelongsToApp(pid, patterns) {
			out = append(out, pid)
		}
	}
	return out
}

func migratePIDs(pids []int, targetCgroup string) int {
	n := 0
	for _, pid := range pids {
		cg, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
		if err == nil && strings.Contains(string(cg), targetCgroup) {
			continue
		}
		var sh *exec.Cmd
		if helperExists() {
			sh = exec.Command("sudo", helperPath, "migrate", strconv.Itoa(pid), targetCgroup)
		} else {
			sh = sudoCmd("sh", "-c", fmt.Sprintf("echo %d > /sys/fs/cgroup%s/cgroup.procs", pid, targetCgroup))
		}
		var buf bytes.Buffer
		sh.Stdout = &buf
		sh.Stderr = &buf
		if err := sh.Run(); err == nil {
			n++
		} else {
			fmt.Fprintf(os.Stderr, "tasima basarisiz pid=%d: %v %s\n", pid, err, strings.TrimSpace(buf.String()))
		}
	}
	return n
}

func cleanupAppScope(id string) {
	unit := "perde-app-" + sanitizeUnitPart(id) + ".scope"
	mgr := procman.New()
	pidfile := filepath.Join(mgr.StateDir, "pids", "app-"+sanitizeUnitPart(id)+".pid")
	placeholder := -1
	if data, err := os.ReadFile(pidfile); err == nil {
		placeholder, _ = strconv.Atoi(strings.TrimSpace(string(data)))
	}
	scopePath := scopePathOf(unit)
	if scopePath != "" {
		target := filepath.Dir(scopePath)
		_ = migratePIDs(appProcessPIDs(id), target)
		// Hala scope icinde kullanici sureci kaldiysa unit'i durdurma (surec olmesin).
		if data, err := os.ReadFile(filepath.Join(scopePath, "cgroup.procs")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				pid, err := strconv.Atoi(strings.TrimSpace(line))
				if err == nil && pid > 1 && pid != placeholder {
					return
				}
			}
		}
	}
	_ = exec.Command("systemctl", "--user", "stop", unit).Run()
	_ = os.Remove(pidfile)
}

// ensureOpenCodeExempt, calisan OpenCode sureclerini (Electron + opencode-cli
// + opencode-pty) perde-app-opencode.scope kapsamına taşır. nft kuralları bu
// kapsamı her modda VPN/Tor dışında tutar; böylece Perde açıkken bile
// OpenCode baglantisi dogrudan gider.
func ensureOpenCodeExempt() {
	pids := appProcessPIDs("opencode")
	if len(pids) == 0 {
		return
	}
	sc, err := ensureAppScope("opencode")
	if err != nil {
		fmt.Fprintf(os.Stderr, "OpenCode istisna kapsami olusturulamadi: %v\n", err)
		return
	}
	if n := migratePIDs(pids, sc.Path); n > 0 {
		fmt.Printf("OpenCode istisnasi: %d surec VPN disi kapsama alindi\n", n)
	}
}

func removeFirefoxProxyBlock() int {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return 0
	}
	files, _ := filepath.Glob(filepath.Join(cfgDir, "mozilla", "firefox", "*", "user.js"))
	removed := 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		var out []string
		skipping := false
		changed := false
		for _, line := range lines {
			if strings.Contains(line, "Perde Tor proxy") {
				skipping = true
				changed = true
				continue
			}
			if skipping && strings.HasPrefix(strings.TrimSpace(line), "user_pref(") {
				continue
			}
			skipping = false
			out = append(out, line)
		}
		if changed {
			content := strings.Join(out, "\n")
			if len(out) > 0 && !strings.HasSuffix(content, "\n") {
				content += "\n"
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err == nil {
				removed++
			}
		}
	}
	return removed
}

func torHealthOK() bool {
	out, err := exec.Command("curl", "-sk", "--max-time", "20", "--socks5-hostname", "127.0.0.1:9050", "https://check.torproject.org/api/ip").CombinedOutput()
	return err == nil && strings.Contains(string(out), "\"IsTor\":true")
}

func dnsQueryOK() bool {
	conn, err := net.DialTimeout("udp", "127.0.0.1:5354", 3*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
	q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, part := range strings.Split("example.com", ".") {
		q = append(q, byte(len(part)))
		q = append(q, part...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	if _, err := conn.Write(q); err != nil {
		return false
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil || n < 12 {
		return false
	}
	return int(binary.BigEndian.Uint16(buf[6:8])) >= 1
}

func dnsQueryOKWait() bool {
	deadline := time.Now().Add(60 * time.Second)
	for {
		if dnsQueryOK() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(1 * time.Second)
	}
}

func notifyUser(summary, body string) {
	if p, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command(p, "-a", "Perde", summary, body).Start()
	}
}

func portOpenLocal(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func wgAnyUp() bool {
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	out, err := sudoCmd(wgBin, "show", "interfaces").CombinedOutput()
	if err != nil {
		return false
	}
	for _, iface := range strings.Fields(string(out)) {
		if wgHandshakeFresh(iface) {
			return true
		}
	}
	return false
}

const perdeRemoteURL = "https://github.com/ulas2205/Perde-Linux.git"

type updateCheckState struct {
	IntervalHours float64 `json:"interval_hours"`
	LastCheckUnix int64   `json:"last_check_unix"`
	LastRemoteSHA string  `json:"last_remote_sha"`
	NotifiedSHA   string  `json:"notified_sha"`
}

func loadUpdateState() updateCheckState {
	st := updateCheckState{IntervalHours: 168}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return st
	}
	data, err := os.ReadFile(filepath.Join(cfg, "perde", "update-check.json"))
	if err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return st
}

func saveUpdateState(st updateCheckState) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return
	}
	p := filepath.Join(cfg, "perde", "update-check.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, p)
	}
}

func installedCommitSHA() string {
	read := func(p string) string {
		data, err := os.ReadFile(p)
		if err == nil {
			s := strings.TrimSpace(string(data))
			if len(s) >= 7 && s != "unknown" {
				return s
			}
		}
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if s := read(filepath.Join(home, ".local", "state", "perde", "installed-commit")); s != "" {
			return s
		}
	}
	if exe, err := os.Executable(); err == nil {
		if s := read(filepath.Join(filepath.Dir(exe), "..", "COMMIT")); s != "" {
			return s
		}
	}
	return ""
}

func fetchRemoteHEAD() (string, error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, gitBin, "ls-remote", perdeRemoteURL, "HEAD").Output()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 || len(fields[0]) < 7 {
		return "", fmt.Errorf("gecersiz ls-remote ciktisi")
	}
	return fields[0], nil
}

// maybeNotifyUpdate, periyodik olarak repo HEAD'ini kontrol eder; kurulu
// damgadan farkliysa bir kez masaustu bildirimi atar.
func maybeNotifyUpdate(lastAttempt *time.Time) {
	st := loadUpdateState()
	if st.IntervalHours <= 0 {
		return
	}
	now := time.Now()
	interval := time.Duration(st.IntervalHours * 3600) * time.Second
	if st.LastCheckUnix > 0 && now.Sub(time.Unix(st.LastCheckUnix, 0)) < interval {
		return
	}
	if !lastAttempt.IsZero() && now.Sub(*lastAttempt) < time.Hour {
		return
	}
	*lastAttempt = now
	remote, err := fetchRemoteHEAD()
	if err != nil {
		return
	}
	st.LastCheckUnix = now.Unix()
	st.LastRemoteSHA = remote
	installed := installedCommitSHA()
	same := installed == "" || remote == installed || strings.HasPrefix(remote, installed) || strings.HasPrefix(installed, remote)
	if same || st.NotifiedSHA == remote {
		saveUpdateState(st)
		return
	}
	short := remote
	if len(short) > 7 {
		short = short[:7]
	}
	notifyUser("Perde", fmt.Sprintf(i18n.T("update_available"), short))
	fmt.Printf("update check: yeni surum %s\n", short)
	st.NotifiedSHA = remote
	saveUpdateState(st)
}

func cmdWatch(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println(i18n.T("watch_started"))
	lastTry := map[string]time.Time{}
	prevDown := map[string]bool{}
	wgUpCache := false
	lastUpdateAttempt := time.Time{}
	iter := 0
	for {
		select {
		case <-ctx.Done():
			fmt.Println(i18n.T("watch_stopped"))
			return 0
		case <-time.After(1 * time.Second):
		}
		routing, err := loadRouting()
		if err != nil {
			continue
		}
		ksI2P := settings.Load().Firewall.KillSwitchI2P
		iter++
		modeNow := loadRoutingMode()
		if iter%30 == 1 {
			ensureOpenCodeExempt()
		}
		if iter%30 == 0 {
			maybeNotifyUpdate(&lastUpdateAttempt)
		}
		torUp := portOpenLocal("127.0.0.1:9050")
		i2pUp := portOpenLocal("127.0.0.1:4444")
		needWG := modeNow == "global-wg"
		if !needWG {
			for _, e := range routing {
				if e.WG {
					needWG = true
					break
				}
			}
		}
		if needWG && iter%5 == 0 {
			wgUpCache = wgAnyUp()
		}
		checkDown := func(key string, down bool, body string) {
			if down && !prevDown[key] {
				notifyUser("Perde", body)
			}
			prevDown[key] = down
		}
		if modeNow == "global-tor" {
			checkDown("__global_tor", !torUp, i18n.T("notify_global_tor"))
		}
		if modeNow == "global-wg" {
			checkDown("__global_wg", !wgUpCache, i18n.T("notify_global_wg"))
		}
		for id, e := range routing {
			if e.Tor {
				checkDown(id+"|tor", !torUp, fmt.Sprintf(i18n.T("notify_tor_down"), id))
			}
			if e.WG {
				checkDown(id+"|wg", !wgUpCache, fmt.Sprintf(i18n.T("notify_wg_down"), id))
			}
			if e.I2P {
				checkDown(id+"|i2p", !i2pUp, fmt.Sprintf(i18n.T("notify_i2p_down"), id))
			}
		}
		for id, e := range routing {
			if !e.Tor && !e.Blocked && !e.WG && !(e.I2P && ksI2P) {
				continue
			}
			sc, err := ensureAppScope(id)
			if err != nil {
				continue
			}
			if t, ok := lastTry[id]; ok && time.Since(t) < 30*time.Second {
				continue
			}
			pids := appProcessPIDs(id)
			if len(pids) == 0 {
				continue
			}
			n := migratePIDs(pids, sc.Path)
			if n > 0 {
				fmt.Printf("watch: %s -> %d surec scope'a tasindi\n", id, n)
				delete(lastTry, id)
			} else {
				lastTry[id] = time.Now()
			}
		}
	}
}

func directTorOK() bool {
	out, err := exec.Command("curl", "-sk", "--max-time", "20", "https://check.torproject.org/api/ip").CombinedOutput()
	return err == nil && strings.Contains(string(out), "\"IsTor\":true")
}

func perAppRulesPresent(scopes []firewall.AppScope, transPort int) bool {
	if len(scopes) == 0 {
		return false
	}
	if transPort == 0 {
		transPort = 9040
	}
	cmd := sudoCmd("nft", "list", "table", "inet", "perde_dns")
	out, err := cmd.CombinedOutput()
	outStr := string(out)
	if err != nil {
		snippet := strings.TrimSpace(outStr)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		fmt.Fprintf(os.Stderr, "kural kontrolu: err=%v cikti=%q\n", err, snippet)
		return false
	}
	portNeedle := strconv.Itoa(transPort)
	for _, sc := range scopes {
		needle := strings.TrimPrefix(sc.Path, "/")
		if !strings.Contains(outStr, needle) || !strings.Contains(outStr, portNeedle) {
			snippet := strings.TrimSpace(outStr)
			if len(snippet) > 600 {
				snippet = snippet[:600]
			}
			fmt.Fprintf(os.Stderr, "kural kontrolu: eksik scope=%s cikti=%q\n", sc.Path, snippet)
			return false
		}
	}
	return true
}

func blockedRulesPresent(scopes []firewall.AppScope) bool {
	if len(scopes) == 0 {
		return false
	}
	cmd := sudoCmd("nft", "list", "table", "inet", "perde")
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "engel kural kontrolu: err=%v\n", err)
		return false
	}
	lines := strings.Split(string(out), "\n")
	for _, sc := range scopes {
		needle := strings.TrimPrefix(sc.Path, "/")
		found := false
		for _, line := range lines {
			if strings.Contains(line, needle) && strings.Contains(line, "drop") {
				found = true
				break
			}
		}
		if !found {
			fmt.Fprintf(os.Stderr, "engel kural kontrolu: eksik scope=%s\n", sc.Path)
			return false
		}
	}
	return true
}

func restartDnscrypt() {
	_ = os.Setenv("PERDE_USE_SCOPES", "1")
	mgr := procman.New()
	if _, alive := mgr.AliveName("dnscrypt"); alive {
		_ = mgr.Stop("dnscrypt")
		time.Sleep(300 * time.Millisecond)
	}
	if pid, err := mgr.Start("dnscrypt"); err == nil {
		fmt.Printf(i18n.T("module_started")+"\n", "dnscrypt", pid)
	} else if pid == 0 {
		fmt.Fprintf(os.Stderr, "dnscrypt baslatilamadi: %v\n", err)
	}
}

func wgDownAll() {
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	out, err := sudoCmd(wgBin, "show", "interfaces").CombinedOutput()
	if err != nil {
		return
	}
	for _, iface := range strings.Fields(string(out)) {
		wgDownInternal(iface)
	}
}

func wgHandshakeFresh(iface string) bool {
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	out, err := sudoCmd(wgBin, "show", iface, "latest-handshakes").CombinedOutput()
	if err != nil {
		return false
	}
	now := time.Now().Unix()
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			if ts, err := strconv.ParseInt(fields[1], 10, 64); err == nil && ts > 0 {
				age := now - ts
				if age >= 0 && age < 180 {
					return true
				}
			}
		}
	}
	return false
}

// wgHandshakeWait, arayuz ayaga kalktiktan sonra trafik uretip el sikismayi
// bekler. Arayuz tek basina el sikismaz; ilk paket bunu tetikler.
func wgHandshakeWait(iface string) bool {
	deadline := time.Now().Add(25 * time.Second)
	triggered := false
	for time.Now().Before(deadline) {
		if wgHandshakeFresh(iface) {
			return true
		}
		if !triggered {
			triggered = true
			_, _ = exec.Command("ping", "-n", "-I", iface, "-c", "1", "-W", "3", "1.1.1.1").CombinedOutput()
			continue
		}
		time.Sleep(time.Second)
	}
	return wgHandshakeFresh(iface)
}

func directHTTPOK() bool {
	out, err := exec.Command("curl", "-sk", "--max-time", "15", "https://example.com", "-o", "/dev/null", "-w", "%{http_code}").CombinedOutput()
	return err == nil && strings.TrimSpace(string(out)) == "200"
}

func origDst(conn net.Conn, v6 bool) (string, error) {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return "", fmt.Errorf("tcp degil")
	}
	raw, err := tcp.SyscallConn()
	if err != nil {
		return "", err
	}
	buf := make([]byte, 28)
	var gerr error
	var dst string
	ctrlErr := raw.Control(func(fd uintptr) {
		level := uintptr(0)
		if v6 {
			level = 41
		}
		var blen uint32 = 28
		_, _, errno := syscall.RawSyscall6(syscall.SYS_GETSOCKOPT, fd, level, 80, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&blen)), 0)
		if errno != 0 {
			gerr = errno
			return
		}
		port := binary.BigEndian.Uint16(buf[2:4])
		if v6 {
			ip := net.IP(append([]byte{}, buf[8:24]...))
			dst = net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))
		} else {
			ip := net.IP(append([]byte{}, buf[4:8]...))
			dst = net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))
		}
	})
	if ctrlErr != nil {
		return "", ctrlErr
	}
	if gerr != nil {
		return "", gerr
	}
	return dst, nil
}

func relayCopy(dst io.WriteCloser, src io.Reader) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
}

func handleRelayConn(client net.Conn, mode, iface string, v6 bool) {
	defer client.Close()
	dst, err := origDst(client, v6)
	if err != nil {
		return
	}
	host, _, _ := net.SplitHostPort(dst)
	ip := net.ParseIP(host)
	var upstream net.Conn
	var upReader io.Reader
	if ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		d := net.Dialer{Timeout: 10 * time.Second}
		upstream, err = d.Dial("tcp", dst)
	} else if mode == "wg" {
		d := net.Dialer{Timeout: 15 * time.Second, Control: func(network, address string, c syscall.RawConn) error {
			var cerr error
			_ = c.Control(func(fd uintptr) {
				cerr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, 25, iface)
			})
			return cerr
		}}
		// Kaynak IP: WireGuard arayuzunun adresi. Policy routing
		// (ip rule from <wg-ip> table 101) bu paketleri tunele yollar.
		if ip4 := ifaceIPv4(iface); ip4 != nil {
			d.LocalAddr = &net.TCPAddr{IP: ip4}
		}
		upstream, err = d.Dial("tcp", dst)
	} else {
		var pc net.Conn
		pc, err = net.DialTimeout("tcp", "127.0.0.1:4444", 10*time.Second)
		if err == nil {
			fmt.Fprintf(pc, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dst, dst)
			br := bufio.NewReader(pc)
			status, _ := br.ReadString('\n')
			if !strings.Contains(status, "200") {
				pc.Close()
				err = fmt.Errorf("proxy reddi: %s", strings.TrimSpace(status))
			} else {
				upstream = pc
				upReader = br
			}
		}
	}
	if err != nil || upstream == nil {
		return
	}
	defer upstream.Close()
	if upReader == nil {
		upReader = upstream
	}
	go relayCopy(client, upReader)
	relayCopy(upstream, client)
}

func cmdRelay(args []string) int {
	mode := "wg"
	iface := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--mode" && i+1 < len(args) {
			mode = args[i+1]
			i++
		}
		if args[i] == "--iface" && i+1 < len(args) {
			iface = args[i+1]
			i++
		}
	}
	port := 4449
	if mode == "i2p" {
		port = 4450
	}
	var wg sync.WaitGroup
	for _, cfg := range []struct {
		addr string
		v6   bool
	}{{fmt.Sprintf("127.0.0.1:%d", port), false}, {fmt.Sprintf("[::1]:%d", port), true}} {
		ln, err := net.Listen("tcp", cfg.addr)
		if err != nil {
			fmt.Fprintln(os.Stderr, "relay dinlenemedi:", err)
			continue
		}
		wg.Add(1)
		go func(ln net.Listener, v6 bool) {
			defer wg.Done()
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go handleRelayConn(c, mode, iface, v6)
			}
		}(ln, cfg.v6)
	}
	wg.Wait()
	return 0
}

func relayPidPath(mode string) string {
	return filepath.Join(procman.New().StateDir, "pids", "relay-"+mode+".pid")
}

func ensureRelay(mode, iface string) error {
	if exec.Command("systemctl", "--user", "is-active", "--quiet", "perde-relay-"+mode+".scope").Run() == nil {
		return nil
	}
	pidPath := relayPidPath(mode)
	if data, err := os.ReadFile(pidPath); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
			if syscall.Kill(pid, 0) == nil {
				return nil
			}
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	mgr := procman.New()
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(mgr.StateDir, "logs"), 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(mgr.StateDir, "logs", "relay-"+mode+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	sr, err := exec.LookPath("systemd-run")
	if err != nil {
		return err
	}
	runArgs := []string{"--user", "--scope", "--unit=perde-relay-" + mode + ".scope", "--", exe, "relay", "--mode", mode}
	if iface != "" {
		runArgs = append(runArgs, "--iface", iface)
	}
	cmd := exec.Command(sr, runArgs...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = os.WriteFile(pidPath, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	port := 4449
	if mode == "i2p" {
		port = 4450
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if portOpenLocal(fmt.Sprintf("127.0.0.1:%d", port)) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("relay baslatilamadi: %s", mode)
}

func stopRelay(mode string) {
	_ = exec.Command("systemctl", "--user", "stop", "perde-relay-"+mode+".scope").Run()
	data, err := os.ReadFile(relayPidPath(mode))
	if err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	_ = os.Remove(relayPidPath(mode))
}

// captureDefaultRoute, sistem varsayilan rotasinin (via/dev) anlik durumunu dondurur.
// Per-app modda WireGuard acilirken ana rotanin DEGISMEDIGINI dogrulamak icin kullanilir.
func captureDefaultRoute() (via, dev string, ok bool) {
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		return "", "", false
	}
	out, err := exec.Command(ipBin, "route", "show", "default").CombinedOutput()
	if err != nil {
		return "", "", false
	}
	fields := strings.Fields(string(out))
	for i, f := range fields {
		if f == "via" && i+1 < len(fields) {
			via = fields[i+1]
		}
		if f == "dev" && i+1 < len(fields) {
			dev = fields[i+1]
		}
	}
	return via, dev, dev != ""
}

// restoreDefaultRoute, kaydedilen varsayilan rotayi geri yukler.
func restoreDefaultRoute(via, dev string) {
	if dev == "" {
		return
	}
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	args := []string{ipBin, "route", "replace", "default"}
	if via != "" {
		args = append(args, "via", via)
	}
	args = append(args, "dev", dev)
	_ = sudoCmd(args...).Run()
}

// ensurePerAppWGNotGlobal, per-app WireGuard modunda sistemin varsayilan
// rotasinin WireGuard arayuzune kaymasini engeller.
// Per-app modda yalnizca secili uygulama trafigi VPN'e yonlendirilir;
// sistemin geri kalani DOGRUDAN cikar. Bir uygulama icin WG anahtari
// acildiginda sistem geneli VPN acilmamalidir.
func ensurePerAppWGNotGlobal(iface string) {
	_, dev, ok := captureDefaultRoute()
	if !ok || dev != iface {
		return
	}
	// Ana rota WG arayuzunde: endpoint'e giden gercek rotayi bulup geri al.
	restoreMainDefaultRoute(iface)
	if _, dev2, ok2 := captureDefaultRoute(); ok2 && dev2 == iface {
		fmt.Fprintln(os.Stderr, "uyari: varsayilan rota WireGuard arayuzunde kaldi, per-app modda geri alinamadi")
	} else {
		fmt.Println("Per-app mod: sistem varsayilan rotası VPN'e kaymadı (yalnızca seçili uygulama yönlendirildi)")
	}
}

// wgPolicyTable, per-app WireGuard icin ayri policy routing tablosu.
// Bu tablo SADECE relay'in kaynak IP'sine sahip paketleri tuneLe yollar;
// sistemin varsayilan rotasi DEGISTIRILMEZ (per-app = sistem geneli VPN olmaz).
const wgPolicyTable = "101"

// ifaceIPv4, arayuzun IPv4 adresini dondurur (nil ise bulunamadi).
func ifaceIPv4(name string) net.IP {
	if name == "" {
		return nil
	}
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return nil
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				return ip4
			}
		}
	}
	return nil
}

// setupWGPolicyRouting, relay'in cikisini WireGuard tuneline yonlendirir.
// Kaynak IP'ye gore policy routing (ip rule from <wg-ip> table 101) kullanilir;
// boylece sistem varsayilan rotasi dokunulmadan kalir.
func setupWGPolicyRouting(iface string) bool {
	ip4 := ifaceIPv4(iface)
	if ip4 == nil {
		fmt.Fprintln(os.Stderr, "uyari: WireGuard arayuzunde IPv4 bulunamadi, policy routing kurulamadi")
		return false
	}
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	// Eski kuralı temizle (idempotent)
	for i := 0; i < 3; i++ {
		if err := sudoCmd(ipBin, "rule", "delete", "from", ip4.String(), "table", wgPolicyTable).Run(); err != nil {
			break
		}
	}
	_ = sudoCmd(ipBin, "route", "flush", "table", wgPolicyTable).Run()
	if err := sudoCmd(ipBin, "route", "replace", "default", "dev", iface, "table", wgPolicyTable).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "uyari: WG policy route yazilamadi: %v\n", err)
		return false
	}
	if err := sudoCmd(ipBin, "rule", "add", "from", ip4.String(), "table", wgPolicyTable).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "uyari: WG policy rule eklenemedi: %v\n", err)
		return false
	}
	fmt.Printf("Per-app WG policy routing: kaynak %s -> table %s (varsayilan rota degismedi)\n", ip4, wgPolicyTable)
	return true
}

func ensureWGUpPerApp() (string, error) {
	s := settings.Load()
	profName := s.WG.SelectedProfile
	if profName == "" {
		if ps, err := profile.List(profileDir(nil)); err == nil && len(ps) > 0 {
			for _, p := range ps {
				if !p.Valid() || len(p.Peers) == 0 {
					continue
				}
				ep := p.Peers[0].Endpoint
				if strings.Contains(ep, "127.0.0.1") || strings.Contains(ep, "[::1]") || strings.Contains(ep, "localhost") {
					continue
				}
				profName = p.Name
				break
			}
			if profName == "" {
				for _, p := range ps {
					if p.Valid() {
						profName = p.Name
						break
					}
				}
			}
			if profName == "" {
				profName = ps[0].Name
			}
		}
	}
	if profName == "" {
		return "", fmt.Errorf("%s", i18n.T("wg_no_profile"))
	}
	file := resolveProfileFile(profName)
	p, err := profile.ParseFile(file)
	if err != nil {
		return "", err
	}
	if errs := p.Validate(); len(errs) > 0 {
		return "", fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	iface := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	// Per-app mod: sistem varsayilan rotasi DEGISMEMELIDIR. Once hali alinir,
	// WG kurulduktan sonra degistiyse geri konur (sistem geneli VPN olusmaz).
	origVia, origDev, origOK := captureDefaultRoute()
	if ipBin, err := exec.LookPath("ip"); err == nil {
		if exec.Command(ipBin, "link", "show", "dev", iface).Run() == nil {
			restoreMainDefaultRoute(iface)
			ensurePerAppWGNotGlobal(iface)
			restoreResolvConf()
			setupWGPolicyRouting(iface)
			if err := ensureRelay("wg", iface); err != nil {
				return "", err
			}
			return iface, nil
		}
	}
	if rc := wgUpPerApp(p, file, iface); rc != 0 {
		return "", fmt.Errorf("wg up basarisiz: %s", iface)
	}
	// Ilk paketi gonderip el sikismayi tetikle (takilma durumunda apply'i bekletme).
	_, _ = exec.Command("ping", "-n", "-I", iface, "-c", "1", "-W", "3", "1.1.1.1").CombinedOutput()
	restoreMainDefaultRoute(iface)
	// Ana rota WG'ye kaymaya calistiyse geri al (per-app: sistem geneli VPN olmaz).
	if origOK {
		if _, dev, ok := captureDefaultRoute(); ok && dev == iface {
			fmt.Println("Per-app mod: varsayilan rota WG'ye kaymaya calisti, geri aliniyor")
			restoreDefaultRoute(origVia, origDev)
		}
	}
	ensurePerAppWGNotGlobal(iface)
	// Relay'in cikisi policy routing ile tunele yonlendirilir.
	setupWGPolicyRouting(iface)
	if err := ensureRelay("wg", iface); err != nil {
		return "", err
	}
	return iface, nil
}

func restoreMainDefaultRoute(iface string) {
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		return
	}
	out, err := exec.Command(ipBin, "route", "show", "default").CombinedOutput()
	if err != nil {
		return
	}
	fields := strings.Fields(string(out))
	dev := ""
	for i, f := range fields {
		if f == "dev" && i+1 < len(fields) {
			dev = fields[i+1]
			break
		}
	}
	if dev != iface {
		return
	}
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	epOut, err := sudoCmd(wgBin, "show", iface, "endpoints").CombinedOutput()
	if err != nil {
		return
	}
	host := ""
	for _, line := range strings.Split(string(epOut), "\n") {
		lf := strings.Fields(line)
		if len(lf) >= 2 && lf[1] != "(none)" {
			host = lf[1]
			break
		}
	}
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return
	}
	rout, err := exec.Command(ipBin, "route", "get", host).CombinedOutput()
	if err != nil {
		return
	}
	rf := strings.Fields(string(rout))
	var via, rdev string
	for i, f := range rf {
		if f == "via" && i+1 < len(rf) {
			via = rf[i+1]
		}
		if f == "dev" && i+1 < len(rf) {
			rdev = rf[i+1]
		}
	}
	if rdev == "" || rdev == iface {
		return
	}
	if via != "" {
		_ = sudoCmd("ip", "route", "replace", "default", "via", via, "dev", rdev).Run()
	} else {
		_ = sudoCmd("ip", "route", "replace", "default", "dev", rdev).Run()
	}
}

func wgDownAllRestoring() {
	wgBin := modules.Find("wg")
	if wgBin == "" {
		wgBin = "wg"
	}
	out, err := sudoCmd(wgBin, "show", "interfaces").CombinedOutput()
	if err == nil {
		for _, iface := range strings.Fields(string(out)) {
			restoreMainDefaultRoute(iface)
			wgDownInternal(iface)
		}
	}
	deleteWGPolicyRouting()
}

func deleteWGPolicyRouting() {
	for _, mark := range []string{"1", "3"} {
		for i := 0; i < 5; i++ {
			if err := sudoCmd("ip", "rule", "delete", "fwmark", mark).Run(); err != nil {
				break
			}
		}
	}
	for i := 0; i < 5; i++ {
		if err := sudoCmd("ip", "route", "delete", "default", "table", "100").Run(); err != nil {
			break
		}
	}
	// Per-app WG policy routing (tablo 101) de temizlenir.
	// DIKKAT: "ip rule show" cikti bicimi "lookup <tablo>" kullanir
	// ("table <tablo>" degil). Her iki bicimi de kabul et.
	ipBin, err := exec.LookPath("ip")
	if err == nil {
		if out, err := exec.Command(ipBin, "rule", "show").CombinedOutput(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				fields := strings.Fields(line)
				from := ""
				hasTable := false
				for i, f := range fields {
					if f == "from" && i+1 < len(fields) {
						from = fields[i+1]
					}
					if (f == "lookup" || f == "table") && i+1 < len(fields) && fields[i+1] == wgPolicyTable {
						hasTable = true
					}
				}
				if !hasTable || from == "" || from == "all" {
					continue
				}
				_ = sudoCmd(ipBin, "rule", "delete", "from", from, "lookup", wgPolicyTable).Run()
			}
		}
	}
	for i := 0; i < 5; i++ {
		if err := sudoCmd("ip", "route", "flush", "table", wgPolicyTable).Run(); err != nil {
			break
		}
	}
}

// ensureOpenCodeBypassRouting, global WG ana rotayi devralmadan once eski
// varsayilan rotayi table 100'e kaydeder ve fwmark 3 kuralini ekler. Boylece
// nft'de mark 3 ile isaretlenen OpenCode paketleri WG yerine dogrudan gider.
func ensureOpenCodeBypassRouting(iface, endpoint string) {
	ipBin, err := exec.LookPath("ip")
	if err != nil {
		ipBin = "ip"
	}
	parseViaDev := func(out string) (string, string) {
		f := strings.Fields(out)
		var via, dev string
		for i, x := range f {
			if x == "via" && i+1 < len(f) {
				via = f[i+1]
			}
			if x == "dev" && i+1 < len(f) {
				dev = f[i+1]
			}
		}
		return via, dev
	}
	hasTableDefault := false
	if out, err := exec.Command(ipBin, "route", "show", "table", "100", "default").CombinedOutput(); err == nil {
		hasTableDefault = len(strings.Fields(string(out))) > 0
	}
	if !hasTableDefault {
		var via, dev string
		if out, err := exec.Command(ipBin, "route", "show", "default").CombinedOutput(); err == nil {
			via, dev = parseViaDev(string(out))
		}
		if (dev == "" || dev == iface) && endpoint != "" {
			host := endpoint
			if strings.HasPrefix(host, "[") {
				if idx := strings.Index(host, "]"); idx >= 0 {
					host = host[1:idx]
				}
			} else if idx := strings.LastIndex(host, ":"); idx > 0 {
				host = host[:idx]
			}
			if out, err := exec.Command(ipBin, "route", "get", host).CombinedOutput(); err == nil {
				if v2, d2 := parseViaDev(string(out)); d2 != "" && d2 != iface {
					via, dev = v2, d2
				}
			}
		}
		if dev != "" && dev != iface {
			args := []string{"route", "replace", "default"}
			if via != "" {
				args = append(args, "via", via)
			}
			args = append(args, "dev", dev, "table", "100")
			if err := sudoCmd(append([]string{"ip"}, args...)...).Run(); err != nil {
				fmt.Fprintf(os.Stderr, "uyari: OpenCode bypass rotasi yazilamadi: %v\n", err)
			}
		} else {
			fmt.Fprintln(os.Stderr, "uyari: OpenCode bypass icin eski varsayilan rota bulunamadi, istisna uygulanamayabilir")
		}
	}
	if out, err := exec.Command(ipBin, "rule", "show").CombinedOutput(); err == nil {
		if !strings.Contains(string(out), "fwmark 0x3") {
			_ = sudoCmd("ip", "rule", "add", "fwmark", "3", "table", "100").Run()
		}
	}
}

func cmdRoutingGlobalWG() int {
	ensureOpenCodeExempt()
	if n := removeFirefoxProxyBlock(); n > 0 {
		fmt.Printf("Firefox proxy blogu %d profilden kaldirildi (yonlendirme firewall ile yapiliyor)\n", n)
	}
	s := settings.Load()
	profName := s.WG.SelectedProfile
	if profName == "" {
		if ps, err := profile.List(profileDir(nil)); err == nil && len(ps) > 0 {
			// Once gercek (loopback olmayan) endpoint'li gecerli profil
			for _, p := range ps {
				if !p.Valid() || len(p.Peers) == 0 {
					continue
				}
				ep := p.Peers[0].Endpoint
				if strings.Contains(ep, "127.0.0.1") || strings.Contains(ep, "[::1]") || strings.Contains(ep, "localhost") {
					continue
				}
				profName = p.Name
				break
			}
			if profName == "" {
				for _, p := range ps {
					if p.Valid() {
						profName = p.Name
						break
					}
				}
			}
			if profName == "" {
				profName = ps[0].Name
			}
		}
	}
	if profName == "" {
		fmt.Fprintln(os.Stderr, i18n.T("wg_no_profile"))
		return 1
	}
	file := resolveProfileFile(profName)
	p, err := profile.ParseFile(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "profil okunamadi:", err)
		return 1
	}
	if errs := p.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Println("HATA:", e)
		}
		return 1
	}
	iface := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	wgPort := 0
	if len(p.Peers) > 0 {
		if idx := strings.LastIndex(p.Peers[0].Endpoint, ":"); idx >= 0 {
			wgPort, _ = strconv.Atoi(p.Peers[0].Endpoint[idx+1:])
		}
	}
	if ipBin, err := exec.LookPath("ip"); err == nil {
		if exec.Command(ipBin, "link", "show", "dev", iface).Run() == nil {
			wgDownInternal(iface)
		}
	}
	endpoint := ""
	if len(p.Peers) > 0 {
		endpoint = p.Peers[0].Endpoint
	}
	ensureOpenCodeBypassRouting(iface, endpoint)
	if rc := wgUpRouting(p, file, iface); rc != 0 {
		deleteWGPolicyRouting()
		return 1
	}
	// Tunel el sikismayi tamamla; DNSCrypt ilk denemeleri bosa gitmesin.
	_ = wgHandshakeWait(iface)
	restartDnscrypt()
	mgr := procman.New()
	script := firewall.ScriptGlobalWG(s.Firewall, s.Tor, os.Getuid(), wgPort, iface)
	genDir := filepath.Join(mgr.ConfigDir, "generated")
	if err := os.MkdirAll(genDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	path := filepath.Join(genDir, "perde.nft")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	chk := sudoCmd("nft", "--check", "-f", path)
	chk.Stdout, chk.Stderr = os.Stdout, os.Stderr
	if err := chk.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "betik gecersiz, uygulanmiyor: %v\n", err)
		wgDownInternal(iface)
		deleteWGPolicyRouting()
		return 1
	}
	snap, serr := snapshotRuleset(mgr.StateDir)
	if serr != nil {
		fmt.Fprintln(os.Stderr, "yedek alinamadi, uygulanmiyor:", serr)
		wgDownInternal(iface)
		deleteWGPolicyRouting()
		return 1
	}
	fmt.Println(i18n.T("firewall_backup"), snap)
	for _, t := range []string{"inet perde", "inet perde_dns", "ip6 perde6"} {
		fields := strings.Fields(t)
		delArgs := append([]string{"nft", "delete", "table"}, fields...)
		_ = sudoCmd(delArgs...).Run()
	}
	cmd := sudoCmd("nft", "-f", path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "nft uygulanamadi: %v\n", err)
		wgDownInternal(iface)
		deleteWGPolicyRouting()
		return 1
	}
	exe, _ := os.Executable()
	unitBase := fmt.Sprintf("perde-fw-rollback-%d-%d", time.Now().Unix(), os.Getpid())
	timerArgs := []string{"--user", "--on-active=120s", "--unit=" + unitBase}
	if pw := os.Getenv("PERDE_SUDO_PASSWORD"); pw != "" {
		timerArgs = append(timerArgs, "--setenv=PERDE_SUDO_PASSWORD=" + pw)
	}
	timerArgs = append(timerArgs, "--", exe, "firewall", "flush")
	armed := false
	if err := exec.Command("systemd-run", timerArgs...).Run(); err == nil {
		armed = true
	} else {
		fmt.Fprintf(os.Stderr, "uyari: rollback zamanlayicisi kurulamadi: %v\n", err)
	}
	hDns := dnsQueryOKWait()
	hCurl := directHTTPOK()
	hWg := wgHandshakeWait(iface)
	fmt.Fprintf(os.Stderr, "wg=%v dns=%v http=%v\n", hWg, hDns, hCurl)
	if hWg && hDns && hCurl {
		if armed {
			stopRollbackTimers()
		}
		fmt.Println(i18n.T("routing_wg_ok"))
		return 0
	}
	fmt.Fprintln(os.Stderr, i18n.T("health_failed"))
	wgDownInternal(iface)
	_ = cmdFirewall([]string{"flush"})
	restartDnscrypt()
	return 1
}

func cmdRoutingGlobal() int {
	ensureOpenCodeExempt()
	if n := removeFirefoxProxyBlock(); n > 0 {
		fmt.Printf("Firefox proxy blogu %d profilden kaldirildi (yonlendirme firewall ile yapiliyor)\n", n)
	}
	wgDownAll()
	restartDnscrypt()
	mgr := procman.New()
	s := settings.Load()
	script := firewall.Script(s.Firewall, s.Tor, os.Getuid())
	genDir := filepath.Join(mgr.ConfigDir, "generated")
	if err := os.MkdirAll(genDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	path := filepath.Join(genDir, "perde.nft")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	chk := sudoCmd("nft", "--check", "-f", path)
	chk.Stdout, chk.Stderr = os.Stdout, os.Stderr
	if err := chk.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "betik gecersiz, uygulanmiyor: %v\n", err)
		return 1
	}
	snap, serr := snapshotRuleset(mgr.StateDir)
	if serr != nil {
		fmt.Fprintln(os.Stderr, "yedek alinamadi, uygulanmiyor:", serr)
		return 1
	}
	fmt.Println(i18n.T("firewall_backup"), snap)
	for _, t := range []string{"inet perde", "inet perde_dns", "ip6 perde6"} {
		fields := strings.Fields(t)
		delArgs := append([]string{"nft", "delete", "table"}, fields...)
		_ = sudoCmd(delArgs...).Run()
	}
	cmd := sudoCmd("nft", "-f", path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "nft uygulanamadi: %v\n", err)
		return 1
	}
	exe, _ := os.Executable()
	unitBase := fmt.Sprintf("perde-fw-rollback-%d-%d", time.Now().Unix(), os.Getpid())
	timerArgs := []string{"--user", "--on-active=120s", "--unit=" + unitBase}
	if pw := os.Getenv("PERDE_SUDO_PASSWORD"); pw != "" {
		timerArgs = append(timerArgs, "--setenv=PERDE_SUDO_PASSWORD="+pw)
	}
	timerArgs = append(timerArgs, "--", exe, "firewall", "flush")
	armed := false
	if err := exec.Command("systemd-run", timerArgs...).Run(); err == nil {
		armed = true
	} else {
		fmt.Fprintf(os.Stderr, "uyari: rollback zamanlayicisi kurulamadi: %v\n", err)
	}
	if torHealthOK() && dnsQueryOKWait() && directTorOK() {
		if armed {
			stopRollbackTimers()
		}
		fmt.Println(i18n.T("routing_global_ok"))
		return 0
	}
	fmt.Fprintln(os.Stderr, i18n.T("health_failed"))
	_ = cmdFirewall([]string{"flush"})
	return 1
}

func cmdRouting(args []string) int {
	if len(args) == 0 || args[0] != "apply" {
		fmt.Fprintln(os.Stderr, "kullanim: perde routing apply")
		return 2
	}
	if n := removeFirefoxProxyBlock(); n > 0 {
		fmt.Printf("Firefox proxy blogu %d profilden kaldirildi (yonlendirme firewall ile yapiliyor)\n", n)
	}
	ensureOpenCodeExempt()
	prevMode := loadRoutingMode()
	mode := prevMode
	if hasFlag(args, "--global") || hasFlag(args, "--global-tor") {
		mode = "global-tor"
	} else if hasFlag(args, "--global-wg") {
		mode = "global-wg"
	} else if hasFlag(args, "--per-app") {
		mode = "per-app"
	}
	if hasFlag(args, "--global") || hasFlag(args, "--global-tor") || hasFlag(args, "--global-wg") || hasFlag(args, "--per-app") {
		if err := saveRoutingMode(mode); err != nil {
			fmt.Fprintln(os.Stderr, "routing modu kaydedilemedi:", err)
			return 1
		}
	}
	if mode == "global-tor" {
		fmt.Println(i18n.T("mode_global"))
		return cmdRoutingGlobal()
	}
	if mode == "global-wg" {
		fmt.Println(i18n.T("mode_global_wg"))
		return cmdRoutingGlobalWG()
	}
	fmt.Println(i18n.T("mode_per_app"))
	if prevMode == "global-wg" {
		wgDownAll()
		restartDnscrypt()
	}
	routing, err := loadRouting()
	if err != nil {
		fmt.Fprintln(os.Stderr, "routing okunamadi:", err)
		return 1
	}
	// Oncelik: WG > Tor > I2P (ayni anda yalniz biri; dosya normalize edilir)
	normalized := false
	for id, e := range routing {
		orig := e
		if e.Blocked {
			e.Tor = false
			e.WG = false
			e.I2P = false
		} else if e.WG {
			e.Tor = false
			e.I2P = false
		} else if e.Tor {
			e.I2P = false
		}
		if e != orig {
			routing[id] = e
			normalized = true
		}
	}
	if normalized {
		if cfgDir, err := os.UserConfigDir(); err == nil {
			if data, err := json.MarshalIndent(routing, "", "  "); err == nil {
				rpath := filepath.Join(cfgDir, "perde", "app-routing.json")
				if os.WriteFile(rpath+".tmp", data, 0o600) == nil {
					_ = os.Rename(rpath+".tmp", rpath)
				}
				fmt.Println("Not: WG+Tor birlikte isaretli uygulamalar WG oncelikli normalize edildi")
			}
		}
	}
	mgr := procman.New()
	ksI2P := settings.Load().Firewall.KillSwitchI2P
	var torApps []string
	var blockedApps []string
	var i2pApps []string
	var wgApps []string
	for id, e := range routing {
		if e.Tor {
			torApps = append(torApps, id)
		} else if e.Blocked {
			blockedApps = append(blockedApps, id)
		} else if e.I2P && ksI2P {
			i2pApps = append(i2pApps, id)
		} else if e.WG {
			wgApps = append(wgApps, id)
		} else {
			cleanupAppScope(id)
		}
	}
	sort.Strings(torApps)
	sort.Strings(blockedApps)
	sort.Strings(i2pApps)
	sort.Strings(wgApps)
	if len(wgApps) > 0 {
		if _, err := ensureWGUpPerApp(); err != nil {
			fmt.Fprintln(os.Stderr, "wg (per-app) acilamadi:", err)
			return 1
		}
	} else {
		deleteWGPolicyRouting()
		wgDownAllRestoring()
		stopRelay("wg")
	}
	if len(i2pApps) > 0 && ksI2P {
		if err := ensureRelay("i2p", ""); err != nil {
			fmt.Fprintln(os.Stderr, "i2p relay acilamadi:", err)
			return 1
		}
	} else {
		stopRelay("i2p")
	}
	if len(torApps) == 0 && len(blockedApps) == 0 && len(i2pApps) == 0 && len(wgApps) == 0 {
		s0 := settings.Load()
		if s0.Firewall.AllowIPv4 && s0.Firewall.AllowIPv6 {
			fmt.Println(i18n.T("no_tor_apps"))
			return cmdFirewall([]string{"flush"})
		}
		// Secim yok ama IP ailesi kisiti var: bos kapsamlarla tablo kur (drop'lar kalsin).
	}
	var scopes []firewall.AppScope
	for _, id := range torApps {
		sc, err := ensureAppScope(id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s scope olusturulamadi: %v\n", id, err)
			return 1
		}
		n := migratePIDs(appProcessPIDs(id), sc.Path)
		fmt.Printf(i18n.T("scope_ready")+"\n", id, sc.Path, n)
		scopes = append(scopes, sc)
	}
	var blockedScopes []firewall.AppScope
	for _, id := range blockedApps {
		sc, err := ensureAppScope(id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s scope olusturulamadi: %v\n", id, err)
			return 1
		}
		n := migratePIDs(appProcessPIDs(id), sc.Path)
		fmt.Printf(i18n.T("scope_ready")+"\n", id, sc.Path, n)
		blockedScopes = append(blockedScopes, sc)
	}
	var i2pScopes []firewall.AppScope
	for _, id := range i2pApps {
		sc, err := ensureAppScope(id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s scope olusturulamadi: %v\n", id, err)
			return 1
		}
		n := migratePIDs(appProcessPIDs(id), sc.Path)
		fmt.Printf(i18n.T("scope_ready")+"\n", id, sc.Path, n)
		i2pScopes = append(i2pScopes, sc)
	}
	var wgScopes []firewall.AppScope
	for _, id := range wgApps {
		sc, err := ensureAppScope(id)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s scope olusturulamadi: %v\n", id, err)
			return 1
		}
		n := migratePIDs(appProcessPIDs(id), sc.Path)
		fmt.Printf(i18n.T("scope_ready")+"\n", id, sc.Path, n)
		wgScopes = append(wgScopes, sc)
	}
	s := settings.Load()
	script := firewall.ScriptPerApp(s.Firewall, s.Tor, os.Getuid(), scopes, blockedScopes, i2pScopes, wgScopes)
	genDir := filepath.Join(mgr.ConfigDir, "generated")
	if err := os.MkdirAll(genDir, 0o700); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	path := filepath.Join(genDir, "perde.nft")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	chk := sudoCmd("nft", "--check", "-f", path)
	chk.Stdout, chk.Stderr = os.Stdout, os.Stderr
	if err := chk.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "betik gecersiz, uygulanmiyor: %v\n", err)
		return 1
	}
	snap, serr := snapshotRuleset(mgr.StateDir)
	if serr != nil {
		fmt.Fprintln(os.Stderr, "yedek alinamadi, uygulanmiyor:", serr)
		return 1
	}
	fmt.Println(i18n.T("firewall_backup"), snap)
	for _, t := range []string{"inet perde", "inet perde_dns", "ip6 perde6"} {
		fields := strings.Fields(t)
		delArgs := append([]string{"nft", "delete", "table"}, fields...)
		_ = sudoCmd(delArgs...).Run()
	}
	cmd := sudoCmd("nft", "-f", path)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "nft uygulanamadi: %v\n", err)
		return 1
	}
	exe, _ := os.Executable()
	unitBase := fmt.Sprintf("perde-fw-rollback-%d-%d", time.Now().Unix(), os.Getpid())
	timerArgs := []string{"--user", "--on-active=120s", "--unit=" + unitBase}
	if pw := os.Getenv("PERDE_SUDO_PASSWORD"); pw != "" {
		timerArgs = append(timerArgs, "--setenv=PERDE_SUDO_PASSWORD="+pw)
	}
	timerArgs = append(timerArgs, "--", exe, "firewall", "flush")
	armed := false
	if err := exec.Command("systemd-run", timerArgs...).Run(); err == nil {
		armed = true
	} else {
		fmt.Fprintf(os.Stderr, "uyari: rollback zamanlayicisi kurulamadi: %v\n", err)
	}
	hTor := len(torApps) == 0 || !s.Firewall.KillSwitchTor || torHealthOK()
	hDns := !s.Firewall.KillSwitchDNS || dnsQueryOKWait()
	hRuleTor := len(scopes) == 0 || !s.Firewall.KillSwitchTor || perAppRulesPresent(scopes, s.Tor.TransPort)
	hRuleBlocked := len(blockedScopes) == 0 || blockedRulesPresent(blockedScopes)
	hRuleI2P := len(i2pScopes) == 0 || !s.Firewall.KillSwitchI2P || perAppRulesPresent(i2pScopes, 4450)
	hRuleWG := len(wgScopes) == 0 || !s.Firewall.KillSwitchWG || perAppRulesPresent(wgScopes, 4449)
	// Relay gercekten ayakta mi? (kural var ama relay olmus olamaz; o zaman
	// uygulama trafigi sessizce takilir -> rollback yapilir)
	if hRuleWG && len(wgScopes) > 0 {
		if !portOpenLocal("127.0.0.1:4449") {
			fmt.Fprintln(os.Stderr, "uyari: WireGuard relay (127.0.0.1:4449) dinlemiyor")
			hRuleWG = false
		}
	}
	hRule := hRuleTor && hRuleBlocked && hRuleI2P && hRuleWG
	fmt.Fprintf(os.Stderr, i18n.T("health_line")+"\n", hTor, hDns, hRule)
	if hTor && hDns && hRule {
		if armed {
			stopRollbackTimers()
		}
		fmt.Println(i18n.T("routing_perapp_ok"))
		return 0
	}
	fmt.Fprintln(os.Stderr, i18n.T("health_failed"))
	_ = cmdFirewall([]string{"flush"})
	return 1
}

func cmdFirewall(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde firewall apply|flush [--dry-run]")
		return 2
	}
	sub := args[0]
	dry := false
	for _, a := range args[1:] {
		if a == "--dry-run" {
			dry = true
		}
	}
	mgr := procman.New()
	genDir := filepath.Join(mgr.ConfigDir, "generated")
	switch sub {
	case "status":
		return cmdFirewallStatus()
	case "confirm":
		if stopRollbackTimers() == 0 {
			fmt.Fprintln(os.Stderr, "aktif rollback zamanlayicisi bulunamadi")
			return 1
		}
		fmt.Println("Rollback iptal edildi; firewall kalici.")
		return 0
	case "check":
		script := firewall.Script(settings.Load().Firewall, settings.Load().Tor, os.Getuid())
		if err := os.MkdirAll(genDir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		path := filepath.Join(genDir, "perde.nft")
		if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Printf("Kontrol: sudo nft --check -f %s\n", path)
		cmd := sudoCmd("nft", "--check", "-f", path)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "betik gecersiz: %v\n", err)
			return 1
		}
		fmt.Println("Betik gecerli (uygulanmadi).")
		return 0
	case "apply":
		if !dry {
			ensureOpenCodeExempt()
		}
		script := firewall.Script(settings.Load().Firewall, settings.Load().Tor, os.Getuid())
		if err := os.MkdirAll(genDir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "dizin olusturulamadi:", err)
			return 1
		}
		path := filepath.Join(genDir, "perde.nft")
		if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "betik yazilamadi:", err)
			return 1
		}
		if dry {
			fmt.Printf("DRY-RUN: sudo nft -f %s\n", path)
			return 0
		}
		if !hasFlag(args, "--yes") {
			fmt.Println("Guvenlik: gercek uygulama icin --yes gerekli (once --dry-run, firewall check ve status).")
			return 2
		}
		snap, serr := snapshotRuleset(mgr.StateDir)
		if serr != nil {
			fmt.Fprintln(os.Stderr, "yedek alinamadi, uygulanmiyor:", serr)
			return 1
		}
		fmt.Println(i18n.T("firewall_backup"), snap)
		fmt.Printf("Uygulaniyor: sudo nft -f %s\n", path)
		// Idempotentlik: once kendi tablolarini sil (yoksa hata yoksayilir), diger tablolara dokunma.
		for _, t := range []string{"inet perde", "inet perde_dns", "ip6 perde6"} {
			fields := strings.Fields(t)
			delArgs := append([]string{"nft", "delete", "table"}, fields...)
			_ = sudoCmd(delArgs...).Run()
		}
		cmd := sudoCmd("nft", "-f", path)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "nft uygulanamadi: %v (root gerekli)\n", err)
			return 1
		}
		fmt.Println(i18n.T("firewall_applied"))
		rb := 120
		for i, a := range args {
			if a == "--rollback-after" && i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					rb = n
				}
			}
		}
		if rb > 0 {
			exe, _ := os.Executable()
			unitBase := fmt.Sprintf("perde-fw-rollback-%d-%d", time.Now().Unix(), os.Getpid())
			timerArgs := []string{"--user", "--on-active=" + fmt.Sprint(rb) + "s", "--unit=" + unitBase}
			if pw := os.Getenv("PERDE_SUDO_PASSWORD"); pw != "" {
				timerArgs = append(timerArgs, "--setenv=PERDE_SUDO_PASSWORD="+pw)
			}
			timerArgs = append(timerArgs, "--", exe, "firewall", "flush")
			tcmd := exec.Command("systemd-run", timerArgs...)
			tcmd.Stdout, tcmd.Stderr = os.Stdout, os.Stderr
			if err := tcmd.Run(); err != nil {
				fmt.Fprintf(os.Stderr, "uyari: rollback zamanlayicisi kurulamadi: %v\n", err)
			} else {
				fmt.Printf("Guvenlik: %d saniye sonra otomatik geri alma zamanlandi. Kalici yapmak icin: perde firewall confirm\n", rb)
			}
		}
		return 0
	case "flush":
		tables := []string{"inet perde", "inet perde_dns", "ip6 perde6"}
		if dry {
			for _, t := range tables {
				fmt.Printf("DRY-RUN: sudo nft delete table %s\n", t)
			}
			return 0
		}
		_ = stopRollbackTimers()
		rc := 0
		for _, t := range tables {
			fields := strings.Fields(t)
			cmdArgs := append([]string{"nft", "delete", "table"}, fields...)
			cmd := sudoCmd(cmdArgs...)
			var buf bytes.Buffer
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			if err := cmd.Run(); err != nil {
				if strings.Contains(buf.String(), "No such file or directory") {
					fmt.Printf("%s: yok (atlandi)\n", t)
					continue
				}
				fmt.Fprintf(os.Stderr, "silinemedi (%s): %v\n%s", t, err, buf.String())
				rc = 1
			}
		}
		deleteWGPolicyRouting()
		if rc == 0 {
			fmt.Println(i18n.T("firewall_flushed"))
		}
		return rc
	default:
		fmt.Fprintln(os.Stderr, "bilinmeyen firewall eylemi:", sub)
		return 2
	}
}

func cmdRun(args []string) int {
	scopeName := ""
	i := 0
	for i < len(args) {
		a := args[i]
		if a == "--scope" && i+1 < len(args) {
			scopeName = args[i+1]
			i += 2
			continue
		}
		if strings.HasPrefix(a, "--scope=") {
			scopeName = strings.TrimPrefix(a, "--scope=")
			i++
			continue
		}
		if a == "--" {
			i++
		}
		break
	}
	rest := args[i:]
	if len(rest) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde run [--scope <ad>] <komut...>")
		return 2
	}
	scopeName = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, scopeName)
	var cmd *exec.Cmd
	var scopePath string
	if scopeName != "" {
		// ONEMLI: Gecici (transient) scope KULLANILMAZ. nft kurallari cgroup
		// inode/id'sine baglanir ("socket cgroupv2 level N <id>"); transient
		// scope her calistirmada yeni inode alir ve kural bayat kalir ->
		// uygulama trafigi DNAT'e girmez (per-app VPN calismaz).
		// ensureAppScope kalici scope'u (perde-app-<ad>.scope) acar ve
		// nft ile ayni inode paylasilir.
		sc, err := ensureAppScope(scopeName)
		if err == nil {
			scopePath = sc.Path
		} else {
			fmt.Fprintf(os.Stderr, "uyari: scope olusturulamadi (%v), scope'suz calistiriliyor\n", err)
		}
	}
	if scopePath != "" {
		// Komutu scope'a TASIYARAK baslat: shell sarmalayici once kendi
		// PID'sini cgroup'a yazar, sonra komutu exec eder. Boylece komut
		// daha ilk ag paketinden once scope'un icindedir (DNAT kurali
		// yakalayabilir). Sonradan tasima (post-start) ise yaristi yaratir.
		script := `echo $$ > "/sys/fs/cgroup$1/cgroup.procs" 2>/dev/null || ` +
			`sudo -n /usr/local/lib/perde/perde-helper migrate $$ "$1" 2>/dev/null || exit 97; ` +
			`shift; exec "$@"`
		args := []string{"-c", script, "perde-run", scopePath}
		args = append(args, rest...)
		cmd = exec.Command("sh", args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 97 {
				fmt.Fprintln(os.Stderr, "hata: komut scope'a tasiyamadi (cgroup yazma izni yok)")
				return 1
			}
			fmt.Fprintf(os.Stderr, "komut basarisiz: %v\n", err)
			return 1
		}
		return 0
	}
	cmd = exec.Command(rest[0], rest[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "komut basarisiz: %v\n", err)
		return 1
	}
	return 0
}

func cmdStatus() int {
	fmt.Println(i18n.T("status_components"))
	for _, t := range modules.Detect([]string{"tor", "dnscrypt-proxy", "i2pd", "wg"}) {
		if t.Found {
			fmt.Printf("%-16s %s  (%s)\n", t.Name, t.Path, t.Version)
		} else {
			fmt.Printf("%-16s YOK\n", t.Name)
		}
	}
	fmt.Println(i18n.T("status_ports"))
	for _, pc := range modules.CheckPorts() {
		state := i18n.T("port_closed")
		if pc.Open {
			state = i18n.T("port_open")
		}
		fmt.Printf("%-12s %-18s %s\n", pc.Name, pc.Addr, state)
	}
	return 0
}

func profileDir(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	var cands []string
	if v := os.Getenv("PERDE_CONFIG"); v != "" {
		cands = append(cands, filepath.Join(v, "profiles"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands, filepath.Join(home, ".config", "perde", "profiles"))
	}
	cands = append(cands, filepath.Join("configs", "profiles.example"))
	for _, d := range cands {
		if ps, err := profile.List(d); err == nil && len(ps) > 0 {
			return d
		}
	}
	return cands[len(cands)-1]
}

func cmdProfiles(args []string) int {
	dir := profileDir(args)
	ps, err := profile.List(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "profil dizini okunamadi (%s): %v\n", dir, err)
		return 1
	}
	fmt.Printf("Dizin: %s (%d profil)\n", dir, len(ps))
	for _, p := range ps {
		state := "OK"
		if !p.Valid() {
			state = "HATALI: " + strings.Join(p.Validate(), "; ")
		}
		fmt.Printf("- %s [%s]\n", p.Summary(), state)
	}
	return 0
}

func cmdValidate(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde validate <dosya.conf>")
		return 2
	}
	p, err := profile.ParseFile(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "okuma hatasi:", err)
		return 1
	}
	fmt.Println(p.Summary())
	if errs := p.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Println("HATA:", e)
		}
		return 1
	}
	fmt.Println("Profil gecerli.")
	return 0
}

func cmdGenConfig(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "kullanim: perde gen-config tor|dnscrypt|i2p")
		return 2
	}
	s := settings.Load()
	switch strings.ToLower(args[0]) {
	case "tor":
		fmt.Print(genconfig.TorrcFromSettings(s.Tor, ""))
	case "dnscrypt":
		fmt.Print(genconfig.DnscryptTomlFromSettings(s.DNSCrypt))
	case "i2p":
		fmt.Print(genconfig.I2PConfFromSettings(s.I2P))
	case "firewall":
		fmt.Print(firewall.Script(s.Firewall, s.Tor, os.Getuid()))
	default:
		fmt.Fprintln(os.Stderr, "bilinmeyen tur:", args[0])
		return 2
	}
	return 0
}
