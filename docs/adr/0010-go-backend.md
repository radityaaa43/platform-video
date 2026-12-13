# Keputusan arsitektur · Backend Go untuk platform-video

Ditetapkan 13 Desember 2026. Berlaku mulai M1. Keputusan pemilik proyek mengganti backend Laravel dengan Go.

## Keputusan

Gunakan satu modul Go di root. CLI validasi Provider, HTTP API, dan worker menjalankan layanan aplikasi yang sama. React dan TypeScript berkomunikasi lewat API JSON dengan kontrak OpenAPI. PostgreSQL menyimpan metadata, hak, pencatatan biaya dan antrean River. FFmpeg memproses media dari worker render.

## Dampak pada keputusan terdahulu

Ketentuan Laravel, Inertia, Artisan, Spatie Teams, PHPUnit, Pint, Larastan, dan Laravel Boost pada catatan terdahulu digantikan oleh implementasi di ENGINEERING.md. Aturan akses per Brand mengikuti ADR 0008 dengan implementasi Go di atas PostgreSQL.

Brand Assignment di PostgreSQL menjadi sumber otorisasi bagi policy Go. Login undangan, pemisahan per Brand, audit keputusan, dan penundaan MFA mengikuti mandat proyek. Tim perlu menyediakan alur undangan, sesi, proteksi CSRF, dan pengujian akses ketika membangun portal M2.

M1 menguji dua adapter dari CLI. Keberhasilan teknis dilaporkan bersama bukti audio eksternal, Take QC, biaya dan status Provider aktual. Gunakan tes dengan adapter simulasi di CI. Jadwal dan kriteria penerimaan mengikuti rencana M1–M4.
