# Semua generasi melalui abstraksi Provider

**Status:** Accepted · 13 Desember 2026

**Context.** Baseline memakai API proprietary (GPT Image, ElevenLabs, HeyGen). Tahap 2 menguji model open-source melalui managed inference (fal.ai, WaveSpeedAI, Runware), dan tahap 3 self-hosted bila terbukti lebih murah atau lebih baik. Model dan tarif berubah cepat.

**Decision.** Domain hanya mengenal jenis langkah generasi (gambar, suara, video bicara, gerakan) dan kontrak adapter: kirim input per jenis Shot, terima ID job eksternal, status, dan aset hasil. Pemilihan Provider adalah konfigurasi, bukan kode alur kerja.

**Alternatives considered.**
- Memanggil SDK vendor langsung dari alur kerja: tercepat untuk satu vendor, tetapi setiap penggantian model menyentuh logika bisnis.
- Bergantung pada satu agregator untuk semua model: abstraksinya "gratis", tetapi mengunci harga dan ketersediaan pada pihak ketiga.

**Rationale.** Keputusan model harus dibuat berdasarkan benchmark (pass rate, Cost per Accepted Second, latensi, Naturalness Evaluation), bukan biaya penulisan ulang.

**Trade-offs.** Adapter hanya bisa memakai fitur bersama. Fitur khas vendor (misalnya mode Expressive/Stable HeyGen) masuk sebagai konfigurasi per Provider, bukan konsep domain.

**Consequences.** Setiap job menyimpan Provider, versi model, konfigurasi, input, estimasi, dan biaya aktual. Worker Python boleh menjadi satu adapter tanpa mengubah aplikasi utama.
