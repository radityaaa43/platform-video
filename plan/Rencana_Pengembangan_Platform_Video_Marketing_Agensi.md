# Rencana pengembangan platform video marketing AI untuk agensi

Revisi backend Go · 13 Desember 2026 · Istilah domain mengikuti [GLOSSARY.md](../GLOSSARY.md). Keputusan teknis mengikuti [ADR](../docs/adr/).

## 1. Hasil yang harus dicapai

Satu Agency mengelola Campaign dari brief sampai laporan. Pilot menguji dua Client dan tiga Brand. Editor mengimpor Character berizin dan memproduksi Shot. QC Reviewer memeriksa Take dan video final. Brand Approver menyetujui paket jika diwajibkan Brand Mandate. Publisher memverifikasi akun dan hasil tayang.

**Demonstrasi penerimaan.** Gunakan satu SKU lipstik, satu karakter, satu video 25 detik, dan dua versi pembuka. Susunan awal terdiri atas hook presenter (0–4 detik), pengenalan kemasan (4–8), satu sapuan produk (8–15), swatch asli (15–20), dan CTA presenter (20–25). Ganti ucapan pembuka. Bukti bahwa revisi bekerja ialah empat adegan lain memakai aset yang sama, biaya tambahan tercatat, dan versi baru kembali ke Brand Approver. Kemudian jalankan alur kedua dengan pengguna dan aset brand berbeda.

**Keputusan lingkup.** Pilot mencakup seluruh 14 fitur blueprint pada kedalaman minimum yang bisa dipakai agensi. Prioritas distribusi adalah Instagram Reels melalui akun berizin dan paket siap tayang untuk TikTok. Asumsi awal adalah distribusi organik, satu bahasa, format 9:16, dan satu agensi. Anggaran iklan berbayar, penagihan pelanggan SaaS, dan penjualan layanan ke banyak agensi menjadi keputusan pengembangan berikutnya. Durasi proyek, kapasitas tim, dan volume uji merupakan estimasi perencanaan.

## 2. Urutan delivery dan tanggung jawab

- **M1 · Dua minggu.** Validasi adapter Go untuk Voice dan Talking Video lewat cmd/provider-check. Simpan checksum audio, Take, biaya, latensi, hak dan hasil Take QC untuk Bahasa Indonesia. Mulai permohonan akses Meta. Jika belum ada adapter audio eksternal yang lolos QC, M2 menggunakan Real Footage aktor berizin dengan suara aslinya.
- **M2 · Fitur 2–10 dan 14.** Studio dan operasi Agency. Bukti selesai berupa dua Variant berbagi empat Shot, satu revisi hook yang dapat ditelusuri, cost ledger yang cocok, Approval dan ekspor paket. Uji isolasi dua Client dan tiga Brand. Studio dapat dirilis sendiri.
- **M3 · Fitur 11–12.** Demonstrasikan Instagram Reels pada akun berizin dan konfirmasi manual paket TikTok. Catat status live secara terpisah jika izin masih tertunda.
- **M4 · Fitur 1 dan 13.** Dashboard dan laporan menyambungkan bukti tayang ke Variant dan sumber metrik. Tetapkan tanggal M2–M4 setelah mengukur kecepatan aktual selama empat minggu pertama M2.

Satu pengembang menjalankan implementasi. PO, QC Reviewer, Brand Approver dan Publisher berpartisipasi sesuai peran bisnis. Aset dan izin disiapkan sejak M1.

## 3. Backlog produk dan bukti penerimaan

Nomor fitur mengikuti blueprint. Label M menunjukkan milestone penerimaan.

