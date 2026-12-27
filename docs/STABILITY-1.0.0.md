# Numen Pool v1.0.0 — Stability preview

## Değişiklikler

Bu paket fixed-payment-cycles sürümünü temel alır. SOLO/POOL hesaplama ve ödeme
döngüleri, dashboard, admin, signer güvenlik sınırları, journal ve Redis verileri
korunmuştur. Ödemeye ilişkin değişiklik yalnızca logların açıklanmasıdır.

- RPC geçici olarak güvenilir iş sağlayamadığında açık TCP oturumları artık
  sunucu tarafından topluca kesilmez. Yeni iş yayınlanmaz; motor doğrulanabilir
  iş alana kadar önceki iş başvuruları nötr hata ile reddedilir. Eski chain-head
  işlerine ödül veya ban cezası verilmez. Normal bağlantı zaman aşımı, flood
  sınırları, TLS ve ban kontrolleri yürürlüktedir; uzun kesintide veya madenci
  kendi bağlantısını kapatırsa yeniden bağlantı gerekebilir.
- Node geri gelince aynı socket üzerinde geçerli mining.notify iş paketi
  yayınlanır. Yeni girişler de normal kimlik/abonelik kontrollerini geçtikten
  sonra işin geri gelmesini bekleyebilir.
- VarDiff örnekleme penceresi kesintiden sonra yeniden başlar; kesinti süresi
  düşük hashrate olarak yorumlanmaz. Geçerli atanmış zorluk ve halihazırda
  hesaplanmış sonraki hedef korunur. Önceki template hedefleri değiştirilmez.
- Gerçek kısa yeniden bağlantılarda son geçerli share ile kanıtlanmış güncel
  zorluk için 5 dakikalık, en fazla 10.000 girişlik RAM önbelleği kullanılır.
  Worker, kaynak IP, port, SOLO/POOL ve port VarDiff ayarları eşleşmelidir.
  Yeni bağlantı yine yeni extranonce ve yeni iş atamaları alır. Cache bir
  muhasebe/verifikasyon kaynağı değildir; yeniden başlatmada temizlenir.
- Rutin yeni iş/başarılı share/VarDiff/stale-share logları DEBUG seviyesinde.
  Doğrulayıcının kullanılamaması için 30 saniyede en fazla bir WARN;
  node kesintisi, geri dönüş, gerçek invalid share, ödeme ve hata kayıtları
  görünür kalır. SSE, Redis sayaçları ve dayanıklı share journal değişmez.
- Ödül kaydı mod, brüt ödül, komisyon ve hak sahibi sayısını gösterir. Ödeme
  gönderimi logu mod, alıcı sayısı ve toplam atomik miktarı içerir. Ödeme
  ancak zincir makbuzu doğrulandıktan sonra finalized olarak kaydedilir.

## Bu paket için çalıştırılmış testler

Go 1.24.1:
- go vet ./...
- go test -count=1 ./...
- go test -race -count=1 ./... (TCP load ve kanonik muhasebe testi de açık)
- go build -buildvcs=false ./...
- Gerçek TCP loopback ve kanonik PoScan doğrulaması: offline share reddi,
  yeni chain head sonrası eski share reddi, aynı oturumda yeni share kabulü,
  Redis uyumlu sayaçlarda yalnızca iki geçerli share ve bir duplicate.
- 8 oturum, 3 tur, 192 kanonik geçerli share, 24 duplicate reddi; dayanıklı
  journal ve izole miniredis uyumlu sayaçlar eşleşti.
- SOLO keşif+600 saniye, POOL süreç başlangıcına göre 600 saniyelik döngüler,
  boş POOL döngüsü, çok bloklu dağıtım, aynı cüzdanda iki modun ayrı
  kalması, geç finality ve yeniden başlatma testleri geçti.
- 100 / 500 / 1000 eşzamanlı gerçek TCP bağlantısında 5'er 500 ms kesinti,
  8.000 nötr ret ve 8.000 iyileşme sonrası başarılı test submit. Bağlantılar
  korunmuş, her grup sonunda tüm test bağlantıları serbest bırakılmıştır.
  Send/notify gecikmeleri yalnızca bu loopback ortamı için ölçüldü.
- Entegre soak döngüsü 10 oturumla 2 saniyelik kısa smoke testini geçti.

Kanonik Rust verifier daha önce derlenen ve Rust kaynak ağacı bu paketle
birebir aynı olan binary ile kullanılmıştır. Bu ortamda yeni Rust derlemesi,
gerçek Redis sunucu testi veya canlı zincir ödeme testi yapılmadı. Yük
testinde 100–1000 bağlantı için veri doğrulaması simüle edildi; bu rakam
1000 gerçek GPU'nun üretim yükünün ölçümü değildir. 24/48 saat soak testi
henüz tamamlanmadı. Üretim donanımında yapılmalıdır.

## Operatör testleri

Önceki sürümün bütün özel ayarlarını, encrypted signer dosyasını, journal,
payout ledger ve Redis verisini saklayın. İki sürümü aynı anda çalıştırmayın.
Güncellemede setup ile cüzdan/muhasebe sıfırlamayın. README ve VERSION-1.0.0
dosyasındaki güvenli yükseltme adımlarını izleyin.

Kısa bağlantı yük testi (wallet, signer ve gerçek node gerekmez):
```bash
NUMEN_LOAD_SIZES=100,500,1000 NUMEN_LOAD_ROUNDS=5 bash scripts/load-test.sh
```

24 veya 48 saat boyunca 1000 loopback oturumunda kesinti/geri dönüş testi:
```bash
NUMEN_LOAD_SIZES=1000 bash scripts/stability-soak.sh 24
# Ya da farklı bir zamanda 48 saat:
NUMEN_LOAD_SIZES=1000 bash scripts/stability-soak.sh 48
```

Bu test, her 30 saniyede bir 500 ms kesinti simüle eder. Sonuçlar
test-results altında zaman damgalı dosyaya yazılır. Gerçek madencilik
veya transfer yapmaz. Ortamda CPU/RAM ve fd limitleri yeterli olmalıdır.
Ayrıca kanonik verifier + izole gerçek Redis muhasebe yük testi:
```bash
bash scripts/accounting-load.sh
NUMEN_ACCOUNTING_SECONDS=86400 bash scripts/accounting-load.sh soak
```
Bu test için redis-server, redis-cli ve derlenmiş verifier gereklidir.
Gerçek mainnet üzerinde küçük ve kontrollü ekip ile ayrı SOLO/POOL
ödeme makbuzlarını ve nihai tutarları karşılaştırmadan halka açılmamalıdır.
Önceki signer güvenlik/release kapıları bu paketle kaldırılmamıştır.
