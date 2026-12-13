# Panduan desain platform-video

Rekomendasi awal untuk M2. Nama Ruang Potong dan Brand Rona dalam contoh hanya data demonstrasi. Gunakan istilah GLOSSARY.md dan aturan ADR yang disetujui di repo. Contoh visual ada di [Studio](examples/Studio.html).

## Apa yang harus jelas dalam lima detik

Editor tahu Brand, Variant, Shot aktif, Take yang tersimpan, dan tindakan yang mengeluarkan biaya. Brand Approver tahu versi mana yang akan tayang, di akun mana, serta apa yang berubah. Publisher tahu jika sebuah publikasi tertahan dan siapa yang harus bertindak.

## Tiga tata letak

1. **Studio produksi**. Header ringkas untuk Brand, Campaign dan Variant. Pada desktop, kiri 220–280 px untuk daftar Shot terurut, tengah fleksibel untuk preview 9:16 dengan latar arang netral, kanan 320–380 px untuk naskah, kandidat dan QC. Gunakan strip durasi untuk navigasi. Bedakan Take yang sedang dilihat dan Selected Take yang tersimpan. Jangan menampilkan skor QC. Pada lebar sedang pindahkan daftar Shot ke atas. Di ponsel tempatkan preview di atas kontrol dan pertahankan konteks saat mengganti Shot.
2. **Persetujuan**. Utamakan ponsel. Tampilkan video dengan caption, identitas Brand, versi paket, akun tujuan, cover, disclosure, perubahan sejak versi lalu dan komentar bertimestamp. Tombol “Minta revisi” dan “Setujui paket” tidak boleh menutupi video atau subtitle. Jika versi berubah saat halaman terbuka, hentikan submit dan tampilkan versi terbaru untuk diperiksa. Client tidak menerima harga vendor, prompt internal atau catatan produksi privat.
3. **Operasi**. Daftar Campaign dengan pencarian, filter Brand, status, tenggat dan penanggung jawab. Gunakan tabel ringkas untuk data berulang, galeri hanya untuk aset visual, dan halaman detail untuk investigasi. M4 menambahkan dashboard berdasarkan antrean kerja dan metrik yang dapat diverifikasi. Tampilkan “Data belum tersedia” untuk nilai yang belum masuk.

## Fondasi visual

- [shadcn/ui Sidebar](https://ui.shadcn.com/blocks/sidebar) sebagai kerangka. Ambil satu pola navigasi, sesuaikan navigasi ke React Router di web/, hapus contoh data dan menu yang belum ada. Tambahkan dialog, sheet, tooltip dan tombol seperlunya. [Linear](https://linear.app/) sebagai referensi keterbacaan daftar kerja dan [Frame.io](https://frame.io/) untuk komentar berbasis waktu. Bentuk identitas visual sendiri.
- [Inter Variable](https://github.com/rsms/inter), WOFF2 lokal dengan lisensi, fallback system-ui. Gunakan 400 untuk isi, 500 untuk kontrol dan 600 untuk heading. Judul halaman 26/34 px, bagian 18/26, isi 14/22 desktop atau 16/24 mobile, metadata 13/18. Gunakan rem agar mengikuti preferensi ukuran pengguna. Angka biaya dan timecode memakai tabular-nums. Font iklan diatur lewat Brand Kit terpisah.
- Grid jarak 4 px. Jarak antarkontrol 8–12, antarkelompok 20–24. Radius 6–8 untuk kontrol dan 10 untuk wadah utama. Utamakan alignment, jarak dan pemisah. Gunakan bayangan untuk overlay yang benar-benar mengambang.
- Canvas #F6F7F9, permukaan #FFFFFF, teks #1D2433, teks sekunder #566173, aksi #4144AA, panggung media #20222A. Garis #DCE0E7 hanya untuk pemisah dekoratif. Gunakan batas yang cukup kontras bila penting untuk mengenali kontrol. Warna produk dan footage asli tetap apa adanya. Sediakan tema gelap penuh setelah kebutuhan diperiksa.
- Target WCAG 2.2 AA. Teks biasa 4,5:1, teks besar 3:1, kontras penanda kontrol penting 3:1. Fokus keyboard terlihat, tombol ikon diberi nama, urutan tab logis, label status berbentuk teks, dialog mengembalikan fokus. Target internal area sentuh utama 44 px. Sediakan subtitle, alternatif keyboard untuk drag, dukung reduced motion dan zoom 200%.

Contoh pemetaan token CSS. Satukan dengan token yang sudah ada pada tema shadcn/ui. Sesuaikan juga token untuk mode gelap jika mode tersebut diaktifkan.

```css
:root {
  --background: #f6f7f9;
  --foreground: #1d2433;
  --card: #fff;
  --primary: #4144aa;
  --primary-foreground: #fff;
  --muted-foreground: #566173;
  --ring: #4144aa;
  --studio-stage: #20222a;
}
@theme inline {
  --color-studio-stage: var(--studio-stage);
  --font-sans: "Inter Variable", Inter, system-ui, sans-serif;
}
```

## Bahasa dan perilaku

Gunakan Bahasa Indonesia, istilah domain asli, dan verba yang menerangkan akibat tindakan. Contoh untuk tiga kondisi berbeda:

- “Pilih Take 02” mengubah pilihan pada draf. Biaya tambahan Rp0.
- “Buat Take baru · estimasi Rp15.000” mengirim job berbayar setelah validasi. Tampilkan jumlah percobaan dan sisa pagu. Bila keduanya terlampaui, jelaskan kedua persetujuan yang belum ada.
- “Menunggu konfirmasi Provider. Biaya masih dicadangkan.” Sembunyikan opsi kirim ulang sampai status diketahui. Beri waktu pembaruan terakhir. Jangan menampilkan persentase progres buatan.

Hindari hero pemasaran di halaman kerja, statistik dekoratif, gradient pada seluruh panel, kartu di dalam kartu, badge untuk setiap atribut, tombol tanpa aksi dan ikon dekoratif berulang. Sebuah komponen layak dipakai jika membantu pengguna memilih, memeriksa, membandingkan atau mengambil tindakan.

## Cara menilai hasil

- Gunakan data uji satu Product dengan SKU berbeda warna dan Product Reference Pack terpisah, lima Shot, dua Variant, satu Take gagal, nama Brand panjang, nol aset, anggaran habis, hak dicabut, file purged dan job belum pasti. Bandingkan screenshot 360, 390, 768, 1024 dan 1440 px dengan ukuran layar yang relevan.
- Jalankan satu tugas lengkap dengan keyboard, kemudian sentuhan. Cek pemutar di Safari pada perangkat target, dukungan seek, subtitle, rotasi, keyboard layar dan waktu muat poster. Uji perpindahan Brand saat panel media terbuka.
- Sertakan screenshot sebelum/sesudah dan temuan prioritas. Perbaiki salah versi, aksi berbayar tanpa konteks, kegagalan navigasi keyboard dan paparan data sebelum merapikan detail dekoratif.
- Referensi aksesibilitas ada di [W3C](https://www.w3.org/WAI/WCAG22/quickref/). Pemeriksaan otomatis hanya salah satu bukti.