1. **Dashboard agensi (M4).** Account manager memfilter klien, brand, penanggung jawab, tenggat, dan materi tertahan. Jumlah yang disetujui dan yang telah tayang dapat ditelusuri ke daftar video penyusunnya.
2. **Klien, brand, dan tim (M2).** Admin membuat struktur klien–brand, mengundang dan mencabut anggota, memberi peran, serta menguji dua brand dalam satu klien. Pembatasan berlaku pada pencarian, akses file, ekspor, serta job latar belakang.
3. **Brand kit dan SKU (M2).** Editor memilih versi logo, kemasan, swatch, dan klaim yang disetujui. Perubahan SKU menandai materi aktif yang memerlukan review sebelum tayang.
4. **Kampanye dan brief (M2).** Account manager menetapkan pesan, audiens, target deliverable, kanal, pemilik, tenggat, dan biaya. Varian A/B punya identitas sendiri dan berbagi kampanye induk.
5. **Karakter dan suara (M2).** Library menyimpan master, tiga referensi sudut, voice ID atau audio, sampel pelafalan, kanal serta masa izin. Hak diperiksa saat pemilihan dan kembali sebelum publikasi.
6. **Storyboard (M2).** Kartu shot bisa diurutkan, diduplikasi, dan dikunci sebagai versi. Penambahan varian mencatat shot yang dibagi serta shot yang berbeda.
7. **Engine AI dan impor (M2).** Editor mendapat still, speech, talking clip atau impor berizin sesuai jenis shot. Setiap hasil memuat asal, provider/model aktual, parameter, dan biaya.
8. **Take dan revisi selektif (M2).** Editor membandingkan kandidat dan memilih take. Mengubah hook meninggalkan identitas aset empat shot lainnya tetap sama. Satu perubahan pada varian B tidak mengubah hasil A.
9. **Finishing dan QC (M2).** Editor mengatur urutan, suara, subtitle, musik, CTA dan cover. Master yang telah dienkode bisa diputar di ponsel dan ditelusuri ke versi sumber.
10. **Portal dan persetujuan (M2).** Brand Approver memberikan komentar bertimestamp, meminta revisi atau menyetujui. Simpan keputusan, waktu, identitas Brand Approver, mandat, dan versi paket.
11. **Koneksi sosial (M3).** Publisher menghubungkan akun, memeriksa nama akun tujuan, melihat izin yang tersedia, serta mencabut atau memperbarui koneksi. Perubahan akun memerlukan pemeriksaan persetujuan.
12. **Kalender dan publikasi (M3).** Jadwal menyimpan waktu lokal dan UTC, paket yang disetujui, akun, upaya pengiriman dan hasil. Fitur manual mencatat siapa yang mengunggah beserta bukti tautan. Status manual dan terkonfirmasi API dibedakan.
13. **Analitik dan laporan klien (M4).** Hubungkan ID post, varian, periode, definisi metrik, dan waktu sinkronisasi. Bandingkan hook dalam kanal dan periode setara. Konversi memerlukan tautan kampanye atau event pembelian yang dapat diatribusikan.
14. **Anggaran dan biaya (M2).** Catat estimasi awal, reservasi, pemakaian aktual, biaya yang masih menunggu konfirmasi, serta percobaan gagal. Dua job paralel tidak boleh memakai sisa anggaran yang sama. Rekonsiliasi tagihan vendor menghasilkan jejak koreksi.

## 4. Desain teknis yang akan dibangun

Backend modular monolith Go di root repo. API HTTP JSON dan CLI berbagi layanan aplikasi dengan worker Go. React 19 dan TypeScript strict di web/ memakai Vite, React Router, Tailwind CSS 4 dan shadcn/ui. OpenAPI mendefinisikan kontrak. PostgreSQL menyimpan transaksi, River menangani antrean render dan publish, object storage privat kompatibel S3 menyimpan media, dan FFmpeg merakit video. CLI M1 dan worker M2 menggunakan adapter yang sama. Pilihan tooling dan layout repo dirinci di ENGINEERING.md.

**Batas modul.** Modul identitas mengelola keanggotaan serta penugasan. Modul brand menguasai aset, karakter dan izin. Modul kampanye menguasai storyboard beserta versi. Modul produksi menguasai job, take, dan ekspor. Modul review menguasai keputusan. Modul distribusi menguasai akun, jadwal, dan hasil. Modul laporan membaca data peristiwa dan biaya. Komunikasi sinkron dipakai untuk perubahan metadata singkat. Panggilan berbayar, pemrosesan media, serta sinkronisasi statistik berjalan di worker.

**Data minimum dan aturan konsistensi**

