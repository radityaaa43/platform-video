# Blueprint platform video marketing AI untuk agensi
Rancangan produk v0.2 · 13 Desember 2026

## 1. Cara kerja agensi dan klien

Agensi mengelola portofolio klien. Satu klien dapat memiliki beberapa brand. Setiap brand memiliki produk, karakter yang boleh digunakan, kampanye, dan akun media sosial. Setiap kampanye memiliki brief, storyboard, varian video, jadwal tayang, dan laporan. Setiap unggahan merujuk pada versi video dan akun brand yang dipilih.

**Contoh.** Klien A memiliki brand skincare dan kosmetik. Klien B memiliki brand kopi. Account manager yang ditugaskan pada ketiganya melihat seluruh tenggat dalam kalender agensi. Reviewer kosmetik membuka materi kosmetik yang dibagikan kepadanya. Editor yang berpindah ke kampanye kopi melihat produk, karakter, dan akun tujuan yang diizinkan untuk brand kopi.

**Alur penugasan dan persetujuan.** Account manager mencatat brief, jumlah video yang dijanjikan, anggaran, tenggat, dan pihak yang berwenang menyetujui. Tim kreatif menyiapkan naskah dan storyboard. Setelah disepakati, editor memproduksi per adegan dan reviewer internal memeriksa hasilnya. Jika mandat brand memerlukan persetujuan klien, portal menampilkan video, caption, dan kanal tujuan kepada perwakilan yang ditunjuk. Permintaan revisi memuat komentar bertimestamp. Publisher menjadwalkan versi yang telah disetujui sesuai mandat brand. Perubahan materi tayang setelah persetujuan mengembalikan versi terkait ke tahap review.

**Cakupan pilot.** Usulan awal menggunakan satu agensi, beberapa brand klien, video vertikal berbahasa Indonesia, dan distribusi organik. Pembelian media berbayar dapat ditambahkan melalui integrasi Ads Manager terpisah. Akses tim agensi, akses reviewer klien, dan keputusan kelak menawarkan platform kepada agensi lain merupakan keputusan terpisah.

## 2. Layar dan objek utama

- **Dashboard agensi.** Tampilkan kampanye aktif, penanggung jawab, video yang dijanjikan dan selesai, tenggat, materi yang menunggu persetujuan, serta anggaran per klien. Kalender gabungan dapat difilter menurut klien, brand, atau anggota tim.
- **Portal klien.** Reviewer melihat materi yang dibagikan untuk brand yang ditugaskan kepadanya, memberi komentar pada detik tertentu, dan menyetujui versi final sesuai mandat. Laporan klien berisi deliverable serta performa yang disepakati. Rincian biaya vendor dan catatan kerja internal hanya tersedia bagi peran agensi yang berwenang.
- **Brand & Products.** Simpan pedoman visual, gaya bahasa, CTA, SKU, foto resmi, swatch, logo, dan klaim yang disetujui beserta sumbernya. Aset memiliki pemilik, versi, dan cakupan penggunaan. Pisahkan akses per brand.
- **Character Library.** Simpan master portrait, profil samping, ekspresi senyum, waist-up, suara, sampel pelafalan, dan hasil uji lintas lingkungan. Catat hak pemakaian wajah dan suara. Bedakan karakter eksklusif brand dan karakter milik agensi yang dapat dilisensikan ke brand tertentu. Simpan brand yang diizinkan, kanal, dan masa penggunaan. Periksa hak saat karakter dipilih dan saat video dijadwalkan untuk tayang. Kunci satu versi karakter untuk setiap produksi.
- **Campaigns.** Simpan brief, audiens, tujuan, bahasa, tenggat, pagu biaya, produk, kanal, serta KPI. Satu kampanye menampung beberapa konsep dan variasi hook atau CTA.
- **Storyboard Studio.** Satu kartu per shot memuat tujuan, durasi, teks ucapan, voice-over, referensi, framing, gerakan, metode produksi, serta kriteria kelulusan. Editor bisa mengganti urutan shot, memilih take, atau membuat varian dengan membagikan shot yang sama.
- **Production & Review.** Perlihatkan estimasi dan biaya aktual, progres antrean, perbandingan kandidat, komentar bertimestamp, dan perubahan yang masih perlu persetujuan. Izinkan unggahan footage nyata.
- **Channels & Calendar.** Petakan akun ke brand, catat izin koneksi, siapkan caption, cover, keterbukaan penggunaan AI atau promosi, zona waktu, dan tanggal tayang per kanal. Tampilkan status setiap tujuan secara independen.
- **Performance.** Hubungkan ID unggahan dengan versi materi dan metrik yang tersedia. Tampilkan waktu pengambilan dan definisi metrik per kanal. Konversi memerlukan sumber tambahan seperti tautan kampanye dan event pembelian.

## 3. Pemetaan SOP V2 ke engine

Bagian I dokumen merupakan baseline kreator. Bagian II merupakan rancangan R&D untuk memperluasnya menjadi iklan. Nama model di bawah merujuk ke SOP. Akses API, hak penggunaan, dan kesetaraan hasil UI/API perlu diuji pada akun yang akan digunakan.

