# Rencana pengembangan platform video marketing AI untuk agensi

Versi 1.0 · 13 Desember 2026 · Dasar perencanaan untuk product owner, tim engineering, creative lead, dan pengelola agensi.

> **Catatan.** Terminologi mengikuti [GLOSSARY.md](../GLOSSARY.md) dan keputusan arsitektur mengikuti ADR yang berlaku di [docs/adr/](../docs/adr/). Bila istilah di dokumen ini berbeda (misalnya "reviewer klien" = Brand Approver), glossary yang berlaku. Kapasitas tim aktual belum dikonfirmasi; asumsi sementara adalah 1 FTE manusia + AI-assisted development (agen AI tidak dihitung sebagai FTE).
>
> **Status jadwal.** Rencana 16 minggu ini adalah *original planning baseline*, bukan komitmen jadwal terbaru. Delivery mengikuti milestone berbasis bukti, dengan 14 fitur tetap menjadi target kapabilitas:
>
> | Milestone | Isi | Waktu |
> | --- | --- | --- |
> | M1 Provider & Production Validation | Validasi API aktual, kualitas, Voice, Production Route, dan biaya melalui Provider Adapter Laravel + artisan command. Otorisasi Meta dimulai. | Timebox 2 minggu |
> | M2 Production Studio & Agency Operations | Fitur 2–10 dan 14 | Ditetapkan setelah 4 minggu pertama M2 |
> | M3 Distribution Operations | Fitur 11–12 | Berdasarkan hasil M2 |
> | M4 Dashboard & Marketing Intelligence | Fitur 1 dan 13 | Berdasarkan hasil M2–M3 |

## 1. Hasil yang harus dicapai

Dalam usulan 16 minggu sejak kickoff, satu agensi menjalankan kampanye video vertikal berbahasa Indonesia dari brief sampai laporan. Account manager mengelola dua klien dengan total tiga brand. Editor membuat presenter dan varian iklan per adegan. Reviewer klien menyetujui versi yang akan tayang. Publisher menjadwalkan unggahan ke akun brand yang tepat. Pemilik agensi dapat menghitung biaya setiap video yang disetujui, termasuk percobaan yang ditolak.

**Demonstrasi penerimaan.** Gunakan satu SKU lipstik, satu karakter, satu video 25 detik, dan dua versi pembuka. Susunan awal terdiri atas hook presenter (0–4 detik), pengenalan kemasan (4–8), satu sapuan produk (8–15), swatch asli (15–20), dan CTA presenter (20–25). Ganti ucapan pembuka. Bukti bahwa revisi bekerja ialah empat adegan lain memakai aset yang sama, biaya tambahan tercatat, dan versi baru kembali ke reviewer. Kemudian jalankan alur kedua dengan pengguna dan aset brand berbeda.

**Keputusan lingkup.** Pilot mencakup seluruh 14 fitur blueprint pada kedalaman minimum yang bisa dipakai agensi. Prioritas distribusi adalah Instagram Reels melalui akun berizin dan paket siap tayang untuk TikTok. Asumsi awal adalah distribusi organik, satu bahasa, format 9:16, dan satu agensi. Anggaran iklan berbayar, penagihan pelanggan SaaS, dan penjualan layanan ke banyak agensi menjadi keputusan pengembangan berikutnya. Durasi proyek, kapasitas tim, dan volume uji merupakan estimasi perencanaan.

## 2. Urutan delivery dan tanggung jawab

Satu sprint berlangsung dua minggu. Product owner (PO) menerima hasil di akhir setiap sprint melalui demonstrasi dengan peran pengguna sebenarnya. Creative lead menerima hasil visual dan audio. Tech lead bertanggung jawab atas integritas data, rilis, dan pemulihan. PIC klien memutuskan kelayakan materi untuk brand sesuai mandatnya.

### Sprint 1 · Minggu 1–2 · Buktikan produksi dasar dan akses kanal

- **Pemilik:** PO, creative lead, dan engineer AI/media. Account manager mengumpulkan brief, SKU, referensi produk, izin aset, referensi suara atau pelafalan, dan alur persetujuan dua klien.
- Produksi satu klip presenter berbahasa Indonesia dan satu klip interaksi produk dengan baseline Workflow V2. Simpan prompt, aset, konfigurasi, kandidat gagal, waktu antrian, dan biaya. Bandingkan dengan rekaman manusia berizin.
- Uji kemampuan API aktual dari input referensi hingga hasil yang dapat diunduh. Catat dukungan bahasa, hak komersial, durasi, rasio, kuota, biaya, dan perilaku job yang terputus. Mulai otorisasi akun uji Meta dan klarifikasi model distribusi TikTok.
- **Bukti selesai:** brief pilot, peta peran, klip contoh dengan penilaian editor, daftar kemampuan provider yang terbukti, serta pagu eksperimen. Jika sebuah tahap hanya berhasil di UI vendor, tandai sebagai langkah manual sementara, tetapkan pemilik, dan ukur waktu operator.