- Agency, Client, Brand, Membership, dan BrandAssignment memberi konteks untuk setiap permintaan. Backend menentukan akses dari identitas pengguna dan relasi yang tersimpan. Tautan pratinjau privat berumur terbatas.
- Product adalah lini produk. SKU memiliki Product Reference Pack. Approved Claim Version milik Brand dapat mencakup Brand, Product atau SKU. Asset Version, Character Version, Voice Version dan Usage Grant mencatat hak dan masa berlaku. Penghapusan media mengikuti Purge (ADR 0007).
- Campaign → Ad → Variant → Storyboard Version. Shot dimiliki Ad, Take dimiliki Shot. Render Job menyimpan input dan ID Provider. Video Version mengunci manifest, audio, subtitle dan checksum, termasuk sumber Storyboard Version pada external finish.
- Approval mereferensikan PublicationPackage immutable yang mencakup VideoVersion, caption, cover, AI Disclosure, akun, dan kanal. PublicationIntent mereferensikan paket itu, jadwal, serta versi persetujuan. Pemeriksaan terakhir mencakup token, izin, hak aset dan perubahan materi.
- PublicationAttempt menyimpan kunci operasi internal, ID container/post eksternal, waktu, serta status. Simpan intent dan event antrean secara atomik melalui pola transactional outbox. Deduplicasi job internal dan rekonsiliasi respons eksternal yang tidak pasti dilakukan secara terpisah.
- BudgetReservation, CostEntry, dan MetricSnapshot mendukung rekonsiliasi serta laporan. Setiap CostEntry punya satu pemilik biaya (Agency, Brand, atau Campaign) tanpa duplikasi; biaya Shot bersama dicatat sekali di level Ad, dan alokasi per Variant hanya tampilan laporan. Simpan mata uang dan unit asli provider. Jika laporan memakai rupiah, catat kurs serta tanggal konversi yang disepakati.

**Kontrak operasi.** API minimum mencakup buat campaign, buat versi storyboard, render shot, pilih take, ekspor, ajukan review, setujui atau revisi, hubungkan akun, jadwalkan atau batalkan publikasi, cek status, dan baca laporan. Setiap operasi panjang mengembalikan job ID. Perubahan storyboard atau approval membawa versi yang terakhir dibaca agar edit bersamaan tidak menimpa pekerjaan orang lain. Hak akses diperiksa sebelum eksekusi worker dan saat keluaran diserahkan.

**Status yang harus dipahami operator.** Alur kreatif bergerak dari draf ke produksi, Final Video QC, Brand Approval bila diwajibkan mandat, lalu disetujui atau perlu revisi. Alur distribusi dimulai dari jadwal, persiapan media, pengiriman, lalu terbit terkonfirmasi. Sediakan status terpisah untuk perlu tindakan, status eksternal belum pasti, gagal, atau dibatalkan. Jika pembatalan bertepatan dengan pengiriman, periksa status kanal sebelum memberi konfirmasi pembatalan.

## 5. Rencana pengembangan engine sesuai Workflow V2

**Step 01–02 — karakter.** Operator membuat atau memperhalus master di luar platform. Platform mengimpor hasil beserta Usage Grant. Pilih portrait, tiga sudut referensi, dan uji kontinuitas di dua scene. Simpan versi master yang dipakai setiap shot. Baseline visual dokumen memakai GPT Image 2.

**Step 03 — lingkungan.** Gunakan referensi karakter dan lingkungan berizin untuk keyframe. Periksa perspektif, cahaya, proporsi, dan rambut pada still sebelum membayar animasi.

**Step 04–05 — suara dan talking avatar.** Uji ElevenLabs Voice Design serta jalur HeyGen Avatar 4 yang diperlihatkan dalam dokumen. Untuk setiap rute API simpan hasil uji aktual. Periksa artikulasi nama brand, angka, jeda, ekspresi, dan lip-sync pada dua kalimat bahasa Indonesia. Sediakan impor audio atau take editor saat jalur otomatis belum mencapai mutu pilot.

**Step 06–07 — storyboard dan produk.** Mulai brief sejak kickoff. Per shot simpan naskah, durasi, metode, referensi, dan syarat lolos. Untuk SKU sediakan foto kemasan terbuka/tertutup, close-up label, contoh warna dan footage tangan bila relevan.

**Step 08–09 — keyframe dan interaksi.** Untuk reveal dengan gerak kecil, uji image-to-video. Untuk kontak tangan, aplikasi pada bibir, bukti warna dan logo close-up, gunakan footage asli sebagai rute pilot. Motion transfer dapat dicoba dengan anggaran eksperimen terpisah.

**Step 10–12 — produksi, finishing dan delivery.** Buat audio dulu, kunci durasi, jalankan shot independen, pilih take, lalu encode master dan preview. Periksa master setelah encode agar subtitle, audio, atau detail kemasan yang rusak pada kompresi dapat ditemukan.

