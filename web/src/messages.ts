// Indonesian copy for API error codes (api/openapi.yaml). Each message says what happened and what to do next.
const messages: Record<string, string> = {
  bad_credentials: "Email atau kata sandi salah. Periksa lagi, lalu masuk kembali.",
  too_many_attempts: "Terlalu banyak percobaan masuk yang gagal. Tunggu sekitar 15 menit, lalu coba lagi.",
  invalid_input: "Data belum lengkap atau formatnya salah. Periksa isian yang ditandai.",
  invitation_not_found: "Tautan undangan tidak dikenali. Salin ulang tautan lengkapnya, atau minta undangan baru.",
  invitation_used: "Undangan ini sudah dipakai. Masuk dengan akun Anda, atau minta undangan baru.",
  invitation_revoked: "Undangan ini sudah dibatalkan. Minta undangan baru kepada pengundang Anda.",
  invitation_expired: "Undangan ini sudah kedaluwarsa. Minta undangan baru kepada pengundang Anda.",
  email_taken: "Email ini sudah punya akun. Masuk dengan akun tersebut.",
  invitation_wrong_email: "Undangan ini untuk email lain. Keluar, lalu masuk dengan email yang diundang.",
  not_found: "Data ini tidak ditemukan. Muat ulang halaman, lalu coba lagi.",
  assignment_not_allowed: "Akun ini adalah Agency Admin dan tidak bisa menjadi Account Manager di Brand. Minta pengundang memilih peran lain.",
  already_revoked: "Data ini sudah dicabut sebelumnya. Muat ulang halaman untuk melihat keadaan terbaru.",
  name_taken: "Nama ini sudah dipakai. Gunakan nama lain.",
  bad_origin: "Permintaan ditolak karena tidak berasal dari Studio. Muat ulang halaman, lalu coba lagi.",
  forbidden: "Akun Anda tidak punya akses ke halaman ini. Minta akses kepada Agency Admin.",
  already_assigned: "Orang ini sudah punya peran tersebut di Brand ini.",
  user_not_found: "Tidak ada akun dengan email ini. Gunakan tombol Undang orang untuk orang yang belum punya akun.",
  cannot_disable_self: "Anda tidak bisa menonaktifkan akun Anda sendiri.",
  mandate_changed: "Brand Mandate sudah diubah orang lain. Halaman memuat versi terbarunya; ulangi perubahan Anda di sana.",
  no_file: "Pilih berkas gambar atau video terlebih dahulu.",
  file_too_large: "Berkas terlalu besar. Batasnya 50 MB; kecilkan berkas, lalu impor lagi.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan gambar PNG atau JPEG, atau video MP4.",
  invalid_image: "Gambar ditolak: berkas rusak, atau sisinya kurang dari 256 px atau lebih dari 8192 px. Perbaiki gambar, lalu impor lagi.",
  invalid_video:
    "Video ditolak: gunakan MP4 dengan codec H.264, durasi paling lama 60 detik, dan sisi 256 sampai 8192 px. Perbaiki video, lalu impor lagi.",
  character_version_not_locked: "Versi Character ini belum terkunci. Selesaikan gate Character dan kunci versinya, atau pilih versi yang sudah terkunci.",
  version_locked: "Versi ini sudah terkunci dan tidak bisa diubah lagi. Muat ulang halaman untuk melihat keadaan terbarunya.",
  shot_limit: "Storyboard ini sudah berisi 20 Shot, batas maksimalnya. Ubah Shot yang ada, bukan menambah yang baru.",
  claim_not_approved:
    "Draf AI menyebut klaim yang bukan Approved Claim berlaku untuk SKU Campaign ini, jadi draf tidak disimpan. Coba lagi, atau pilih Tulis sendiri.",
  draft_provider_failed: "Penyedia AI menolak permintaan draf, dan tidak ada storyboard yang dibuat. Coba lagi, atau pilih Tulis sendiri.",
  draft_outcome_unknown:
    "Hasil draf AI belum pasti: penyedia mungkin sudah memprosesnya, tetapi tidak ada storyboard yang dibuat. Cek biaya di penyedia sebelum mencoba lagi, karena setiap percobaan bisa dikenai biaya.",
  draft_invalid_plan: "Draf AI melanggar aturan Shot, jadi tidak disimpan. Coba lagi, atau pilih Tulis sendiri.",
  planner_unavailable: "Draf dengan AI belum tersedia. Pilih Tulis sendiri.",
  bad_csrf_token: "Sesi halaman ini sudah tidak berlaku. Muat ulang halaman, lalu coba lagi.",
  attempt_in_flight: "Shot ini masih punya percobaan yang berjalan. Tunggu sampai selesai, lalu generate ulang.",
  not_regenerable: "Shot ini tidak dibuat lewat generasi. Impor klip berlisensi sebagai Take baru.",
  not_awaiting_limit_extension: "Shot ini tidak sedang menunggu perpanjangan batas. Muat ulang halaman untuk melihat keadaan terbarunya.",
};

