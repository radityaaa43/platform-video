import { AudioLinesIcon, SparklesIcon } from "lucide-react";

import type { components } from "@/api/schema";
import { CostLabel } from "@/design-system/components/cost-label";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { jobFailures } from "@/messages";
import { StudyDetails, StudyFailureBadge } from "@/routes/character-studies";
import { estimateText, maxStudies, previewLanguages, samplePreviews, voiceDesignEstimate } from "@/routes/character-study-form";
import { FormDialog } from "@/routes/library-dialog";

type Study = components["schemas"]["CharacterStudies"]["studies"][number];

const countField = (noun: string) => ({
  type: "select" as const,
  name: "count",
  label: `Jumlah ${noun}`,
  options: Array.from({ length: maxStudies }, (_, i) => ({ value: String(i + 1), label: `${i + 1} ${noun}` })),
  defaultValue: "1",
  hint: `Satu tindakan membuat 1 sampai ${maxStudies} ${noun}.`,
});

function statusBadge(s: Study, saved: string) {
  if (s.chosen) return <StatusBadge tone="pass">{saved}</StatusBadge>;
  if (s.status === "pending") return <StatusBadge tone="waiting">Sedang dibuat</StatusBadge>;
  if (s.status === "failed") return <StudyFailureBadge code={s.failureCode} />;
  return null;
}

/**
 * SOP Step 04 in Studio (ADR-0014): Studio writes a voice description from the master portrait, designs voice previews
 * from it, and the Editor listens to each and saves the chosen one as a Voice Version with its ElevenLabs voice ID.
 */
