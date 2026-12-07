# Perde

İnternete perde çek. — Linux masaüstü için gizlilik paketi: **Tor + DNSCrypt + WireGuard + I2P** tek çatı altında.

Geliştirici: **Ulaş Çavuşoğlu** ([@ulas2205](https://github.com/ulas2205))

> Bu proje, Android muadilinden alınan mimari fikrin özgün bir Linux uyarlamasıdır. İsim ve marka kendisine aittir.

## Mimari (Android -> Linux eşlemesi)

| Android tarafı | Perde (Linux) karşılığı |
|---|---|
| Modüller servisi (Tor/DNSCrypt/WireGuard orkestrasyonu, karşılıklı dışlama) | `internal/app` (planlanan) + `cmd/perde` CLI |
| Tor modülü (yerel binary + torrc) | `internal/tor` (planlanan) — `perde gen-config tor` |
| DNSCrypt modülü (5354, root iptables REDIRECT) | `internal/dnscrypt` (planlanan) — `perde gen-config dnscrypt`, nftables ile |
| WireGuard (GoBackend, profiller, uygulama filtresi) | `internal/profile` + `internal/wireguard` (planlanan, wgctrl) |
| I2P | `perde gen-config i2p` |
| Tünel / VPN katmanı | nftables kill-switch + policy routing (planlanan) |

Uygulama başına filtreleme Linux'ta Android'deki gibi olmaz: cgroup v2 + nftables meta kuralı veya network namespace ile yapılacak (faz 2).

## Durum

- [x] Proje iskeleti, CLI kabuğu (`status`, `profiles`, `validate`, `gen-config`, `version`)
- [x] WireGuard profil ayrıştırıcı/doğrulayıcı (bağımlılıksız)
- [x] Bileşen binary edinimi: Tor, DNSCrypt-Proxy, i2pd, wg (bkz. `third_party/`)
- [x] Örnek yapılandırmalar: torrc / dnscrypt-proxy.toml / i2pd.conf üretimi
- [x] Ayar modeli (Android muadilinin alt menü karşılıkları) + `perde settings`
- [x] nftables firewall DRY-RUN üreteci (`perde gen-config firewall`)
- [x] Android muadili bileşen analizi: [docs/ANALYSIS.md](docs/ANALYSIS.md)
- [x] 7 günlük deneme + çoklu ayna HMAC kayit + saat geri-alma korumasi
- [x] Ed25519 imzalı kahve açma kodu (özel anahtar repo dışında)
- [x] Sistem diline göre arayüz (tr/en)
- [x] Süreç başlatma/durdurma (tor, dnscrypt-proxy, i2pd) + pid/log yönetimi
- [x] `perde wg up/down [--dry-run]` (wg-quick üzerinden; gerçek uygulama root ister)
- [ ] wgctrl ile doğrudan çekirdek WireGuard uygulaması (faz 2)
- [x] nftables kill-switch + DNS yönlendirme üretimi ve `perde firewall apply/flush` (root gerekir; önce `--dry-run`)
- [x] Uygulama bazlı Tor yönlendirme (`perde routing apply`: scope + süreç taşıma + firewall, sağlık kontrolüyle)
- [x] `perde watch` arka plan izleyicisi (sonradan açılan uygulamaları scope'a taşır) + açılış servisleri
- [x] `perde run --scope <ad>` uygulama sarmalayıcısı (cgroup scope) ve bileşen scope modu (`PERDE_USE_SCOPES=1`)
- [ ] Grafik arayüz (faz 3)

## Araçlar (edinildi)

| Araç | Sürüm | Konum |
|---|---|---|
| Go | 1.27.4 (portable tarball) | `~/opt/go` |
| Tor | 0.4.9.15 (Debian paketi ayıklandı) | `third_party/bin/tor` |
| DNSCrypt-Proxy | 2.1.8 (Debian paketi ayıklandı) | `third_party/bin/dnscrypt-proxy` |
| i2pd | 2.56.0 (+ boost kitaplığı) | `third_party/bin/i2pd`, `third_party/lib/` |
| wireguard-tools | 1.0.20210914 | `third_party/bin/wg` |
| Çekirdek WireGuard modülü | mevcut | `modinfo wireguard` ✓ |

Sistemde ayrıca `gcc 14`, `nftables` ve `iptables` hazır.

## DNS çözümleyicileri ve düğüm ülkeleri

- **DNS (varsayılan):** Filtresiz, log tutmayan ve **5 Göz ülkelerinin dışında** unicast sunucular kullanılır: `dct-de` ve `dct-de2` (Almanya), `dnsforge.de-nofilter` (Almanya), `nic.cz` (Çekya), `doh.appliedprivacy.net` (Avusturya) ve `uncensoreddns-dk-ipv4` (Danimarka). Cloudflare/Quad9 gibi anycast servisler en yakın PoP'a gittiği için Türkiye (İstanbul) görünebiliyordu; bu yüzden varsayılan listede yer almazlar.
- DNSCrypt çıkışları **Tor SOCKS (`127.0.0.1:9050`)** üzerinden gider; şifreli sunuculara ulaşılamazsa düz DNS fallback'e düşülmez (`fail-closed`).
- **Reklam/zararlı engelleme (eklentisiz):** StevenBlack listeleri uygulamayla hazır gelir; DNSCrypt kartındaki açılır menüden seçilir (Reklam, +Haber, +Kumar, +Yetişkin). Tarayıcı eklentisine gerek kalmadan tüm uygulamaların DNS sorguları üzerinden engellenir.
- **Tor düğüm ülkeleri:** Dışlanacak ülkeler arayüzdeki **“Ülkeleri seç…”** penceresinden seçilebilir (varsayılan: Türkiye). Seçim `~/.config/perde/settings.json` içine `tor.exclude_countries` olarak yazılır ve katı dışlama (`StrictNodes`) ile torrc'a `ExcludeNodes {...}` olarak yansır. Hazır grup: “5 Göz'ü ekle” (ABD, Birleşik Krallık, Kanada, Avustralya, Yeni Zelanda).
- **I2P:** Tor'dan bağımsızdır; Tor kapalıyken de çalışır. Uygulama bazlı I2P seçimi şeffaf yakalama yapmaz; yalnızca Perde üzerinden başlatılan uygulamada I2P HTTP proxy'sini (`127.0.0.1:4444`) uygular. Normal masaüstü açılışı Tor/I2P için yakalanmaz.

## Derleme

```bash
./scripts/build.sh        # GO=... degiskeniyle baska Go da kullanabilirsin
./bin/perde status
./bin/perde profiles      # configs/profiles.example icindeki ornegi listeler
./bin/perde validate configs/profiles.example/example.conf
./bin/perde gen-config tor
```

Gerçek profiller `~/.config/perde/profiles/*.conf` altına konur (bu klasör repo dışıdır, `.gitignore`'da).

## Deneme süresi ve lisans

- İlk çalışmada 7 günlük deneme başlar. Kayıt tek dosyada değil; config/state/cache aynalarında + dizin xattr'ında, HMAC bütünlüklü tutulur.
- Sistem saati geri alınırsa deneme uzamaz (son görülen zaman korunur, görülen en eski başlangıç geçerlidir).
- Süre bitince ana komutlar kilitlenir; `perde trial`, `perde coffee` ve `perde unlock` açık kalır. Kahve tutarı **10 EUR**'dur; TL karşılığı (anlık kur) ve BTC karşılığı (anlık) `perde coffee` çıktısında gösterilir. IBAN ile ödeme **TL olarak** yapılmalıdır. Kahve desteği sonrası geliştiriciden imzalı kod alınır: `perde unlock <kod>` (kod makineye özeldir; özel anahtar repoda değildir, yalnızca herkese açık anahtar gömülüdür).
- Dürüst sınır: Çevrimdışı masaüstü kilidi kararlı saldırgana karşı %100 değildir. Hedef; tek dosyayı silme, saati geri alma, config sıfırlama gibi **basit** yöntemleri etkisiz bırakmaktır.

### Master key ve full kullanım anahtarı

- **Son kullanıcı alanı:** `perde unlock` (argümansız sorar, yapıştırılır), `perde unlock <token>` veya `perde unlock --file dosya`. Token, makineye özel imzalı tam (kalıcı) kullanım anahtarıdır.
- **Geliştirici master key:** `perde unlock --master <key>` — senin belirleyeceğin tek anahtar her makinede kalıcı açar. Anahtarın kendisi kodda/repoda yok; yalnızca SHA-256 hash'i `internal/license/masterkey.go` içine gömülür. Hash boş ise master devre dışıdır.
- Master belirleme: anahtarı kimseyle paylaşmadan `PERDE_MASTER_KEY='...' ./tools/genunlock -hashmaster` çıktısındaki hash'i `masterKeyHashHex` alanına koyup yeniden derle. Uzun, rastgele bir passphrase kullan (hash çevrimdışı kırılabilir — zayıf anahtar seçme).

## Dil

Arayüz, sistem diliyle (`LC_ALL`/`LC_MESSAGES`/`LANG`/`LANGUAGE`) seçilir. Şu an **Türkçe, İngilizce ve Almanca** kapsanır; diğer diller İngilizceye düşer. Test için `PERDE_LANG=de perde-gui` (veya `PERDE_LANG=de perde ...`) ile dili zorlayabilirsin.

## Var olan firewall ile birlikte çalışma

- Perde yalnızca **kendi** nft tablolarını (`inet perde`, `inet perde_dns`, `ip6 perde6`) oluşturur ve siler. Sistemdeki UFW/firewalld/nftables tablolarına dokunmaz; `perde firewall flush` da yalnızca kendininkileri kaldırır.
- `perde firewall status` var olan tabloları/servisleri listeler — uygulamadan önce bununla kontrol et.
- Hook sırası uyarısı: DNS yönlendirme (dstnat) erken çalışır ve host firewall'ından önce DNS'i 5354'e çevirir (Perde aktifken amaçlanan davranış; flush ile kalkar). Kill-switch zinciri host kurallarıyla aynı öncelikteyse sıra farkı olabilir — bileşenler cgroup muafiyetli olduğu için kendi trafiği etkilenmemeli; yine de ilk uygulamada `--dry-run` + fiziksel erişim (SSH değil, konsol) hazır olsun.
- İkinci uygulama güvenli: `apply`, önce kendi tablolarını silip yeniden kurar.
- Geri alma zamanlayıcısı: `apply` varsayılan **120 saniye** sonra tabloları otomatik siler; kalıcı yapmak için `perde firewall confirm` (veya `--rollback-after 0` ile baştan kalıcı).

## Notlar

- i2pd, `third_party/lib` altındaki boost kitaplığına ihtiyaç duyar; başlatıcı (faz 2) `LD_LIBRARY_PATH`'i ayarlayacak.
- Kök (root) gerektiren işler (nftables kuralları, wg ayarları) faz 2'de `sudo` ile çalışan yardımcıdan yapılacak; şu anki iskelet salt okunur/üretim modundadır.
