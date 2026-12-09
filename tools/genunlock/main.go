// Perde - VPN / gizlilik uygulamasi
// Copyright (c) 2026 Ulas Cavusoglu. Tum haklari saklidir.
//
// Lisans: GNU GPL-3.0 (bkz. LICENSE) veya ticari lisans (COMMERCIAL-LICENSE.md).
// Kapalı kaynakli ticari kullanim, lisanssiz marka/dergi kullanimi veya bu
// kodun ucuncu taraf model egitimi icin veri seti olarak kullanilmasi
// telif hakki ihlalidir; hak sahibi yasal haklarini kullanir.

// genunlock - Perde lisans anahtari uretimi ve unlock token imzalama (GELISTIRICI ARACI).
//
// Kullanim:
//   genunlock -genkey <ozelAnahtarDosyasi>          yeni ed25519 anahtar cifti uretir
//   genunlock sign <machineID> [sonKullanmaUnix|0]  token imzalar (ozel anahtar: PERDE_LICENSE_KEY veya varsayilan yol)
//   genunlock verify <token> <machineID> -pub <hex> tokeni dogrular (test)
//
// Ozel anahtar asla repoya girmez; yalnizca herkese acik anahtar (hex) uygulamaya gomulur.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const payloadPrefix = "perde-unlock-v1"

func payloadFor(machineID, expiry string) []byte {
	return []byte(machineID + "|" + payloadPrefix + "|" + expiry)
}

func genKey(path string) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return err
	}
	fmt.Printf("ozel anahtar yazildi: %s (0600)\n", path)
	fmt.Printf("herkese acik anahtar (hex): %s\n", hex.EncodeToString(pub))
	fmt.Println("Bu hex degeri internal/license/pubkey.go icine publicKeyHex olarak konulacak.")
	return nil
}

func loadPriv(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("PEM cozulemedi: %s", path)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("ed25519 anahtar degil: %s", path)
	}
	return priv, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "kullanim: genunlock -genkey <dosya> | sign <machineID> [expiryUnix|0] | verify <token> <machineID> -pub <hex>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "-genkey":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "kullanim: genunlock -genkey <ozelAnahtarDosyasi>")
			os.Exit(2)
		}
		if err := genKey(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "hata:", err)
			os.Exit(1)
		}
	case "sign":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "kullanim: genunlock sign <machineID> [expiryUnix|0]")
			os.Exit(2)
		}
		mid := os.Args[2]
		expiry := "0"
		if len(os.Args) > 3 {
			expiry = os.Args[3]
		}
		keyPath := os.Getenv("PERDE_LICENSE_KEY")
		if keyPath == "" {
			home, _ := os.UserHomeDir()
			keyPath = filepath.Join(home, ".config", "perde-dev", "license.key")
		}
		priv, err := loadPriv(keyPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ozel anahtar okunamadi:", err)
			os.Exit(1)
		}
		sig := ed25519.Sign(priv, payloadFor(mid, expiry))
		token := mid + "|" + expiry + "|" + base64.StdEncoding.EncodeToString(sig)
		fmt.Println(token)
	case "verify":
		if len(os.Args) < 5 {
			fmt.Fprintln(os.Stderr, "kullanim: genunlock verify <token> <machineID> -pub <hex>")
			os.Exit(2)
		}
		token, mid := os.Args[2], os.Args[3]
		var pubHex string
		for i, a := range os.Args {
			if a == "-pub" && i+1 < len(os.Args) {
				pubHex = os.Args[i+1]
			}
		}
		pubBytes, err := hex.DecodeString(pubHex)
		if err != nil || len(pubBytes) != ed25519.PublicKeySize {
			fmt.Fprintln(os.Stderr, "gecersiz herkese acik anahtar")
			os.Exit(1)
		}
		parts := strings.Split(token, "|")
		if len(parts) != 3 {
			fmt.Fprintln(os.Stderr, "gecersiz token bicimi")
			os.Exit(1)
		}
		sig, err := base64.StdEncoding.DecodeString(parts[2])
		if err != nil || parts[0] != mid {
			fmt.Fprintln(os.Stderr, "gecersiz token")
			os.Exit(1)
		}
		if ed25519.Verify(ed25519.PublicKey(pubBytes), payloadFor(parts[0], parts[1]), sig) {
			fmt.Println("OK expiry=" + parts[1])
		} else {
			fmt.Fprintln(os.Stderr, "imza dogrulanamadi")
			os.Exit(1)
		}
	case "-hashmaster":
		key := os.Getenv("PERDE_MASTER_KEY")
		if key == "" {
			fmt.Fprintln(os.Stderr, "PERDE_MASTER_KEY env tanimli degil")
			os.Exit(2)
		}
		sum := sha256.Sum256([]byte(key))
		fmt.Println(hex.EncodeToString(sum[:]))
		fmt.Fprintln(os.Stderr, "Bu hash internal/license/masterkey.go icine masterKeyHashHex olarak konulacak; anahtarin kendisi repoya/binary'e konulmaz.")
	default:
		fmt.Fprintln(os.Stderr, "bilinmeyen komut:", os.Args[1])
		os.Exit(2)
	}
}
