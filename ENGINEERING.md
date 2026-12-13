# Standar teknis platform-video

Panduan implementasi untuk satu Agency dengan beberapa Client dan Brand. Dokumen ini menggabungkan keputusan ronde 1–8 dengan usulan teknis yang dapat ditinjau saat implementasi. Asumsi kapasitas satu pengembang berbantuan AI belum dikonfirmasi. Rekomendasi layout, nama folder, batas awal concurrency dan tooling pengujian dapat diubah sesuai bukti. Tidak ada perubahan otomatis pada repo.

## 1. Urutan kerja

- **M1, dua minggu.** Uji Provider lewat Artisan dan kode Laravel yang akan dipakai worker. Siapkan satu SKU, Character dan Voice Version berizin, fixture kontrol manusia, dua kalimat Indonesia serta satu interaksi produk. Catat hasil, biaya, jumlah percobaan, latensi dan alasan gagal. Mulai akses Meta. Bila tidak ada AI Talking Shot dengan audio eksternal yang lolos QC, tandai kemampuan belum tervalidasi. M2 dapat memakai Real Footage berizin dengan identitas konsisten.
- **M2, fitur 2–10 dan 14.** Kerjakan per alur yang bisa didemonstrasikan. Minggu pertama ukur login undangan, dua Client dan tiga Brand, akses privat serta impor aset. Berikutnya uji satu job sampai Take dan biaya, kemudian pemilihan dan revisi antar-Variant. Ukur waktu aktual empat minggu pertama untuk memperkirakan sisa M2, M3 dan M4. Target akhir M2 ialah satu SKU, satu Ad, video 25 detik, dua Variant berbagi empat Shot, QC, Approval dan ekspor. Studio boleh dirilis sendiri.
- **M3, fitur 11–12.** Jadwal, akun, pemeriksaan hak, Instagram sesuai izin dan TikTok manual dengan bukti. Jika izin eksternal tertahan laporkan statusnya. Uji simulasi tidak sama dengan keberhasilan live.
- **M4, fitur 1 dan 13.** Dashboard dan laporan Client. Hubungkan Metric Snapshot ke ID post, periode, kanal dan Variant yang tepat. Metrik belum tersedia ditampilkan sebagai belum tersedia. Keempat pilot dan 14 fitur tetap dalam target. Rencana 16 minggu lama hanya pembanding.

## 2. Stack dan batas aplikasi

Gunakan Laravel 13 di root, starter kit React 19, Inertia 3, TypeScript strict, Tailwind CSS 4, shadcn/ui, Lucide, Vite dan PostgreSQL. Gunakan versi PHP dan Node yang memenuhi constraint aktual. Simpan composer.lock dan satu lockfile JavaScript. CI dan produksi menggunakan dependency terkunci. Konvensi kode dan tes berbahasa Inggris, antarmuka Bahasa Indonesia.

Gunakan satu Laravel modular monolith. Ikuti konvensi repo dahulu. Contoh arah struktur ketika modul bertambah:

```text
app/
  Actions/Production/SelectTake.php
  Actions/Budget/ReserveRenderBudget.php
  Actions/Review/ApprovePackage.php
  Contracts/Media/TalkingVideoProvider.php
  Integrations/Media/
  Jobs/Render/
  Jobs/Publish/
  Models/
  Policies/
resources/js/
  components/ui/
  features/studio/
  features/review/
  pages/
tests/Feature/
tests/Unit/
```

HTTP/Artisan/Job menerjemahkan input ke aksi aplikasi yang sama. Form Request memvalidasi bentuk data, Policy memeriksa tindakan pada resource, Action mengatur transaksi dan aturan bisnis. Gunakan Eloquent langsung untuk operasi biasa. Buat interface pada batas nyata seperti Provider atau layanan kanal. Hindari class pembungkus yang hanya meneruskan panggilan. Pisahkan kemampuan Voice, Talking Video dan Motion agar setiap adapter hanya menjanjikan fungsi yang telah terbukti.

