# RC6 işletim ve kurtarma kılavuzu

## Test ve yükseltme

Önce yeni dizinde sadece `bash test-all.sh` çalıştırın. Derleme için Go 1.24.1, Rust 1.101.0, Cargo, Clippy ve C derleyicisi kullanıldı. Tekrarlı testler ve race denetimi birkaç dakika sürebilir. Raporu test-results/rc6.log altında bulabilirsiniz. Ek kontroller için Ubuntu üzerinde age, redis-server, redis-tools ve nodejs paketleri gerekir. 5000 bağlantı testi ayrı bir Stratum örneğinde limitleri geçici yükseltir.

Mevcut sunucuda önce tüm ödeme kayıtlarını, günlüğü, Redis'i ve kurtarma bilgilerini ayrı yerde yedekleyin. Aynı cüzdanla iki imzalayıcı çalıştırmayın. Eski kurulumun journal dizinini, ödül politikasını, genesis değerini, madenci adreslerini ve bekleyen işlemlerini karşılaştırın. Eski .env ve yerel ayarları doğrulamadan üzerine yeni örnek kopyalamayın. Yeni kurulum önceki ödeme geçmişini bulamazsa canlı ödemeleri başlatmayın.

## Özel kurulum

Aşağıdaki komutlar yalnızca yeni ve güvendiğiniz, tek kullanıcıya ait /opt/numen-pool ağacı içindir. Testi ayrı bir kopyada çalıştırın. Kurulum ağacında sembolik bağlantı bulunmamalı. İlk iki komutu normal kullanıcıyla çalıştırın. İkinci komut isteğe bağlıdır ve özel terminalde elle girilecek TOTP anahtarını bir kez gösterir.

```bash
bash scripts/setup.sh
python3 scripts/setup-2fa.py
sudo bash scripts/install-private-service.sh /opt/numen-pool
```

setup.sh özel yapılandırmada otomatik ödemeyi açar. Ana ağ genesis değeri örnekte hazır gelir. Ayarları kontrol etmeden servis başlatmayın. Cüzdan için Sr25519 veya Ed25519, mnemonic veya ham anahtar seçilebilir. Cüzdan parolasını ve kurtarma bilgilerini çevrimdışı saklayın. Eski secrets/signer.password otomatik olarak silinmez. Yeni kurulum doğrulandıktan sonra eski açık parola kopyalarını güvenli biçimde kaldırın.

Kurucu dizinin sahipliğini root'a geçirir. systemd-creds ile şifreli kimlik bilgisi desteği gerekir. İmzalayıcı numen-signer, havuz numen-pool kullanıcısıyla çalışır. Cüzdan /etc/numen-signer altında tutulur. İmzalayıcı iletişimi Unix soketinden geçer. Kurulum servisleri kapalı bırakır. Yerel scripts/start.sh iki işlemi aynı kullanıcı hesabıyla çalıştıran geliştirme seçeneğidir. Bu iki yöntemi birlikte kullanmayın.

Kontrollerden sonra servisleri başlatmak için aşağıdaki komutları kullanın.

```bash
sudo systemctl enable --now numen-signer numen-pool
sudo systemctl status numen-signer numen-pool --no-pager
```

Yönetim adresi http://127.0.0.1:20000/admin/ olarak ayarlanır. Yerel veya SSH tüneli üzerinden erişin. Portları dışarı açmadan önce TLS, erişim kuralları ve listenHost değerini kontrol edin. Örnek Stratum ayarları yalnızca yerel makineyi dinler.

## Ödemeler ve istatistikler

- Özel kurulumun varsayılan eşiği 1 NUMN, kontrol aralığı 10 dakika, işlem grubu üst sınırı 100 NUMN ve günlük imza limiti 1000 NUMN'dir. Bunlar işletmeci tercihleridir. DAILY_SIGN_LIMIT_NUMN değerini kapasitenize göre ayarlayın. Kurulumdan sonra imzalayıcı politikasını da eşleştirin.
- UTC gün sınırı kullanılır. İmzalanan tutar yayın başarısız olsa bile limitten düşer. Saklanan aynı imzayı tekrar yayınlamak yeni imza gerektirmez. /var/lib/numen-signer/daily.json dosyasını geri sarmayın. Yöntem değiştirirken günlük limit durumunu koruyun.
- /etc/numen-pool/config.numen.json içindeki numen.accounting.minerMinimums işletmecinin yönettiği bir nesnedir. Anahtar madencinin Numen adresi, değer atomik birimle yazılmış metindir. Örneğin 2 NUMN için "2000000000000000000" kullanın. Havuz minimumu ve grup üst sınırı içinde kalın.
- Ödül tutarı zincir olayından okunur. Desteklenen runtime numen-runtime, spec 10300 ve işlem sürümü 1'dir. Yeni bir runtime veya tanınmayan ödeme şemasında inceleme gerekir. API'de runtimeStatus ve payoutCallReady alanlarını ayrı ayrı kontrol edin.
- Stratum için numen.maxConnections 2048, maxPerIP 64 ve requestsPerSecond 10 gelir. NAT arkasında çok sayıda cihaz varsa IP sınırını gözden geçirin.
- 30 ve 90 günlük geçmiş yeni birikmeye başlar. Kaydı bulunmayan eski aralıklar sıfır görünebilir. Tahmini günlük brüt kazanç son hız örneklerine dayanır ve kesinleşmiş bakiye değildir.

