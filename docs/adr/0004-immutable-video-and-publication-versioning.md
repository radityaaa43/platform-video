# Storyboard Version, Video Version, dan Publication Package yang terpisah dan immutable

**Status:** Accepted · 13 Desember 2026

**Context.** Shot dipakai ulang antar-Variant, Take bisa diganti, dan caption atau akun tujuan bisa berubah setelah persetujuan. Approval, jadwal, dan metrik harus selalu menunjuk materi yang persis sama dengan yang disetujui.

**Decision.** Tiga snapshot berlapis:
- **Storyboard Version**: urutan Shot, naskah, dan konfigurasi. Draf bisa diubah, tetapi immutable setelah dipakai untuk render.
- **Video Version**: video hasil rakitan + manifest aset (Selected Take, audio, subtitle). Selalu immutable.
- **Publication Package**: Video Version + caption, cover, AI Disclosure, akun, dan kanal. Inilah unit Approval dan penjadwalan.

Take baru tidak pernah mengubah versi yang ada. Penerapannya eksplisit: editor memilih Variant yang memakai Take baru, sistem membuat Storyboard Version dan Video Version baru, lalu Publication Package baru melewati QC dan Approval lagi.

**Alternatives considered.**
- Satu objek "video" yang bisa diubah dengan status approval: perubahan diam-diam mematahkan audit trail dan atribusi metrik.
- Menyatukan Video Version dan Publication Package: mengganti caption atau akun memaksa render ulang.

**Rationale.** Approval dan metrik hanya bermakna bila objeknya tidak berubah. Dengan pemisahan ini, perubahan caption cukup memicu Approval ulang tanpa biaya render.

**Trade-offs.** Jumlah record dan storage bertambah, dan UI harus menjelaskan versi mana yang aktif dan mengapa ada Take lebih baru yang belum dipakai.

**Consequences.** Immutable tidak berarti tidak bisa diblokir: Publication Hold tetap berlaku bila klaim dicabut, Usage Grant kedaluwarsa, Approval ditarik, atau Take lama ternyata gagal QC kritis. Dependensi (Approved Claim, Character Version, Usage Grant, Brand Mandate version) dicatat per versi agar dampaknya bisa ditelusuri.
