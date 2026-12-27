# Numen Pool — v0.7.0 (kapalı test / beta)

MIT lisanslı [Not-Only-Mining-Pool](https://github.com/mining-pool/not-only-mining-pool)
Go altyapısı üzerine Numen Proof of Scan desteği. Upstream kaynak ve lisanslar
korunur.

**Önemli:** Bu paket gerçek NUMN transferi yapabilecek kod içerir, fakat yeni
kurulum ve yükseltmede otomatik ödeme **kapalıdır**. Ana ağ üzerinde gerçek
ödeme, blok bulma → ödül muhasebesi → ödeme döngüsü ve uzun süreli çok madencili
test henüz yapılmamıştır. Dış madenci kabul etmeyin; aşağıdaki test aşamasında
mevcut ödül adresinizi ve journal'ınızı değiştirmeyin.

## v0.7.0 — Entegrasyonlar

- Birlikte çalışan, farklı portlara bağlı POOL ve SOLO. Önerilen portlar
  **3032 POOL**, **3033 SOLO**. Her port için integer VarDiff devam eder.
  Paylar ve blok adayları değişmez politika etiketi taşır; SOLO payları
  POOL ödül penceresine girmez. v0.6 politika dosyası korunur, diğer moda
  ayrı politika kaydedilir. Tek port eski modu korur. v0.5 etiketsiz
  geçmiş payları ödeme hakkı olarak otomatik dönüştürülmez.
- Gerçekleşen yerel işlem ücretleri: aynı extrinsic içindeki
  TransactionPayment.TransactionFeePaid ve madenciye Balances.Deposit
  olayları eşleştirilirse, kaynak runtime 10300'ün madenciye düşen
  %20 native fee + tip kuralına uyan **gerçek yatırılmış miktar** eklenir.
  Belirsiz, eşleşmeyen, kendi işlemi ve EVM ücretleri dışarıda kalır;
  inceleme sayacı gösterilir. v0.6'nın daha önce kesin kaydedilen blok
  gelirleri değiştirilmez. Bu, tüm ücret gelirinin muhasebeleştirildiği
  anlamına gelmez.
- NUMN'nin 18 basamaklı tutarlarında tam sayı, komisyon, alacak,
  ayrılmış ödeme, kesinleşmiş ödeme ve kalan harcanmamış alacak.
  Havuz ödül adresine ait pay ayrı gösterilir; aynı adrese tekrar gönderilmez.
- Ayrı Ed25519 ödeme imzalayıcısı; AES-GCM ile şifreli anahtar, scrypt,
  terminalde parola girişi, özel Unix socket. Pool sürecine seed konulmaz.
  İmzalayıcı yalnızca belirtilen chain genesis, kendi adresi ve üst tutar
  sınırı için native Utility.batch_all içinde transfer_keep_alive imzalar.
  Bu yerel süreç ayrımıdır, aynı OS kullanıcısına karşı güvenlik sınırı değildir.
- Nonce, finalized/best runtime ve metadata, serbest bakiye, cüzdan rezervi,
  işlem ücreti tavanı, payment_queryInfo ve system_dryRun kontrolü.
  64 blok mortal extrinsic, sınırlı alıcı sayısı, sıfır tip.
  Runtime spec 10300 / transactionVersion 1 dışında ödeme durur.
  RPC method'ları yoksa veya dry-run başarılı değilse gönderim yapılmaz.
- İmzalanan işlem dosyası atomik ve kalıcı kaydedilmeden gönderilmez.
  Aynı anda en fazla bir çözülmemiş batch. RPC timeout veya yanıt kaybında
  aynı imzalı işlem izlenir; yeni nonce ile tekrar ödeme oluşturulmaz.
  GRANDPA kesinleşmesi, tam işlem hash'i ve aynı extrinsic index'inde
  ExtrinsicSuccess + BatchCompleted + alıcı/tutar Transfer olayları
  eşleşmeden borçtan düşülmez. Tam taranmış mortal süre dolumu ve
  değişmemiş finalized nonce dışında rezerv otomatik kaldırılmaz.
  Kesinleşmiş fakat başarısız/belirsiz işlem incelemeye alınır.
  Sağlam zincir kanıtı bulunmadan journal'ı elle değiştirmeyin.
- Web paneli TR/EN; POOL/SOLO portları, gerçek muhasebe, ödeme durumu,
  ücretler, ayrılan tutar ve cüzdana ait son kesinleşen ödeme kayıtları.
  API salt okunur, özel anahtar veya imzalı işlem yayınlamaz.

## Mevcut yerel kurulumu yükseltin

Windows İndirilenler klasöründeki ZIP'i Ubuntu ev dizinine açın.
Önce eski havuzu Ctrl+C ile durdurun (Desktop Miner node açık kalsın).
Mevcut journal ve yan dizinlerinin, Redis'in tutarlı yedeğini alın.

```bash
cd ~/numen-pool-v0.7.0
bash scripts/build-numen.sh
python3 scripts/upgrade-numen-config.py ../numen-pool-v0.6.0/config.numen.json
./bin/numen-pool -c config.numen.json
```

v0.6 mevcut değilse v0.5 config yolunu kullanın. Helper mevcut yeni config'i
üzerine yazmaz. Node RPC, genesis, ödül adresi, Redis ve kalıcı journal
korunur. Eski config ayrı dosya olarak kalır; yerel test listener'ları
127.0.0.1'de kalır. Eski sürümü aynı journal ile eşzamanlı çalıştırmayın.
Yükseltme sonrası **ödemeleri etkinleştirmeyin**.

Numen Desktop Miner'da Multi-Remote Solo + Pool, node senkronize,
GPU %100 Pool. Sırayla `stratum+tcp://127.0.0.1:3032` ve
`stratum+tcp://127.0.0.1:3033` ile test edin. Panel:
http://127.0.0.1:20000/

```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/accounting" | ConvertTo-Json -Depth 10
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/config/ports" | ConvertTo-Json -Depth 10
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/blocks" | ConvertTo-Json -Depth 10
```

Beklenen: `mode: mixed`, portlarda `rewardMode: pool/solo`,
`autoPaymentEnabled:false`, `payoutStatus:disabled` (önceden çözülmemiş
ödeme yoksa). `runtimeStatus:ready` yalnızca örnek ağ bloğunun ödül
olayının doğrulandığını gösterir; `payoutCallReady:true` yalnızca metadata
çağrı şemasını doğrular (imza veya gerçek transfer testi değildir).
`sampleNativeFeeAtomic` ve `sampleFeeReview` örnek ağ bloğuna aittir,
havuz kazancı değildir. Havuzun gerçek blokları kesinleşmeden gelir sıfırdır.

## İmzalayıcı ve ödeme testi (sonraki aşama; testnet)

Bu aşama için **ayrı bir testnet cüzdanı ve ayrı veri dizini/Redis
coin namespace'i** kullanın. Dahil edilen signer yalnızca Ed25519
yeni cüzdan üretir; mevcut Sr25519 cüzdanını içe aktarmaz. Ödül
adresinin signer'ın adresiyle ve node'un --miner adresiyle aynı
olması gerekir. Ödül adresine ve genesis'e bağlı eski journal'ı
yeniden kullanmayın. Ana ağda ödeme açmadan önce mevcut adres için uygun
signer/migrasyon planı oluşturulmalıdır. Seed veya parolayı paylaşmayın.
İmzalama anahtarının benzersiz, şifreli yedeğini saklayın.

İmzalayıcı programının yardım bilgileri:
```bash
./bin/numen-payout-signer
```
Ödeme için `numen.payouts.enabled`, `confirmGenesis`, `signerSocket`,
`maxBatchRecipients`, `maxBatchAtomic`, `maxFeeAtomic`,
`reserveAtomic`, `intervalSeconds` alanları bulunur. Örnek config
kapalıdır; legacy `disablePayment:true` korunmalıdır. Gerçek testnet
ödeme aktivasyonu ayrı adımda yapılmalıdır. Ödeme RPC'si yalnızca loopback
olmalı ve herkese açık unsafe RPC açılmamalıdır. İmzalayıcı çalışmıyorsa,
zincir sürümü değişirse veya kanıt eksikse transfer gönderilmez.

Tam journal + blocks + evidence + accounting + payouts verilerini
birlikte, süreç durmuşken yedekleyin. Eski yedeği geri yüklerken
ödemeleri kesinlikle kapatın ve zincir geçmişini yeniden doğrulamadan
ödeme başlatmayın. İmzalayıcı sadece özel, yetkili kullanıcı için
çalıştırılmalıdır; güvenilmeyen cüzdan işlemleri aynı hesaptan yapılmamalıdır.

## Test kapsamı

Rust canonical PoScan golden vectors; Go engine, Stratum, pool, storage,
API; imzalı extrinsic oluşturma ve doğrulama; ayrı politika penceresi;
native fee ve transfer event fixture'ları; RPC yanıtı kaybı ve restart
sonrası tek ödeme kaydı; bozuk ödeme kanıtının reddi. Bu testler gerçek
Numen node'a transfer göndermez. Unix socket entegrasyonu WSL'de ayrıca
test edilecektir. Tarayıcı paneli API fixture'ları ile kullanılabilir.

---

## Eski sürümlerin değişiklik günlüğü

Aşağıdaki bölümler geçmiş sürümleri tarif eder. Mevcut sürümün
kurulum ve ödeme talimatları için **v0.7.0** bölümünü izleyin.

## v0.6.0 — Birleşik muhasebe, POOL / SOLO ve VarDiff

### Canlı ödül testi ve muhasebe

- Arka planda son GRANDPA-finalized ağ bloğunun hash'i, PoScan yazarı ve
  parent runtime metadata'sı okunur. Gerçek `System.Events` çözülür.
  Bu **ağ örneği** hiçbir zaman havuza blok veya gelir olarak yazılmaz.
  `/api/accounting` çıktısında `runtimeStatus: ready`, `runtimeSpecVersion`,
  `metadataVersion`, `sampleHeight` ve `sampleRewardAtomic` gösterilir.
  Başka runtime/metadata veya beklenmedik olay olduğunda `review` döner.
- Çözümleyici, kaynakları incelenen **numen-runtime spec 10300,
  transactionVersion 1** ve portable SCALE metadata v14/v15 için yazıldı.
  Sabit event indeksi kullanmaz. `Balances.Deposit` olayında
  Finalization fazındaki gerçek PoScan yazarı ve miktar eşleşmelidir.
  40 NUMN brüt başlangıç ödülünün yarısı, 12.500.000 blok halving
  kuralı ile yalnızca doğrulama için karşılaştırılır. **Olay mevcut
  değilse formülden alacak üretilmez.** İşlem ücretleri ve tipler,
  validator ödülü ve yakım bu sürümün hesaplamasına dahil değildir.
- Havuzun kendi tamamen kesinleşmiş adayının hash, aday kimliği,
  parent runtime metadata hash'i, olay ve havuz ödül adresi eşleşmeden
  kayıt oluşturulmaz. Belirsiz veya desteklenmeyen bloklar incelemede kalır.
  Önceki sürüm adaylarının ham kanıtları korunur, politika etiketi
  olmayan eski paylar otomatik olarak geriye dönük alacak oluşturmaz.
- 18 basamaklı NUMN, zincirin atomik birimlerinde Go big.Int ile
  hesaplanır. Redis'in float istatistikleri para muhasebesinde kullanılmaz.
  Her blok değişmez ayrı dosyaya yazılır. Yeniden başlatmada kayıt ve
  kaynak kanıtı kontrol edilerek bir kez yüklenir. Fee ve madenci payları
  toplamı gerçek ödüle eşit olmak zorundadır. Yuvarlama artığı
  deterministik en büyük kalan yöntemine göre dağıtılır.
- POOL: başlangıç varsayılanı son ağ zorluğunun 2 katı kadar **atanmış
  pay zorluğu** ağırlığıdır. Pencere bloğu bulan kabul edilmiş payda
  kapanır. En eski pay gerekirse kesirli **iş ağırlığı** olarak alınır;
  dolmamış ilk pencere için mevcut geçerli ağırlıklar kullanılır.
  SOLO: yalnızca bloğu bulan madencinin cüzdanına atfedilir.
  Bir süreç / journal bir dağıtım politikasına bağlıdır; aynı port
  üzerinden kullanıcı başına SOLO/POOL seçimi henüz desteklenmez.
  Aynı journal ile dağıtım politikasını değiştirmeyin.
- Varsayılan komisyon %0, ödeme eşiği 1 NUMN. Bunlar test varsayımlarıdır.
  `numen.accounting` alanı ilk çalıştırmadan önce ayarlanabilir:
  `mode: "pool" | "solo"`, `feeBps: 0` (100 bps = %1),
  `poolMultiplier: 2`, `minimumPayoutAtomic: "1000000000000000000"`.
  Ödeme eşiği değişebilir; dağıtım politikası ilk açılıştan sonra kilitlenir.
- `journal.accounting/policy.json` ve `rewards/block-*.json` kalıcıdır.
  `payout-preview.json` yerel operatör dosyası, yalnızca eşiği geçen
  bakiyelerin deterministik **ödeme önizlemesidir**, imzalanacak işlem değildir.
  Hiçbir private key istenmez; transfer oluşturan API yoktur.
  `paidAtomic=0` ve `autoPaymentEnabled=false` olarak kalır.
  Tüm journal, blocks, evidence ve accounting dizinlerini birlikte yedekleyin.
- `GET /api/accounting`: toplam ödül, komisyon, ayrılan tutar, eşik
  ve runtime örneği. `GET /api/accounting/miner/{SS58}`: sadece o
  cüzdanın önizleme bakiyesi. Blok API'sine ödül ve muhasebe durumu
  eklendi. Dashboard'da Ödüller ve cüzdan bazlı bakiyeler TR/EN.
  Toplu ödeme planı API'den yayınlanmaz.

### VarDiff

- Numen Stratum oturumlarında yeni iş kimliğine **atanan tam sayı hedef**
  kaydedilir. Yeni zorluk ancak yeni template üzerinde uygulanır.
  Eski işin geçerli payı eski hedefiyle doğrulanır ve aynı ağırlıkla
  Redis ile journal'a işlenir. Önceki zorluk için kör tolerans kullanılmaz.
- Varsayılan yeni port: başlangıç 131072, min 65536, max 16777216,
  hedef pay aralığı 5 saniye, retarget 30 saniye, varyans 0.30.
  Her adım en fazla iki kat / yarı; ağ difficulty üstüne çıkmaz.
  Çok yavaş ya da boşta kalan madenci için aşağıya retarget de desteklenir.
  `varDiff: null` ile sabit zorluk çalışmaya devam eder.
  Upgrade helper uygun eski sabit portlarda VarDiff'i açar.
- Numen miner'ın TCP mesajları ve aynı preHash'i eşleyen job book yapısı
  korunur. Gerçek Desktop Miner/GPU ile retarget testi henüz yapılmadı.

### v0.5.0'dan yükseltme

Eski çalışan havuzu Ctrl+C ile durdurun. ZIP'i açtıktan sonra Ubuntu'da:

```bash
cd ~/numen-pool-v0.6.0
bash scripts/build-numen.sh
python3 scripts/upgrade-numen-config.py ../numen-pool-v0.5.0/config.numen.json
./bin/numen-pool -c config.numen.json
```

Helper mevcut yeni config'i üzerine yazmaz, node/ödül adresi/journal/Redis
ayarlarını korur. Yeni verifier yolunu düzenler ve önerilen VarDiff'i
ekler. Eski journal ve zincir verisini silmeyin. Desktop Miner'da
Multi-Remote Solo + Pool modunda senkronize node açık, GPU %100 Pool.

```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/accounting" | ConvertTo-Json -Depth 10
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/blocks" | ConvertTo-Json -Depth 10
```

`runtimeStatus: ready` görmek ilk kontrol; `sampleRewardAtomic` örnek
ağ bloğudur, havuz ödülü değildir. `accountedBlocks: 0` normaldir.
Gerçek havuz bloğu kesinleştikten sonra `rewardAtomic`,
`accountedBlocks` ve madenci önizlemelerinin zincirle uyumunu
doğrulayın. `review` olursa node runtime/metadata ve logları inceleyin.
Otomatik transferi açmayı denemeyin.

### Test kapsamı ve sınırlar

- Synthetic portable metadata ve RPC ile gerçek event yapısının çözümü,
  yanlış miktar/yanlış runtime/yanlış madenci/tekrar/truncated kayıt reddi;
  gerçek verifier ile eski ve yeni iş hedefi kontrolleri; POOL pencere
  sınırı, SOLO, atomic yuvarlama, yeniden başlatma, komisyon,
  yalnız okuma API, payout-preview ve statik panel.
- Canlı node üzerinden ödül çözümleme, gerçek blok ve Desktop Miner
  VarDiff davranışı kullanıcının WSL ortamında henüz doğrulanacak.
- Otomatik imzalama/transfer, finalized transfer receipt ve çift ödeme
  önleme **canlı ödeme için hazır değildir**. Bu sürümden çıkan önizleme
  gerçek ödeme emri olarak kullanılmamalıdır. İşlem ücreti gelirleri dahil
  edilmediği için bütün gerçek ödül dağıtımı tamamlanmış sayılmaz.
- Tek süreç ve dosya tabanlı beta muhasebe. POOL tarama sınırı 1 GiB
  share journal ve 1 milyon aktif pencere payı; aşılırsa inceleme, kayıt yok.
  Büyük havuzlar için indeksleme, arşivleme/yedek, kaynak sınırı, ayrı
  güvenli imzalayıcı ve yük testleri gereklidir.

## v0.5.0 — Blok bulma ve zincir kesinliği

- Gerçek ağ zorluğuna ulaşan canonical PoScan payı, node'a gönderilmeden
  önce kalıcı aday günlüğüne kaydedilir. RPC yanıtı kaybolsa bile aday takip
  edilir; otomatik olarak tekrar submit edilmez.
- Node'un submit yanıtı ödül veya zincir onayı değildir. SCALE başlığı,
  Blake2b-256 hash, parent, preHash, PoScan seal ve miner kimliği kontrol edilir.
  Ana zincir ile eşleşen blok canonical olur; GRANDPA finalized zincirinde de
  birebir eşleşirse finalized olur. Kesinleşmeden önce reorg ile pending
  durumuna dönebilir. İlgili yükseklik kesinleşip aday eşleşmezse not_canonical.
- `GET /api/blocks` ve paneldeki Bloklar bölümü salt okunurdur. `chainReady`
  node başlıklarının uyumlu biçimde okunup doğrulandığını gösterir; henüz aday
  yokken de test edilir. `candidates`, `pending`, `canonical`, `finalized`,
  `notCanonical` sayaçları, en son 100 aday ve node yanıtı ayrıdır.
  RPC hatasında önceki zincir kayıtları korunur ve takip durumu degraded olur.
  Madenciliği engellemeden arka planda yaklaşık 15 saniyede bir (aday varsa
  5 saniyede bir; RPC süreleri hariç) kontrol edilir.
- Mevcut `numen.journal` yoluna eklenen `.blocks.jsonl` aday günlüğü
  yeniden başlatmalarda korunur. Önceki sürümün geçerli aday kayıtları bir kez
  içe alınır; mevcut share günlüğü ve Redis verisi silinmemelidir.
  Aynı günlükle ikinci havuz sürecini çalıştırmayın.
- Kesinleşmiş blok için ham System.Events, parent runtime metadata ve runtime
  sürümü `numen.journal` yoluna eklenen `.evidence/` dizinine yazılır.
  `rewardEvidence: captured` yalnızca bu ham kanıtların kaydedildiğini belirtir.
  Runtime event decoding, gerçek ödül hesabı, dağıtım ve bakiye yazımı henüz yoktur.
  Bu dosyaları yedekleyin; arşivlenmiş state RPC'de bulunamazsa kanıt pending
  kalabilir. Disk kullanımı ve log büyümesi üretim öncesinde planlanmalıdır.
- Testler: hash vektörleri, gerçek canonical verifier ile sahte node RPC,
  yanıt kaybı, reorg, kesinleşme, zincir dışı aday, yeniden başlatma, önceki
  günlükten geçiş ve kanıt dosyaları. Gerçek mainnet kesinleşmiş blok henüz
  uçtan uca görülmedi. Otomatik ödemeler ve VarDiff kapalıdır.

### Yerel canlı test

Windows Desktop Miner'da Multi-Remote / Solo + Pool modunda node'u açık
ve senkronize tutun. RTX 4060'ı %100 Pool'a yönlendirin. Havuz adresi
`stratum+tcp://127.0.0.1:3032`. Havuz eski örnek config ile çalışıyorsa
ödül adresini, journal yolunu ve Redis'i koruyun; verifier yolunu yeni sürüme
çevirin. Aynı anda iki havuz çalıştırmayın.

```bash
curl http://127.0.0.1:20000/api/blocks
```

PowerShell:
```powershell
Invoke-RestMethod -Uri "http://127.0.0.1:20000/api/blocks" | ConvertTo-Json -Depth 10
```

İlk hedef: `chainReady: true` ve güncellenen best/finalized yükseklikler.
Aday sayısının sıfır olması normaldir; normal share blok değildir.
Gerçek ağ zorluğunu karşılayan bir aday bulunursa zincir onayı ve hash'i
panelde takip edin, ardından explorer ile doğrulayın. Testi hızlandırmak için
mainnet ağ zorluğunu değiştirmeyin veya sahte ödül yazmayın.

## v0.4.1 — Numen logosu

- Kullanıcının gönderdiği orijinal Numen WebP logosu, baytları değiştirilmeden
  panel başlığına ve favicon olarak tarayıcı sekmesine yerleştirildi.
- Madencilik, API, istatistikler ve ödeme davranışı değişmedi.

## v0.4.0 — Canlı web paneli

Havuzu önceki sürümde olduğu gibi derleyip çalıştırın. Tarayıcıdan
**http://127.0.0.1:20000/dashboard/** adresini açın (varsayılan API portu).
HTML, CSS ve JavaScript Go binary içine gömülür; ayrı Node.js, npm, Nginx,
CORS ayarı veya ikinci web sunucusu gerekmez. Orijinal JSON API adresleri korunur.

- Türkçe / İngilizce, mobil uyumlu, salt okunur web arayüzü. Havuz, ağ, share
  ve aktif oturum istatistikleri aynı origin üzerinden canlı okunur (5 saniye).
- 1/6/24 saat geçmişi gerçek Redis pay serisinden hesaplanır. Her aralık 60
  tamamlanmış kovadan oluşur (1/6/24 dakika); henüz tamamlanmayan son dakika
  grafiğe girmez. Pay olmayan kovalar 0 gösterir; eski veriler Redis'te duruyorsa
  yükseltme sonrasında da görünür. API:
  `GET /api/pool/history?window=1h` (1h, 6h veya 24h). Veriler dakika
  sonuna kadar cache'lenir. Beta grafiği tek istek başına 250.000 pay örneği
  üst sınırına sahiptir; sınır aşılırsa eksik grafik yerine açık hata gösterir.
  Büyük havuzlarda önceden toplanan istatistik kovaları ve yük testi gerekir.
- Cüzdanla madenci sorgusu, 1/5/10 dakika worker hızları ve bağlantı durumu.
  `/api/miner/{miner}` üzerindeki `activeRigs` yalnızca sorgulanan adrese ait
  yetkilendirilmiş bağlantıları gösterir. Worker tablosu sayfa başına 10 kayıt.
  Global madenci/worker listesi public API'den açılmaz.
- Zorluk ve Stratum portu mevcut public config'ten okunur. Gösterilen bağlantı
  adresi panelin tarayıcıdaki host adını kullanır (yerel beta için localhost).
  Ödeme ve yönetim işlemleri panelden gerçekleştirilemez.
- Redis hatası durumunda istatistik API'si 503 döndürür; arayüz son değerlerin
  güncelliği konusunda uyarı gösterir. Gizli RPC/journal/şifre bilgileri açılmaz.
- API ve Stratum bind adresleri değişmemiştir. Sadece yerel, size ait cihazlarda
  test edin; ana ağ ödül muhasebesi ve ödemeler hazır değildir.

v0.4.0 → v0.5.0 tarihsel güncelleme örneği (v0.6.0 için yukarıdaki helper kullanılmalıdır):
```bash
cd ~/numen-pool-v0.5.0
bash scripts/build-numen.sh
if [ -f ../numen-pool-v0.4.1/config.numen.json ]; then
  cp ../numen-pool-v0.4.1/config.numen.json .
else
  cp ../numen-pool-v0.4.0/config.numen.json .
fi
sed -i -E 's|numen-pool-v0\.[1234]\.[01]/bin|numen-pool-v0.5.0/bin|g' config.numen.json
./bin/numen-pool -c config.numen.json
```

## v0.3.0 — Havuz ve ağ istatistikleri

- Havuz, madenci ve rig API'lerinde 5 ve 10 dakikalık çalışma hızı pencereleri
  eklendi; önceki 1 dakika, 30 dakika, 1/6/24 saat alanları korundu. Tahmin,
  yalnızca kabul edilen payların atanan zorluğunun pencere süresine bölünmesidir.
  Yeni çalışmaya başlandığında uzun pencere dolana kadar düşük görünmesi normaldir.
- `activeMinerCount`: yetkilendirilmiş açık oturumların benzersiz cüzdan sayısı.
  `activeWorkerCount`: benzersiz cüzdan/worker çiftleri;
  `activeConnectionCount`: yetkilendirilmiş açık bağlantı sayısı.
  `minerCount` ise geriye uyumluluk için tarihsel Redis indeksidir.
- `shareStats`: toplam kabul (`accepted`), geçersiz (`rejected`), eski iş
  (`stale`), node/doğrulayıcı kullanılamıyor (`unavailable`).
  Yüzdeler bütün kayıtlı sonuçlar üzerinden hesaplanır:
  kabul = accepted / total; ret = (rejected + stale + unavailable) / total.
  Sonuç yoksa yüzdeler null olur. Stale/unavailable iş karşılığı veya ban cezası
  üretmez. Yetkisiz gönderimler ve protokol hataları bu istatistiğe dahil değildir.
- `shareStats10min`: son 10 dakikanın sonuçları, yalnızca v0.3'ten beri kaydedilen
  olaylardan oluşur. Eski Redis toplamları korunur; önceki sürümlerde kayıt
  edilmeyen stale/unavailable sonuçları geriye dönük hesaplanamaz.
- `network` ve yeni `/api/network`: Numen node'undan finalized yükseklik,
  32 byte little-endian zorluk (tam ondalık **string**), son en fazla 100
  finalized blok aralığında ortalama blok süresi (saniye) ve tahmini ağ hashrate
  (H/s = zorluk / ortalama süre). `updatedAt` Unix saniyesidir. 15 saniyelik
  arka plan örnekleme (RPC süresine ek olarak) madencilikten bağımsızdır.
  `status`: available, stale (son geçerli ölçüm), unavailable (henüz ölçüm yok).
  RPC hata verirse geçerli son değerler korunur ve stale olarak işaretlenir.
  Bu tahmin Web Miner'daki aynı zincir verisi formülünü kullanır.
- API, Redis, aktif worker sayımı, mock RPC ve eski veri davranışı testleri eklendi.
  Canlı node üzerinde yeni ağ API'si henüz doğrulanmadı.
- Ödeme sistemi ve public pool açma koşulları değişmedi. Eski config, Redis
  ve journal korunabilir; verifier yolu yeni dizine yönlendirilmelidir.

## v0.2.0 — RPC ve iş yönetimi düzeltmesi

Gerçek Windows/WSL testinde node RPC timeout sonrasında `job not found` hataları
ve 92/100 geçersiz pay nedeniyle otomatik bağlantı kesilmesi görüldü.
- RPC zaman aşımında madenci bağlantısı ban olmadan kesilir. Yeni iş yoksa login reddedilir.
- RPC geri geldiğinde madenci tekrar bağlanabilir; hata logları her 10 saniyede tekrarlanır.
- HTTP polling için bağlantı yeniden kullanımı kapatıldı. Bu, Windows/WSL'deki olası eski
  bağlantı sorunlarını azaltmayı amaçlar; Desktop Miner node'u durduruyorsa bu paket node'u
  kendiliğinden başlatamaz.
- Aynı başa ait daha eski işlere ait geçerli paylar canonical replay ile doğrulanır.
  Ağ başı değişince eski işler reddedilir, fakat ban hesabına katılmaz.
- Work unavailable ve stale hataları Redis invalid/ban sayaçlarına yazılmaz, hiçbir pay
  bu hatalar için ödüllendirilmez.
- Yeni paket önceki config'inizle uyumludur. Verifier yolunu yeni dizine yönlendirin.
  Eski journal ve Redis verisini silmeniz gerekmez.

## Neler çalışıyor?

- NOMP Stratum TCP/TLS, ban sistemi, Redis istatistikleri ve HTTP API.
- Numen miner v1 Stratum wire biçimi: 8-byte extranonce, integer zorluk, `mining.notify [jobId, preHash, clean]`,
  `mining.submit [wallet.worker, jobId, nonceBE, work]`.
- SS58 prefix 14240 ve checksum kontrolü. Login kimliği bağlantı boyunca değiştirilemez.
- Numen RPC: `chain_getBlockHash` ve `mining_getTask`; polling 500 ms (istek gecikmesi eklenir).
  `mining_submitSeal [preHash, SCALE(nonce) || work]` sadece gerçek ağ hedefini sağlayan paylar için.
- `poscan-v1` protokolü, genesis ve node'un ödül adresi kontrolü. RPC kesildiğinde pay
  kabulü durdurulur. Aynı zincir başına ait en fazla 32 iş saklanır; clean job sadece yeni başta veya RPC geri geldiğinde gönderilir. Eski başın işleri stale sayılır. RPC kesintisi veya stale işler ban cezası oluşturmaz.
- Her pay için zincirin orijinal Compute::work kodu ile canonical replay. İlk başlangıçta
  referans hash kontrolü; derleme scripti zincirin bütün 4 golden vektörünü test eder.
- Sahte work, düşük zorluk, hatalı nonce prefix, duplicate ve stale pay reddi.
- Payların ve aday blok sonuçlarının fsync'li JSONL günlüğü. `imported` node'un
  kabul ettiği adayı gösterir, GRANDPA finality anlamına gelmez. `unknown` sonuçları
  zincirden araştırılmalıdır.
- Varsayılan yerel bind, herkese açık RPC yok; eşzamanlı PoScan doğrulayıcı sayısı sınırlı.

## Derleme (Debian 13 / Linux x86_64)

Go 1.24.1+, Rust stable (edition 2024; test edilen 1.101.0), C derleyicisi,
Redis ve derleme bağımlılıklarını indirmek için internet erişimi gerekir.

```bash
sudo apt update
sudo apt install build-essential redis-server
sudo systemctl enable --now redis-server
bash scripts/build-numen.sh
```

Go ve Rust'ı resmi dağıtımlarından kurun (Debian paketinin sürümünü kontrol edin).
Kaynak paketinde platforma özel derleme çıktısı yoktur; script iki çalıştırılabilir dosya üretir.

## Kapalı test kurulumu

1. Ayrı, senkronize bir Numen node kullanın. Ödül adresi olarak test için kendi kontrolünüzde
   bir SS58 adresi seçin; node ile havuz config'indeki adres aynı olmalıdır. Validatörünüzün
   yapılandırmasına dokunmayın. Madencilik RPC'yi internete açmayın.
2. Node'u aynı makinede kendi zincir dosyanızla başlatın:
   `numen --chain mainnet-raw.json --miner YOUR_SS58_ADDRESS`.
   Bu örnek ana ağ zincir dosyası içindir. Testnet kullanacaksanız testnet zincir dosyasını,
   gerçek testnet genesis hash'ini ve coin.testnet=true alanını kullanın.
3. Redis'i loopback'te bırakın; AOF/persistence ve yedekleri yapılandırın. Beta için varsayılan
   Stratum ve API de sadece 127.0.0.1 üzerinde çalışır.

```bash
sudo install -d -m 0755 /opt/numen-pool/bin
sudo install -m 0755 bin/numen-pool bin/numen-poscan-verifier /opt/numen-pool/bin/
sudo install -d -m 0700 -o "$(id -un)" /var/lib/numen-pool
cp config.numen.example.json config.numen.json
# config.numen.json'da poolAddress.address alanını kendi ödül adresinizle değiştirin.
# nodeRpc, genesisHash, verifierWorkers ve madencilik portunu kontrol edin.
/opt/numen-pool/bin/numen-pool -c config.numen.json
```

İlk bağlantı testinde network difficulty 16384 altında ise örnek port zorluğunu düşürün.
Port zorluğu ağ zorluğunun üstündeyken iş gönderilmez. Diff pozitif tam sayı olmalıdır.
VarDiff v0.6.0 ile desteklenir; varDiff=null sabit zorluk modudur. Çok düşük diff DoS/CPU yükü oluşturur; diff=1 sadece
yerel sentetik testlerde kullanılmalıdır.

Aynı makinede madenci adresi: `stratum+tcp://127.0.0.1:3032`. Kullanıcı adı:
`YOUR_NUMEN_ADDRESS.rig1`, şifre: `x`. Uzak masaüstü testleri için SSH tüneli kullanın
veya yalnızca size ait test cihazlarıyla sınırlı ağda çalışın; public bind yapmayın.
Web Miner'ın mevcut gateway havuz allowlist'ine gerçek havuz adresinin ayrıca eklenmesi
gereklidir. Tarayıcı doğrudan TCP Stratum'a bağlanamaz.

```bash
curl http://127.0.0.1:20000/api/pool
curl http://127.0.0.1:20000/api/network
curl http://127.0.0.1:20000/api/config/ports
curl http://127.0.0.1:20000/api/miner/YOUR_NUMEN_ADDRESS
tail -f /var/lib/numen-pool/shares.jsonl
```

## Kaynak ve uyumluluk

- NOMP commit: `528ce507d9882db633281460de4e84a424cefc15`, MIT.
- Numen node commit: `8e64b5cf12987966e9e39bc16ee3a5f99ca41099`, MIT; runtime
  kaynak spec 10300; protokol poscan-v1. Verifier bu snapshot'taki obj-asteroid ve poscan
  kaynaklarını değiştirmeden içerir (workspace bağımlılık manifestleri uyarlanmıştır).
- spectral3d commit: `af77fd99dc8dce93adb4eb869b667a03bccfe78b`, MIT.
- Stratum uyumluluğu kullanıcının Numen Miner 1.0.0 ve Web Miner 1.0.0 kaynakları ile
  karşılaştırıldı; gerçek cihaz veya canlı mainnet uçtan uca testi yapılmadı.
- Upstream web portalı ayrı bir depoda bulunur; çekilen sürümde lisans dosyası
  olmadığından pakete dahil edilmedi.

## Test kapsamı ve sınırlamalar

- Rust: 4 golden hash vektörü, tekrarlanabilirlik.
- Go: SS58 checksum, endian dönüşümü, exact U256 hedef karşılaştırması, sahte / duplicate /
  yanlış worker / stale pay, gerçek canonical verifier, mock node submitSeal ile SCALE byte uyumu.
- TCP entegrasyon: subscribe, authorize, difficulty, notify, gerçek work submit, duplicate
  rejection, Redis uyumlu test sunucusunda valid/invalid counters; RPC outage + reconnect;
  aynı başta eski iş, yeni başta stale ve duplicate koruması. Upstream stratum ve
  pool paketlerinin mevcut testleri.
- Ağın gerçek node'u, TLS sertifikalı bağlantı, madenci GPU performansı, uzun süreli
  yük testi ve özel/çoklu port operasyonu henüz test edilmedi. v0.6.0 ödül muhasebesi sentetik metadata ile test edildi; canlı zincir verisi bekleniyor.
- DoS, disk dolması, journaling ve Redis hata senaryoları, kalıcı duplicate yönetimi,
  oturum/iş yeniden başlatma ve worker/rate limit sertleştirmesi public yayından önce gerekir.
- Sonraki aşama: gerçek testnet node ile end-to-end blok üretimi; ardından finalized
  canonical block hash/height ve gerçek miner ödülü event'lerinden izlenebilir ledger,
  18 decimal için kesin integer muhasebe, yeniden başlatmaya dayanıklı PROP/POOL/SOLO
  ve güvenli ayrı imzalayıcı. Ödemeler en son açılmalıdır.

### v0.8.0-beta.2 — accounting diagnostics

The accounting API now reports `runtimeProbeStage` and `payoutSchemaStatus` separately. The payout call layout probe runs independently of subsidy decoding; it is not authorization to pay. Local logs report the payout schema error and distinguish a missing/ambiguous author deposit from an amount mismatch. Existing ledger validation and payment safety gates remain unchanged. Capture local lines containing `Numen runtime reward probe`, `Numen payout schema probe`, and `Numen reward review` after startup. Do not enable automatic payouts based on this diagnostic release. No live runtime compatibility fix is asserted.
