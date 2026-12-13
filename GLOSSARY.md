# Platform Video Marketing AI

Platform tempat satu **Agency** memproduksi, menyetujui, menerbitkan, dan mengukur video iklan bergaya UGC dengan **Character** sintetis untuk **Brand** milik **Client**-nya.

## Organisasi

**Agency**:
Perusahaan pemasaran yang mengoperasikan platform dan memproduksi video untuk **Client**. Satu instalasi melayani satu Agency.
_Avoid_: tenant, workspace, organisasi

**Client**:
Perusahaan yang membayar **Agency** untuk produksi video dan memiliki satu atau lebih **Brand**.
_Avoid_: customer, akun, pelanggan

**Brand**:
Merek milik **Client** yang memiliki produk, **Approved Claim**, **Brand Mandate**, dan akun media sosial. Satu Brand dapat berada di beberapa **Product Category**.
_Avoid_: merchant, label

**Product Category**:
Kelompok produk sejenis dalam daftar datar yang dikelola **Agency**; dasar eksklusivitas **Usage Grant** antar-**Brand** pesaing. Bentrok hanya terjadi pada kategori yang sama dan periode yang beririsan.
_Avoid_: niche, vertical, segmen

**Brand Mandate**:
Aturan tata kelola per **Brand** yang berversi: kewajiban QC, internal approval opsional, **Approval Policy**, siapa **Brand Approver** dan **Publisher**-nya, **Segregation of Duties**, dan rujukan ke **Brand Budget**. **Campaign** tidak dapat mengabaikannya.
_Avoid_: kebijakan brand, SLA, kontrak

**Approval Policy**:
Aturan dalam **Brand Mandate** yang menentukan apakah **Approval** cukup dari salah satu **Brand Approver** (ANY, default) atau dari semua yang diwajibkan (ALL).
_Avoid_: quorum, approval rule

**Segregation of Duties**:
Aturan opsional dalam **Brand Mandate** yang melarang pembuat **Take** menjadi **QC Reviewer** atas **Take** tersebut.
_Avoid_: four-eyes, maker-checker

**Brand Assignment**:
Penugasan seorang pengguna ke satu **Brand** dengan peran tertentu; satu-satunya dasar akses ke materi **Brand** itu.
_Avoid_: membership, akses brand

**Brand Budget**:
Batas biaya **Provider** dan produksi eksternal untuk satu **Brand**; satu sumber kebenaran yang dirujuk **Brand Mandate**.
_Avoid_: pagu brand, limit

**Campaign Budget**:
Alokasi dari **Brand Budget** untuk satu **Campaign**; tidak dapat melampaui sisa **Brand Budget**.
_Avoid_: pagu kampanye

**Budget Override**:
Persetujuan tercatat untuk menambah **Campaign Budget** dengan realokasi dari sisa **Brand Budget**, diberikan **Account Manager**; bila **Brand Budget** tidak cukup, hanya **Agency Admin** yang dapat menaikkannya dan job tertahan sampai itu terjadi.
_Avoid_: top-up, tambah pagu

**Generation Limit**:
Batas jumlah percobaan generasi per **Shot** menurut jenis langkah, dikonfigurasi di **Brand Mandate** (default: 2–4 still, 2 take untuk **Talking Shot**, 2 putaran koreksi aksi). Percobaan gagal ikut dihitung; pergantian **Production Route** tidak meresetnya.
_Avoid_: kuota take, retry limit

**Generation Limit Override**:
Persetujuan tercatat untuk percobaan tambahan setelah **Generation Limit** tercapai; terpisah dari **Budget Override** walau memakai alur persetujuan yang sama.
_Avoid_: extra take, bypass

**Agency Overhead Budget**:
Anggaran **Agency** untuk biaya yang bukan milik satu **Brand**: **Character** milik Agency, eksperimen **Provider**, dan aset bersama.
_Avoid_: biaya umum, overhead