**Eksperimen setelah baseline.** Kandidat dari lampiran SOP mencakup Qwen-Image-Edit untuk visual, Wan2.2-S2V untuk presenter, dan Wan2.2-Animate untuk aksi. Bandingkan dengan referensi, batas iterasi, dan panel yang sama. Tahap 2 memakai model terkelola per detik. Pada tahap 3 pindahkan satu komponen ke self-hosting hanya jika kualitas yang diterima, biaya menyeluruh, kebutuhan perangkat, dan waktu operasi memenuhi target agensi.

## 6. Uji kualitas, pemasaran dan ekonomi produksi

Panel di luar aplikasi menggunakan 24 video AI dan 8 kontrol manusia berizin. Acak dan sembunyikan sumber. Gunakan 3 Panel Rater valid per video. Natural membutuhkan minimal dua skor 4 atau 5. Keluarkan rater yang memberi skor ≤2 pada lebih dari separuh kontrol, dan ganti jika perlu. Batch valid bila sedikitnya enam kontrol Natural. Kunci protokol sebelum sesi. Panel mengukur sampel berkala.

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

1. **Fungsional end-to-end.** Account manager membuat brief, editor membuat dua varian, Brand Approver meminta revisi lalu menyetujui, publisher menyerahkan atau menerbitkan, dan laporan menampilkan hasil masing-masing. Rekam bukti dari UI sampai ID eksternal atau bukti manual.
2. **Isolasi Brand dan peran.** Gunakan akun uji yang ditugaskan ke brand berbeda. Pastikan pencarian, unduhan, komentar, daftar jadwal, dan laporan hanya berisi materi yang diizinkan. Cabut anggota dan periksa akses berikutnya. Kegagalan isolasi memblokir pilot.
3. **Versi dan hak.** Ubah naskah, SKU, caption dan akun setelah persetujuan secara terpisah. Verifikasi bahwa kebutuhan render atau review dihitung sesuai perubahan. Uji hak karakter yang berakhir di antara waktu penjadwalan dan waktu tayang.
4. **Kegagalan parsial.** Simulasikan kuota provider, timeout setelah submit, worker restart setelah publish, callback ganda, token dicabut dan pembatalan bersamaan. Pastikan status dapat ditelusuri, antrean dapat dipulihkan, dan tidak ada biaya atau unggahan ganda yang tidak terjelaskan.
5. **Kapasitas.** Tetapkan volume target saat kickoff. Sebagai profil awal, jalankan 10 editor simulasi dan 20 permintaan render bercampur job publikasi di staging. Catat p95 waktu respons metadata, delay jadwal, antrean vendor, dan sisa pagu. Pisahkan kemacetan internal dari waktu render vendor.
6. **UAT dan rilis.** PO memeriksa kelengkapan alur, creative lead menerima kualitas tayang, tech lead membuktikan isolasi dan restore, publisher menunjukkan bukti kanal, dan pemilik anggaran menerima biaya. Temuan salah akun, paparan data klien lain, publikasi versi belum disetujui, atau pengiriman ganda yang belum teratasi memblokir jalur terdampak.
7. **Peluncuran terbatas.** Aktifkan satu brand dahulu dengan batas biaya dan sakelar publikasi per kanal. Tinjau insiden dan biaya setiap hari selama lima hari kerja pertama. Perluas ke brand berikutnya setelah hasil diterima dan kegagalan kritis ditutup. Simpan prosedur rollback untuk aplikasi dan prosedur koreksi terpisah bagi konten yang sudah tayang.

## 9. Tim, kapasitas, dan keputusan anggaran

Baseline aktif memakai satu pengembang. Estimasi awal 5,5 FTE selama 16 minggu menjadi pembanding historis. Sesudah empat minggu pertama M2, gunakan fitur yang benar-benar diterima, waktu kerja dan hambatan eksternal untuk memperkirakan tanggal M2–M4.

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

- [Blueprint Platform Video Marketing](https://chatgpt.com/library?file_id=libfile_eb09b5ba9b00819192567ac0e304adfc&account_id=personal), cakupan agensi, pemisahan brand, fitur, dan pilot.
- [End-to-End Realistic AI UGC Workflow V2](https://chatgpt.com/library?file_id=libfile_7142bbda8c9c8191a73e7d04fdf98db6&account_id=personal), Step 01–05 untuk baseline kreator, Step 06–12 untuk R&D produksi, serta lampiran untuk contoh eksekusi dan QC.