### Sprint 2 · Minggu 3–4 · Bangun fondasi multi-klien dan alur media pertama

- **Pemilik:** tech lead dan engineer aplikasi. Siapkan repositori, migrasi database, lingkungan pengembangan dan staging, penyimpanan aset privat, login, keanggotaan, peran per brand, serta audit aktivitas.
- Bangun alur tipis yang dapat dijalankan dari UI: pilih brand, unggah referensi, kirim satu job media, pantau progres, simpan hasil dan biaya. AI/media engineer menyelesaikan dua versi kasar video 25 detik.
- **Dependensi:** aset berizin, sampel dari sprint 1, akses API atau jalur impor yang tercatat.
- **Bukti selesai:** dua klien dan tiga brand tersedia di staging. Reviewer satu brand hanya melihat file penugasannya. Satu klip dapat dihasilkan atau diimpor melalui alur aktual. PO memilih rute produksi awal berdasarkan mutu, biaya, dan kemampuan integrasi.

### Sprint 3 · Minggu 5–6 · Siapkan ruang kerja marketer dan editor

- **Pemilik:** engineer aplikasi dan desainer, bersama account manager. Buat brand kit, katalog SKU, persetujuan klaim, katalog karakter dan suara, kampanye, target jumlah video, serta pagu biaya.
- Buat editor storyboard dengan kartu per shot, durasi, naskah, referensi, metode produksi, dan kriteria penerimaan. Tambahkan duplikasi varian dan penggunaan bersama shot yang identik.
- **Dependensi:** akses per brand dan versi aset dari sprint 2.
- **Bukti selesai:** editor membuat kampanye dari brief, memilih karakter yang diizinkan, menyusun lima shot, dan membuat varian hook. Pemilihan karakter eksklusif lintas brand ditolak, termasuk saat dipanggil melalui API.

### Sprint 4 · Minggu 7–8 · Hubungkan storyboard ke engine video

- **Pemilik:** AI/media engineer dan backend engineer. Hubungkan alur referensi karakter dan scene, speech, talking avatar, animasi ringan, dan impor footage. Tambahkan pratinjau suara, pemilihan take, retry terbatas, serta pencatatan biaya tiap percobaan.
- Gunakan durasi audio untuk timing presenter dan subtitle. Jalankan shot independen secara paralel dalam batas kuota dan anggaran brand.
- **Bukti selesai:** editor menghasilkan dua kandidat hook dan memilih satu. Mengubah dialog hanya menjadwalkan ulang aset turunannya. Job mahal dengan status provider yang belum jelas masuk rekonsiliasi sebelum percobaan berikutnya.

### Sprint 5 · Minggu 9–10 · Selesaikan video dan persetujuan klien

- **Pemilik:** frontend, AI/media engineer, dan creative lead. Rakit klip, VO, musik berizin, subtitle, CTA, dan cover. Ekspor MP4, pratinjau ponsel, serta manifest aset. Sediakan komentar pada detik tertentu, revisi, dan riwayat keputusan.
- Simpan persetujuan per versi media beserta caption, cover, akun, dan kanal tujuan. Terapkan alur internal atau internal ditambah reviewer klien sesuai mandat brand.
- **Bukti selesai:** klien meminta perubahan pada detik tertentu lalu menyetujui versi baru. Perubahan pada materi yang telah dijadwalkan menahan publikasi sampai paket revisi memperoleh persetujuan yang berlaku. Dua versi lama dan baru dapat diperiksa.

### Sprint 6 · Minggu 11–12 · Sambungkan akun dan kalender publikasi