1. **Step 01–02, karakter.** Karakter yang sudah ada masuk ke refinement. Karakter baru dibuat dari deskripsi, dipilih dari beberapa kandidat, lalu diperhalus bila perlu. Simpan master dan tiga sudut referensi. Baseline visual menggunakan GPT Image 2 sesuai dokumen.
2. **Step 03, lingkungan.** Pasangkan referensi karakter dengan foto lingkungan berizin. Reviewer memeriksa kontinuitas identitas, arah cahaya, pose, perspektif, dan latar.
3. **Step 04–05, suara dan talking avatar.** Rancang serta pilih suara melalui ElevenLabs Voice Design. Hasilkan speech, dengarkan, lalu pasangkan dengan still scene. Baseline dokumen memakai HeyGen Avatar 4 melalui antarmuka ElevenLabs. Lakukan tes pendek sebelum render seluruh dialog.
4. **Step 06–07, storyboard dan produk.** Mulai brief sejak awal. Setelah karakter dipilih, kunci naskah, shot list, dan reference pack SKU. Simpan foto produk terbuka dan tertutup, close-up label, contoh ukuran dan warna, serta footage aksi bila tersedia.
5. **Step 08–09, keyframe dan interaksi.** Setujui komposisi manusia–produk sebelum animasi. Untuk reveal sederhana, coba image-to-video dengan gerak kecil. Untuk jari menyentuh bibir, membuka tutup, atau menunjukkan warna yang dijual, prioritaskan demonstrasi atau packshot nyata. Jika gerakan sintetis merusak produk, ganti shot dengan footage.
6. **Step 10–12, produksi dan delivery.** Render audio terlebih dahulu untuk menentukan timing. Jalankan shot independen secara paralel. Satukan take terpilih, VO, caption, CTA, musik berizin, dan cover. Periksa video setelah pengodean akhir, lalu ekspor MP4 beserta metadata dan catatan persetujuan.

**Opsi eksperimen dari lampiran V2.** Bandingkan Qwen-Image-Edit-2511 untuk visual, Wan2.2-S2V untuk talking, dan Wan2.2-Animate untuk gerak dengan baseline yang sama. Uji suara Indonesia memakai sampel brand sebelum mengganti komponen voice. Catat durasi, biaya per detik yang diterima, tingkat pengulangan, dan kegagalan per kelas shot. Biaya per detik diterima = seluruh biaya percobaan / durasi klip yang lolos. Jika tidak ada klip yang lolos, laporkan kegagalan.

## 4. KPI realisme dan penerimaan

Usulan definisi operasional “99% human-like” adalah 99% video final mendapat nilai natural dari panel target pada kondisi uji yang ditetapkan. Ini ambisi pilot, belum merupakan hasil pengukuran. Susun sampel terpisah dari aset yang dipakai menyetel prompt, dengan variasi karakter, cahaya, dialog Indonesia, durasi, dan interaksi produk. Acak urutan bersama contoh rekaman manusia dengan konteks serupa. Sembunyikan asal produksi selama penilaian dan ungkapkan setelah sesi.

Contoh aturan yang perlu disepakati sebelum tes: tiga reviewer independen per video dan sekurangnya dua memberi skor 4 atau 5 dari 5 untuk naturalitas. Laporkan jumlah video yang lulus dibagi jumlah video yang dinilai, ukuran sampel, serta interval ketidakpastian. Pisahkan hasil per jenis shot, tingkat kelulusan percobaan pertama, dan jumlah render ulang agar seleksi take tidak menyamarkan biaya. Satu pilot kecil cukup untuk menemukan cacat dan belum cukup untuk membuktikan angka 99% berlaku umum.

Kelayakan tayang dinilai terpisah. Wajah berganti, lip-sync jelas meleset, SKU/warna keliru, jari menembus produk, klaim tanpa dukungan, atau hak aset kedaluwarsa mengembalikan versi ke editor. Ukur kelulusan realisme pada layar ponsel dengan audio, lalu periksa detail kontak tangan dan label pada frame kritis.

## 5. Arsitektur implementasi awal