export function VoiceStudyPanel({
  studies,
  descriptionEstimate,
  designEstimatePerKChar,
  base,
  editable,
  hasMaster,
  characterName,
  hidden,
}: {
  studies: Study[];
  descriptionEstimate?: number;
  designEstimatePerKChar?: number;
  base: string;
  editable: boolean;
  hasMaster: boolean;
  characterName: string;
  hidden: Record<string, string>;
}) {
  const descriptions = studies.filter((s) => s.source === "voice_description");
  const previews = studies.filter((s) => s.source === "voice_design");
  const ready = descriptions.filter((s) => s.status === "succeeded" && s.description);
  const number = (list: Study[], s: Study) => list.length - list.indexOf(s);
  return (
    <Section
      title="Desain suara"
      action={
        editable ? (
          <div className="flex flex-wrap gap-2">
            {hasMaster ? (
              <FormDialog
                title="Tulis deskripsi suara"
                description={`Studio menulis prompt ElevenLabs Voice Design dari potret master dengan Prompt Template Langkah 04. Setiap deskripsi menjadi satu proses pembuatan.${descriptionEstimate !== undefined ? ` ${estimateText(descriptionEstimate, "deskripsi")} Biaya hanya informasi.` : " Biayanya dicatat."}`}
                submitLabel="Tulis deskripsi"
                savedMessage="Deskripsi suara sedang ditulis."
                hidden={{ ...hidden, intent: "voice-studies", source: "voice_description" }}
                fields={[countField("deskripsi")]}
                trigger={
                  <Button variant="outline" size="sm" className="max-md:h-11">
                    <SparklesIcon data-icon="inline-start" />
                    Tulis deskripsi suara
                  </Button>
                }
              />
            ) : null}
            {ready.length > 0 ? (
              <FormDialog
                title="Desain preview suara"
                description="ElevenLabs Voice Design membuat preview dari deskripsi suara, yang mengucapkan teks preview dalam bahasa Campaign. Biaya dihitung dari panjang teks preview, hanya sebagai informasi dan tidak membatasi pembuatan."
                submitLabel="Desain preview"
                savedMessage="Preview suara sedang dibuat."
                hidden={{ ...hidden, intent: "voice-studies", source: "voice_design" }}
                fields={[
                  {
                    type: "select",
                    name: "studyId",
                    label: "Deskripsi suara",
                    options: ready.map((s) => ({ value: String(s.id), label: `Deskripsi ${number(descriptions, s)}` })),
                    defaultValue: String(ready[0]!.id),
                  },
                  { type: "select", name: "language", label: "Bahasa preview", options: [...previewLanguages], defaultValue: "id" },
                  { type: "textarea", name: "previewText", label: "Teks preview", defaultValue: samplePreviews.id, hint: (text) =>
                      `100 sampai 1000 karakter, dalam bahasa preview.${designEstimatePerKChar !== undefined ? ` ${estimateText(voiceDesignEstimate(designEstimatePerKChar, text), "preview")}` : ""}` },
                  countField("preview"),
                ]}
                trigger={
                  <Button variant="outline" size="sm" className="max-md:h-11">
                    <AudioLinesIcon data-icon="inline-start" />
                    Desain preview suara
                  </Button>
                }
              />
            ) : null}
          </div>
        ) : undefined
      }
    >
      <p className="max-w-[70ch] text-muted-foreground">
        {editable && !hasMaster
          ? "Tambahkan potret master agar Studio bisa menulis deskripsi suara."
          : "Deskripsi suara ditulis dari potret master, lalu ElevenLabs mendesain preview darinya. Dengarkan setiap preview, lalu simpan satu sebagai Voice Version."}
      </p>
      {descriptions.length + previews.length > 0 ? (
        <DataList>
          {descriptions.map((s) => (
            <DataListRow
              key={s.id}
              title={
                <span className="flex flex-wrap items-center gap-2">
                  Deskripsi {number(descriptions, s)}
                  {statusBadge(s, "")}
                </span>
              }
              meta={
                <>
                  {s.description ? <span className="block max-w-[70ch] text-foreground">{s.description}</span> : null}
                  {s.status === "failed" ? <span className="block text-foreground">{jobFailures[s.failureCode ?? "failed"]}</span> : null}
                  <span className="block">
                    {s.templateId}@{s.templateVersion} · {s.model} · <CostLabel totals={{ estimatedMicros: s.estimatedMicros, actualMicros: s.actualMicros ?? 0 }} />
                  </span>
                  <StudyDetails study={s} label={`Deskripsi ${number(descriptions, s)}`} />
                </>
              }
            />
          ))}
          {previews.map((s) => {
            const label = `Preview ${number(previews, s)}`;
            return (
              <DataListRow
                key={s.id}
                title={
                  <span className="flex flex-wrap items-center gap-2">
                    {label}
                    {statusBadge(s, "Voice Version tersimpan")}
                  </span>
                }
                meta={
                  <>
                    {s.status === "failed" ? <span className="block text-foreground">{jobFailures[s.failureCode ?? "failed"]}</span> : null}
                    <span className="block">
                      {s.model} · <CostLabel totals={{ estimatedMicros: s.estimatedMicros, actualMicros: s.actualMicros ?? 0 }} />
                    </span>
                    <StudyDetails study={s} label={label} />
                    {s.purgeState !== "available" ? (
                      <span className="block">Media sudah dihapus permanen</span>
                    ) : s.status === "succeeded" ? (
                      <audio controls preload="none" aria-label={`Dengarkan ${label}`} src={`${base}/studies/${s.id}/image`} className="mt-2 w-full max-w-md" />
                    ) : null}
                  </>
                }
                trailing={
                  editable && s.purgeState === "available" && s.status === "succeeded" && !s.chosen ? (
                    <FormDialog
                      title={`Simpan ${label} sebagai Voice Version`}
                      description="Studio membuat suara di ElevenLabs dari preview ini, lalu menyimpannya sebagai Voice baru dengan ElevenLabs voice ID-nya. Voice Version ini juga dicatat untuk pemeriksaan Voice Version."
                      submitLabel="Simpan"
                      savedMessage="Preview disimpan sebagai Voice Version."
                      hidden={{ ...hidden, intent: "save-voice", studyId: String(s.id) }}
                      fields={[{ type: "text", name: "name", label: "Nama Voice", defaultValue: `Suara ${characterName}` }]}
                      trigger={
                        <Button variant="outline" size="sm" aria-label={`Simpan sebagai Voice Version: ${label}`} className="max-md:h-11">
                          Simpan sebagai Voice Version
                        </Button>
                      }
                    />
                  ) : undefined
                }
              />
            );
          })}
        </DataList>
      ) : null}
    </Section>
  );
}