## Yedek ve geri yükleme

Sadece havuza ayrılmış, 127.0.0.1 üzerinde 6379 portunda çalışan, AOF kapalı, /var/lib/redis/dump.rdb kullanan Redis kurulumu desteklenir. Journal yolu /var/lib/numen-pool/shares.jsonl olmalıdır. age kimliğini ayrı güvenli bir cihazda üretin. Sunucuya yalnızca age1 ile başlayan alıcı açık anahtarını verin.

```bash
sudo bash scripts/setup-backup.sh /opt/numen-pool age1_ALICI_ACIK_ANAHTARI
sudo systemctl list-timers numen-backup.timer
```

İlk yedek çalışan havuzdan alınır. Sonrasında zamanlayıcı her gün 03.00 UTC'de çalışır. /var/backups/numen altındaki .tar.gz.age ve .hmac çiftlerini diğer bir makineye kopyalayın. Disk kullanımını izleyin. /etc/numen-backup/integrity.key, age özel kimliği, cüzdan kurtarma bilgileri ve yönetici bilgilerini ayrı güvenli ortamlarda yedekleyin. Arşivde yapılandırma bulunur. İmzalayıcı cüzdanı ve günlük imza sayacı dahil edilmez. Redis ve muhasebe farklı anlarda kaydedilir. Pay günlüğü ve muhasebe kanıtları esas alınır. Eski backup-numen.py yalnızca şifresiz çevrimdışı dışa aktarma içindir.

Aşağıdaki işlem duruş gerektirir ve ayrılmış Redis'in tamamını değiştirir. Önce izole kopyada deneyin. Aynı kurulum yolu, ağ, cüzdan, bütünlük anahtarı ve mevcut yapılandırma gerekir.

```bash
sudo bash scripts/restore.sh /opt/numen-pool /tam/yol/yedek.tar.gz.age /tam/yol/age-kimligi
```

RESTORE onayından önce doğrulamalar yapılır. Önceki kayıtların kurtarma dizini ekrana yazılır. Havuz kapalı kalır. Yedek tarihinden sonraki paylar arşivden geri gelmez. Eksik günlükleri ve dış transferleri inceleyin. Tekrar başlatıldığında restore-payment-hold ödemeleri engeller. Mutabakatın kilidi otomatik kaldırabilmesi için cüzdan yalnızca bu havuza ait olmalı, hesap hiç sıfırlanmamış olmalı ve tüm işlem sıra numaraları doğrulanmalıdır. Yalnızca bu koşulları doğruladıysanız numen-pool systemd servisinin [Service] bölümüne Environment=NUMEN_RESTORE_DEDICATED_WALLET=1 ekleyip daemon-reload sonrası başlatın. Mutabakat bitince bu geçici beyanı kaldırın. Kilit dosyasını elle silmeyin.

## İzleme

deploy/monitor.example.json dosyasını depo dışında izinleri 0600 olan bir dosyaya kopyalayın. watch dizisine wallet ve rig alanları olan nesneler ekleyebilirsiniz. Telegram için telegram nesnesinde token ve chat, SMTP TLS için email nesnesinde host, port, user, password, from ve to alanlarını doldurun. Boş kanallar kapalı kalır. Varsayılan olarak art arda üç örnekten sonra alarm gönderilir.

```bash
sudo bash scripts/install-monitor.sh /ozel/dizin/monitor.json
curl -fsS http://127.0.0.1:9216/metrics
```

Prometheus ve Grafana için deploy/prometheus.yml ile deploy/grafana.json örneklerini kullanın. İzleyici cüzdan anahtarına erişmez. Mesaj iletimi, systemd servislerinin gerçek sunucuda çalışması ve canlı zincir ödemeleri ayrıca doğrulanmalıdır.