- **Pemilik:** engineer integrasi dan publisher agensi. Selesaikan koneksi akun, pemetaan akun ke brand, kalender, zona waktu, penjadwalan dan pembatalan, serta konfirmasi status per kanal.
- Untuk Instagram, uji alur container, status siap, publish, dan penyimpanan ID unggahan pada akun yang diotorisasi. Untuk TikTok, buat paket MP4, caption, cover, instruksi label, pengingat, serta kolom tautan dan waktu tayang aktual untuk publisher.
- **Dependensi eksternal:** izin akun dan aplikasi yang sesuai. Waktu peninjauan pihak ketiga terpisah dari estimasi sprint. Jika tertunda, jalankan uji integrasi tersimulasi dan paket manual. Status kanal live tetap terbuka sampai diuji dengan akun yang sah.
- **Bukti selesai:** demonstrasikan satu publikasi Instagram terotorisasi jika akses tersedia, bukti status aktual, dan satu penyerahan TikTok manual. Respons terlambat atau pekerja yang restart tidak menyebabkan pengiriman ulang tanpa pemeriksaan.

### Sprint 7 · Minggu 13–14 · Laporan, biaya dan kesiapan operasional

- **Pemilik:** backend, QA, dan account manager. Bangun dashboard portofolio, jumlah video diperjanjikan dan selesai, tenggat, performa per varian, dan biaya per klien. Tambahkan waktu pembaruan serta sumber metrik. Pisahkan biaya vendor dari laporan klien.
- Uji antrean sibuk, pembatasan provider, pengiriman ganda, pencabutan akses, pemulihan database dan media, prosedur penghentian publikasi, dan rekonsiliasi biaya. Latih editor serta publisher menggunakan satu kampanye contoh.
- **Bukti selesai:** biaya kampanye cocok dengan transaksi render, data performa yang belum tersedia ditandai, pemulihan berhasil di staging, dan petugas dapat menangani jadwal tertahan dengan runbook.

### Sprint 8 · Minggu 15–16 · Pilot agensi dan keputusan peluncuran

- **Pemilik:** PO memimpin UAT bersama account manager, editor, reviewer klien, publisher dan tech lead. Jalankan kampanye utama end-to-end, lalu uji pergantian klien dan brand. Tinjau mutu, waktu kerja, biaya, hak akses, revisi, dan hasil tayang.
- Jalankan penggunaan terbatas dengan brand yang menyetujui dan pagu harian. Triase masalah tiap hari. Aktifkan lebih banyak brand setelah alur dasar stabil dan biaya diterima agensi.
- **Bukti selesai:** daftar hasil UAT, biaya aktual per varian, daftar batasan provider, hasil panel kualitas, keputusan rilis per kanal, dan backlog berikutnya dengan PIC. Jika kanal tertahan, rilis studio produksi secara terpisah dan laporkan status distribusi secara eksplisit.

**Jalur yang menentukan jadwal:** aset dan izin pemakaian → validasi provider → storyboard berversi → take terpilih → ekspor → persetujuan → distribusi → pengukuran. Akses Meta, kesiapan materi klien, dan evaluasi suara dimulai pada minggu pertama karena ketiganya bisa menahan pilot meskipun aplikasi selesai.

## 3. Backlog produk dan bukti penerimaan

Setiap butir di bawah dapat menjadi epic. Pecah menjadi tiket UI, API, worker, dan pengujian hanya bila dibutuhkan oleh alur pengguna. Angka S menunjukkan sprint pertama yang ditargetkan untuk penerimaan fitur minimum.

