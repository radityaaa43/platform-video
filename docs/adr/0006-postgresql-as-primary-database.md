# PostgreSQL 18 sebagai database utama

**Status:** Accepted · 13 Desember 2026

**Context.** Domain ini butuh konfigurasi Provider dan snapshot versi yang skemanya beragam, cost ledger, audit trail, antrean job, dan state publikasi yang konsisten di bawah job paralel (Blueprint §5).

**Decision.** PostgreSQL **18** dipakai untuk development, test, CI, dan produksi. Isinya: data transaksional, metadata berversi, cost ledger, audit trail, antrean River, dan state publikasi. JSONB hanya untuk data semi-terstruktur (konfigurasi dan respons Provider, manifest). Entitas domain, relasi, hak akses, dan constraint tetap relasional.

**Alternatives considered.**
- MySQL: dukungan JSON dan constraint lebih lemah untuk kebutuhan snapshot dan ledger ini, dan River membutuhkan PostgreSQL.
- PostgreSQL 19: baru GA pada 19 November 2026. Ditunda sampai rilis minor pertamanya dan dukungan pustaka (pgx, sqlc, River) terbukti.

**Rationale.** Snapshot immutable, rekonsiliasi status Provider, dan reservasi anggaran bergantung pada transaksi dan constraint yang ketat. JSONB menghindari tabel per-vendor untuk konfigurasi.

**Trade-offs.** Test yang menyentuh transaksi, concurrency, JSONB, atau constraint harus berjalan di PostgreSQL asli, sehingga lebih lambat daripada database in-memory.

**Consequences.** Docker Compose dev dan service container CI memakai PostgreSQL 18, dengan database dev dan test terpisah. Database in-memory tidak dipakai untuk test integrasi.
