# Platform Overview — AI Video Marketing Platform for Agency

Status: baseline pengenalan produk dan keputusan domain hasil ronde 1–4 · 13 Desember 2026

## 1. Tujuan dan cakupan

Platform web end-to-end untuk satu Agency yang mengelola video marketing bagi banyak Client dan Brand. Platform menghubungkan AI Creative Studio, Agency Management, dan Marketing Operations dari brief sampai pengukuran hasil. Workflow V2 menjadi baseline kualitas produksi; aplikasi mengorkestrasi langkah yang telah terbukti melalui API Provider dan menyediakan impor terkontrol bila diperlukan.

Pilot 16 minggu: satu Agency, dua Client, tiga Brand, satu bahasa (Indonesia), video vertikal 9:16, distribusi organik, dan keempat pilot produksi, operasi agensi, distribusi, serta pemasaran. Pilot awal menggunakan satu SKU lipstik, satu Character, video 25 detik, dan dua Variant hook. Cakupan tidak terbatas pada kosmetik.

Dokumen pendamping:
- [Blueprint Platform Video Marketing](Blueprint_Platform_Video_Marketing.md)
- [Rencana Pengembangan Platform Video Marketing Agensi](Rencana_Pengembangan_Platform_Video_Marketing_Agensi.md)
- End-to-End Realistic AI UGC Workflow V2 (dokumen SOP produksi).
- GLOSSARY.md dan ADR pada repository menjadi acuan istilah dan keputusan arsitektur; overview ini tidak menggantikan dokumen tersebut.

Keputusan domain pada dokumen ini memperjelas blueprint; apabila pilihan stack awal atau istilah pada blueprint berbeda, gunakan keputusan eksplisit ronde 1–4 (terutama PostgreSQL, Laravel, Ad, Storyboard Version, Video Version, Publication Package). Perubahan scope bisnis memerlukan keputusan perubahan yang eksplisit.

## 2. Peran pengguna

- **Agency Admin**: konfigurasi Agency, akses, Client, Brand, Category, Provider, kebijakan dan anggaran.
- **Account Manager**: onboarding dan brief Client, penugasan, Campaign, tenggat, komunikasi, komentar dan monitoring.
- **Editor**: merancang storyboard, Character, media, Shot, Take, assembly dan revisi; hanya mengakses Brand yang ditugaskan.
- **QC Reviewer**: Take QC dan Final Video QC berbasis PASS/FAIL per aspek kritis.
- **Brand Approver**: menyetujui atau meminta revisi Publication Package sesuai Brand Mandate dan Brand Assignment. Wajib login.
- **Publisher**: koneksi akun, jadwal, distribusi, konfirmasi manual dan Takedown Task.
- **Panel Rater**: penilai independen pada Naturalness Evaluation; tidak diberi identitas sumber video selama tes.

Satu pengguna boleh memiliki beberapa role bila berwenang. Editor dapat menjalankan QC atas Take buatannya sendiri jika Brand Mandate mengizinkan; pembuat dan pemeriksa tercatat. Brand Mandate dapat mewajibkan Segregation of Duties. Account Manager tidak memiliki persetujuan terpisah secara default.

## 3. End-to-end platform workflow

```mermaid
flowchart TD
    A[Agency, Client dan Brand Onboarding] --> B[Brand Kit, Product dan Approved Claim]
    B --> C[Character dan Voice Studio]
    C --> D[Campaign Brief]
    D --> E[Ad dan Variant]
    E --> F[Storyboard Version dan Shot]
    F --> G[Render Job melalui Provider atau media import]
    G --> H[Take QC]
    H -->|FAIL| G
    H -->|PASS| I[Selected Take]
    I --> J[Auto Assembly atau External Finish]
    J --> K[Final Video QC]
    K -->|FAIL| F
    K -->|PASS| L[Publication Package]
    L --> M{Mandat Approval terpenuhi?}
    M -->|Revision Request| F
    M -->|Ya| N[Scheduling dan Publishing]
    N --> O[Analytics dan Client Reporting]
    O --> P[Creative Optimization]
    P --> D
```