1. **Dashboard agensi (S7).** Account manager memfilter klien, brand, penanggung jawab, tenggat, dan materi tertahan. Jumlah yang disetujui dan yang telah tayang dapat ditelusuri ke daftar video penyusunnya.
2. **Klien, brand, dan tim (S2).** Admin membuat struktur klien–brand, mengundang dan mencabut anggota, memberi peran, serta menguji dua brand dalam satu klien. Pembatasan berlaku pada pencarian, akses file, ekspor, serta job latar belakang.
3. **Brand kit dan SKU (S3).** Editor memilih versi logo, kemasan, swatch, dan klaim yang disetujui. Perubahan SKU menandai materi aktif yang memerlukan review sebelum tayang.
4. **Kampanye dan brief (S3).** Account manager menetapkan pesan, audiens, target deliverable, kanal, pemilik, tenggat, dan biaya. Varian A/B punya identitas sendiri dan berbagi kampanye induk.
5. **Karakter dan suara (S3–4).** Library menyimpan master, tiga referensi sudut, voice ID atau audio, sampel pelafalan, kanal serta masa izin. Hak diperiksa saat pemilihan dan kembali sebelum publikasi.
6. **Storyboard (S3).** Kartu shot bisa diurutkan, diduplikasi, dan dikunci sebagai versi. Penambahan varian mencatat shot yang dibagi serta shot yang berbeda.
7. **Engine AI dan impor (S4).** Editor mendapat still, speech, talking clip atau impor berizin sesuai jenis shot. Setiap hasil memuat asal, provider/model aktual, parameter, dan biaya.
8. **Take dan revisi selektif (S4).** Editor membandingkan kandidat dan memilih take. Mengubah hook meninggalkan identitas aset empat shot lainnya tetap sama. Satu perubahan pada varian B tidak mengubah hasil A.
9. **Finishing dan QC (S5).** Editor mengatur urutan, suara, subtitle, musik, CTA dan cover. Master yang telah dienkode bisa diputar di ponsel dan ditelusuri ke versi sumber.
10. **Portal dan persetujuan (S5).** Reviewer memberikan komentar bertimestamp, meminta revisi atau menyetujui. Simpan keputusan, waktu, identitas reviewer, mandat, dan versi paket.
11. **Koneksi sosial (S6).** Publisher menghubungkan akun, memeriksa nama akun tujuan, melihat izin yang tersedia, serta mencabut atau memperbarui koneksi. Perubahan akun memerlukan pemeriksaan persetujuan.
12. **Kalender dan publikasi (S6).** Jadwal menyimpan waktu lokal dan UTC, paket yang disetujui, akun, upaya pengiriman dan hasil. Fitur manual mencatat siapa yang mengunggah beserta bukti tautan. Status manual dan terkonfirmasi API dibedakan.
13. **Analitik dan laporan klien (S7).** Hubungkan ID post, varian, periode, definisi metrik, dan waktu sinkronisasi. Bandingkan hook dalam kanal dan periode setara. Konversi memerlukan tautan kampanye atau event pembelian yang dapat diatribusikan.
14. **Anggaran dan biaya (S2, S4, S7).** Catat estimasi awal, reservasi, pemakaian aktual, biaya yang masih menunggu konfirmasi, serta percobaan gagal. Dua job paralel tidak boleh memakai sisa anggaran yang sama. Rekonsiliasi tagihan vendor menghasilkan jejak koreksi.

## 4. Desain teknis yang akan dibangun

**Bentuk awal.** Gunakan modular monolith Laravel 13 + Inertia React untuk agency console, studio, dan portal Brand Approver. PostgreSQL untuk transaksi (ADR 0006), object storage kompatibel S3 untuk media, dan antrean persisten dengan Render Worker serta Publish Worker yang terpisah (baseline driver database, dapat beralih ke Redis). FFmpeg untuk tugas media. Setiap langkah generasi melalui Provider Adapter (ADR 0003); worker Python hanya bila sebuah adapter membutuhkannya. Mulai dengan API vendor dan CPU untuk koordinasi serta encoding sesuai hasil benchmark. Pembelian GPU menunggu bukti bahwa self-hosting menguntungkan pada beban agensi.

**Batas modul.** Modul identitas mengelola keanggotaan serta penugasan. Modul brand menguasai aset, karakter dan izin. Modul kampanye menguasai storyboard beserta versi. Modul produksi menguasai job, take, dan ekspor. Modul review menguasai keputusan. Modul distribusi menguasai akun, jadwal, dan hasil. Modul laporan membaca data peristiwa dan biaya. Komunikasi sinkron dipakai untuk perubahan metadata singkat. Panggilan berbayar, pemrosesan media, serta sinkronisasi statistik berjalan di worker.

**Data minimum dan aturan konsistensi**

