# Panduan untuk Claude Code dan Codex

AGENTS.md merupakan sumber utama instruksi proyek. CLAUDE.md mengimpor @AGENTS.md dan hanya menambahkan konvensi khusus Claude Code. Rujuk skill dan dokumen yang benar-benar tersedia; pertahankan aturan repo yang masih berlaku.

## Instruksi ringkas untuk repo

Baca GLOSSARY.md dan ADR yang relevan, lalu cocokkan dengan milestone aktif. Baca DESIGN.md untuk pekerjaan UI. Periksa package.json, composer.json dan lockfile sebelum memilih API. Jika menemukan pertentangan dengan overview lama, jelaskan perbedaannya dan ikuti keputusan proyek terbaru yang disepakati. Batasi setiap perubahan pada satu perilaku pengguna yang bisa didemonstrasikan. Sertakan bukti gagal dan lulus untuk aturan domain yang diubah. Jaga agar pemanggilan Provider berbayar dan publikasi eksternal tetap eksplisit. Laporkan file yang diubah, pengujian aktual, asumsi dan celah verifikasi.

## Pemilihan skill sesuai pekerjaan

- **Perancangan layar baru** — [Anthropic frontend-design](https://github.com/anthropics/skills/tree/main/skills/frontend-design). Buat dua wireframe singkat untuk tugas yang sama. Pilih satu berdasarkan keterbacaan preview, jumlah perpindahan dan risiko salah Variant. Jadikan DESIGN.md batas visual. Jangan membuat ulang sistem warna setiap halaman.
- **Penerapan komponen** — [shadcn/ui skill](https://ui.shadcn.com/docs/skills). Periksa komponen, konfigurasi alias, preset dan tema yang sudah ada. Gunakan ulang primitive dan pastikan contoh yang diambil sesuai Inertia. Hapus impor dan konvensi khusus Next.js.
- **Review UI hasil render** — [Impeccable](https://github.com/pbakaus/impeccable). Jalankan critique untuk hierarki dan kegunaan, audit untuk aksesibilitas, responsivitas dan implementasi, lalu polish pada temuan spesifik. Simpan bukti layar dan interaksi. Bila belum bisa melihat render, tulis keterbatasannya dengan jelas.
- **Laravel** — [Laravel Boost](https://laravel.com/php/docs/13.x/boost) untuk dokumentasi dan konvensi sesuai versi dependency. Pasang pada lingkungan pengembangan. Periksa diff instruksi setelah generator berjalan dan batasi akses ke database uji saja.
- **Domain dan kualitas kode** — [Matt Pocock Skills](https://github.com/mattpocock/skills). Pakai grill-with-docs saat keputusan domain masih ambigu, tdd untuk perilaku baru, code-review sebelum merge, dan improve-codebase-architecture ketika ditemukan coupling atau duplikasi nyata. Pertahankan GLOSSARY.md sebagai kamus proyek. Jangan membuat kamus paralel hanya karena nama default skill berbeda.

Untuk pekerjaan UI, gunakan frontend-design, shadcn/ui skill dan Impeccable sesuai tahap yang relevan. Ketiga skill merupakan project dependencies, bukan syarat plugin pribadi. Setelah review lisensi dan sumber (termasuk SKILL.md dan script), vendor versi yang diizinkan untuk disalin, catat repository, source path, commit SHA penuh, checksum dan lisensi dalam skills-lock.json. Gunakan salinan konsisten dari revisi sumber yang sama di .claude/skills/ (Claude Code) dan .agents/skills/ (Codex); jangan mempertahankan versi manual yang berbeda. Commit file skill dan lock setelah diperiksa. Jika lisensi tidak mengizinkan redistribusi, gunakan setup script yang mengambil versi terkunci secara sah. Matt Pocock Skills dan Superpowers opsional dan pribadi. Laravel Boost dikelola terpisah melalui instalasi Boost; review perubahan guideline.

Pilih hanya skill yang relevan. Jangan memberi akses token produksi. Paket ini tidak menginstal skill, tidak mengklaim SHA yang belum diverifikasi, dan tidak menyediakan lockfile yang seolah-olah sudah mengunci skill.

## Contoh tugas pertama M1

Implementasikan satu perintah Artisan untuk menguji Voice Provider dan Talking Video Provider melalui interface aplikasi. Gunakan fixture berizin, pengujian fake secara default dan mode live eksplisit dengan pagu. Coba kalimat Indonesia yang memuat nama Brand, angka dan jeda. Simpan ID versi Voice, checksum audio, provider job ID, biaya aktual atau pending, latency dan lokasi hasil privat. Simulasikan timeout setelah submit dan callback ganda. Buktikan tidak ada submit kedua selama hasil pertama belum pasti. Jangan membuat UI atau mengganti audio dengan suara bawaan.

## Contoh tugas pertama Studio M2

Implementasikan pemilihan Take pada S02 di dua Variant. Kedua Variant merujuk Shot yang sama. Preview kandidat tidak mengubah pilihan. Menyimpan Take PASS membuat Storyboard Version baru untuk Variant aktif. Tolak Take FAIL, Take dari Shot lain, pengguna tanpa assignment dan perubahan dari draft kedaluwarsa. Usahakan nol panggilan Provider. Tampilkan biaya tambahan Rp0. Buktikan Variant lain dan paket lama tidak berubah. Lampirkan hasil pengujian PostgreSQL dan screenshot desktop serta mobile.

## Format review singkat

Tulis perilaku yang berubah, hasil tes, risiko tersisa dan cara membatalkan perubahan. Untuk UI, lampirkan tampilan normal dan satu kondisi gagal. Untuk migration, sebutkan dampak terhadap data lama dan rencana pemulihan. Untuk Provider, nyatakan fake atau live dan biaya yang benar-benar muncul.
