import type { components } from "@/api/schema";
import { calendarDate, wibDateTime } from "@/lib/format";

// Indonesian copy for API error codes (api/openapi.yaml). Each message says what happened and what to do next.
const messages: Record<string, string> = {
  connection_lost:
    "Koneksi terputus, jadi belum pasti permintaan ini sampai ke server. Isian Anda masih ada. Periksa koneksi, lalu cek apakah perubahannya sudah tersimpan sebelum mengirim lagi.",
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
  mandate_changed: "Aturan persetujuan Brand sudah diubah orang lain. Halaman memuat versi terbarunya; ulangi perubahan Anda di sana.",
  no_file: "Pilih berkas gambar atau video terlebih dahulu.",
  file_too_large: "Berkas terlalu besar. Batasnya 50 MB; kecilkan berkas, lalu impor lagi.",
  unsupported_type: "Jenis berkas tidak didukung. Gunakan gambar PNG atau JPEG, atau video MP4.",
  invalid_image: "Gambar ditolak: berkas rusak, atau sisinya kurang dari 256 px atau lebih dari 8192 px. Perbaiki gambar, lalu impor lagi.",
  invalid_video:
    "Video ditolak: gunakan MP4 dengan codec H.264, durasi paling lama 60 detik, dan sisi 256 sampai 8192 px. Perbaiki video, lalu impor lagi.",
  invalid_audio: "Audio ditolak: berkas rusak atau tidak berisi suara. Perbaiki berkas, lalu unggah lagi.",
  character_version_not_locked: "Versi Character ini belum terkunci. Selesaikan gate Character dan kunci versinya, atau pilih versi yang sudah terkunci.",
  study_not_ready: "Gambar uji ini belum selesai, jadi belum bisa dipilih. Tunggu sampai selesai dibuat, atau buat gambar uji baru.",
  study_saved: "Preview ini sudah disimpan sebagai Voice Version. Muat ulang halaman untuk melihatnya.",
  voice_rejected: "ElevenLabs menolak membuat suara dari preview ini. Desain preview baru, lalu simpan lagi.",
  extractor_unavailable: "Ekstraksi dari foto belum tersedia di server ini. Hubungi operator.",
  version_locked: "Versi ini sudah terkunci dan tidak bisa diubah lagi. Muat ulang halaman untuk melihat keadaan terbarunya.",
  storyboard_changed: "Storyboard ini sudah diubah orang lain. Halaman memuat versi terbarunya; ulangi perubahan Anda di sana.",
  shot_limit: "Storyboard ini sudah berisi 20 Shot, batas maksimalnya. Ubah Shot yang ada, bukan menambah yang baru.",
  last_shot: "Storyboard harus berisi minimal satu Shot, jadi Shot terakhir tidak bisa dihapus.",
  duration_unreachable: "Target durasi tidak bisa dicapai, karena setiap Shot hanya boleh 1 sampai 60 detik. Ubah target durasi Campaign, atau duplikat Shot jika totalnya masih kurang.",
  claim_not_approved:
    "Draf AI menyebut klaim di luar klaim yang disetujui untuk SKU Campaign ini, jadi draf tidak disimpan. Coba lagi, atau pilih Tulis sendiri.",
  draft_provider_failed: "Penyedia AI menolak permintaan draf, dan tidak ada storyboard yang dibuat. Coba lagi, atau pilih Tulis sendiri.",
  draft_outcome_unknown:
    "Hasil draf AI belum pasti: penyedia mungkin sudah memprosesnya, tetapi tidak ada storyboard yang dibuat. Cek biaya di penyedia sebelum mencoba lagi, karena setiap percobaan bisa dikenai biaya.",
  draft_invalid_plan: "Draf AI melanggar aturan Shot, jadi tidak disimpan. Coba lagi, atau pilih Tulis sendiri.",
  planner_unavailable: "Draf dengan AI belum tersedia. Pilih Tulis sendiri.",
  bad_csrf_token: "Sesi halaman ini sudah tidak berlaku. Muat ulang halaman, lalu coba lagi.",
  attempt_in_flight: "Shot ini masih punya percobaan yang berjalan. Tunggu sampai selesai, lalu buat ulang.",
  not_regenerable: "Shot ini tidak dibuat lewat generasi. Impor klip berlisensi sebagai Take baru.",
  not_awaiting_limit_extension: "Shot ini tidak sedang menunggu perpanjangan batas. Muat ulang halaman untuk melihat keadaan terbarunya.",
  account_exists: "Akun ini sudah tercatat di Brand ini untuk channel yang sama. Cek daftar akun.",
  instagram_unavailable: "Koneksi Instagram belum diatur di server ini. Minta Agency Admin mengisi aplikasi Instagram dan kunci token.",
  oauth_state_invalid: "Permintaan koneksi Instagram sudah tidak berlaku: sudah dipakai, kedaluwarsa, atau dimulai orang lain. Mulai lagi dari Hubungkan Instagram.",
  not_connected: "Akun ini tidak tersambung lewat API, atau sambungannya baru saja berubah. Muat ulang halaman.",
  reconnect_required: "Instagram menolak perpanjangan token. Tokennya sudah kedaluwarsa, dicabut, atau baru dibuat (tunggu 24 jam). Hubungkan ulang akun ini.",
  instagram_unreachable: "Instagram tidak bisa dihubungi sekarang. Tidak ada yang berubah. Coba lagi beberapa saat lagi.",
  package_not_draft: "Paket posting ini sudah diajukan dan tidak bisa diubah lagi. Muat ulang halaman, lalu buat versi baru.",
  caption_not_draft: "Paket posting ini sudah diajukan sebelum draf caption selesai, jadi draf tidak disimpan. Muat ulang halaman, lalu buat versi baru.",
  caption_in_flight: "Draf caption untuk versi ini masih berjalan. Tunggu sampai selesai, lalu muat ulang halaman.",
  caption_required: "Isi caption dulu sebelum mengajukan paket posting.",
  package_not_submitted: "Paket posting ini belum diajukan, jadi belum bisa diputuskan. Muat ulang halaman untuk melihat keadaan terbarunya.",
  approval_not_required: "Aturan persetujuan Brand untuk paket posting ini tidak mewajibkan persetujuan Brand. Tidak ada keputusan yang perlu dicatat.",
  comment_required: "Isi komentar agar Editor tahu apa yang perlu diperbaiki.",
  already_decided: "Anda sudah memutuskan paket posting ini. Keputusan tidak bisa diubah; muat ulang halaman untuk melihatnya.",
  package_revision_requested: "Brand Approver lain sudah meminta revisi untuk paket posting ini, jadi paketnya tidak bisa disetujui. Muat ulang halaman, lalu tunggu versi baru.",
  package_changed: "Paket posting ini berubah setelah Anda membukanya, jadi tidak ikut dicatat. Periksa isinya yang terbaru, lalu ulangi.",
  package_not_approved: "Paket posting ini belum disetujui, jadi belum bisa dijadwalkan. Selesaikan persetujuannya terlebih dahulu.",
  video_version_purged: "Media Video Version ini sudah dihapus permanen, jadi paket postingnya tidak bisa dijadwalkan.",
  already_scheduled: "Versi paket posting ini sudah dijadwalkan atau sudah tayang. Muat ulang halaman untuk melihat jadwalnya.",
  after_purge_deadline: "Waktu ini melewati batas hapus permanen video, 7 hari setelah pertama kali tayang. Pilih waktu yang lebih awal.",
  music_license_expired: "Lisensi musik di video ini tidak berlaku pada waktu tayang tersebut. Pilih waktu lain di dalam masa lisensi, atau buat Video Version baru dengan musik berlisensi.",
  send_started: "Postingan ini sudah mulai dikirim atau siap diunggah, jadi perubahan jadwal tidak bisa diterima lagi.",
  schedule_ended: "Jadwal ini sudah ditahan, gagal dikirim, atau dibatalkan. Jadwalkan lagi paket postingnya.",
  not_upload_ready: "Paket posting ini tidak sedang menunggu unggah manual: belum waktunya, ditahan, atau buktinya sudah dicatat. Muat ulang halaman untuk melihat keadaan terbarunya.",
  revalidation_failed: "Hak, klaim, persetujuan atau QC paket posting ini tidak lagi berlaku, jadi paketnya tidak bisa diunduh. Perbaiki penyebabnya, lalu jadwalkan lagi.",
  not_retryable: "Jadwal ini tidak bisa dicoba ulang dalam keadaannya sekarang. Muat ulang halaman untuk melihat keadaan terbarunya.",
  captioner_unavailable: "Draf caption dengan AI belum tersedia. Tulis caption sendiri.",
  caption_claim_not_approved: "Caption menyebut klaim di luar klaim yang disetujui untuk semua SKU di video ini. Pilih klaim dari daftar, atau tulis ulang caption.",
  caption_provider_failed: "Penyedia AI menolak permintaan caption, dan caption Anda tidak berubah. Coba lagi, atau tulis caption sendiri.",
  caption_outcome_unknown:
    "Hasil draf caption belum pasti: penyedia mungkin sudah memprosesnya, tetapi caption tidak berubah. Cek biaya di penyedia sebelum mencoba lagi, karena setiap percobaan bisa dikenai biaya.",
  caption_invalid_caption: "Draf caption AI melanggar aturan caption, jadi tidak disimpan. Coba lagi, atau tulis caption sendiri.",
};

