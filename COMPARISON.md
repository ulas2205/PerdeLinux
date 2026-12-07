# Perde — Rakip Karşılaştırma Şablonu

> **Şablon notu:** Bu tablo bir başlangıç iskeletidir. Yayımlamadan veya
> ürün sayfasında kullanmadan önce her satırı üreticinin güncel
> dokümantasyonundan/sürüm notlarından doğrulayın; özellikler sürümlerden
> sürüme değişir. Perde satırları `0.2.0-dev` sürümüyle doğrulanmıştır.
>
> İşaretler: ● tam var · ◐ kısmi/sınırlı · ○ yok · — uygulanamaz/ölçülmedi

| Özellik | Perde (Linux/Windows) | Mullvad VPN | Proton VPN | IVPN | Safing Portmaster | InviZible Pro* |
|---|---|---|---|---|---|---|
| Platformlar | Linux + Windows 10+ (macOS yok) | Win/mac/Linux/Android/iOS | Win/mac/Linux/Android/iOS | Win/mac/Linux/Android/iOS | Linux (Win. erken) | Android* |
| Uygulama bazlı yönlendirme | ● Linux'ta kanal bazlı (Tor/WG/I2P/Engel) | ○ Linux'ta yok (Win/Android'de hariç tutma) | ◐ hariç/dahil tutma (Win/Android) | ◐ hariç tutma (bazı platformlarda) | ● uygulama bazlı izin/izleme | ● Android'de kanal bazlı |
| Uygulamaya kanal seçimi (Tor/WG/I2P) | ● her uygulamaya tek kanal | ○ | ○ | ○ | ○ (kanal yok, izin var) | ● |
| Tüm sistem Tor | ● | ○ | ○ | ○ | ○ | ● (Android) |
| Tüm sistem WG | ● | ● (VPN olarak) | ● (VPN olarak) | ● (VPN olarak) | ○ | ● (Android) |
| Modül bazlı ayrı kill switch | ● Tor/DNS/WG/I2P ayrı ayrı | ◐ tek genel kill switch | ◐ tek genel kill switch | ◐ tek genel kill switch | ◐ güvenlik profilleri | ● modül bazlı |
| DNS bağımsızlığı (Tor kapalıyken de çalışır) | ● DNSCrypt Tor'suz da çalışır | — (kendi DNS'i VPN üzerinden) | — | — | ● kendi çözücü | ● |
| Varsayılan DNS Five Eyes dışında | ● DE/CZ/AT/DK, filtresiz | ◐ kendi sunucuları (İsveç) | ◐ İsviçre | ◐ kendi sunucuları | ◐ seçilebilir | ● seçilebilir |
| Reklam/malware DNS engeli | ● 4 hazır liste (seçilebilir) | ◐ DNS seçeneği | ◐ NetShield | ◐ anti-tracker DNS | ● filtreler | ● |
| I2P desteği | ● HTTP proxy + uygulama yönlendirme | ○ | ○ | ○ | ○ | ● (Android) |
| Bağlantı günlüğü (uygulama/ülke/IP, bayrak) | ● gruplamalı + kırmızı engelli satırlar | ○ sınırlı | ◐ sınırlı | ○ sınırlı | ● çok detaylı | ◐ |
| Günlükten tıklayarak IP/uygulama engelleme | ● sağ tık menüsü | ○ | ○ | ○ | ◐ kurallarla | ◐ |
| Hesap/e-posta gerekmez | ● hesap yok | ● hesap no ile | ○ e-posta hesap | ● e-posta yok | ● hesap yok | ● |
| Abonelik yok / kalıcı lisans | ● 7 gün deneme → tek seferlik kahve lisansı (10 €) | ○ aylık abonelik | ○ aylık abonelik | ○ aylık abonelik | ◐ ücretsiz çekirdek + ücretli SPN | ● ücretsiz |
| Anonim ödeme (nakit/kripto) | ◐ BTC + IBAN (TL) | ● nakit/kripto | ◐ kripto vb. | ● nakit/kripto | ◐ kripto | ● bağış |
| Açık kaynak istemci | ◐ kod görünür, LICENSE dosyası yok | ● | ● | ● | ● | ● |
| Bağımsız güvenlik denetimi | ○ henüz yok | ● düzenli denetimler | ● denetimler | ● denetimler | ◐ sınırlı | ◐ sınırlı |
| Çoklu atlama (multihop) | ○ (Tor'un kendi 3 atlaması hariç) | ● | ◐ Secure Core | ● çift atlama | ◐ SPN (ücretli) | ○ |
| Sansür engelleme / obfuscation | ◐ Tor köprüleri ayarı var, WG düz | ● multihop/DAITA vb. | ● Stealth | ◐ | ○ | ◐ |
| Otomatik güncelleme | ○ elle (git/build.sh) | ● | ● | ● | ● | ◐ mağazaya bağlı |
| IPv6 / Port 80 anahtarları | ● ayrı ayrı | ◐ | ◐ | ◐ | ◐ | ◐ |
| Kaynak tüketimi (RAM, boşta) | ~170 MB (arayüzle, ölçüldü) | — | — | — | — | — |
| Fiyat | deneme + 10 € kalıcı | ~5 €/ay | katmana göre aylık | ~6 €/ay'dan | ücretsiz + ücretli katman | ücretsiz/bağış |

\* InviZible Pro bir Android uygulamasıdır; Perde'nin PC karşılığı olarak
eklenmiştir, platformlar birebir karşılaştırılamaz.

## Fazlamız

- PC'de tek uygulamada Tor + WireGuard + I2P + DNSCrypt + firewall ve
  uygulama bazında kanal seçimi. VPN uygulamalarında uygulama bazlı
  "kanal" seçimi yok; Portmaster'da izin var ama kanal seçimi yok.
- Modül bazlı ayrı kill switch'ler: Tor kapalıyken DNS bağımsız çalışıyor.
- Masaüstünde I2P desteği (VPN uygulamalarında yok).
- Bağlantı günlüğünde ülke bayrakları, grup görünümü ve sağ tıkla
  anında IP/uygulama engelleme.
- Hesap yok, abonelik yok; deneme sonrası tek seferlik düşük bedelli lisans.
- Varsayılan DNS filtresiz ve Five Eyes dışında; kendi WG profilin ve
  kendi Tor bileşeninle çalışıyor (üçüncü taraf sunucu aboneliği şart değil).

## Eksiğimiz

- macOS ve mobil sürüm yok; Windows'ta uygulama bazlı WG yok (sistem geneli).
- Bağımsız güvenlik denetimi yok; proje geçmişi ve marka güveni rakiplerden geride.
- Otomatik güncelleme yok; destek kanalı ve dokümantasyon rakipler kadar olgun değil.
- WG'de obfuscation/multihop yok; sansürlü ağlarda rakipler kadar esnek değil.
- LICENSE dosyası yok: kod görünür ama lisans metni olmadan yeniden kullanım belirsiz.
- Tek geliştirici riski (bakım sürekliliği).
- Uygulama bazlı WG IPv6 taşımıyor; I2P clearnet tek genel outproxy'ye bağlı.

## Şablonu güncelleme

1. Her çeyrekte üretici dokümantasyonlarını ve sürüm notlarını kontrol edin.
2. Perde satırını `perde version` çıktısındaki sürümle birlikte güncelleyin.
3. "Ölçülmedi" alanlarını uydurmayın; aynı makine/koşullarda ölçüp sayı yazın.