- Agency, Client, Brand, Membership, dan BrandAssignment memberi konteks untuk setiap permintaan. Backend menentukan akses dari identitas pengguna dan relasi yang tersimpan. Tautan pratinjau privat berumur terbatas.
- AssetVersion, Product (SKU), CharacterVersion, VoiceVersion, dan UsageGrant merekam kepemilikan, asal, izin, serta masa berlaku. Pertahankan versi yang digunakan video existing selama kebijakan retensi mengizinkan; penghapusan media mengikuti Purge (ADR 0007).
- Campaign memiliki Ad. Ad memiliki Variant dan Shot; Shot dapat dirujuk beberapa Variant, dan perubahan spesifikasi kreatif membuat Shot baru dengan `forked_from_shot_id`. Variant memiliki StoryboardVersion yang immutable setelah dipakai render; Shot memiliki Take; Selected Take dicatat per StoryboardVersion. RenderJob menyimpan snapshot input dan provider job ID. VideoVersion menyimpan manifest take, subtitle, audio, template dan checksum hasil, atau berasal dari External Finish (ADR 0004).
- Approval mereferensikan PublicationPackage immutable yang mencakup VideoVersion, caption, cover, AI Disclosure, akun, dan kanal. PublicationIntent mereferensikan paket itu, jadwal, serta versi persetujuan. Pemeriksaan terakhir mencakup token, izin, hak aset dan perubahan materi.
- PublicationAttempt menyimpan kunci operasi internal, ID container/post eksternal, waktu, serta status. Simpan intent dan event antrean secara atomik melalui pola transactional outbox. Deduplicasi job internal dan rekonsiliasi respons eksternal yang tidak pasti dilakukan secara terpisah.
- BudgetReservation, CostEntry, dan MetricSnapshot mendukung rekonsiliasi serta laporan. Setiap CostEntry punya satu pemilik biaya (Agency, Brand, atau Campaign) tanpa duplikasi; biaya Shot bersama dicatat sekali di level Ad, dan alokasi per Variant hanya tampilan laporan. Simpan mata uang dan unit asli provider. Jika laporan memakai rupiah, catat kurs serta tanggal konversi yang disepakati.

**Kontrak operasi.** API minimum mencakup buat campaign, buat versi storyboard, render shot, pilih take, ekspor, ajukan review, setujui atau revisi, hubungkan akun, jadwalkan atau batalkan publikasi, cek status, dan baca laporan. Setiap operasi panjang mengembalikan job ID. Perubahan storyboard atau approval membawa versi yang terakhir dibaca agar edit bersamaan tidak menimpa pekerjaan orang lain. Hak akses diperiksa sebelum eksekusi worker dan saat keluaran diserahkan.

**Status yang harus dipahami operator.** Alur kreatif bergerak dari draf ke produksi, review internal, review klien bila diperlukan, lalu disetujui atau perlu revisi. Alur distribusi dimulai dari jadwal, persiapan media, pengiriman, lalu terbit terkonfirmasi. Sediakan status terpisah untuk perlu tindakan, status eksternal belum pasti, gagal, atau dibatalkan. Jika pembatalan bertepatan dengan pengiriman, periksa status kanal sebelum memberi konfirmasi pembatalan.

## 5. Rencana pengembangan engine sesuai Workflow V2

**Step 01–02 — karakter.** Cabangkan alur untuk master existing dan karakter baru dari deskripsi. Pilih portrait, tiga sudut referensi, dan uji kontinuitas di dua scene. Simpan versi master yang dipakai setiap shot. Baseline visual dokumen memakai GPT Image 2.

**Step 03 — lingkungan.** Gunakan referensi karakter dan lingkungan berizin untuk keyframe. Periksa perspektif, cahaya, proporsi, dan rambut pada still sebelum membayar animasi.

**Step 04–05 — suara dan talking avatar.** Uji ElevenLabs Voice Design serta jalur HeyGen Avatar 4 yang diperlihatkan dalam dokumen. Untuk setiap rute API simpan hasil uji aktual. Periksa artikulasi nama brand, angka, jeda, ekspresi, dan lip-sync pada dua kalimat bahasa Indonesia. Sediakan impor audio atau take editor saat jalur otomatis belum mencapai mutu pilot.

**Step 06–07 — storyboard dan produk.** Mulai brief sejak kickoff. Per shot simpan naskah, durasi, metode, referensi, dan syarat lolos. Untuk SKU sediakan foto kemasan terbuka/tertutup, close-up label, contoh warna dan footage tangan bila relevan.

**Step 08–09 — keyframe dan interaksi.** Untuk reveal dengan gerak kecil, uji image-to-video. Untuk kontak tangan, aplikasi pada bibir, bukti warna dan logo close-up, gunakan footage asli sebagai rute pilot. Motion transfer dapat dicoba dengan anggaran eksperimen terpisah.

**Step 10–12 — produksi, finishing dan delivery.** Buat audio dulu, kunci durasi, jalankan shot independen, pilih take, lalu encode master dan preview. Periksa master setelah encode agar subtitle, audio, atau detail kemasan yang rusak pada kompresi dapat ditemukan.

**Eksperimen setelah baseline.** Kandidat dari lampiran SOP mencakup Qwen-Image-Edit untuk visual, Wan2.2-S2V untuk presenter, dan Wan2.2-Animate untuk aksi. Bandingkan dengan referensi, batas iterasi, dan panel yang sama. Pindahkan satu komponen ke self-hosting hanya jika kualitas yang diterima, biaya menyeluruh, kebutuhan perangkat, dan waktu operasi memenuhi target agensi.