export function errorMessage(code: string | undefined): string {
  return (code && messages[code]) || "Permintaan gagal diproses. Coba lagi beberapa saat lagi.";
}

// The codes that blame what the person typed or picked. Every other failure belongs to the form as a whole, never to a field that may be right.
const inputCodes = new Set([
  "invalid_input", "name_taken", "account_exists", "comment_required",
  "no_file", "file_too_large", "unsupported_type", "invalid_image", "invalid_video", "invalid_audio",
]);

/** What a form shows for a refused request: the message, on `field` only when the code blames the input. */
export function refusal<F extends string>(code: string | undefined, field: F, message = errorMessage(code)): { error: string; field?: F } {
  return code && inputCodes.has(code) ? { error: message, field } : { error: message };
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
  qc_reviewer: "Memeriksa Take dan video akhir: Lulus atau Gagal.",
  publisher: "Menjadwalkan dan menayangkan paket posting yang sudah disetujui.",
  brand_approver: "Menyetujui atau meminta revisi paket posting.",
  client_viewer: "Hanya melihat, tanpa mengubah apa pun.",
};

/** What each trade term means (GLOSSARY.md), shown once where a task first asks for one. */
export const termHint = {
  shot: "Shot adalah satu potongan adegan dengan durasi, visual, dan dialognya sendiri.",
  take: "Take adalah satu hasil generasi atau klip impor untuk sebuah Shot.",
  variant: "Variant adalah versi video dari pesan inti yang sama, dengan pembuka (hook) dan ajakan bertindak (CTA) yang berbeda.",
  scene: "Scene adalah foto latar, misalnya dapur atau kafe, untuk membuat gambar awal Shot.",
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
  "brand_mandate.changed": "Aturan persetujuan Brand diubah",
  "campaign.created": "Campaign dibuat",
  "campaign.updated": "Campaign diubah",
  "brand_assignment.granted": "Peran Brand diberikan",
  "brand_assignment.revoked": "Peran Brand dicabut",
  "brand_assignment.self_assigned": "Menetapkan diri ke Brand",
  "client.created": "Client dibuat",
  "client.renamed": "Client diganti nama",
  "client.retention_policy_changed": "Retention Policy Client diubah",
  "character.check_recorded": "Pemeriksaan Character dicatat",
  "character.created": "Character dibuat",
  "character.image_added": "Gambar Character ditambahkan",
  "character.studies_requested": "Gambar uji Character dibuat",
  "character.study_chosen": "Gambar uji Character dipilih",
  "character.study_voice_saved": "Preview suara disimpan",
  "character.version_locked": "Versi Character dikunci",
  "character.version_updated": "Identitas Character diubah",
  "claim.created": "Klaim dibuat",
  "claim.revoked": "Klaim dicabut",
  "claim.versioned": "Versi klaim dibuat",
  "invitation.accepted": "Undangan diterima",
  "invitation.created": "Undangan dibuat",
  "invitation.issued": "Undangan Agency Admin dibuat",
  "invitation.revoked": "Undangan dibatalkan",
  "brand_account.connected": "Akun Instagram disambungkan",
  "brand_account.recorded": "Akun Brand dicatat",
  "brand_account.renewed": "Token akun diperbarui",
  "brand_account.revoked": "Akses akun dicabut",
  "product.created": "Product dibuat",
  "publication_package.caption_drafted": "Draf caption AI dibuat",
  "publication_package.caption_failed": "Draf caption AI gagal",
  "publication_package.approved": "Paket posting disetujui",
  "publication_package.created": "Paket posting dibuat",
  "publication_package.edited": "Paket posting diubah",
  "publication_package.revision_requested": "Revisi paket posting diminta",
  "publication_package.submitted": "Paket posting diajukan",
  "publication_package.versioned": "Versi baru paket posting dibuat",
  "publication_intent.scheduled": "Publikasi dijadwalkan",
  "publication_intent.send_started": "Pengiriman ke Instagram dimulai",
  "publication_intent.sent": "Diterima Instagram",
  "publication_intent.upload_ready": "Siap diunggah manual",
  "manual_upload_proof.recorded": "Bukti unggah manual dicatat",
  "publication_intent.published": "Tayang di Instagram",
  "publication_intent.held": "Posting ditahan",
  "purge.started": "Penghapusan permanen dimulai",
  "purge.completed": "Penghapusan permanen selesai",
  "publication_intent.failed": "Pengiriman ditolak",
  "publication_intent.uncertain": "Hasil pengiriman belum pasti",
  "publication_intent.reconciled": "Hasil pengiriman dicocokkan",
  "publication_intent.retry_requested": "Coba ulang diminta",
  "publication_intent.rescheduled": "Jadwal diubah",
  "publication_intent.cancelled": "Jadwal dibatalkan",
  "takedown_task.created": "Posting harus diturunkan",
  "takedown_task.completed": "Posting sudah diturunkan",
  "reference.downloaded": "Referensi diunduh",
  "reference.imported": "Referensi diimpor",
  "scene.created": "Scene dibuat",
  "scene.version_created": "Versi Scene dibuat",
  "shot.duplicated": "Shot diduplikat",
  "shot.forked": "Shot di-fork",
  "shot.limit_extended": "Batas generasi Shot diperpanjang",
  "shot.removed": "Shot dihapus dari draf",
  "shot.updated": "Shot diubah",
  "sku.created": "SKU dibuat",
  "storyboard.created": "Storyboard dibuat",
  "storyboard.draft_failed": "Draf storyboard gagal",
  "storyboard.locked": "Storyboard Version dikunci",
  "storyboard.reordered": "Urutan Shot diubah",
  "take.imported": "Take diimpor",
  "take.reviewed": "Take diperiksa QC",
  "take.qc_held": "Take menunggu QC Reviewer",
  "take.selected": "Take dipilih",
  "usage_grant.created": "Izin pakai dicatat",
  "usage_grant.revoked": "Izin pakai dicabut",
  "user.agency_role_granted": "Peran Agency diberikan",
  "user.disabled": "Akun dinonaktifkan",
  "video_version.assembled": "Video Version dirakit",
  "video_version.assembly_failed": "Perakitan Video Version gagal",
  "video_version.downloaded": "Video Version diunduh",
  "video_version.external_finish_uploaded": "External Finish diunggah",
  "video_version.reassembly_requested": "Perakitan ulang diminta",
  "video_version.reviewed": "Video Version diperiksa QC",
  "video_version.qc_held": "Video Version menunggu QC Reviewer",
  "voice.created": "Voice dibuat",
  "voice.version_locked": "Versi Voice dikunci",
};