### 3.1 Client dan Brand onboarding

Agency Admin atau Account Manager membuat struktur Agency → Client → Brand, mengundang anggota, memberikan Brand Assignment, mengatur Brand Mandate, Brand Budget dan peran. Asset dan job hanya boleh diakses oleh pihak yang berwenang, termasuk ketika dieksekusi oleh background worker.

Brand Mandate berversi mengatur QC, kebutuhan internal approval opsional, Brand Approval (ANY atau ALL; default ANY), Brand Approver yang berwenang, Publisher, Segregation of Duties, hak penggunaan serta referensi Brand Budget. Campaign dapat menggunakan pagu teralokasi di bawah Brand Budget tanpa melewati batas yang berlaku.

### 3.2 Brand Kit dan Product onboarding

Editor menyiapkan identitas Brand, gaya bahasa, logo, CTA dan Product/SKU, berikut product reference pack: foto kemasan dan label, kondisi terbuka/tertutup, sudut berbeda, warna/swatch asli, ukuran, serta footage produk berizin.

Approved Claim dimiliki Brand dengan cakupan seluruh Brand atau satu/beberapa Product/SKU. Claim memiliki versi, sumber pendukung, status dan masa berlaku. Naskah/Shot dan Publication Package harus mereferensikan Approved Claim yang digunakan secara eksplisit; tidak hanya menyimpan teks bebas.

Product Category dikelola Agency sebagai taksonomi datar. Usage Grant yang eksklusif diperiksa berdasarkan irisan ID kategori dan periode, tidak berdasarkan hierarki atau dugaan semantik pesaing. Kategori yang mencakup beberapa Product dapat dimiliki satu Brand.

### 3.3 Character dan Voice Studio

Gunakan Character sebagai istilah domain, bukan Avatar, Model, atau Influencer sebagai sinonim. AI Model dan nama produk Provider tetap dapat memakai istilah teknis resminya.

1. Buat atau pilih Character.
2. Generate master portrait dan pilih referensi utama.
3. Siapkan multi-angle reference dan uji kontinuitas di beberapa scene.
4. Buat atau pilih Voice dan uji pelafalan bahasa Indonesia.
5. Terbitkan Character Version dan Voice Version.
6. Dokumentasikan ownership, Usage Grant, cakupan Brand/Category/channel, eksklusivitas dan masa berlaku.

Default Character adalah Brand-exclusive; Agency-owned Character dapat dilisensikan dengan Usage Grant. Sistem menolak tumpang tindih eksklusivitas kategori dan periode yang dilarang. Tidak ada penggunaan lintas Brand secara otomatis.

Character Version memiliki satu Voice Version default per bahasa. Hak wajah dan Voice dikelola terpisah. Campaign menetapkan default versi untuk setiap Character, kemudian Ad/Variant menggunakan versi yang dikunci; upgrade eksplisit menciptakan revisi, tidak mengubah produksi lama. Voice Version dan Product Asset Version aktual ikut dikunci pada produksi.

### 3.4 Campaign dan Ad

Account Manager membuat brief: tujuan, audiens, Product/SKU, Approved Claim, target deliverable, bahasa, kanal, tenggat dan Campaign Budget. Editor menggunakan brief untuk menyusun Ad, yaitu satu konsep kreatif dan naskah dasar. Variant mengubah hook, CTA, atau pendekatan kreatif; format dan bahasa tambahan merupakan ekspansi setelah MVP.

### 3.5 Storyboard dan Shot

Editor menyusun storyboard dalam draft yang dapat diedit. Storyboard Version adalah snapshot immutable yang digunakan Render Job/assembly dan mencegah perubahan bersamaan menimpa hasil. Snapshot mencakup urutan Shot, naskah, panjang adegan, referensi, Production Route, versi aset, Selected Take (jika tersedia), trim dan kriteria penerimaan.

