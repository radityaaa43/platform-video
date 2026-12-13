# Platform untuk satu Agency, bukan SaaS multi-agency

**Status:** Accepted · 13 Desember 2026

**Context.** Platform dibangun untuk satu agensi pemasaran yang melayani banyak Client dan Brand (pilot: 2 Client, 3 Brand). Menawarkan platform ke agensi lain adalah keputusan bisnis terpisah (Blueprint §1).

**Decision.** Satu instalasi melayani tepat satu Agency. Pemisahan data dan akses terjadi di level Client dan Brand melalui penugasan dan peran, bukan melalui tenant di atas Agency.

**Alternatives considered.**
- SaaS multi-agency sejak awal (tenant_id di setiap tabel, billing per agensi, onboarding mandiri): menambah beban yang tidak dibutuhkan pilot.
- Satu instalasi per Client: memutus dashboard, kalender, dan laporan biaya lintas Client yang menjadi inti kerja agensi.

**Rationale.** Batas akses yang sulit dan berisiko ada di Brand, misalnya Brand Approver hanya melihat Brand-nya dan Character tidak bocor ke pesaing. Batas itu dikerjakan dengan benar terlebih dahulu.

**Trade-offs.** Bila nanti menjadi multi-agency SaaS, diperlukan migrasi: menambah kepemilikan Agency di data akar, scoping query global, dan memisahkan storage per Agency.

**Consequences.** Model data tetap menyimpan Agency sebagai entitas eksplisit di akar hierarki (Agency → Client → Brand), sehingga jalan ke multi-agency tidak tertutup. Yang tidak dibangun sekarang: isolasi antar-Agency, billing, dan onboarding mandiri.
