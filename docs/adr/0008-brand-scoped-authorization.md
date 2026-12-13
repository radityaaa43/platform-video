# Otorisasi per Brand melalui Brand Assignment

**Status:** Accepted · 13 Desember 2026 · implementasi Go sesuai [ADR 0010](0010-go-backend.md)

**Context.** Brand Assignment adalah satu-satunya dasar akses operasional ke materi sebuah Brand. Satu pengguna bisa punya peran berbeda di Brand berbeda, misalnya Editor di Brand A dan Client Viewer di Brand B. Kebocoran lintas Brand memblokir pilot (Rencana §8).

**Decision.** Peran level Agency (Agency Admin, Account Manager) disimpan pada pengguna. Peran per Brand (Editor, QC Reviewer, Publisher, Brand Approver, Client Viewer) disimpan di tabel `brand_assignments(user_id, brand_id, role)` di PostgreSQL. Satu paket policy Go memutuskan setiap aksi. Peran level Agency tidak otomatis memberi akses ke semua Brand: Account Manager tetap butuh Brand Assignment, dan kewenangan lintas Brand bagi Agency Admin harus dinyatakan eksplisit di policy.

**Alternatives considered.**
- Spatie Permission dengan Brand sebagai team context: dipilih saat backend masih Laravel, lalu ditinggalkan bersama Laravel (ADR 0010). Context team-nya juga harus di-reset manual di worker.
- Peran di level Client: Brand baru milik Client akan terlihat otomatis, dan itu bertentangan dengan keputusan Client Viewer.

**Rationale.** Tabel assignment yang eksplisit dan satu policy menjadi mekanisme yang sama untuk handler HTTP, CLI, dan worker, tanpa state context tersembunyi.

**Trade-offs.** Logika peran dan izin ditulis sendiri, sehingga test policy harus lengkap.

**Consequences.** Isolasi data ditegakkan oleh policy ditambah query yang selalu dibatasi `brand_id` (sqlc), di handler, unduhan, ekspor, signed URL, dan worker. Worker membaca ulang assignment sebelum menimbulkan efek eksternal. Test isolasi lintas Brand wajib ada sejak M2. Pengguna produksi masuk lewat undangan; tidak ada registrasi publik yang memberi akses ke Agency atau Brand. Row-Level Security PostgreSQL dapat ditambahkan kemudian sebagai lapisan pertahanan tambahan.