Inertia menangani navigasi, form dan data server. Kirim props eksplisit sesuai role. Gunakan state React lokal untuk kandidat yang sedang dipratinjau, titik putar dan panel terbuka. URL menyimpan filter dan paginasi yang aman dibagikan. Backend menentukan Selected Take, biaya, hak dan keputusan. Mulai dengan polling yang berhenti pada status terminal, jeda saat tab tersembunyi dan backoff bila koneksi gagal. Tambah realtime bila hasil pengukuran membenarkan.

## 3. Data dan konsistensi PostgreSQL

Gunakan foreign key dan constraint untuk aturan yang harus bertahan meski dua request bersamaan. Data penting untuk pencarian, izin, biaya, hak dan hubungan versi disimpan relasional. JSONB dipakai untuk parameter Provider, snapshot terstruktur dan metadata yang bervariasi, dengan schema_version. File biner masuk private object storage.

- **Akses.** Agency → Client → Brand. Spatie Teams memakai Brand sebagai konteks untuk role operasional. Identitas global Account Manager tetap membutuhkan penugasan. Brand baru tidak otomatis terlihat oleh Client Viewer. Terapkan scope pada daftar, pencarian, hitungan, download, komentar, export, signed URL dan worker. Validasi konteks dari assignment pengguna, bersihkan konteks worker dan relasi permission setelah tiap job. Policy untuk pengecualian admin harus eksplisit.
- **Aset.** Product adalah lini produk dalam Brand; SKU adalah varian jual yang berada di dalam Product. Gunakan products dan product_skus dengan foreign key SKU ke Product. Product Reference Pack dan referensi warna, swatch, footage serta versi aset dimiliki SKU. Campaign/Shot yang menampilkan produk harus merujuk SKU yang dipakai beserta Asset Version. Approved Claim Version dimiliki Brand dan dapat memiliki cakupan Brand, Product atau SKU; validasi SKU benar-benar berada dalam cakupan klaim yang disetujui. SKU, Approved Claim Version, Character Version, Voice Version per bahasa dan Usage Grant dicatat terpisah. Validasi masa izin dan irisan kategori eksklusif ketika memilih, merender, menjadwalkan dan mengirim. Untuk perubahan lisensi serentak, kunci Character secara konsisten dan ulangi pemeriksaan konflik di dalam transaksi.
- **Kreatif.** Campaign → Ad → Variant → Storyboard Version. Shot milik Ad. Perubahan dialog atau instruksi visual substansial membuat Shot baru dengan forked_from_shot_id. Regenerasi spesifikasi sama menghasilkan Take baru. Satu baris storyboard menghubungkan urutan, Shot, trim dan Selected Take. Simpan pilihan pada snapshot masing-masing Variant. Kombinasi FK (shot_id, selected_take_id) ke Take (shot_id, id) mencegah salah Shot bila pasangan target dibuat UNIQUE. Verifikasi kecocokan Ad dan Brand, hasil QC serta kelengkapan semua slot sebelum assembly.
- **Versi.** Gunakan UNIQUE(variant_id, version_number), UNIQUE(storyboard_version_id, position), dan pemeriksaan expected_version pada penyimpanan draf. Kembalikan konflik jika versi lama diajukan. Snapshot yang sudah digunakan tidak ditimpa. Video Version menyimpan manifest dan checksum. External Finish menyimpan provenance dasar dan deklarasi aset/klaim tambahan, diikuti QC file aktual.
- **Publikasi.** Publication Package mengunci video, caption, cover, disclosure, kanal dan akun. Approval mencatat paket, versi mandat, pelaku, keputusan dan waktu. Perubahan caption dapat memakai video yang sama dengan paket baru. ANY/ALL mengikuti Brand Mandate. Revision Request yang sah menahan publikasi. Ketika klaim dicabut, tahan paket terdampak, rekonsiliasi jika sedang dikirim, dan buat Takedown Task manual bila sudah tayang.
- **Waktu dan biaya.** Simpan instant dalam timestamptz, sertakan zona IANA untuk jadwal lokal. Simpan biaya dengan NUMERIC presisi memadai untuk unit vendor atau integer unit terkecil yang terdokumentasi. Pertahankan mata uang, satuan, kurs dan tanggal. Hindari floating point untuk ledger. Biaya hasil gagal tetap dicatat. Koreksi berbentuk entri penyesuaian dengan referensi transaksi asal.
- **Indeks awal.** Pertimbangkan (brand_id, status, updated_at) untuk pencarian Campaign, (shot_id, created_at) untuk Take, (status, scheduled_at) untuk penerbitan, dan unique key berbasis Provider, akun vendor serta external event ID. Evaluasi dengan EXPLAIN pada data representatif. Indeks JSONB atau service pencarian tambahan menunggu bukti kebutuhan.

