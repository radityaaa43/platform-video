import { SparklesIcon } from "lucide-react";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { money } from "@/lib/format";
import { jobFailures } from "@/messages";
import { StudyFailureBadge } from "@/routes/character-studies";
import { FormDialog } from "@/routes/library-dialog";

type Study = components["schemas"]["CharacterStudies"]["studies"][number];

/** Step 02 (ADR-0014): the upload of a licensed reference photo, with the estimate shown before it is sent. */
export function ExtractTraitsDialog({ estimate, hidden }: { estimate: number; hidden: Record<string, string> }) {
  return (
    <FormDialog
      title="Ekstrak deskripsi fisik dari foto"
      description={`Hasilnya menggambarkan orang dewasa fiktif baru, bukan orang di foto. Perkiraan biaya ${money(estimate)}. Biaya hanya informasi dan tidak membatasi pembuatan.`}
      submitLabel="Ekstrak deskripsi"
      savedMessage="Ekstraksi selesai. Periksa hasilnya di Identitas untuk prompt."
      hidden={{ ...hidden, intent: "traits" }}
      fields={[
        { type: "file", name: "file", label: "Foto referensi", accept: "image/png,image/jpeg", hint: "Gambar PNG atau JPEG dengan sisi 256 sampai 8192 px. Ukuran paling besar 50 MB." },
        { type: "textarea", name: "licenseNote", label: "Catatan lisensi atau persetujuan", hint: "Wajib. Dari mana foto berasal dan izin yang mencakupnya. Paling banyak 1000 karakter." },
      ]}
      trigger={
        <Button variant="outline" size="sm" className="max-md:h-11">
          <SparklesIcon data-icon="inline-start" />
          Ekstrak dari foto
        </Button>
      }
    />
  );
}

/**
 * The trait extractions of a draft, newest first. A result is only offered: the Editor reviews, edits and saves it
 * through the identity route, and is told when that replaces a description already there.
 */
export function TraitExtractions({ studies, current, editable, hidden }: { studies: Study[]; current: string; editable: boolean; hidden: Record<string, string> }) {
  if (studies.length === 0) return null;
  return (
    <DataList>
      {studies.map((s, i) => {
        const label = `Ekstraksi ${studies.length - i}`;
        const used = s.status === "succeeded" && s.description === current;
        return (
          <DataListRow
            key={s.id}
            title={label}
            meta={
              <span className="whitespace-pre-line">
                {s.status === "failed" ? jobFailures[s.failureCode ?? "failed"] : s.description}
                <span className="block">
                  {s.actualMicros !== undefined ? `Biaya ${money(s.actualMicros)}` : `Perkiraan biaya ${money(s.estimatedMicros)}`}
                </span>
              </span>
            }
            trailing={
              s.status === "pending" ? (
                <StatusBadge tone="waiting">Sedang diekstrak</StatusBadge>
              ) : s.status === "failed" ? (
                <StudyFailureBadge code={s.failureCode} />
              ) : used ? (
                <StatusBadge tone="pass">Dipakai</StatusBadge>
              ) : editable ? (
                <FormDialog
                  title="Tinjau hasil ekstraksi"
                  description={
                    current
                      ? `Deskripsi fisik yang sudah ada akan diganti dengan teks di bawah. Yang sekarang: “${current}”`
                      : "Periksa dan ubah bila perlu, lalu simpan sebagai deskripsi fisik draf."
                  }
                  submitLabel={current ? "Ganti deskripsi fisik" : "Simpan deskripsi fisik"}
                  savedMessage="Deskripsi fisik tersimpan."
                  hidden={{ ...hidden, intent: "identity" }}
                  fields={[{ type: "textarea", name: "physicalDescription", label: "Deskripsi fisik", defaultValue: s.description, hint: "Paling banyak 4000 karakter." }]}
                  trigger={
                    <Button variant="outline" size="sm" className="max-md:h-11" aria-label={`Tinjau dan simpan: ${label}`}>
                      Tinjau dan simpan
                    </Button>
                  }
                />
              ) : undefined
            }
          />
        );
      })}
    </DataList>
  );
}