Shot dimiliki Ad dan dapat dirujuk oleh Storyboard Version beberapa Variant. Perubahan substansial konsep/dialog/aksi dapat membuat Shot baru atau revisi/fork Shot; perubahan trim, urutan atau Selected Take hanya membuat Storyboard Version baru. Regenerasi berdasarkan Shot yang sama menghasilkan Take baru, bukan menimpa Take atau selalu membuat Shot baru.

### 3.6 AI Production Engine

Orchestrator menjalankan Step 01–12 Workflow V2 sesuai input yang tervalidasi. Pilih Production Route per Shot:

- Full-AI Generation: seluruh media Shot dari AI, bila hasil lolos QC.
- Hybrid Generation: kombinasi AI dan real footage.
- Real Footage: impor media asli berizin.
- Motion Transfer: animasi berdasarkan referensi gerak berizin.

Baseline memilih AI talking Character untuk presenter, dan real footage untuk packshot, kontak tangan/bibir, demonstrasi atau bukti warna yang sulit. Full-AI pada interaksi kompleks hanya digunakan setelah benchmark dan QC terbukti.

Render Job menyimpan snapshot input, versi Provider/AI Model, parameter, job ID eksternal, status, biaya/reservasi, output dan kegagalan. Gunakan Provider Adapter untuk image, voice, talking clip dan animasi; uji kemampuan API aktual (bukan asumsi kesetaraan UI dan API). Audio dibuat lebih dahulu untuk mengunci timing; jalankan Shot independen paralel sesuai kuota/pagu. Impor terkontrol tersedia saat API belum memenuhi kebutuhan. Retry terbatas dan status eksternal tidak pasti harus direkonsiliasi sebelum retry berbayar.

### 3.7 Take QC, selection dan Selective Regeneration

Take adalah satu kandidat hasil generasi atau impor untuk Shot. Take immutable dan seluruh percobaan termasuk yang gagal tercatat. QC Reviewer menentukan PASS/FAIL per aspek kritis, bukan skor 1–5. Aspek antara lain identitas, lip-sync, naturalness visual yang tampak, akurasi produk, interaksi, artefak dan hak aset.

Editor memilih Selected Take dari kandidat PASS. Draft boleh belum memiliki Selected Take; storyboard yang akan digunakan assembly membutuhkan tepat satu Selected Take pada setiap Shot. Perubahan pilihan melahirkan Storyboard Version baru. Selective Regeneration selalu membuat Take baru dan hanya menjadwalkan ulang dependensi yang terdampak.

Shot bersama yang memiliki Take baru tidak otomatis mengubah Video Version lama: Editor memilih apakah Variant tertentu menggunakan kandidat baru. Jika Take sebelumnya terbukti cacat kritis, lakukan Publication Hold atau Takedown Task terhadap publikasi terdampak walaupun versi lama immutable.

### 3.8 Assembly dan finishing

Auto-assembly melalui template FFmpeg: urutan Shot, trim, speech/VO, musik berizin, subtitle, overlay CTA dan AI Disclosure; output master 1080×1920, 30 fps, MP4 H.264 sebagai target awal, plus preview, cover, captions dan manifest. UI menyediakan kontrol editing dasar; browser-based professional timeline editor di luar MVP.

Video Version adalah immutable output beserta metadata, checksum, Storyboard Version, manifest dan provenance. Untuk assembly internal, manifest menghubungkan Selected Take dan aset yang benar-benar digunakan. External Finish memungkinkan ekspor aset untuk finishing di DaVinci dan impor hasil. Video Version external finish merujuk ke Storyboard Version dasar, mencatat aset/klaim tambahan dan metadata; manifest dasar tidak menjamin isi final identik. Final Video QC harus memeriksa hasil aktual. Perubahan Take yang relevan memerlukan finishing ulang, bukan propagasi otomatis.

### 3.9 Final Video QC dan Approval

