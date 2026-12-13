# M1: Validasi Provider dan produksi

Status: **belum tervalidasi.** Kontrak, Fake Provider, adapter dan kontrol biaya sudah diuji otomatis. Uji berbayar menunggu akun dan API key ElevenLabs serta HeyGen.

Dokumen ini mencatat bukti untuk kriteria selesai M1. Kriteria dinilai dari hasil run nyata, bukan dari keberhasilan uji Fake Provider.

## Cara menjalankan

```powershell
docker compose up -d --wait          # PostgreSQL 18, database platform dan platform_test
copy .env.example .env               # isi API key hanya di .env lokal
go run ./cmd/provider-check voice --op m1-voice-01 --voice-id <VOICE_ID> --text "..." --live --max-cost 1
go run ./cmd/provider-check qc --take <ID> --aspect pronunciation --result PASS --reviewer <nama> --notes "..."
go run ./cmd/provider-check talking --op m1-talk-01 --audio-take <ID> --image <still.png> --live --max-cost 5
go run ./cmd/provider-check qc --take <ID> --aspect identity --result PASS --reviewer <nama>
go run ./cmd/provider-check qc --take <ID> --aspect lip_sync --result PASS --reviewer <nama>
go run ./cmd/provider-check report > docs/benchmarks/M1-run-<tanggal>.md
```

Tanpa `--live`, CLI memakai Fake Provider. `--max-cost` wajib dengan `--live` dan paling tinggi US$5 per run. Jika estimasi melampaui batas, job berstatus `awaiting_budget_override` dan tidak ada panggilan ke vendor. Operation ID yang sama dengan input yang sama mengembalikan job lama. Input berbeda pada ID yang sama ditolak.

Bila run berakhir `needs_reconciliation`, jangan kirim ulang. Periksa dasbor atau riwayat vendor, lalu jalankan `resolve --op <ID> --external-id <id vendor>` jika video ditemukan, atau `resolve --op <ID> --failed --cost-usd <tagihan> --notes "..."` jika tidak ada hasil.

## Kriteria dan bukti

| Kriteria M1 | Bukti saat ini | Bukti yang masih dibutuhkan |
|---|---|---|
| Aplikasi berjalan dengan PostgreSQL | Migrasi goose dan semua uji integrasi lulus pada PostgreSQL 18.7 lokal; CI memakai service postgres:18 | Run CI pertama di GitHub Actions |
| Quality gate lulus | gofmt, go vet, go test lokal lulus | `go test -race` di CI Linux |
| Voice Provider menghasilkan audio Bahasa Indonesia | Adapter ElevenLabs teruji dengan httptest (`language_code`, `wav_24000`, `character-cost`) | Dua kalimat Indonesia dan satu interaksi produk, dinilai pelafalannya oleh manusia |
| Talking Video Provider menerima audio eksternal | Adapter HeyGen mengirim `audio_asset_id` tanpa `voice_id` atau `script`; engine `avatar_iv` dikunci | Run nyata dengan audio dari Take PASS |
| Identitas dan lip-sync diperiksa lewat Take QC | Tabel `take_qc_checks` (pronunciation, identity, lip_sync, artifacts); video hanya bisa dibuat dari audio dengan QC pelafalan PASS | QC manusia atas hasil nyata |
| Waktu, biaya, konfigurasi dan kegagalan tercatat | `render_jobs` menyimpan input, checksum, estimasi, biaya aktual, sumber biaya, status, kode gagal; `render_job_attempts` menyimpan setiap percobaan | Laporan run nyata |
| Timeout dan callback ganda tidak menggandakan generasi atau biaya | Uji: klaim bersamaan (8 goroutine, 1 panggilan), timeout sesudah submit tidak dikirim ulang, penyelesaian ganda mencatat biaya sekali, rekonsiliasi tanpa generasi kedua | Perilaku `Idempotency-Key` HeyGen pada kiriman ulang dengan aset berbeda (belum diverifikasi) |
| Hasil benchmark terdokumentasi | Templat ini dan perintah `report` | Tabel hasil di bawah |
| Pemeriksaan akses kanal Meta dimulai | Belum | Checklist Meta di bawah |

## Asumsi harga

Biaya dicatat dalam micro-USD. ElevenLabs melaporkan jumlah karakter lewat header `character-cost`; harga per karakter tetap asumsi dari `.env`. HeyGen tidak melaporkan biaya di API, jadi biaya video dihitung dari durasi dikali `HEYGEN_USD_PER_SECOND` dan ditandai `estimate`. Tarif Avatar IV untuk akun self-serve tidak dipublikasikan; nilai awal US$0,10 per detik berasal dari contoh 0,1 kredit per detik pada halaman burst Enterprise. Cocokkan dengan tagihan sesudah run pertama.

Mulai 1 Januari 2027 engine bawaan HeyGen berubah ke Avatar 6. Adapter mengunci `avatar_iv` agar hasil dan harga tidak berubah diam-diam.

## Hasil run

Isi dari keluaran `provider-check report`. Penilaian kualitas ditulis di kolom catatan oleh peninjau manusia.

| Tanggal | Operation | Provider / model | Status | Biaya aktual (USD) | Latensi (detik) | QC | Catatan peninjau |
|---|---|---|---|---|---|---|---|
| | | | | | | | |

Total biaya live bulan berjalan: US$0. Target bulanan Rp2 juta, pagu Rp5 juta. CLI baru menegakkan batas per run; pagu bulanan masih diperiksa manual dari laporan.

## Checklist akses Meta

- [ ] Meta Business account milik Agency terverifikasi
- [ ] Aplikasi Meta dibuat, produk Instagram API ditambahkan
- [ ] Akun Instagram Professional uji terhubung ke Facebook Page
- [ ] Izin `instagram_basic` dan `instagram_content_publish` diajukan untuk App Review
- [ ] Status App Review dicatat beserta tanggal

## Celah yang diketahui

- Rekonsiliasi otomatis belum ada. Job ambigu menunggu keputusan operator lewat `resolve`.
- Job yang terhenti di `submitting` karena proses mati tidak dipulihkan otomatis; terlihat di laporan dan perlu diperiksa manual.
- River, Budget Reservation dan Brand scope baru masuk di M2. M1 hanya memakai pagu per run.
- Media M1 disimpan di `MEDIA_DIR` lokal yang diabaikan Git; R2 privat menyusul di M2.