- **Aplikasi web + API modular.** Mulai dengan aplikasi web untuk studio dan persetujuan, PostgreSQL untuk metadata, serta object storage untuk master, speech, take, dan ekspor. Terapkan akses berdasarkan keanggotaan agensi, penugasan klien/brand, serta peran. Terapkan cakupan yang sama pada pencarian aset, akses file, job render, persetujuan, penjadwalan, dan ekspor laporan.
- **Orkestrator + worker.** Setiap job menyimpan versi input, prompt, provider, konfigurasi, estimasi, biaya aktual, dan ID operasi eksternal. Gunakan antrean terpisah untuk render dan publikasi agar render berat tidak menunda jadwal tayang. Adapter vendor menerima input per jenis shot dan mengembalikan ID job, status, serta aset hasil. Simpan kegagalan berikut alasan dan opsi penggantian footage.
- **Versi dan dependensi.** Campaign memiliki creative variant, storyboard version, shot, dan take. Video version menyimpan daftar take beserta audio final dan caption. Mengubah ucapan membuat speech, lip-sync, subtitle terkait, dan persetujuan ekspor memerlukan pembaruan. Shot lain dapat digunakan kembali. Perubahan harga atau klaim harus memicu pemeriksaan materi terjadwal yang terdampak.
- **Distribusi.** Satu jadwal mengacu pada versi media, akun, kanal, waktu, caption dan pengaturan yang disetujui. Simpan ID transaksi provider sebelum retry. Jika status tidak pasti, rekonsiliasi terlebih dahulu untuk mencegah unggahan ganda. Cek ulang koneksi dan versi sebelum mengirim. Token disimpan terenkripsi dan bisa dicabut.
- **Biaya.** Reserve anggaran sebelum mengirim job, batasi jumlah take per shot, dan mintakan persetujuan untuk melampaui pagu. Catat semua percobaan ke kampanye asal, termasuk take yang ditolak. Agregasikan biaya per video, kampanye, brand, dan klien. Tampilkan pemakaian anggaran bersamaan dengan realisasi jumlah video yang diperjanjikan.

## 6. Kanal dan batas otomatisasi

**Instagram Reels.** Hubungkan akun profesional melalui otorisasi Meta dengan izin publikasi yang sesuai. Scheduler membuat container Reel, memantau hingga siap, memanggil media_publish, dan mencatat media ID. Keberhasilan upload media dan keberhasilan publikasi merupakan dua status berbeda. [Koleksi resmi Meta](https://www.postman.com/meta/instagram/documentation/6yqw8pt/instagram-api) · [Publish Reel](https://www.postman.com/meta/instagram/request/gabnx7r/publish-reel)

**TikTok.** Desain UX Direct Post harus menampilkan akun dan pengaturan yang relevan, mengizinkan pengguna memeriksa konten serta memberikan persetujuan eksplisit, dan membawa informasi AI serta promosi yang sesuai. Aplikasi yang belum diaudit memiliki pembatasan visibilitas. TikTok mencantumkan utilitas internal yang hanya mengunggah ke akun yang dikelola tim sebagai contoh penggunaan yang tidak diterima untuk Direct Post. Untuk operasi internal agensi yang mengelola akun brand klien, MVP dapat menyediakan paket siap unggah dengan pengingat dan konfirmasi manual. Untuk SaaS kreator, rancang alur persetujuan dan ajukan audit sebelum mengandalkan publikasi publik. [Panduan TikTok](https://developers.tiktok.com/docs/en/content-sharing-guidelines) · [Direct Post untuk video](https://developers.tiktok.com/docs/en/content-posting-api-reference-direct-post)

**Kanal berikutnya.** Setiap adapter mendeklarasikan dukungan format, izin, publikasi terjadwal, cover, caption, label, dan metrik. Kalender hanya menampilkan pilihan yang tersedia untuk akun terkait.

## 7. Pilot dan kriteria selesai

Siapkan dua klien dan tiga brand untuk menguji operasi agensi. Jalankan produksi awal pada satu brand. Gunakan satu SKU lipstik, satu karakter, dan satu video 25 detik mengikuti runbook V2. Detik 0–4 berisi pertanyaan pembuka dari presenter, 4–8 reveal melalui footage produk, 8–15 demonstrasi satu sapuan, 15–20 swatch asli, dan 20–25 CTA oleh presenter. Buat varian B dengan hook berbeda dan gunakan kembali media lainnya. Dengan demikian, biaya incremental untuk varian B bisa diukur.

1. **Pilot produksi.** Pengguna dapat membuat brand, campaign, karakter, storyboard, dua variasi, dan satu ekspor yang disetujui. Buktikan bahwa revisi hook hanya mengulang aset yang terdampak. Simpan biaya dan catatan QC.
2. **Pilot distribusi.** Dengan akun yang telah diotorisasi untuk pengujian, jadwalkan versi final ke Instagram Reels dan rekam media ID. Uji token kedaluwarsa dan respons terlambat. Untuk TikTok, uji jalur yang sesuai model bisnis. Akun, kredensial, anggaran model dan izin tayang tersedia sebelum uji langsung.
3. **Pilot pemasaran.** Hubungkan metrik kanal ke setiap varian. Bandingkan retensi atau penyelesaian tayangan dalam kanal dan periode yang sebanding. Catat distribusi audiens dan belanja bila relevan sebelum menafsirkan hasil sebagai dampak hook.
4. **Pilot operasi agensi.** Tugaskan reviewer hanya ke satu brand. Pastikan daftar aset, tautan pratinjau, dan laporan menghormati penugasannya. Periksa bahwa akun tujuan selalu milik brand kampanye. Ubah caption setelah persetujuan, pastikan versi baru menunggu persetujuan yang diperlukan, dan cocokkan total biaya klien dengan rincian job kampanyenya.

**Acuan produksi.** End to End Realistic AI UGC Workflow V2, Step 01–12 serta Lampiran A–D, dokumen yang dilampirkan. Blueprint ini menjabarkan rancangan dan kriteria penerimaan. Validasi model, skor realisme, dan pengujian akun sosial merupakan pekerjaan pilot.
