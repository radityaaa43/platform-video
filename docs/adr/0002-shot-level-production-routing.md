# Production Route dipilih per Shot

**Status:** Accepted · 13 Desember 2026

**Context.** Satu iklan mencampur shot dengan risiko berbeda. Talking shot bisa dibuat AI dengan andal. Sebaliknya, kontak tangan–produk, label, dan warna shade sering gagal secara generatif (SOP V2 Step 09, Lampiran C).

**Decision.** Setiap Shot memilih Production Route-nya sendiri: Full-AI, Hybrid, Real Footage, atau Motion Transfer. Video dirakit dari Selected Take tiap Shot, apa pun rutenya.

**Alternatives considered.**
- Rute per video (seluruh video full-AI atau seluruhnya hybrid): satu shot yang gagal memaksa seluruh video pindah rute.
- Hanya hybrid: menutup kemungkinan full-AI ketika model sudah lolos acceptance criteria yang sama.

**Rationale.** Biaya, risiko, dan akurasi produk berbeda per Shot. Selective Regeneration dan penggantian Shot dengan footage asli hanya masuk akal bila rute adalah atribut Shot.

**Trade-offs.** Ada lebih banyak jalur yang harus didukung engine dan QC, dan kontinuitas antar-Shot dengan rute berbeda (cahaya, wardrobe) harus diperiksa eksplisit di Final Video QC.

**Consequences.** Take bisa berasal dari Provider generatif maupun impor media. Full-AI menjadi rute produksi untuk satu kelas Shot hanya setelah lolos Naturalness Evaluation dan QC yang sama dengan hybrid.