## 6. Uji kualitas, pemasaran dan ekonomi produksi

**Rancangan panel.** Pada minggu 2, creative lead mengunci rubrik dan sampel uji terpisah untuk wajah, suara Indonesia, dan interaksi produk. Contoh pilot adalah 24 video pendek dari beberapa karakter, scene, dan jenis shot. Acak urutan dengan klip manusia berizin yang setara, evaluasi di ponsel dengan audio, dan gunakan tiga reviewer independen. Usulan lulus naturalitas per video ialah sedikitnya dua reviewer memberi nilai keseluruhan 4/5 atau 5/5. Catat juga tiap dimensi dan segmen yang gagal. Bandingkan sebelum serta sesudah pergantian provider.

**Interpretasi 99%.** Laporkan jumlah lulus, denominator, metode sampling dan interval ketidakpastian. Bahkan hasil 24/24 pada pilot hanya menunjukkan hasil sampel tersebut. Perlu studi lanjutan dengan ukuran sampel dan keragaman yang ditentukan untuk klaim populasi 99%. Syarat tayang setiap video tetap meliputi identitas stabil, sinkronisasi yang diterima, produk dan warna akurat, keterbacaan caption, klaim sesuai brief, dan hak aset yang berlaku.

**Ukuran manfaat bagi agensi.** Pada awal pilot, ukur waktu kerja manual dari brief hingga disetujui pada beberapa pekerjaan sejenis. Saat pilot, pisahkan waktu kerja aktif, waktu tunggu provider, dan waktu tunggu klien. Catat persentase take pertama yang diterima, waktu revisi hook, biaya per video yang lolos, jumlah deliverable tepat waktu, dan perbedaan biaya antarvarian. PO dan agensi menetapkan ambang bisnis pada akhir sprint 1 berdasarkan tarif jasa dan target margin mereka.

**Model biaya.** Jumlahkan biaya gambar, speech, detik video provider, render ulang, encoding, penyimpanan, dan transfer. Catat jam kerja editor serta alokasi biaya tetap secara terpisah untuk menghitung harga pokok per video. Biaya media per detik diterima = seluruh biaya percobaan media / durasi unik klip yang diterima. Jika tidak ada yang diterima, laporkan biaya dengan hasil nol. Hindari membebankan biaya shot bersama dua kali ke kampanye.

**Contoh perhitungan volume, tanpa asumsi harga vendor.** Untuk 20 video dengan dua shot AI × lima detik dan rata-rata tiga take berbayar per shot, kebutuhan ilustratif adalah 600 detik video yang ditagih, di luar gambar, TTS, penyimpanan, pajak dan kerja editor. Masukkan harga aktual per model dan jenis output dari sprint 1. Saat anggaran habis, tahan job baru dan selesaikan rekonsiliasi reservasi yang masih terbuka.

## 7. Kanal, identitas, dan operasi

