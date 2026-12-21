import { SparklesIcon } from "lucide-react";
import { useEffect } from "react";
import { useFetcher, useRevalidator } from "react-router";

import type { components } from "@/api/schema";
import { CostLabel } from "@/design-system/components/cost-label";
import { MediaGrid, MediaTile } from "@/design-system/components/media-tile";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { money } from "@/lib/money";
import { maxStudies, studySources } from "@/routes/character-study-form";
import { FormDialog, type FormResult } from "@/routes/library-dialog";

type Studies = components["schemas"]["CharacterStudies"];
type Study = Studies["studies"][number];

const POLL_MS = 2000;

/** What a Study's draft must have for each source: the description, or a master portrait with subject and pronouns. */
export type StudyReadiness = { description: boolean; fromPortrait: boolean };

const sourceLabel = (s: Study) => studySources.find((o) => o.value === s.source)?.label ?? s.source;

/**
 * The master-portrait Character Studies of a draft (ADR-0014): generate 1 to 4 with the estimate shown first, compare them
 * side by side and choose one as the master portrait. The API leaves Studies out for Client roles, so then nothing shows.
 */
export function StudyPanel({ studies, base, editable, ready, hidden }: { studies?: Studies; base: string; editable: boolean; ready: StudyReadiness; hidden: Record<string, string> }) {
  // The page follows the worker until every Study has ended.
  const { revalidate, state } = useRevalidator();
  const pending = Boolean(studies?.studies.some((s) => s.status === "pending"));
  useEffect(() => {
    if (!pending) return;
    const timer = setInterval(() => {
      if (state === "idle") void revalidate();
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [pending, revalidate, state]);

  if (!studies) return null;
  const sources = studySources.filter((s) => (s.value === "description" ? ready.description : ready.fromPortrait));
  const estimate = studies.estimateMicros;
  return (
    <Section
      title="Character Study"
      action={
        editable && sources.length > 0 ? (
          <FormDialog
            title="Buat Study potret master"
            description={
              estimate !== undefined
                ? `Perkiraan biaya ${money(estimate)} per Study, ${money(estimate * maxStudies)} untuk ${maxStudies} Study. Biaya hanya informasi dan tidak membatasi pembuatan.`
                : "Setiap Study dibuat sebagai Render Job dan biayanya dicatat."
            }
            submitLabel="Buat Study"
            savedMessage="Study sedang dibuat."
            hidden={{ ...hidden, intent: "studies" }}
            fields={[
              { type: "select", name: "source", label: "Sumber", options: [...sources], defaultValue: sources[0]!.value },
              {
                type: "select",
                name: "count",
                label: "Jumlah Study",
                options: Array.from({ length: maxStudies }, (_, i) => ({ value: String(i + 1), label: `${i + 1} Study` })),
                defaultValue: "1",
                hint: `Satu tindakan membuat 1 sampai ${maxStudies} Study.`,
              },
            ]}
            trigger={
              <Button variant="outline" size="sm" className="max-md:h-11">
                <SparklesIcon data-icon="inline-start" />
                Buat Study
              </Button>
            }
          />
        ) : undefined
      }
    >
      <p className="max-w-[70ch] text-muted-foreground">
        {editable && sources.length === 0
          ? "Isi deskripsi fisik, atau subjek dan kata ganti, agar Study bisa dibuat."
          : "Potret master yang dibuat di Studio dari deskripsi fisik, atau dari potret master dengan Prompt Template Option 3 atau Option 4. Bandingkan hasilnya, lalu pilih satu sebagai potret master."}
      </p>
      {studies.studies.length > 0 ? (
        <MediaGrid>
          {studies.studies.map((s, i) => (
            <StudyTile key={s.id} s={s} n={studies.studies.length - i} base={base} editable={editable} hidden={hidden} />
          ))}
        </MediaGrid>
      ) : null}
    </Section>
  );
}

function StudyTile({ s, n, base, editable, hidden }: { s: Study; n: number; base: string; editable: boolean; hidden: Record<string, string> }) {
  const fetcher = useFetcher<FormResult>();
  const label = `Study ${n}`;
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  return (
    <MediaTile
      label={label}
      poster={s.status === "succeeded" ? `${base}/studies/${s.id}/image` : undefined}
      ratio={3 / 4}
      playable={false}
      onPlay={() => {}}
      selected={s.chosen}
      meta={
        <>
          <span className="block">
            {sourceLabel(s)}
            {s.templateId ? ` · ${s.templateId}@${s.templateVersion}` : ""}
          </span>
          {s.status === "failed" ? <span className="block text-foreground">{s.failureReason}</span> : null}
          <span className="block">
            <CostLabel totals={{ estimatedMicros: s.estimatedMicros, actualMicros: s.actualMicros ?? 0 }} />
          </span>
        </>
      }
      badges={
        s.chosen ? (
          <StatusBadge tone="pass">Potret master</StatusBadge>
        ) : s.status === "pending" ? (
          <StatusBadge tone="waiting">Sedang dibuat</StatusBadge>
        ) : s.status === "failed" ? (
          <StatusBadge tone="fail">Gagal</StatusBadge>
        ) : null
      }
      actions={
        editable && s.status === "succeeded" && !s.chosen ? (
          <>
            <fetcher.Form method="post">
              {Object.entries(hidden).map(([k, v]) => (
                <input key={k} type="hidden" name={k} value={v} />
              ))}
              <input type="hidden" name="intent" value="choose-study" />
              <input type="hidden" name="studyId" value={s.id} />
              <Button type="submit" size="sm" variant="outline" loading={fetcher.state !== "idle"} aria-label={`Pilih sebagai potret master: ${label}`} className="max-md:h-11">
                Pilih sebagai potret master
              </Button>
            </fetcher.Form>
            {failure ? (
              <Alert variant="destructive" role="alert">
                <AlertDescription>{failure}</AlertDescription>
              </Alert>
            ) : null}
          </>
        ) : undefined
      }
    />
  );
}