**Cost Entry**:
Satu catatan biaya aktual dengan tepat satu pemilik biaya (**Agency Overhead Budget**, **Brand Budget**, atau **Campaign Budget**). Biaya **Shot** bersama dicatat sekali; alokasi per **Variant** hanya tampilan laporan.
_Avoid_: transaksi, tagihan, charge

## Peran

**Agency Admin**:
Personel **Agency** yang mengonfigurasi struktur **Client** dan **Brand**, pengguna, **Product Category**, **Provider**, kebijakan, dan anggaran.
_Avoid_: superadmin, owner

**Account Manager**:
Personel **Agency** yang membuat **Client**, **Brand**, dan **Campaign**, serta memegang brief, pagu, dan jumlah **Deliverable** yang dijanjikan.
_Avoid_: AM, PIC, project manager

**Editor**:
Personel **Agency** yang menyusun storyboard, menjalankan generasi, memilih **Selected Take**, dan merakit video.
_Avoid_: kreator, produser, operator

**QC Reviewer**:
Personel **Agency** yang melakukan **Take QC** dan **Final Video QC**.
_Avoid_: reviewer, reviewer internal

**Brand Approver**:
Perwakilan **Brand** yang diberi wewenang oleh **Brand Mandate** untuk menyetujui atau meminta revisi **Publication Package**.
_Avoid_: reviewer, brand reviewer, reviewer klien, PIC klien

**Client Viewer**:
Pengguna pihak **Client** dengan akses baca-saja ke **Brand** yang ditugaskan lewat **Brand Assignment**: Campaign, materi yang dibagikan, status **Deliverable**, dan laporan performa, tanpa biaya vendor maupun catatan internal **Agency**.
_Avoid_: client admin, direktur, stakeholder

**Panel Rater**:
Penilai independen dari proses produksi yang memberi skor dalam **Naturalness Evaluation** tanpa mengetahui video mana yang dibuat AI.
_Avoid_: reviewer, juri, tester

**Publisher**:
Personel **Agency** yang diberi wewenang oleh **Brand Mandate** untuk menjadwalkan dan menerbitkan **Publication Package** yang telah disetujui.
_Avoid_: social media admin, poster

## Character dan aset

**Character**:
Persona sintetis (wajah dan suara) yang tampil sebagai presenter dalam video. Dimiliki eksklusif oleh satu **Brand** atau dimiliki **Agency** dan dipakai melalui **Usage Grant**.
_Avoid_: avatar, model, AI influencer

**Character Version**:
Snapshot terkunci dari master portrait dan referensi sudut sebuah **Character**. **Campaign** menyematkan satu Character Version; pembaruan hanya terjadi secara eksplisit.
_Avoid_: revisi karakter, karakter terbaru

**Voice**:
Suara sintetis yang dipakai sebuah **Character**, dengan versi dan hak pakainya sendiri.
_Avoid_: TTS, voice ID, speaker

**Voice Version**:
Snapshot terkunci dari sebuah **Voice**. Satu **Character Version** punya satu Voice Version default per bahasa; hak pakai Voice dikelola terpisah dari hak wajah.
_Avoid_: suara terbaru

**Product**:
Lini produk milik **Brand** (misalnya Rose Lipstick) yang terdiri atas satu atau lebih **SKU**.
_Avoid_: item, barang, lini

**SKU**:
Varian jual dari sebuah **Product** (misalnya Rose 02) dengan **Product Reference Pack** sendiri. Setiap **Shot** yang menampilkan produk merujuk satu SKU dan versi asetnya.
_Avoid_: varian produk, shade, item

**Product Reference Pack**:
Kumpulan foto, label resmi, footage, swatch, dan spesifikasi berversi milik satu **SKU**; sumber kebenaran untuk bentuk, warna, ukuran, dan logo selama generasi.
_Avoid_: aset produk, referensi

**Usage Grant**:
Izin pemakaian sebuah **Character** oleh **Brand** tertentu untuk **Product Category**, kanal, dan masa berlaku tertentu, beserta kebijakan eksklusivitasnya.
_Avoid_: lisensi, kontrak karakter