- **Instagram.** Pilih jalur login yang sesuai dengan akun pilot dan persyaratan kanal. Lakukan pemeriksaan izin sejak sprint 1. Worker membuat container, menunggu siap, memanggil publish, dan menyimpan media ID sebelum menandai terbit. Gunakan backoff dan hentikan retry yang memerlukan otorisasi ulang. [Koleksi resmi Meta untuk Instagram](https://www.postman.com/meta/instagram/documentation/6yqw8pt/instagram-api) dan [Publish Reel](https://www.postman.com/meta/instagram/request/gabnx7r/publish-reel).
- **TikTok.** Panduan Direct Post membatasi penggunaan untuk utilitas internal yang hanya mengunggah ke akun yang dikelola tim. Untuk operasi agensi ini, pilot menyiapkan video, teks, cover, petunjuk label, pengingat, dan bukti unggahan manual. Buka pengembangan Direct Post apabila use case, akses dan audit sesuai. Pengalaman produk perlu memberi pengguna kontrol dan persetujuan atas konten yang dikirim. [TikTok Content Sharing Guidelines](https://developers.tiktok.com/docs/en/content-sharing-guidelines).
- **Data dan hak pakai.** Simpan kredensial provider di pengelola secret, token kanal terenkripsi, serta catatan akses dan pencabutan. Parameter retensi master, take mentah, cache provider dan backup ditetapkan per kontrak klien. Saat kontrak berakhir, cabut akses, hentikan jadwal yang belum dikirim, dan proses ekspor atau penghapusan sesuai kesepakatan.
- **Lingkungan.** Pisahkan development, staging, dan produksi beserta akun sosial, kredensial, data, dan pagu provider. Tes otomatis memakai fixture dan adapter simulasi. Smoke test terbatas memakai akun dan dana yang diotorisasi khusus.
- **Telemetri.** Pantau kedalaman antrean, waktu tunggu dan waktu render, tingkat kegagalan per provider, biaya menunggu konfirmasi, kegagalan token, jadwal terlewat, dan status kanal tidak pasti. Tetapkan PIC, kanal notifikasi, dan runbook pada setiap alarm.
- **Pemulihan.** Backup metadata dan media berversi, lakukan restore di staging, lalu cocokkan manifest dan checksum. Saat gangguan, operator bisa menghentikan worker publikasi per brand, menjaga antrean untuk rekonsiliasi, dan memulihkan versi aplikasi tanpa mengirim balik post yang sudah tayang.

## 8. Pengujian dan keputusan go-live

1. **Fungsional end-to-end.** Account manager membuat brief, editor membuat dua varian, reviewer meminta revisi lalu menyetujui, publisher menyerahkan atau menerbitkan, dan laporan menampilkan hasil masing-masing. Rekam bukti dari UI sampai ID eksternal atau bukti manual.
2. **Pemisahan tenant dan peran.** Gunakan akun uji yang ditugaskan ke brand berbeda. Pastikan pencarian, unduhan, komentar, daftar jadwal, dan laporan hanya berisi materi yang diizinkan. Cabut anggota dan periksa akses berikutnya. Kegagalan isolasi memblokir pilot.
3. **Versi dan hak.** Ubah naskah, SKU, caption dan akun setelah persetujuan secara terpisah. Verifikasi bahwa kebutuhan render atau review dihitung sesuai perubahan. Uji hak karakter yang berakhir di antara waktu penjadwalan dan waktu tayang.
4. **Kegagalan parsial.** Simulasikan kuota provider, timeout setelah submit, worker restart setelah publish, callback ganda, token dicabut dan pembatalan bersamaan. Pastikan status dapat ditelusuri, antrean dapat dipulihkan, dan tidak ada biaya atau unggahan ganda yang tidak terjelaskan.
5. **Kapasitas.** Tetapkan volume target saat kickoff. Sebagai profil awal, jalankan 10 editor simulasi dan 20 permintaan render bercampur job publikasi di staging. Catat p95 waktu respons metadata, delay jadwal, antrean vendor, dan sisa pagu. Pisahkan kemacetan internal dari waktu render vendor.
6. **UAT dan rilis.** PO memeriksa kelengkapan alur, creative lead menerima kualitas tayang, tech lead membuktikan isolasi dan restore, publisher menunjukkan bukti kanal, dan pemilik anggaran menerima biaya. Temuan salah akun, paparan data klien lain, publikasi versi belum disetujui, atau pengiriman ganda yang belum teratasi memblokir jalur terdampak.
7. **Peluncuran terbatas.** Aktifkan satu brand dahulu dengan batas biaya dan sakelar publikasi per kanal. Tinjau insiden dan biaya setiap hari selama lima hari kerja pertama. Perluas ke brand berikutnya setelah hasil diterima dan kegagalan kritis ditutup. Simpan prosedur rollback untuk aplikasi dan prosedur koreksi terpisah bagi konten yang sudah tayang.

## 9. Tim, kapasitas, dan keputusan anggaran

**Asumsi kapasitas rata-rata.** Satu tech lead/backend, satu engineer aplikasi full-stack, satu engineer AI/media, dan satu engineer integrasi/backend bekerja penuh waktu. PO/account lead, QA, serta gabungan dukungan desain/creative lead masing-masing dialokasikan rata-rata setengah waktu. Total indikatif 5,5 ekuivalen penuh waktu atau sekitar 88 orang-minggu selama 16 minggu. Peran bisa dirangkap selama alokasinya tetap tersedia. Perwakilan klien menyediakan waktu review di luar perhitungan itu. Jika tim aktual jauh lebih kecil, hitung ulang jadwal berdasarkan kapasitas dan dependensi.

**Penyusunan anggaran proyek.** Biaya tenaga kerja = jumlah orang-minggu per peran × tarif internal per peran. Tambahkan biaya eksperimen vendor per sprint, hosting, penyimpanan/transfer, lisensi aset, produksi footage, dan waktu panel. PO menyetujui batas eksperimen pertama saat kickoff. Pada akhir minggu 4, gunakan tarif aktual serta jumlah percobaan yang diterima untuk menyusun perkiraan kas pilot dan rentang biaya per video. Tarif vendor, gaji, cloud, dan durasi audit belum diberikan sehingga nilai rupiah total perlu diisi dengan data agensi.

**Ritme keputusan.** Account manager memelihara backlog dan daftar hambatan klien. Setiap sprint ditutup dengan demo menggunakan aset berizin dan laporan satu halaman berisi hasil penerimaan, risiko, biaya aktual, serta keputusan untuk sprint berikutnya. Perubahan besar pada kanal, workflow persetujuan, atau model AI diestimasi bersama pemilik fitur sebelum dimasukkan ke sprint aktif.

## 10. Risiko dan tindakan ketika asumsi gagal

- **Model UI berbeda dari API.** AI/media engineer membuktikan input/output aktual pada minggu 1–2. Gunakan adapter lain atau impor terkontrol untuk step terdampak dan catat konsekuensi biaya/operator.
- **Wajah atau suara berubah antaradegan.** Creative lead mengunci referensi dan suara, menjalankan tes pendek lintas scene dan menilai pratinjau sebelum render panjang.
- **Demo produk tidak akurat.** Editor memakai packshot dan footage asli. Reviewer mencocokkan label dan warna dengan SKU pada master akhir.
- **Review klien lambat.** Account manager menetapkan reviewer utama, pengganti, dan tenggat review saat menerima brief. Dashboard menampilkan pekerjaan yang menunggu klien. Jadwal tayang menunggu mandat persetujuan yang berlaku.
- **Izin kanal terlambat atau dicabut.** Publisher menggunakan paket siap unggah dan mencatat sumber konfirmasi. Engineering melanjutkan studio dan mengaktifkan pengiriman API setelah verifikasi akun.
- **Biaya atau antrean melampaui pagu.** Tech lead menetapkan kuota per brand dan batas percobaan. Editor bisa memilih alternatif footage. PO mengevaluasi harga pokok dan waktu operator sebelum memperluas volume.
- **Hasil pilot kurang representatif.** QA memisahkan sampel evaluasi dari materi penyetelan prompt. Tambah kategori produk, warna kulit, karakter suara, dan kondisi cahaya sebelum menyimpulkan kualitas lintas klien.

## 11. Pengembangan setelah pilot

**Rilis berikutnya, prioritas menurut data pilot.** Jika mayoritas waktu habis di revisi, prioritaskan template storyboard per kategori, variasi hook/CTA massal dan penggunaan kembali aset. Jika antrean menjadi kendala, prioritaskan kuota antar-klien, routing provider, dan benchmark GPU. Jika distribusi menjadi hambatan, tambah satu kanal berdasarkan permintaan brand dan bukti izin publikasi serta data insight.

**Ekspansi produk.** Evaluasi multibahasa dengan uji pelafalan, paid ads dengan izin serta anggaran media tersendiri, atribusi konversi melalui tautan dan event yang disepakati, dan SaaS multi-agensi dengan isolasi tambahan, onboarding, billing serta dukungan pelanggan. PO mengurutkan backlog lanjutan berdasarkan jam kerja yang dihemat, peningkatan deliverable yang diterima, dan margin per klien.

**Hasil lima hari kerja pertama.** Hari 1 pilih brand, PIC dan mandat persetujuan. Hari 2 kumpulkan referensi SKU, izin wajah/suara, dan contoh video yang diterima klien. Hari 3 buat satu scene presenter serta verifikasi akses API dan akun Meta. Hari 4 bandingkan demo sintetis dengan footage asli sambil mencatat biaya dan waktu. Hari 5 tinjau dua hasil tersebut bersama agensi dan tetapkan rute produksi sementara, pemilik hambatan, dan target uji minggu kedua.

## Acuan proyek

- [Blueprint Platform Video Marketing v0.2](https://chatgpt.com/library?file_id=libfile_eb09b5ba9b00819192567ac0e304adfc&account_id=personal), cakupan agensi, pemisahan brand, fitur, dan pilot.
- [End-to-End Realistic AI UGC Workflow V2](https://chatgpt.com/library?file_id=libfile_7142bbda8c9c8191a73e7d04fdf98db6&account_id=personal), Step 01–05 untuk baseline kreator, Step 06–12 untuk R&D produksi, serta lampiran untuk contoh eksekusi dan QC.