QC Reviewer memeriksa seluruh video aktual: identitas, kontinuitas, produk/warna/skala, audio, lip-sync, subtitle, klaim, hak penggunaan, disclosure, framing dan spesifikasi teknis. Seluruh aspek kritis harus PASS; skor rata-rata tidak dapat menutupi kegagalan kritis. Final Video QC PASS merupakan gerbang penerimaan internal default. Internal approval tambahan dapat diwajibkan melalui Brand Mandate, terpisah dari QC.

Publication Package adalah snapshot immutable dari Video Version, caption, cover, AI Disclosure, akun dan kanal tujuan, serta dependensi Approved Claim/hak penggunaan. Approval mereferensikan versi paket dan mandat yang berlaku, bukan Variant yang bisa berubah. Brand Approver login, memberi komentar bertimestamp, menyetujui atau meminta revisi; semua keputusan tercatat.

ANY (default) berarti minimal satu Brand Approver yang berwenang; ALL berarti seluruh pihak wajib menyetujui. Revision Request yang sah dari salah satu approver memblokir publikasi dan mengembalikan paket ke revisi. Perubahan caption/cover/akun dapat membuat paket baru tanpa render video ulang; perubahan video membuat Video Version baru. Keduanya memerlukan approval yang berlaku kembali.

### 3.10 Scheduling dan publishing

Publisher membuat Publication Intent per akun, kanal dan waktu dari Publication Package yang memenuhi Brand Mandate. Pemeriksaan terakhir mencakup approval, hak wajah/suara/asset, Approved Claim, AI Disclosure, status QC, kuota dan otorisasi akun.

- Instagram Reels: otorisasi akun, container, status ready, publish dan media ID aktual jika izin tersedia.
- TikTok: paket MP4, caption, cover, instruksi disclosure, pengingat dan konfirmasi manual berupa tautan/waktu tayang. Tidak mengandalkan Direct Post pada MVP untuk use case internal agensi.

Simpan intent dan event antrean atomik (transactional outbox), Publication Attempt dan status tidak pasti; rekonsiliasi sebelum retry. Jika sebuah akun belum tersedia, studio dan paket manual tetap dapat digunakan. Status manual berbeda dari konfirmasi API.

**Perubahan hak/claim setelah jadwal:** dependency analysis mencari semua Video Version/Publication Package terdampak (termasuk External Finish dari referensi dasar dan deklarasi tambahan). Belum dikirim → Publication Hold; sedang dikirim → rekonsiliasi status; sudah tayang → Takedown Task untuk Publisher (tindakan dan konfirmasi manual, tanpa hapus otomatis). Notifikasi dan audit trail wajib. Approval lama tidak menghapus kebutuhan validasi ulang.

### 3.11 Analytics, Client Reporting dan optimization

Hubungkan konfirmasi publikasi/post ID ke Publication Package, Video Version dan Variant. Simpan Metric Snapshot dengan sumber, definisi dan waktu sinkronisasi; data belum tersedia tidak boleh dianggap nol. Bandingkan views, engagement, retention/spot completion, serta konversi jika atribusi tersedia. Perbandingan Variant memperhitungkan kanal, periode dan distribusi audiens, bukan klaim kausal tanpa kontrol.

Agency Dashboard mengikuti target deliverable, tenggat, review tertahan, biaya dan status tayang; Client hanya melihat laporan serta materi Brand yang ditugaskan. Creative optimization menggunakan data ini untuk brief, hook, CTA, template atau pemilihan Provider berikutnya.

## 4. Contoh konkret — Rose Lipstick

Satu Campaign: Rose Lipstick Launch. Satu Ad; Character Nadia v1 dan Voice Indonesia v1 terkunci; SKU dan klaim disetujui; 9:16, 25 detik. Naskah presenter bersifat promosi, bukan testimoni rekaan atas pengalaman pribadi.

| Shot | Durasi | Aktivitas | Production Route awal |
| --- | --- | --- | --- |
| S01 | 0–4 s | Hook presenter | AI talking Character |
| S02 | 4–8 s | Product Reveal | Real Footage |
| S03 | 8–15 s | Satu sapuan produk | Real Footage |
| S04 | 15–20 s | Swatch/hasil warna asli | Real Footage |
| S05 | 20–25 s | CTA presenter | AI talking Character |

