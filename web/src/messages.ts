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
  name_taken: "Nama ini sudah dipakai. Gunakan nama lain.",
  bad_origin: "Permintaan ditolak karena tidak berasal dari Studio. Muat ulang halaman, lalu coba lagi.",
  forbidden: "Akun Anda tidak punya akses ke halaman ini. Minta akses kepada Agency Admin.",
  bad_csrf_token: "Sesi halaman ini sudah tidak berlaku. Muat ulang halaman, lalu coba lagi.",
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
