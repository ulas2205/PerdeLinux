// Perde - VPN / gizlilik uygulamasi
// Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
//
// Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
// Kapalı kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
// kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
// telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

// Package modules, harici bilesen binary'lerini bulur ve durumlarini yoklar.
package modules

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Tool struct {
	Name    string
	Path    string
	Found   bool
	Version string
}

// SearchDirs, binary arama dizinlerini dondurur.
func SearchDirs() []string {
	var dirs []string
	if v := os.Getenv("PERDE_THIRD_PARTY"); v != "" {
		dirs = append(dirs, filepath.Join(v, "bin"))
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		dirs = append(dirs,
			filepath.Join(d, "..", "third_party", "bin"),
			filepath.Join(d, "third_party", "bin"),
		)
	}
	dirs = append(dirs, filepath.Join("third_party", "bin"))
	return dirs
}

func Find(name string) string {
	for _, dir := range SearchDirs() {
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

// Verify, third_party binary'sinin SHA256SUMS ile eslestigini dogrular.
// Sums dosyasi yoksa (gelistirme ortami) nil doner.
func Verify(path string) error {
	sumsPath := filepath.Join(filepath.Dir(filepath.Dir(path)), "SHA256SUMS")
	data, err := os.ReadFile(sumsPath)
	if err != nil {
		return nil
	}
	base := filepath.Base(path)
	var want string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == base {
			want = fields[0]
			break
		}
	}
	if want == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("binary butunlugu bozuk: %s (beklenen %s, bulunan %s)", base, want, got)
	}
	return nil
}

func versionOf(name, path string) string {
	var args []string
	switch name {
	case "tor", "i2pd", "wg":
		args = []string{"--version"}
	case "dnscrypt-proxy":
		args = []string{"-version"}
	default:
		args = []string{"--version"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	libDir := filepath.Join(filepath.Dir(path), "..", "lib")
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+libDir+string(os.PathListSeparator)+os.Getenv("LD_LIBRARY_PATH"))
	out, _ := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 140 {
				line = line[:140]
			}
			return line
		}
	}
	return ""
}

func Detect(names []string) []Tool {
	var out []Tool
	for _, n := range names {
		p := Find(n)
		t := Tool{Name: n, Path: p, Found: p != ""}
		if t.Found {
			t.Version = versionOf(n, p)
		}
		out = append(out, t)
	}
	return out
}

type PortCheck struct {
	Name string
	Addr string
	Open bool
}

func Open(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 400*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func CheckPorts() []PortCheck {
	checks := []PortCheck{
		{Name: "Tor SOCKS", Addr: "127.0.0.1:9050"},
		{Name: "DNSCrypt", Addr: "127.0.0.1:5354"},
		{Name: "I2PD HTTP", Addr: "127.0.0.1:7070"},
	}
	for i := range checks {
		checks[i].Open = Open(checks[i].Addr)
	}
	return checks
}