Variant A dan B berbeda hanya hook. Variant B merujuk media S02–S05 yang sama, sehingga hanya Generate/Select Take untuk hook baru. Render ulang hook tidak mengubah Video Version A yang sudah disetujui. Jika S03 invalid secara kritis, Hold berlaku pada semua materi terdampak. Revisi menyimpan tambahan biaya, kembali ke QC dan approval, lalu dijadwalkan.

## 5. Domain model ringkas dan invariants

- Agency → Client → Brand; Brand Assignment mengikat akses per Brand.
- Brand → Product/SKU, Approved Claim, Product Category, Brand Mandate, Brand Budget, Social Account.
- Character/Voice dan Asset memiliki Version serta Usage Grant yang dapat dicabut/berakhir.
- Brand → Campaign → Ad → Variant → Storyboard Version. Shot dimiliki Ad dan dapat digunakan bersama antar-Variant; Shot → Take; Selected Take dicatat per snapshot storyboard.
- Storyboard Version → Video Version (assembly internal atau external finish) → Publication Package → Approval / Publication Intent / Publication Attempt → Metric Snapshot.
- Render Job, Budget Reservation dan Cost Entry terkait Campaign/Shot/Take. Pagu harus di-reserve atomik sebelum submit job; simpan biaya gagal dan status rekonsiliasi.
- Publication Hold dan Takedown Task mereferensikan dependensi serta status publikasi aktual.

Invariant: tidak ada media lama yang ditimpa; approval tidak berpindah otomatis ke versi baru; tidak ada biaya tanpa jejak; tidak ada distribusi pada akun/Brand yang tidak berwenang; perubahan hak/claim memblokir materi terdampak; setiap publish/retry yang ambigu direkonsiliasi.

## 6. Naturalness Evaluation

QC operasional adalah PASS/FAIL pada Take dan video final. Naturalness Evaluation terpisah dari QC/Approval, dilakukan berkala terhadap sampel oleh Panel Rater independen dengan skor 1–5. Tidak menahan pengiriman setiap video, tetapi dapat menjadi gate penerimaan pilot/provider/Production Route.

Protokol pilot usulan yang disepakati ronde 4: 24 video AI + 8 video manusia berizin sebagai kontrol, acak dan blind, 3 Panel Rater valid per video, Natural bila minimal 2 memberi 4/5 atau 5/5. Panel valid bila minimal 6/8 video kontrol Natural. Rater yang memberi ≤2 pada lebih dari separuh kontrol dapat dikeluarkan hanya berdasarkan aturan terkunci sebelum sesi, dan digantikan bila penilaian valid kurang dari tiga. Laporkan sampel, numerator, denominator, ketidakpastian, dimensi dan kegagalan. Threshold pilot bukan bukti 99%; 99% Human-like Rate adalah ambisi evaluasi populasi yang membutuhkan sampel representatif dan studi lanjutan. CTR/CVR tidak menggantikan penilaian realisme.

## 7. Biaya dan kemampuan operasional

Cost Ledger menghitung penggunaan Provider dan biaya produksi eksternal langsung yang dilacak, dari estimasi, reservasi, biaya terkonfirmasi, gagal, hingga koreksi. Laporkan biaya per Take, Video Version, Variant, Campaign, Brand dan Client, termasuk percobaan yang ditolak. Brand Budget satu sumber kebenaran yang dirujuk Brand Mandate; Campaign Budget dibatasi alokasi/pagu Brand. Pagu eksperimen Rp2–5 juta/bulan adalah usulan, bukan tarif aktual. Penagihan, harga jual, margin, invoice dan SaaS billing di luar MVP. Ukur pula waktu operator, biaya footage, hosting dan biaya tenaga kerja terpisah saat evaluasi ekonomi pilot. Dashboard Client tidak menampilkan rincian vendor internal.

## 8. Arsitektur implementasi