### Contoh transaksi budget

Gunakan satu sumber jumlah teralokasi. Misalnya Brand menyediakan Rp500.000, Rp300.000 sudah dialokasikan ke Campaign dan Rp50.000 untuk operasi Brand sudah dibelanjakan di luar Campaign. Dana belum dialokasikan Rp150.000. Jangan mengurangi saldo Brand sekali lagi untuk setiap Take yang dibayar dari alokasi Campaign. Di bawah Campaign, saldo tersedia = pagu dikurangi biaya yang terkonfirmasi dan reservasi aktif.

1. Terima operation ID yang stabil untuk satu maksud pengguna. Validasi bahwa ID yang sama tidak dipakai pada input berbeda. Gunakan unique constraint per scope dan operation ID.
2. Mulai transaksi singkat. Kunci pemilik pagu yang relevan secara konsisten dari induk ke anak. Periksa ulang akses, batas percobaan, saldo dan override di dalam transaksi.
3. Jika saldo cukup, catat Budget Reservation, Render Job dan outbox dalam transaksi yang sama. Jika dua request masing-masing Rp15.000 memperebutkan Rp20.000, hanya satu yang lolos. Lepaskan lock sebelum memanggil vendor.
4. Account Manager berwenang dapat merealokasi kekurangan dari sisa Brand. Jika Brand kurang, tunggu Agency Admin. Generation Limit Override terpisah dari Budget Override. Simpan alasan dan pelaku keduanya.
5. Ketika tagihan pasti, selesaikan reservasi dan buat entri biaya satu kali. Bila biaya aktual melampaui estimasi, catat selisih, tahan pekerjaan lanjutan yang melampaui pagu dan eskalasi. Jangan membuang biaya yang sudah terjadi. Pertahankan reservasi pada hasil belum pasti.

Satu Cost Entry hanya memiliki satu pemilik biaya utama. Character eksklusif masuk Brand dan Character bersama milik Agency masuk overhead Agency. Shared Shots Rp120.000 + Hook A Rp30.000 + Hook B Rp30.000 = Rp180.000. Biaya tambahan B Rp30.000. Jika perlu, tampilkan alokasi analitis sebagai view terpisah.

## 4. Worker, Provider dan pipeline media

Gunakan database queue dahulu. Pisahkan worker render dan publish beserta timeout dan kuotanya. Aktifkan after_commit untuk pekerjaan biasa yang membaca data baru. Untuk operasi kritis berbayar dan publikasi, simpan transactional outbox agar job tetap dapat ditemukan setelah proses mati di antara commit dan dispatch. Relay bisa menyerahkan pesan dua kali, sehingga konsumen harus idempoten.