/** Indonesian label of an audit action; an action the app gains later reads "Aktivitas lain" (other activity) until it is listed here. */
export function auditActionLabel(action: string): string {
  return auditActions[action] ?? "Aktivitas lain";
}

/** The Brand area an audit route pattern belongs to: the segment after `{brandID}`. */
const auditAreas: Record<string, string> = {
  mandate: "aturan persetujuan Brand",
  products: "Product",
  skus: "SKU",
  scenes: "Scene",
  characters: "Character",
  voices: "Voice",
  claims: "klaim yang disetujui",
  accounts: "akun Brand",
  "publication-packages": "paket posting",
  "usage-grants": "izin pakai",
  campaigns: "Campaign",
  storyboards: "Storyboard",
  takes: "Take",
  "video-versions": "Video Version",
  assignments: "peran Brand",
  invitations: "undangan Brand",
};

// What a Character Study was generated from, as the audit entry names it.
const studySources: Record<string, string> = {
  description: "deskripsi fisik",
  option3: "potret master (Option 3)",
  option4: "potret master (Option 4)",
  voice_description: "potret master (deskripsi suara)",
  voice_design: "deskripsi suara (preview suara)",
};

const characterChecks: Record<string, string> = {
  skin_texture: "tekstur kulit",
  reference_angles: "sudut referensi",
  scene_test: "uji Scene",
  voice_version: "Voice Version",
  lip_sync: "lip-sync",
};