- Aplikasi modular monolith: Laravel 13 + Inertia React; PostgreSQL untuk metadata/transaksi, object storage privat kompatibel S3 untuk media, FFmpeg untuk pemrosesan; Python worker jika adapter memerlukan.
- Modul identitas/otorisasi, Brand & assets, Campaign/storyboard, produksi, review, distribusi, laporan dan cost management; kontrak antar modul jelas.
- Queue persistent dengan render dan publish worker terpisah; baseline database queue bisa berkembang ke broker lain. Retry terbatas, deduplication, idempotency, transactional outbox, rekonsiliasi Provider, concurrency control, reservasi anggaran, audit trail dan restore.
- Provider abstraction: proprietary API baseline → managed open-source inference → self-hosting bila benchmark manfaat ekonomi, kualitas dan operasi terbukti. Cloud CPU untuk orchestrator/encoding; GPU on-demand jika eksperimen memang memerlukan.
- Integration test PostgreSQL untuk perilaku transaksi, constraint, JSONB dan concurrency; SQLite tidak menggantikan uji tersebut.
- Preview privat dan akses file terbatas; akses diperiksa juga pada worker/ekspor. Backup metadata dan media berversi, uji restore dan checksum; observability dan runbook.

## 9. Cakupan MVP dan 16 minggu

Seluruh 14 fitur: Agency Dashboard; Client/Brand/Team; Brand Kit & SKU; Campaign/Brief; Character/Voice; Storyboard; AI Engine & Import; Take/Selective Regeneration; Finishing/QC; Client Portal/Approval; Social Account; Calendar/Publishing; Analytics/Reporting; Budget/Cost.

| Sprint | Minggu | Hasil minimum |
| --- | --- | --- |
| 1 | 1–2 | Baseline klip presenter/interaksi, akses Provider dan kanal, rubrik, hak aset dan pagu |
| 2 | 3–4 | Fondasi multi-Client/Brand, identitas, akses, private asset dan media job awal |
| 3 | 5–6 | Brand Kit, Character, Campaign, storyboard dan Variant |
| 4 | 7–8 | Integrasi AI engine, Take, selective regeneration dan biaya |
| 5 | 9–10 | Assembly, final QC, Client portal, revision dan Approval |
| 6 | 11–12 | Social account, kalender, Instagram API jika tersedia, paket manual TikTok |
| 7 | 13–14 | Analytics, cost ledger, laporan dan kesiapan operasi/restore |
| 8 | 15–16 | UAT dua Client/tiga Brand, pilot terbatas, hasil kualitas dan keputusan rilis |

Akses kanal dan aset berizin sudah dimulai Sprint 1; tahapan berjalan paralel sesuai dependensi. Jika otorisasi eksternal menahan publikasi, studio dapat dirilis terpisah sambil menandai status integrasi terbuka. Tidak menghapus fitur distribusi/reporting dari target 16 minggu. Paid ads, multi-agency SaaS, billing, timeline editor kompleks dan format/bahasa tambahan merupakan ekspansi.

## 10. Navigasi aplikasi

1. Agency Dashboard
2. Clients & Brands (Brand Mandate, Team Assignment)
3. Product Library (Product Category, Asset Version dan Approved Claim)
4. Character & Voice Studio (Usage Grant dan Version)
5. Campaign Manager (Ad dan Variant)
6. Video Production Studio (Storyboard, Shot, Take)
7. Video Finishing (Auto Assembly dan External Finish)
8. Quality & Approval (QC, Publication Package, revision)
9. Publishing Calendar (Publication Hold dan Takedown Task)
10. Analytics & Reports (Metric Snapshot dan Variant)
11. Cost Management (Budget Reservation dan Cost Entry)
12. Administration (roles, policy, Provider, audit)

Prinsip: Brief → Create → Generate → Validate → Approve → Publish → Measure → Optimize. Keputusan dan audit terpelihara sepanjang alur; pemilihan model, media, hak, kualitas dan biaya dapat ditelusuri.