**Approved Claim**:
Klaim produk terstruktur dan berversi milik **Brand**, dengan cakupan seluruh **Brand**, satu atau beberapa **Product**, atau **SKU** tertentu, serta sumber pendukung dan masa berlaku. Dirujuk secara eksplisit oleh naskah; hanya klaim ini yang boleh diucapkan, dan **Character** tidak pernah memberi testimoni pengalaman pribadi.
_Avoid_: klaim, testimoni, tagline

## Struktur kreatif

**Campaign**:
Tujuan pemasaran sebuah **Brand** dengan brief, audiens, kanal, tenggat, dan pagu biaya.
_Avoid_: proyek, job, order

**Ad**:
Satu konsep kreatif dan naskah dasar di dalam **Campaign**.
_Avoid_: concept, creative, konten

**Variant**:
Variasi sebuah **Ad** pada hook, CTA, atau pendekatan kreatif.
_Avoid_: versi, A/B, turunan

**Deliverable**:
**Variant** yang memiliki minimal satu **Publication Package** yang disetujui. Satu **Variant** yang tayang di beberapa kanal tetap dihitung satu.
_Avoid_: video jadi, output, konten

**Storyboard Version**:
Snapshot urutan **Shot**, naskah, dan konfigurasi sebuah **Variant**. Draf boleh diubah; snapshot yang sudah dipakai untuk render tidak boleh diubah.
_Avoid_: storyboard final, shot list

**Shot**:
Unit adegan milik sebuah **Ad**, dengan durasi, visual, dialog atau voice-over, dan **Production Route** sendiri. Dapat dirujuk oleh **Storyboard Version** beberapa **Variant**. Spesifikasi kreatifnya tidak pernah diubah: perubahan dialog, aksi, atau visual membuat Shot baru yang tercatat sebagai fork dari Shot asal, sedangkan perubahan trim, urutan, atau **Selected Take** tidak mengubah Shot.
_Avoid_: scene, klip, segmen

**Talking Shot**:
**Shot** tempat **Character** berbicara di depan kamera. Audionya selalu dibuat lebih dulu dari **Voice Version** yang terkunci, lalu dipakai sebagai input video; suara bawaan **Provider** tidak pernah menggantikannya.
_Avoid_: talking head, lip-sync shot, avatar shot

**Take**:
Satu hasil generasi atau impor media untuk sebuah **Shot**. Satu **Shot** punya banyak Take; Take tidak pernah ditimpa.
_Avoid_: kandidat, output, render

**Selected Take**:
**Take** yang dipilih untuk sebuah **Shot** dalam satu **Storyboard Version**. Selama produksi sebuah **Shot** boleh belum memilikinya; saat siap dirakit wajib tepat satu.
_Avoid_: take final, pemenang

**Render Job**:
Satu permintaan generasi berbayar ke **Provider** untuk menghasilkan satu **Take**, dengan snapshot input, reservasi anggaran, ID job eksternal, status, dan biaya aktual. Status yang belum pasti direkonsiliasi sebelum percobaan berikutnya.
_Avoid_: task, request, generation

**Production Route**:
Cara sebuah **Shot** dihasilkan: Full-AI, Hybrid, Real Footage, atau Motion Transfer. Dipilih per **Shot**, bukan per video.
_Avoid_: mode, pipeline, jalur render

**Selective Regeneration**:
Menghasilkan **Take** baru hanya untuk **Shot** yang gagal pemeriksaan, tanpa mengubah **Shot** lain maupun **Video Version** yang sudah ada.
_Avoid_: re-render, regenerate all

**Provider**:
Layanan atau model eksternal yang mengerjakan satu langkah generasi (gambar, suara, video bicara, gerakan). Dapat diganti tanpa mengubah alur kerja produksi.
_Avoid_: vendor, engine

## Rilis

**Video Version**:
Video yang tidak bisa diubah beserta checksum dan asal-usulnya, berbasis satu **Storyboard Version**. Berasal dari auto-assembly (dengan manifest **Selected Take**, audio, subtitle) atau dari **External Finish**.
_Avoid_: render final, export, master

