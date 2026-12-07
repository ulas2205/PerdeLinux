# Android muadili analiz — Perde'ye aktarım haritası

Bu belge, Android muadilinin alt menü/bileşen envanterini ve Linux karşılığını özetler.
Kararlar: **Eklendi** (bu sürümde kodda var), **Faz 2** (tasarım hazır, uygulama bekliyor), **Yok** (Android'a özgü).

## 1. Ana modüller

| Bileşen | Android'de yaptığı | Perde'de durum |
|---|---|---|
| Tor | tor binary + torrc, transproxy (9040/9050), pluggable transport'lar | Binary edinildi; torrc üreteci **eklendi** (ülke dışlama, köprü, IPv6, FascistFirewall) |
| DNSCrypt | dnscrypt-proxy, 5354, sunucu/relay/rule seçimi | Binary edinildi; toml üreteci **eklendi** (ignore_system_dns, DNS64, bootstrap/netprobe, force_tcp, engelli tipler) |
| I2P (i2pd) | i2pd süreç + HTTP proxy | Binary edinildi; conf üreteci **eklendi** (IPv6, reseed/proxy notları) |
| WireGuard | GoBackend tünel, profiller, uygulama filtresi, DNS-via-DNSCrypt | Profil ayrıştırıcı **eklendi**; çekirdek uygulama **Faz 2** (wgctrl) |
| Firewall (uygulama başına) | owner-uid iptables: LAN/WiFi/GSM/roaming/VPN bazında izin + son REJECT | Ayar modeli **eklendi**; uygulama **Faz 2** (cgroup + nft) |
| Orkestrasyon | Modül durumları, karşılıklı dışlama (tek aktif VPN), restart/kill zincirleri | CLI iskeleti **eklendi**; süreç yaşam döngüsü **Faz 2** |

## 2. Ayar envanteri (alt menülerden)

### Tor
- Portlar: SOCKS / Trans / DNS / HTTP-tunnel → `settings.Tor` (SocksPort/TransPort/DNSPort) **eklendi**
- Ülke dışlama: ExcludeNodes / ExitNodes / ExcludeExitNodes / EntryNodes + StrictNodes → **eklendi** (config üreteci yazar)
- Köprüler: varsayılan (obfs4/webtunnel/snowflake/conjure/dnstt), kendi köprülerim, köprü iste (captcha), köprü ping kontrolü → metin satırları + UseBridges **eklendi**; otomatik köprü isteme **Faz 2+**
- IPv6: ClientUseIPv6 anahtarı → **eklendi**
- FascistFirewall (+lock) ve izin verilen portlar → **eklendi**
- Snowflake: rendezvous, STUN sunucuları, DormantClientTimeout → alanlar + config satırları **eklendi** (binary Faz 2)
- Giden SOCKS5 proxy (çıkan proxy) → **eklendi**
- Uygulama/IP bazlı Tor'a alma/kılavuzdan çıkarma listeleri (unlock/clearnet) → Linux'ta cgroup/IP eşlemesi, **Faz 2**

### DNSCrypt
- Sunucu seçimi (ping'li liste), relay seçimi → ServerNames alanı **eklendi** (liste yenileme Faz 2)
- Kurallar: yerel/uzaktan blacklist, whitelist, cloaking, forwarding → modelde kısmi (engelli query tipleri); kural dosyaları **Faz 2**
- block_ipv6 → ipv6_servers=false **eklendi**
- ignore_system_dns → **eklendi**
- force_tcp, fallback_resolvers, bootstrap_resolvers, netprobe_address → **eklendi**
- dns64 + prefix → **eklendi**
- Giden proxy (Enable proxy + port) → alan **eklendi**, toml karşılığı Faz 2'de doğrulanacak (yorum satırı üretilir)
- http3 (QUIC) → dnscrypt-proxy'de doğrudan karşılık yok; alan saklanır, üretimde not düşülür

### WireGuard
- Profil içe aktarma (.conf / ZIP), seçili profil → profil ayrıştırıcı **eklendi**; ZIP içe aktarma **Faz 2**
- Uygulama filtresi: Tümü / Yalnızca seçilenler / Hariç → alan **eklendi**, uygulama cgroup ile **Faz 2**
- DNS'i DNSCrypt üzerinden → alan **eklendi**; nft REDIRECT uygulaması **Faz 2**
- Profil alanları (Address/DNS/MTU/Endpoint/AllowedIPs/Keepalive) → ayrıştırıcıda **eklendi**

### I2P
- IPv6 kullanımı, giden ntcp proxy, abonelikler (reseed/addressbook URL'leri) → alanlar + conf notları **eklendi**

### Genel / Hızlı ayarlar
- Kill switch, always-on → Linux karşılığı systemd + nft policy drop (**Faz 2**; üreteçte iskelet var)
- DNS sızıntı önleme (PreventDnsLeaks): 53→5354 DNAT + bilinen DoH IP'lerine 443 engeli → üreteçte **eklendi** (DRY-RUN)
- HTTP bloklama, DoT (853) bloklama → ayarda + üreteçte **eklendi**
- IPv6 bloklama (ip6tables OUTPUT DROP karşılığı) → nft ip6 tablosu üreteçte **eklendi**
- TTL düzeltme → alan **eklendi** (mangle uygulaması Faz 2)
- Tümü Tor'dan (all-through-Tor) → alan **eklendi** (transproxy Faz 2)
- Otomatik başlatma listesi + gecikme → alan **eklendi**
- Root ile çalıştırma, iptables bekleme → Faz 2 root yardımcısı tasarımı
- Hotspot/tethering paylaşımı → Faz 2 (forward zinciri)
- ARP spoof tespiti, fake SNI, remote shell kontrol → **Yok/Faz 3** (ayrı araçlar gerekir; remote shell güvenlik nedeniyle alınmayacak)

## 3. Firewall kuralları: iptables -> nft eşleme

Android tarafında kurallar `ModulesIptablesRules` içinde root ile uygulanır. Özeti ve Linux karşılığı:

| Android kuralı | Ne yapar | Linux (nft) karşılığı / Durum |
|---|---|---|
| TCP (seçili uygulama/IP) REDIRECT -> TransPort (9040); TCP dışı REJECT | Seçili trafiği Tor transparent proxy'e sokar, UDP'yi kapatır | Faz 2: cgroup eşlemeli `redirect to :9040` + `drop` |
| DNS 53 DNAT -> 127.0.0.1:5354 (udp+tcp) | Tüm DNS'i DNSCrypt'e zorlar | Üreteçte **var** (`perde_dns` tablosu) |
| .onion / torproject.org sorgusu string-match -> Tor DNSPort | Onion adları Tor çözücüsüne gider | Faz 2 araştırma (payload string eşleme) |
| 80 (HTTP) DNAT->blackhole + REJECT | HTTP bloklama (hızlı ayar) | Üreteçte drop kuralı **var** (BlockHTTP) |
| 853 (DoT) DNAT->blackhole + REJECT | DNS-over-TLS sızıntısını kapatır | Üreteçte drop **var** (BlockDoT) |
| Bilinen DoH IP'leri (8.8.8.8, 1.1.1.1...) !53 DNAT->blackhole + REJECT | DoH ile DNSCrypt'i baypas etmeyi engeller | Üreteçte drop **var** (BlockKnownDoH) |
| I2P: 10.191.0.1 -> 127.0.0.1:i2pdHttpProxyPort DNAT | I2P HTTP proxy'e yönlendirir | Faz 2 (politika bazlı) |
| Otomatik adres aralığı (10.192.0.0/10) -> TransPort DNAT | Tor automap adreslerini çevirir | Faz 2 |
| Kill-switch: zincir sonunda DROP + ip6tables OUTPUT DROP | Tünel dışı sızıntıyı keser | Üreteçte iskelet **var**; süreç muafiyetleri (cgroup) Faz 2 şartı |
| TTL düzeltme (mangle) | Hop sayısını gizler | Alan **var**, uygulama Faz 2 |
| Hotspot FORWARD DROP | Paylaşımı engeller | Faz 2 (forward zinciri anahtarı) |

Önemli ders (canlıda yaşandı): Tor/DNSCrypt kuralları WireGuard modundayken de zincirde kalırsa trafiği ölü transproxy adresinde REJECT eder. Linux'ta mod geçişlerinde nft tablosunun bütünüyle kaldırılması (`nft delete table inet perde`) bu sınıf hatayı engeller — orkestratör bunu yapacak.

## 4. Faz planı

- **Faz 2:** Süreç yaşam döngüsü (tor/dnscrypt/i2pd başlat/gözetle), wgctrl ile profil uygulama, nft uygulama (root yardımcısı + cgroup muafiyetleri), .onion DNS özel durumu, köprü binary edinimi (snowflake/obfs4).
- **Faz 3:** Grafik arayüz, bildirimler, köprü otomatik isteme, fake-SNI aracı değerlendirmesi.
