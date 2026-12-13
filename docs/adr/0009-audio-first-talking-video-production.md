# Produksi Talking Shot berbasis audio terlebih dahulu

**Status:** Accepted · 13 Desember 2026

**Context.** Provider talking video (misalnya HeyGen) sering menawarkan suara bawaan yang paling mudah dipakai. Namun Voice Version adalah aset Brand yang dikunci, punya hak pakai sendiri yang terpisah dari wajah, dan harus konsisten antar-Shot dan antar-Variant. Belum terbukti apakah API HeyGen menerima audio eksternal; itu diuji di M1.

**Decision.** Setiap AI Talking Shot dimulai dari Voice Version yang terkunci. Speech dihasilkan dan divalidasi lebih dulu (pelafalan, intonasi, durasi), lalu file audionya menjadi input Talking Video Provider. Suara bawaan Provider tidak pernah menggantikan Voice Version. Provider yang tidak menerima audio eksternal tidak memenuhi syarat untuk rute ini. Bila tidak ada Provider yang lolos, Talking Shot memakai Real Footage (aktor manusia dengan audio berizin) sebagai fallback yang sah.

**Alternatives considered.**
- Memakai suara bawaan Provider talking video: integrasi lebih sederhana, tetapi suara bisa berbeda antar-Provider, hak pakai suara tidak terkendali, dan timing tidak bisa dikunci sebelum render video.
- Melonggarkan aturan bila API terbatas: Voice Version kehilangan makna sebagai aset yang dikunci.

**Rationale.** Audio yang dikunci menentukan timing Shot dan subtitle, menjaga suara Character konsisten saat Provider diganti (ADR 0003), dan membuat Usage Grant suara bisa ditegakkan.

**Trade-offs.** Pilihan Provider lebih sedikit. Bila M1 gagal, kemampuan AI Talking Video dicatat sebagai belum tervalidasi dan Provider dievaluasi ulang setiap bulan.

**Consequences.** Kontrak Talking Video Provider mewajibkan input audio. Storyboard dengan fallback Real Footage tidak boleh mencampur Character sintetis dan aktor manusia sebagai satu identitas. Keberhasilan jalur fallback tidak boleh dilaporkan sebagai tercapainya target produksi AI.