const channelNames: Record<string, string> = { instagram: "Instagram", tiktok: "TikTok" };

const captionFailures: Record<string, string> = {
  claims: "Draf caption AI menyebut klaim di luar klaim yang disetujui, jadi tidak disimpan.",
  provider_failed: "Penyedia AI menolak permintaan draf caption.",
  outcome_unknown: "Hasil draf caption belum pasti; penyedia mungkin sudah memprosesnya.",
  invalid_caption: "Draf caption AI melanggar aturan caption, jadi tidak disimpan.",
  not_draft: "Paket posting sudah diajukan sebelum draf caption selesai, jadi draf tidak disimpan.",
};

const generationSteps: Record<string, string> = { keyframe: "gambar awal", action: "aksi", talking: "bicara" };

type Metadata = Record<string, string>;
const quoted = (name?: string) => (name ? ` \u201c${name}\u201d` : "");
const role = (r?: string) => (r && (brandRoleLabel[r] ?? roleLabel[r])) || "yang dipilih";
const created = (kind: string) => (m: Metadata) => `${kind}${quoted(m.name)} dibuat.`;

/** What a Brand route in the audit trail was about, as a sentence: "Mencoba membuka aturan persetujuan Brand di Brand ID 15 tanpa izin." ("Tried to open the Brand approval rules in Brand ID 15 without permission.") The Brand ID is the evidence: the Brand may not exist. */
function deniedDetail(m: Metadata, subjectId?: number | null): string {
  const parts = (m.route ?? "").split("/");
  const area = auditAreas[parts[parts.indexOf("{brandID}") + 1] ?? ""] ?? "data Brand";
  const attempt = `Mencoba ${m.method === "GET" ? "membuka" : "mengubah"} ${area}${subjectId ? ` di Brand ID ${subjectId}` : ""}`;
  return m.status === "404" ? `${attempt}, tetapi datanya tidak tersedia bagi akun ini.` : `${attempt} tanpa izin.`;
}