- Status Render Job mencakup queued, submitting, pending_provider, processing, awaiting_budget_override, awaiting_limit_override, needs_reconciliation, succeeded, failed dan cancelled. Jika lebih dari satu persetujuan diperlukan, simpan semua alasan tertahan dan periksa kembali kedua syarat sebelum lanjut. succeeded menyatakan keberhasilan teknis render; QC tetap terpisah. Istilah Hold dikhususkan untuk Publication Hold dalam domain ini. Catat setiap attempt. Callback yang sama atau terlambat tidak boleh menggandakan biaya atau mengembalikan status terminal ke pending. Pastikan signature dan identitas akun eksternal sesuai protokol Provider.
- Gunakan idempotency key vendor bila tersedia. Timeout sesudah submit dapat berarti job diterima. Cek external ID, webhook, status dan biaya. Jika tidak tersedia mekanisme pemeriksaan, tahan untuk peninjauan manual. Jangan retry buta. Terapkan batas dan backoff pada polling. Jaga timeout worker lebih pendek daripada retry_after. Pecah proses submit, polling dan pengambilan hasil agar worker tidak tidur menunggu vendor.
- **M1.** Impor Character, referensi, Voice Version dan bukti izin. Untuk AI Talking Shot, buat speech terkunci lebih dahulu. Simpan checksum audio, durasi, input dan hasil uji pelafalan. Gunakan hanya adapter yang menerima audio itu dan lolos QC. Batas awal SOP adalah 2–4 kandidat still, 2 kandidat talking dan maksimal 2 putaran koreksi aksi. Bedakan kandidat awal dari putaran koreksi.
- **M2.** Assembly FFmpeg dari Selected Take PASS. Jalankan binary melalui argumen yang terpisah dan filter terkontrol. Batasi CPU, memori, durasi dan ruang sementara. Jangan interpolasi input pengguna ke shell. Gunakan FFprobe untuk stream, codec, resolusi dan durasi. Periksa juga hasil visual, loudness dan sinkronisasi. Target awal MP4 H.264 1080×1920 CFR 30 fps dan audio AAC. Buat poster dan preview ringan, satu pemutar aktif, jangan memuat seluruh master untuk grid. Master final tetap dasar QC.
- **M3.** Cek approval, izin, hak, hold dan akun kembali sebelum efek eksternal. Satu Publication Intent per tujuan dan jadwal. Simpan external post ID sebelum menyatakan publikasi API berhasil. Status manual harus memiliki bukti dan waktu aktual.

## 5. Keamanan dan deployment

Mulai dengan satu VPS CPU, HTTPS melalui Nginx, PHP-FPM, PostgreSQL pada jaringan privat, Laravel Scheduler dan proses worker terawasi. Jalankan satu encode berat bersamaan sebagai titik awal lalu ukur CPU, memori, I/O, disk sementara dan waktu tunggu. Sisakan kapasitas untuk web dan publish. R2 privat menyimpan media. Single VPS memiliki risiko downtime ketika host gagal. Gunakan backup di luar host dan uji restore sebelum pilot.

- Login berbasis undangan, assignment eksplisit, rate limiting, session dan CSRF Laravel. MFA/2FA ditunda dan menjadi backlog keamanan; jangan memasang enrollment wajib, challenge tambahan atau gate MFA dalam scope implementasi saat ini. Tinjau ulang rencana MFA sebelum ekspansi akses sensitif. Default tolak akses tanpa izin. Jangan mengirim informasi vendor dalam props halaman Client walaupun tersembunyi di UI.
- Unggah ke lokasi karantina dengan object key unik. Validasi ukuran, tipe aktual, codec, dimensi, durasi dan kepemilikan sebelum promosi. Batasi URL masukan Provider ke tujuan yang diizinkan. Link preview ditandatangani, singkat dan hanya diterbitkan setelah Policy lolos. Untuk pencabutan seketika gunakan jalur akses yang memeriksa otorisasi tiap permintaan karena URL yang sudah terbit dapat bertahan sampai kedaluwarsa.
- Simpan secret terpisah antar lingkungan. Enkripsi token integrasi saat disimpan. Log hanya ID korelasi, durasi, status, kode kesalahan dan biaya yang relevan. Hilangkan token, signed URL, data suara dan payload sensitif.
- Purge terotorisasi memeriksa aset bersama, dependensi, retensi dan backup. Simpan jejak minimum yang diizinkan. Saat restore, terapkan ulang catatan purge dan hold sebelum akses dibuka.
- Pantau usia job tertua, error per Provider, waktu render, reservasi tertahan, kegagalan backup, biaya per detik lolos QC dan jadwal lewat. Sediakan sakelar tahan publikasi per kanal/Brand. Sebelum rilis, backup, lakukan migration kompatibel, deploy, restart worker dengan aman, uji satu alur, lalu pantau antrean. Uji rollback tanpa mengirim ulang job vendor.