**External Finish**:
**Video Version** hasil finishing di editor luar platform, yang merujuk **Storyboard Version** dasarnya dan mendeklarasikan aset serta **Approved Claim** tambahan. Isinya tidak dianggap identik dengan manifest dasar.
_Avoid_: manual edit, upload ulang

**Publication Package**:
**Video Version** beserta caption, cover, **AI Disclosure**, akun, dan kanal tujuan. Unit yang disetujui dan dijadwalkan.
_Avoid_: post, konten, paket upload

**Approval**:
Keputusan tercatat atas satu **Publication Package** sesuai **Brand Mandate** yang berlaku saat itu. Perubahan material pada paket mewajibkan Approval ulang.
_Avoid_: sign-off, ACC

**Revision Request**:
Keputusan **Brand Approver** yang mengembalikan **Publication Package** ke revisi dan memblokir publikasinya, apa pun **Approval Policy**-nya.
_Avoid_: reject, tolak, changes requested

**Publication Intent**:
Rencana menerbitkan satu **Publication Package** ke satu akun dan kanal pada waktu tertentu. Diterbitkan via API atau secara manual oleh **Publisher**; kedua status itu dibedakan.
_Avoid_: post, jadwal, upload, tayang

**Publication Hold**:
Pemblokiran **Publication Intent** yang belum terkirim karena sebuah dependensinya tidak lagi sah: **Approved Claim** dicabut, **Usage Grant** kedaluwarsa, **Approval** ditarik, atau kegagalan QC kritis ditemukan.
_Avoid_: unschedule, pause

**Purge**:
Penghapusan permanen file media sebuah versi yang terotorisasi dan tercatat, sesuai kebijakan retensi, tanpa menghapus record minimum (ID, checksum, **Cost Entry**, **Approval**, audit). Versi berstatus Available, Purge Pending, atau Purged.
_Avoid_: delete, hapus, cleanup

**Takedown Task**:
Tugas manual bagi **Publisher** untuk menurunkan materi yang sudah tayang karena alasan yang sama dengan **Publication Hold**. Platform tidak pernah menghapus otomatis.
_Avoid_: delete, unpublish, auto-takedown

## Kualitas dan kepatuhan

**Take QC**:
Pemeriksaan PASS/FAIL atas satu **Take**: identitas, gerakan, lip-sync, akurasi produk, dan artefak.
_Avoid_: review, cek kualitas

**Final Video QC**:
Pemeriksaan PASS/FAIL atas **Video Version** dan **Publication Package**: kontinuitas, audio, subtitle, CTA, **AI Disclosure**, klaim, dan spesifikasi ekspor.
_Avoid_: review akhir, final check

**Naturalness Evaluation**:
Penilaian berkala dan blind atas sampel video oleh **Panel Rater**, minimal tiga per video, skala 1–5, dicampur rekaman manusia berizin sebagai kontrol. Bukan gerbang setiap video; menjadi gerbang saat mengganti **Provider** atau mengaktifkan **Production Route** baru.
_Avoid_: realism score, uji 99%

**Natural**:
Status video yang mendapat skor 4 atau 5 dari minimal dua **Panel Rater** dan lolos semua aspek kritis.
_Avoid_: realistik, lolos realisme

**Human-like Rate**:
Persentase video yang **Natural** dalam sebuah **Naturalness Evaluation**. Target 99% adalah ambisi kualitas, bukan klaim yang sudah terbukti.
_Avoid_: "99% realistik", tingkat realisme

**Cost per Accepted Second**:
Seluruh biaya percobaan, termasuk **Take** yang ditolak, dibagi durasi klip yang lolos. Bila tidak ada klip yang lolos, dilaporkan sebagai kegagalan, bukan angka.
_Avoid_: biaya per video, biaya per output

**AI Disclosure**:
Penanda bahwa video dibuat dengan AI, diterapkan sesuai ketentuan kanal distribusi dan kebutuhan **Brand**.
_Avoid_: watermark, label AI
