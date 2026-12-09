// Perde - VPN / gizlilik uygulamasi
// Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
//
// Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
// Kapalı kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
// kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
// telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

// Package procman, bilesen sureclerinin (tor, dnscrypt-proxy, i2pd) yasam dongusunu yonetir.
package procman

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"perde-linux/internal/genconfig"
	"perde-linux/internal/modules"
	"perde-linux/internal/settings"
)

// Manager, durum dizini tabanli surec yoneticisidir.
type Manager struct {
	ConfigDir string
	StateDir  string
}

func New() Manager {
	home, _ := os.UserHomeDir()
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	st := os.Getenv("XDG_STATE_HOME")
	if st == "" {
		st = filepath.Join(home, ".local", "state")
	}
	return Manager{
		ConfigDir: filepath.Join(cfg, "perde"),
		StateDir:  filepath.Join(st, "perde"),
	}
}

func (m Manager) genDir() string    { return filepath.Join(m.ConfigDir, "generated") }
func (m Manager) pidPath(n string) string {
	return filepath.Join(m.StateDir, "pids", n+".pid")
}
func (m Manager) logPath(n string) string {
	return filepath.Join(m.StateDir, "logs", n+".log")
}

func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// AliveName, modulun pid dosyasindaki surecin yasadigini bildirir.
func (m Manager) AliveName(name string) (int, bool) {
	data, err := os.ReadFile(m.pidPath(name))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || !alive(pid) {
		return 0, false
	}
	return pid, true
}

func (m Manager) prepare(name string) (binPath, cfgPath string, args []string, err error) {
	s := settings.Load()
	binNames := map[string]string{"tor": "tor", "dnscrypt": "dnscrypt-proxy", "i2p": "i2pd"}
	binPath = modules.Find(binNames[name])
	if binPath == "" {
		return "", "", nil, fmt.Errorf("binary bulunamadi: %s", name)
	}
	if strings.Contains(binPath, "third_party") {
		if err := modules.Verify(binPath); err != nil {
			return "", "", nil, err
		}
	}
	if err := os.MkdirAll(m.genDir(), 0o700); err != nil {
		return "", "", nil, err
	}
	switch name {
	case "tor":
		dataDir := filepath.Join(m.StateDir, "tor")
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return "", "", nil, err
		}
		cfgPath = filepath.Join(m.genDir(), "torrc")
		content := genconfig.TorrcFromSettings(s.Tor, dataDir)
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			return "", "", nil, err
		}
		args = []string{"-f", cfgPath}
	case "dnscrypt":
		cfgPath = filepath.Join(m.genDir(), "dnscrypt-proxy.toml")
		content := genconfig.DnscryptTomlFromSettings(s.DNSCrypt)
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			return "", "", nil, err
		}
		if s.DNSCrypt.Blocklist != "" {
			listsDir := filepath.Join(filepath.Dir(filepath.Dir(binPath)), "lists")
			unified, err := os.ReadFile(filepath.Join(listsDir, "unified.txt"))
			if err != nil {
				return "", "", nil, fmt.Errorf("engel listesi bulunamadi: %w", err)
			}
			combined := append([]byte{}, unified...)
			if s.DNSCrypt.Blocklist != "unified" {
				extra, err := os.ReadFile(filepath.Join(listsDir, s.DNSCrypt.Blocklist+"-extra.txt"))
				if err != nil {
					return "", "", nil, fmt.Errorf("engel listesi bulunamadi: %w", err)
				}
				combined = append(combined, extra...)
			}
			if err := os.WriteFile(filepath.Join(m.genDir(), "blocked-names.txt"), combined, 0o600); err != nil {
				return "", "", nil, err
			}
		}
		// Yapilandirmayi gercek binary ile dogrula
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		check := exec.CommandContext(ctx, binPath, "-check", "-config", cfgPath)
		check.Dir = m.genDir()
		if out, cerr := check.CombinedOutput(); cerr != nil {
			if !strings.Contains(string(out), "None of the servers") {
				return "", "", nil, fmt.Errorf("dnscrypt config gecersiz: %s (%v)", strings.TrimSpace(string(out)), cerr)
			}
			// Kaynak listesi henuz inmemiş olabilir; gercek baslatmada inecek.
		}
		args = []string{"-config", cfgPath}
	case "i2p":
		dataDir := filepath.Join(m.StateDir, "i2pd")
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return "", "", nil, err
		}
		cfgPath = filepath.Join(m.genDir(), "i2pd.conf")
		content := genconfig.I2PConfFromSettings(s.I2P)
		if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
			return "", "", nil, err
		}
		args = []string{"--conf=" + cfgPath, "--datadir=" + dataDir}
	default:
		return "", "", nil, fmt.Errorf("bilinmeyen modul: %s", name)
	}
	return binPath, cfgPath, args, nil
}

func rotateLog(path string) {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() < (1 << 20) {
		return
	}
	_ = os.Remove(path + ".1")
	_ = os.Rename(path, path+".1")
}

// Start, modulu baslatir. Zaten calisiyorsa pid + hata dondurur.
func (m Manager) Start(name string) (int, error) {
	if pid, ok := m.AliveName(name); ok {
		return pid, fmt.Errorf("zaten calisiyor")
	}
	binPath, _, args, err := m.prepare(name)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(m.pidPath(name)), 0o700); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(m.logPath(name)), 0o700); err != nil {
		return 0, err
	}
	rotateLog(m.logPath(name))
	logFile, err := os.OpenFile(m.logPath(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()

	libDir := filepath.Join(filepath.Dir(binPath), "..", "lib")
	var cmd *exec.Cmd
	if os.Getenv("PERDE_USE_SCOPES") == "1" {
		if sr, err := exec.LookPath("systemd-run"); err == nil {
			unit := "perde-" + name
			runArgs := []string{"--user", "--scope", "--unit=" + unit,
				"--setenv=LD_LIBRARY_PATH=" + libDir + string(os.PathListSeparator) + os.Getenv("LD_LIBRARY_PATH"),
				"--", binPath}
			runArgs = append(runArgs, args...)
			cmd = exec.Command(sr, runArgs...)
		}
	}
	if cmd == nil {
		cmd = exec.Command(binPath, args...)
		cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+libDir+string(os.PathListSeparator)+os.Getenv("LD_LIBRARY_PATH"))
	}
	cmd.Dir = m.genDir()
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(m.pidPath(name), []byte(strconv.Itoa(pid)), 0o600); err != nil {
		_ = cmd.Process.Kill()
		return 0, err
	}
	return pid, nil
}

// Stop, modulu grup sinyaliyle durdurur.
func (m Manager) Stop(name string) error {
	pid, ok := m.AliveName(name)
	if !ok {
		_ = os.Remove(m.pidPath(name))
		return fmt.Errorf("calismiyor")
	}
	// Once grup (negatif pid), olmazsa tekil pid
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	for i := 0; i < 25; i++ {
		time.Sleep(200 * time.Millisecond)
		if !alive(pid) {
			break
		}
	}
	if alive(pid) {
		if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	_ = os.Remove(m.pidPath(name))
	return nil
}
