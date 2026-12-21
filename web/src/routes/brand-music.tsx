import { MusicIcon } from "lucide-react";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { maxLicense, musicStatus } from "@/routes/brand-music-form";
import { FormDialog, type FieldSpec } from "@/routes/library-dialog";
import { formatPeriod, rightsStatusLabel, rightsStatusTone } from "@/routes/rights-format";

type MusicTrack = components["schemas"]["MusicTrack"];

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

const musicFields: FieldSpec[] = [
  { type: "textarea", name: "license", label: "Catatan lisensi", hint: `Sumber dan nomor lisensi, serta penggunaan yang diizinkan. Paling banyak ${maxLicense} karakter.` },
  { type: "datetime-local", name: "validFrom", label: "Berlaku mulai" },
  { type: "datetime-local", name: "validUntil", label: "Berlaku sampai", hint: "Sejak saat ini musik tidak dipakai lagi di video baru." },
  { type: "file", name: "file", label: "Berkas musik", accept: "audio/wav,audio/x-wav,audio/mpeg", hint: "Audio WAV atau MP3. Ukuran paling besar 50 MB." },
];

/** The Brand Kit's licensed music, newest first: the newest track valid now is the one the next Video Version carries. */
export function MusicSection({ tracks, canManage }: { tracks: MusicTrack[]; canManage: boolean }) {
  const now = new Date();
  const inUse = tracks.find((t) => musicStatus(t, now) === "active")?.id;
  return (
    <Section
      title="Musik Brand Kit"
      action={
        canManage ? (
          <FormDialog
            title="Tambah musik ke Brand Kit"
            description="Musik wajib punya catatan lisensi dan periode berlaku. Musik yang tersimpan tidak bisa diubah: lisensi baru berarti musik baru."
            submitLabel="Simpan musik"
            savedMessage="Musik tersimpan."
            hidden={{ intent: "music" }}
            fields={musicFields}
            trigger={
              <Button className="max-md:h-11">
                <MusicIcon data-icon="inline-start" />
                Tambah musik
              </Button>
            }
          />
        ) : undefined
      }
    >
      <p className="text-sm text-muted-foreground">
        Video Version berikutnya memakai musik terbaru yang lisensinya berlaku saat video dirakit. Musik diletakkan di bawah dialog dan dikecilkan saat ada yang berbicara.
        Tanpa musik yang berlaku, video dirakit tanpa musik.
      </p>
      {tracks.length === 0 ? (
        <EmptyState
          title="Belum ada musik"
          description={canManage ? "Tambahkan musik berlisensi supaya video mendapat musik latar." : "Account Manager Brand ini menambahkan musik berlisensi di sini."}
        />
      ) : (
        <DataList>
          {tracks.map((t) => {
            const status = musicStatus(t, now);
            return (
              <DataListRow
                key={t.id}
                title={<span className="break-words">{t.filename}</span>}
                meta={
                  <>
                    <span className="block break-words">Lisensi: {t.license}</span>
                    <span className="block">Berlaku {formatPeriod(t.validFrom, t.validUntil)}</span>
                    <span className="block">
                      Ditambahkan oleh <span className="break-all">{t.createdBy}</span> pada {dateTime.format(new Date(t.createdAt))}
                    </span>
                  </>
                }
                trailing={t.id === inUse ? <StatusBadge tone="pass">Dipakai</StatusBadge> : <StatusBadge tone={rightsStatusTone[status]}>{rightsStatusLabel[status]}</StatusBadge>}
              />
            );
          })}
        </DataList>
      )}
    </Section>
  );
}
