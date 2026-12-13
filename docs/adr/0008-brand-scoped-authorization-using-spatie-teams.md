# Otorisasi per Brand dengan Spatie Permission Teams

**Status:** Aturan Brand Assignment berlaku. Implementasi Spatie digantikan oleh [ADR 0010](0010-go-backend.md). · 13 Desember 2026

**Context.** Brand Assignment adalah satu-satunya dasar akses operasional ke materi sebuah Brand. Satu pengguna bisa punya peran berbeda di Brand berbeda, misalnya Editor di Brand A dan Client Viewer di Brand B. Kebocoran lintas Brand memblokir pilot (Rencana §8).

**Decision.** Spatie Permission dipakai dengan fitur teams, dan **Brand menjadi team context**. Peran per Brand (Editor, QC Reviewer, Publisher, Brand Approver, Client Viewer) diberikan di team tersebut. Agency Admin dan Account Manager adalah peran level Agency. Namun peran level Agency tidak otomatis memberi akses ke semua Brand: Account Manager tetap butuh Brand Assignment, dan kewenangan lintas Brand bagi Agency Admin diatur oleh kebijakan administratif yang eksplisit.

**Alternatives considered.**
- Tabel assignment buatan sendiri + Gate/Policy saja: fleksibel, tetapi menulis ulang yang sudah disediakan Spatie.
- Peran di level Client: Brand baru milik Client akan terlihat otomatis, dan itu bertentangan dengan keputusan Client Viewer.

**Rationale.** Peran berscope Brand menjadi satu mekanisme yang sama untuk UI, API, dan worker, memakai pustaka yang sudah ada di stack.

**Trade-offs.** Team context Spatie bersifat per request/proses. Worker, ekspor, dan pembuatan signed URL harus menetapkan Brand context secara eksplisit, dan context harus di-reset saat pengguna berpindah Brand. Kalau lupa, izin bisa terbaca dari Brand yang salah.

**Consequences.** Spatie hanya mengelola peran dan izin, bukan isolasi data. Isolasi tetap ditegakkan oleh Laravel Policy yang memeriksa kepemilikan resource, query scoping per Brand, dan pemeriksaan Brand context di request, background worker, ekspor, serta akses object storage. Test isolasi lintas Brand wajib ada sejak M2. Registrasi publik dari starter kit tidak pernah memberi akses ke Agency atau Brand; pengguna produksi masuk lewat undangan dan Brand Assignment.