export function errorMessage(code: string | undefined): string {
  return (code && messages[code]) || "Permintaan gagal diproses. Coba lagi beberapa saat lagi.";
}

export const roleLabel: Record<string, string> = {
  agency_admin: "Agency Admin",
  account_manager: "Account Manager",
};

export const brandRoleLabel: Record<string, string> = {
  account_manager: "Account Manager",
  editor: "Editor",
  qc_reviewer: "QC Reviewer",
  publisher: "Publisher",
  brand_approver: "Brand Approver",
  client_viewer: "Client Viewer",
};

/** One line on what each Brand role does, shown when choosing a role (GLOSSARY.md). */
export const brandRoleHint: Record<string, string> = {
  account_manager: "Membuat Campaign dan memegang brief.",
  editor: "Menyusun storyboard, menjalankan generasi, dan merakit video.",
  qc_reviewer: "Memeriksa Take dan video akhir: PASS atau FAIL.",
  publisher: "Menjadwalkan dan menerbitkan paket yang sudah disetujui.",
  brand_approver: "Menyetujui atau meminta revisi paket publikasi.",
  client_viewer: "Hanya melihat, tanpa mengubah apa pun.",
};

export const invitationStatusLabel: Record<string, string> = {
  pending: "Menunggu",
  accepted: "Diterima",
  expired: "Kedaluwarsa",
  revoked: "Dibatalkan",
};

const auditActions: Record<string, string> = {
  "access.denied": "Akses ditolak",
  "auth.sign_in": "Masuk",
  "auth.sign_out": "Keluar",
  "brand.created": "Brand dibuat",
  "brand_mandate.changed": "Brand Mandate diubah",
  "brand_assignment.granted": "Peran Brand diberikan",
  "brand_assignment.revoked": "Peran Brand dicabut",
  "brand_assignment.self_assigned": "Menetapkan diri ke Brand",
  "client.created": "Client dibuat",
  "client.renamed": "Client diganti nama",
  "invitation.accepted": "Undangan diterima",
  "invitation.created": "Undangan dibuat",
  "invitation.issued": "Undangan Agency Admin dibuat",
  "invitation.revoked": "Undangan dibatalkan",
  "product.created": "Product dibuat",
  "reference.downloaded": "Referensi diunduh",
  "reference.imported": "Referensi diimpor",
  "shot.duplicated": "Shot diduplikat",
  "shot.updated": "Shot diubah",
  "sku.created": "SKU dibuat",
  "storyboard.created": "Storyboard dibuat",
  "storyboard.reordered": "Urutan Shot diubah",
  "user.agency_role_granted": "Peran Agency diberikan",
  "user.disabled": "Akun dinonaktifkan",
};

/** Indonesian label of an audit action; an action the app gains later shows its code until it is listed here. */
export function auditActionLabel(action: string): string {
  return auditActions[action] ?? action;
}