const reviewedDetail = (subject: string) => (m: Metadata) => {
  if (m.result !== "FAIL") return `${subject} lulus QC.`;
  const failed = (m.failed_aspects ?? "").split(",").filter(Boolean).map((k) => (k in qcAspectLabel ? qcAspectLabel[k as keyof typeof qcAspectLabel] : "aspek lain"));
  return failed.length ? `${subject} gagal QC pada ${failed.join(", ")}.` : `${subject} gagal QC.`;
};

const purgeScope = (scope?: string) => (scope === "video_version" ? "Video Version" : scope === "brand" ? "Brand" : "media");

/** Why a Publication Hold or Takedown Task exists, in words for a Publisher. */
const holdReasons: Record<string, string> = {
  usage_grant_expired: "Izin pakai sudah berakhir",
  claim_revoked: "Klaim yang disetujui dicabut atau kedaluwarsa",
  approval_withdrawn: "Persetujuan ditarik",
  qc_failed: "Final Video QC tidak lagi lulus",
  account_unavailable: "Akun Instagram tidak tersedia",
  media_purged: "Media sudah dihapus permanen",
  music_license_expired: "Lisensi musik sudah berakhir",
};
export const holdReason = (code: string) => holdReasons[code] ?? "Alasan lain";

/** The sentence under an audit action's label. Never an id, a key or a route: an action without one shows nothing. */
const auditDetails: Record<string, (m: Metadata, subjectId?: number | null) => string> = {
  "access.denied": deniedDetail,
  "brand.created": created("Brand"),
  "brand_assignment.granted": (m) => `Peran ${role(m.role)} diberikan.`,
  "brand_assignment.revoked": (m) => `Peran ${role(m.role)} dicabut.`,
  "brand_assignment.self_assigned": (m) => `Menetapkan diri sebagai ${role(m.role)}.`,
  "campaign.created": created("Campaign"),
  "campaign.updated": () => "Brief Campaign diperbarui.",
  "brand_mandate.changed": (m) => `Aturan persetujuan Brand versi ${m.previousVersion} diganti versi ${m.version}.`,
  "character.check_recorded": (m) => `Pemeriksaan ${characterChecks[m.check ?? ""] ?? "Character"} dicatat.`,
  "character.created": created("Character"),
  "character.image_added": (m) => `Gambar${quoted(m.filename)} ditambahkan.`,
  "character.studies_requested": (m) =>
    `${m.count ?? "Beberapa"} ${m.source?.startsWith("voice_") ? "uji suara" : "gambar uji potret master"} diminta dari ${studySources[m.source ?? ""] ?? "Character"}.`,
  "character.study_chosen": (m) => `Gambar uji dipilih sebagai ${m.as === "skin_texture" ? "bukti tekstur kulit" : "potret master"}.`,
  "character.study_voice_saved": () => "Preview suara disimpan sebagai Voice Version dan dicatat untuk pemeriksaan Voice Version.",
  "character.version_locked": (m) => `Versi ${m.version} dikunci.`,
  "character.version_updated": () => "Subjek, kata ganti, dan deskripsi fisik diperbarui.",
  "claim.created": (m) => `Klaim versi ${m.version} dibuat.`,
  "claim.versioned": (m) => `Klaim versi ${m.version} dibuat.`,
  "client.created": created("Client"),
  "client.renamed": (m) => `Client diganti nama menjadi${quoted(m.name)}.`,
  "client.retention_policy_changed": (m) =>
    `Retention Policy: tanggal akhir kontrak ${m.oldContractEndDate ? calendarDate(m.oldContractEndDate) : "kosong"} menjadi ${m.newContractEndDate ? calendarDate(m.newContractEndDate) : "kosong"}, masa simpan ${m.oldRetentionMonths || "kosong"} menjadi ${m.newRetentionMonths || "kosong"} bulan.`,
  "invitation.created": (m) => `Undangan untuk ${m.email} sebagai ${role(m.role)}.`,
  "invitation.issued": () => "Undangan untuk Agency Admin pertama.",
  "invitation.revoked": (m) => `Undangan untuk ${m.email} sebagai ${role(m.role)} dibatalkan.`,
  "brand_account.connected": (m) => `Akun Instagram${quoted(m.handle ? "@" + m.handle : "")} disambungkan lewat API.`,
  "brand_account.renewed": (m) => `Token akun${quoted(m.handle ? "@" + m.handle : "")} diperbarui.`,
  "brand_account.revoked": (m) => `Akses akun${quoted(m.handle ? "@" + m.handle : "")} dicabut: kembali ke manual.`,
  "brand_account.recorded": (m) => `Akun ${channelNames[m.channel ?? ""] ?? "Brand"}${quoted(m.handle ? "@" + m.handle : "")} dicatat secara manual.`,
  "product.created": created("Product"),
  "publication_package.caption_drafted": (m) => `Draf caption versi ${m.version} dibuat AI${m.automatic === "true" ? " setelah video lulus Final Video QC" : " atas permintaan Editor"}.`,
  "publication_package.caption_failed": (m) => captionFailures[m.code ?? ""] ?? "Draf caption AI tidak disimpan.",
  "publication_package.approved": (m) =>
    `Versi ${m.version} disetujui menurut aturan persetujuan Brand versi ${m.mandateVersion}${m.completes === "true" ? ", dan persetujuan sudah lengkap" : ", dan menunggu persetujuan lain"}.`,
  "publication_package.created": () => "Paket posting dibuat setelah video lulus Final Video QC.",
  "publication_package.edited": (m) => `Caption, klaim atau cover versi ${m.version} diubah.`,
  "publication_package.revision_requested": (m) => `Revisi diminta untuk versi ${m.version} menurut aturan persetujuan Brand versi ${m.mandateVersion}. Versi ini tertahan.`,
  "publication_package.submitted": (m) => `Versi ${m.version} diajukan dan tidak bisa diubah lagi.`,
  "publication_package.versioned": (m) => `Perubahan setelah pengajuan disimpan sebagai versi ${m.version}.`,
  "publication_intent.scheduled": () => "Publikasi dijadwalkan pada waktu setempat yang dipilih.",
  "publication_intent.send_started": () => "Percobaan pengiriman dicatat sebelum Instagram dihubungi.",
  "publication_intent.sent": () => "Instagram menerima kiriman dan sedang memprosesnya.",
  "publication_intent.upload_ready": () => "Paket posting siap diunggah setelah hak dan klaim diperiksa ulang. Belum ada yang tayang sampai Publisher mencatat bukti.",
  "manual_upload_proof.recorded": () => "Publisher mencatat tautan dan waktu posting. Postingan dianggap tayang berdasarkan bukti ini.",
  "publication_intent.published": () => "Instagram mengonfirmasi bahwa Reel sudah tayang.",
  "purge.started": (m) => `Penghapusan permanen ${purgeScope(m.scope)} dimulai: ${m.objects} file akan dihapus.`,
  "purge.completed": (m) => `Penghapusan permanen ${purgeScope(m.scope)} selesai: ${m.objects} file dihapus. Catatan tetap tersimpan.`,
  "publication_intent.held": (m) => `Ditahan: ${(m.reasons ?? "").split(",").filter(Boolean).map((r) => holdReason(r)).join(", ") || "alasan lain"}.`,
  "publication_intent.failed": () => "Instagram menolak kiriman. Tidak ada yang tayang.",
  "publication_intent.uncertain": () => "Instagram tidak menjawab. Hasilnya dicocokkan lebih dulu sebelum ada percobaan lain.",
  "publication_intent.reconciled": () => "Status kiriman dicocokkan dengan Instagram.",
  "publication_intent.retry_requested": () => "Publisher meminta percobaan ulang setelah hasil sebelumnya dicocokkan.",
  "publication_intent.rescheduled": (m) => (m.from && m.scheduled_at ? `Dipindah dari ${wibDateTime(m.from)} ke ${wibDateTime(m.scheduled_at)}.` : ""),
  "publication_intent.cancelled": (m) => (m.scheduled_at ? `Jadwal ${wibDateTime(m.scheduled_at)} dibatalkan sebelum ada yang dikirim.` : ""),
  "takedown_task.created": (m) =>
    (m.reasons ?? "").split(",").includes("media_purged")
      ? "Agency Admin meminta postingan diturunkan karena medianya dihapus permanen. Platform tidak menghapus postingan."
      : "Material yang sudah tayang kehilangan hak atau klaim. Platform tidak menghapus postingan.",
  "takedown_task.completed": () => "Postingan diturunkan secara manual dan tugas ditandai selesai.",
  "reference.downloaded": (m) => `Referensi SKU versi ${m.version} diunduh.`,
  "reference.imported": (m) => `Referensi${quoted(m.filename)} diimpor sebagai versi ${m.version}.`,
  "scene.created": created("Scene"),
  "scene.version_created": (m) => `Versi ${m.version} dari berkas${quoted(m.filename)} dibuat.`,
  "shot.duplicated": () => "Shot disalin.",
  "shot.forked": () => "Shot dibuat dari spesifikasi kreatif yang diubah.",
  "shot.limit_extended": (m) => `Batas generasi tahap ${generationSteps[m.step ?? ""] ?? "ini"} diperpanjang.`,
  "shot.removed": () => "Shot dihapus dari draf Storyboard Version. Biaya yang sudah tercatat tetap dihitung.",
  "sku.created": created("SKU"),
  "storyboard.created": (m) => `${m.mode === "ai" ? "Draf AI" : "Ditulis sendiri"}, ${m.variants} Variant.`,
  "storyboard.draft_failed": () => "Draf AI tidak disimpan.",
  "take.imported": (m) => `Take${quoted(m.filename)} diimpor.`,
  "take.reviewed": reviewedDetail("Take"),
  "take.selected": () => "Take dipilih untuk dirakit.",
  "usage_grant.created": (m) => `Izin pakai ${m.assetKind === "voice" ? "Voice" : "Character"} dicatat.`,
  "usage_grant.revoked": (m) => `Izin pakai ${m.assetKind === "voice" ? "Voice" : "Character"} dicabut.`,
  "user.agency_role_granted": (m) => `Peran Agency: ${role(m.agencyRole)}.`,
  "video_version.assembled": (m) => `Video Version ${m.version} dirakit.`,
  "video_version.assembly_failed": () => "Perakitan gagal.",
  "video_version.downloaded": (m) => `Video Version ${m.version} diunduh.`,
  "video_version.external_finish_uploaded": (m) => `Video Version ${m.version} dari berkas${quoted(m.filename)} diunggah.`,
  "video_version.reviewed": reviewedDetail("Video Version"),
  "video_version.reassembly_requested": () => "Perakitan diulang setelah gagal.",
  "voice.created": created("Voice"),
  "voice.version_locked": (m) => `Versi ${m.version} dikunci.`,
};

