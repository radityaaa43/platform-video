# PostgreSQL sebagai database utama

**Status:** Accepted · 13 Desember 2026 · menggantikan pilihan MySQL dari diskusi awal

**Context.** `CLAUDE.md` mewarisi MySQL dan test di SQLite in-memory dari proyek lain, sedangkan Blueprint §5 menetapkan PostgreSQL. Domain ini butuh konfigurasi Provider dan snapshot versi yang skemanya beragam, cost ledger, audit trail, dan state publikasi yang konsisten di bawah job paralel.

**Decision.** PostgreSQL untuk data transaksional, metadata berversi, cost ledger, audit trail, job tracking, dan state publikasi. JSONB hanya untuk data semi-terstruktur (konfigurasi dan respons Provider, manifest). Entitas domain, relasi, hak akses, dan constraint tetap relasional.

**Alternatives considered.**
- MySQL: setara untuk Laravel, tetapi dukungan JSON dan constraint lebih lemah untuk kebutuhan snapshot dan ledger ini.

**Rationale.** Snapshot immutable, rekonsiliasi status Provider, dan reservasi anggaran bergantung pada transaksi dan constraint yang ketat. JSONB menghindari tabel per-vendor untuk konfigurasi.

**Trade-offs.** Test yang menyentuh transaksi, concurrency, JSONB, atau constraint harus berjalan di PostgreSQL, sehingga lebih lambat dibanding SQLite in-memory. Skill `mysql` di proyek tidak berlaku.

**Consequences.** Lingkungan test dan CI menyediakan PostgreSQL. SQLite tidak dipakai untuk test integrasi tersebut.
