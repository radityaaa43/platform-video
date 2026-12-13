# TikTok memakai publikasi manual di MVP

**Status:** Accepted · 13 Desember 2026

**Context.** Instagram Reels dapat diterbitkan via API setelah otorisasi akun profesional. TikTok Direct Post mewajibkan UX persetujuan khusus dan audit aplikasi. Aplikasi yang belum diaudit dibatasi visibilitasnya, dan TikTok menyebut utilitas internal yang mengunggah ke akun yang dikelola tim sebagai contoh penggunaan yang tidak diterima (Blueprint §6).

**Decision.** Untuk TikTok, MVP menyediakan Publication Package siap unggah, penjadwalan internal, pengingat, dan konfirmasi manual oleh Publisher (termasuk pencatatan ID postingan). Instagram Reels memakai API.

**Alternatives considered.**
- Mengajukan audit Direct Post sejak awal: model bisnis agensi-internal berisiko ditolak, dan jadwal MVP bergantung pada pihak luar.
- Menunda TikTok sepenuhnya: kalender dan laporan kehilangan kanal utama UGC.

**Rationale.** Kalender, Approval, Publication Hold, dan analytics tetap konsisten lintas kanal. Hanya langkah pengiriman TikTok yang dikerjakan manusia.

**Trade-offs.** Ada risiko salah unggah (versi atau akun keliru) dan pencatatan status yang terlambat. Publication Hold tidak bisa mencegah unggahan manual yang sudah dilakukan.

**Consequences.** Channel adapter TikTok mendeklarasikan "manual publication". Statusnya baru menjadi published setelah konfirmasi Publisher. Bila model bisnis berubah, misalnya menjadi SaaS kreator, keputusan ini ditinjau ulang.
