# Immutability yang sadar retensi dan Purge terkendali

**Status:** Accepted · 13 Desember 2026

**Context.** ADR 0004 menjadikan Storyboard Version, Video Version, Take, dan Publication Package immutable. Kontrak Client dapat mewajibkan penghapusan media (master Character, Take, ekspor) saat kontrak berakhir (Rencana §7). Bila immutability ditafsirkan sebagai "simpan selamanya", platform melanggar kontrak dan tidak bisa membatasi penyimpanan data.

**Decision.** Immutability berarti isi sebuah versi tidak pernah ditimpa selama versi itu disimpan, bukan berarti file wajib tersedia selamanya. Media dihapus hanya melalui **Purge**, dengan status Available → Purge Pending → Purged. Purge mewajibkan otorisasi eksplisit, memeriksa retention policy, referensi dan pemakaian lintas Brand, serta status publikasi, lalu mencatat pelaksana, waktu, cakupan, dan hasil. Record minimum (ID, checksum, Cost Entry, Approval, audit) dipertahankan selama kebijakan retensi mengizinkan.

**Alternatives considered.**
- Hard delete record dan file: memutus cost ledger, audit approval, dan rekonsiliasi publikasi.
- Tidak pernah menghapus: melanggar kontrak dan memperbesar risiko data.
- Menimpa file dengan placeholder: melanggar immutability dan membuat checksum tidak bermakna.

**Rationale.** Riwayat biaya dan keputusan tetap dapat diaudit, sementara kewajiban penghapusan tetap terpenuhi.

**Trade-offs.** Setiap tampilan dan worker harus menangani versi yang record-nya ada tetapi media-nya tidak ada lagi. Purge juga harus menjangkau salinan, cache Provider, dan backup sesuai kebijakan.

**Consequences.** Media yang masih dipakai secara sah oleh versi lain tidak ikut di-Purge. Video yang sudah tayang tidak terhapus dari kanal oleh Purge; penurunannya tetap lewat Takedown Task. Retention policy menjadi atribut kontrak Client dan Brand yang perlu dimodelkan.