## 6. Pengujian dan kriteria selesai

Terapkan quality gates bertahap. Gunakan PHPUnit sebagai satu framework pengujian backend sejak instalasi starter kit; jangan instal Pest. CI menginstal dependency dari lockfile.

- M1: Pint, Larastan/PHPStan dan PHPUnit dengan PostgreSQL sungguhan untuk transaksi, JSONB, constraint dan race condition. Jika scaffold frontend sudah tersedia, build dasar tetap harus berhasil.
- M2: pertahankan gate M1 dan tambahkan TypeScript strict, ESLint, Vitest, build Vite, Playwright untuk alur kritis (Take selection, Approval, isolasi Brand), axe serta pemeriksaan aksesibilitas dengan keyboard.
- Akhir M2: aktifkan visual regression setelah layout Studio stabil dan baseline screenshot telah diperiksa.
- M3–M4: perluas pengujian sesuai fitur distribusi dan analytics. Pisahkan smoke test berbayar dari CI harian. Test integrasi palsu memakai respons sanitasi yang mewakili kontrak aktual.

Skenario penerimaan domain dan security wajib diuji sejak fitur terkait dibuat. Penahapan tooling tidak menunda uji isolasi, reservasi bersamaan atau idempotensi.

Skenario penerimaan prioritas:

- [ ] Client Viewer A tidak dapat menemukan atau mengunduh aset B melalui ID langsung, filter, export maupun worker. Pindah konteks dalam worker yang sama tidak mewariskan izin.
- [ ] Bentrok dua reservasi menggunakan dua koneksi DB terpisah. Satu saja yang berhasil jika saldo hanya cukup untuk satu.
- [ ] Dua permintaan identik menghasilkan satu operasi bisnis. Ulang webhook dan simulasi mati setelah submit tidak menghasilkan tagihan/publikasi ganda.
- [ ] Take FAIL ditolak di server. Mengubah Take pada Variant A tidak mengubah B. Fork dialog membuat Shot baru. Empat media lain tetap sama.
- [ ] Hak Voice kedaluwarsa di antara jadwal dan pengiriman. Job tertahan. Pencabutan klaim pada post terbit membuat Takedown Task.
- [ ] Caption berubah sesudah persetujuan. Paket baru memerlukan review walau checksum video sama.
- [ ] Restore DB dan sampel media di staging. Cocokkan checksum dan verifikasi hold serta purge tetap berlaku.
- [ ] Panel naturalitas dijalankan terpisah di luar aplikasi untuk pilot. Simpan ID versi, sampel 24 AI + 8 kontrol, protokol terkunci dan hasil. QC operasional tetap PASS/FAIL.

## Referensi teknis

[Laravel Starter Kit](https://laravel.com/starter-kits) · [Laravel Queue](https://laravel.com/docs/13.x/queues) · [Laravel Filesystem](https://laravel.com/docs/13.x/filesystem) · [Spatie Teams](https://github.com/spatie/laravel-permission/blob/main/docs/basic-usage/teams-permissions.md) · [PostgreSQL locking](https://www.postgresql.org/docs/current/explicit-locking.html) · [OWASP Authorization](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) · [OWASP File Upload](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html) · [Playwright](https://playwright.dev/docs/test-snapshots) · [R2](https://developers.cloudflare.com/r2/pricing/)

Lihat [panduan visual](DESIGN.md), [panduan agent](docs/engineering/AGENT_GUIDE.md) dan [demo lokal](examples/Studio.html). Rekomendasi ini belum menguji Provider live, konfigurasi VPS maupun aplikasi produksi.