export function auditDetail(action: string, metadata: Metadata, subjectId?: number | null): string {
  return auditDetails[action]?.(metadata, subjectId) ?? "";
}

/** Indonesian label of each QC aspect, by the API's aspect key. One map for every QC form: the Final Video QC aspects join it here. */
export const qcAspectLabel = {
  identity: "Identitas",
  anatomy: "Anatomi",
  contact: "Kontak fisik",
  sku_colour_logo: "Warna dan logo SKU",
  claims: "Klaim",
  rights: "Hak pakai",
  lip_sync: "Sinkronisasi bibir",
  continuity: "Kontinuitas",
  audio: "Audio",
  subtitles: "Subtitel",
  cta: "Ajakan bertindak",
  ai_disclosure: "AI Disclosure",
  export_spec: "Spesifikasi ekspor",
} as const;

/** Why a Render Job or Character Study failed or is uncertain, and what to do next. */
export const jobFailures: Record<components["schemas"]["JobFailureCode"], string> = {
  content_refused: "Provider menolak isinya. Ubah deskripsi atau gambar acuannya, lalu buat ulang.",
  rate_limited: "Provider sedang membatasi jumlah permintaan. Coba buat ulang nanti.",
  configuration: "Kunci API, akun, atau kuota Provider bermasalah. Minta Agency Admin memeriksanya, lalu buat ulang.",
  cost_ceiling: "Perkiraan biayanya di atas batas per panggilan, jadi tidak dikirim. Minta Agency Admin memeriksa batas itu, lalu buat ulang.",
  rejected: "Permintaan ini ditolak. Periksa isinya; bila tetap ditolak, minta Agency Admin memeriksanya.",
  audio_failed: "Suara kalimat uji gagal dibuat, jadi klip lip-sync tidak dibuat. Coba buat ulang nanti.",
  assignment_revoked: "Dibatalkan karena akses yang memintanya sudah tidak berlaku.",
  failed: "Provider gagal membuatnya. Coba buat ulang nanti.",
  checking: "Hasil dari Provider belum pasti. Studio sedang memeriksanya; jangan buat ulang sekarang.",
  needs_operator: "Hasil dari Provider belum pasti. Minta operator mencocokkannya agar tidak dibayar dua kali; jangan buat ulang sekarang.",
};
