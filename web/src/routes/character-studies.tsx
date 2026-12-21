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
import { type FieldSpec, FormDialog, type FormResult } from "@/routes/library-dialog";

type Studies = components["schemas"]["CharacterStudies"];
type Study = Studies["studies"][number];

const POLL_MS = 2000;

/**
 * What a Study's draft must have for each source: the description; a master portrait with subject and pronouns for
 * Option 3 and 4; a master portrait for the angles, the cross-scene test and the Scene placements.
 */
export type StudyReadiness = { description: boolean; fromPortrait: boolean; fromMaster: boolean };

type Source = (typeof studySources)[number];
type Option = { value: string; label: string };

const sourceOf = (s: Study) => studySources.find((o) => o.value === s.source);

/** What choosing a Study makes of it, by its source's group; a cross-scene Study is only compared. */
const chosenAs: Record<string, { badge: string; action: string }> = {
  master: { badge: "Potret master", action: "Pilih sebagai potret master" },
  angle: { badge: "Sudut referensi", action: "Pilih sebagai sudut referensi" },
  scene: { badge: "Bukti uji Scene", action: "Pilih sebagai bukti uji Scene" },
};

/**
 * The Character Studies of a draft (ADR-0014): master portraits, the reference angles and cross-scene test from the
 * master portrait, and Step 03 placements into a Brand Scene. Generate 1 to 4 with the estimate shown first, compare them
 * side by side and choose one into the draft or its gate. The API leaves Studies out for Client roles, so then nothing
 * shows.
 */
export function StudyPanel({ studies, base, editable, ready, hidden, scenes }: { studies?: Studies; base: string; editable: boolean; ready: StudyReadiness; hidden: Record<string, string>; scenes: Option[] }) {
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
  const masters = studySources.filter((s) => s.group === "master" && (s.value === "description" ? ready.description : ready.fromPortrait));
  const references = ready.fromMaster ? studySources.filter((s) => s.group === "angle" || s.group === "cross") : [];
  const placements = ready.fromMaster && scenes.length > 0 ? studySources.filter((s) => s.group === "scene") : [];
  const estimate = studies.estimateMicros;
  const dialog = { estimate, hidden };
  const anything = masters.length + references.length + placements.length > 0;
  // Voice Studies have their own panel (VoiceStudyPanel); this one compares master portraits.
  const portraits = studies.studies.filter((s) => s.source !== "voice_description" && s.source !== "voice_design");
  return (
    <Section
      title="Character Study"
      action={
        editable && anything ? (
          <div className="flex flex-wrap gap-2">
            {masters.length > 0 ? <GenerateDialog {...dialog} title="Buat Study potret master" trigger="Potret master" sources={masters} /> : null}
            {references.length > 0 ? <GenerateDialog {...dialog} title="Buat Study sudut dan uji lintas Scene" trigger="Sudut dan lintas Scene" sources={references} /> : null}
            {placements.length > 0 ? (
              <GenerateDialog
                {...dialog}
                title="Tempatkan Character di Scene"
                trigger="Tempatkan di Scene"
                sources={placements}
                extra={[
                  { type: "select", name: "sceneId", label: "Scene (gambar 2)", options: scenes, defaultValue: scenes[0]!.value },
                  { type: "text", name: "setting", label: "Latar", hint: "Wajib untuk Place (misalnya podcast) dan Street (misalnya new york street), dalam bahasa Inggris seperti Prompt Template; diabaikan untuk Recreate." },
                ]}
              />
            ) : null}
          </div>
        ) : undefined
      }
    >
      <p className="max-w-[70ch] text-muted-foreground">
        {editable && !anything
          ? "Isi deskripsi fisik, atau subjek dan kata ganti, agar Study bisa dibuat."
          : "Potret master dari deskripsi fisik atau dengan Option 3 dan Option 4, lalu dari potret master: tiga sudut referensi, uji lintas Scene dan penempatan di Scene Brand. Bandingkan hasilnya, lalu pilih yang dipakai sebagai potret master, sudut referensi atau bukti uji Scene."}
      </p>
      {portraits.length > 0 ? (
        <MediaGrid>
          {portraits.map((s, i) => (
            <StudyTile key={s.id} s={s} n={portraits.length - i} base={base} editable={editable} hidden={hidden} />
          ))}
        </MediaGrid>
      ) : null}
    </Section>
  );
}

function GenerateDialog({ title, trigger, sources, extra = [], estimate, hidden }: { title: string; trigger: string; sources: readonly Source[]; extra?: FieldSpec[]; estimate?: number; hidden: Record<string, string> }) {
  return (
    <FormDialog
      title={title}
      description={
        estimate !== undefined
          ? `Perkiraan biaya ${money(estimate)} per Study, ${money(estimate * maxStudies)} untuk ${maxStudies} Study. Biaya hanya informasi dan tidak membatasi pembuatan.`
          : "Setiap Study dibuat sebagai Render Job dan biayanya dicatat."
      }
      submitLabel="Buat Study"
      savedMessage="Study sedang dibuat."
      hidden={{ ...hidden, intent: "studies" }}
      fields={[
        { type: "select", name: "source", label: "Sumber", options: sources.map(({ value, label }) => ({ value, label })), defaultValue: sources[0]!.value },
        ...extra,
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
          {trigger}
        </Button>
      }
    />
  );
}

function StudyTile({ s, n, base, editable, hidden }: { s: Study; n: number; base: string; editable: boolean; hidden: Record<string, string> }) {
  const fetcher = useFetcher<FormResult>();
  const label = `Study ${n}`;
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const src = sourceOf(s);
  const as = src && chosenAs[src.group];
  return (
    <MediaTile
      label={label}
      poster={s.status === "succeeded" ? `${base}/studies/${s.id}/image` : undefined}
      ratio={src?.group === "master" || src?.group === "angle" ? 3 / 4 : 9 / 16}
      playable={false}
      onPlay={() => {}}
      selected={s.chosen}
      meta={
        <>
          <span className="block">
            {src?.label ?? s.source}
            {s.templateId ? ` · ${s.templateId}@${s.templateVersion}` : ""}
          </span>
          {s.status === "failed" ? <span className="block text-foreground">{s.failureReason}</span> : null}
          <span className="block">
            <CostLabel totals={{ estimatedMicros: s.estimatedMicros, actualMicros: s.actualMicros ?? 0 }} />
          </span>
        </>
      }
      badges={
        s.chosen && as ? (
          <StatusBadge tone="pass">{as.badge}</StatusBadge>
        ) : s.status === "pending" ? (
          <StatusBadge tone="waiting">Sedang dibuat</StatusBadge>
        ) : s.status === "failed" ? (
          <StatusBadge tone="fail">Gagal</StatusBadge>
        ) : null
      }
      actions={
        editable && s.status === "succeeded" && !s.chosen && as ? (
          <>
            <fetcher.Form method="post">
              {Object.entries(hidden).map(([k, v]) => (
                <input key={k} type="hidden" name={k} value={v} />
              ))}
              <input type="hidden" name="intent" value="choose-study" />
              <input type="hidden" name="studyId" value={s.id} />
              <Button type="submit" size="sm" variant="outline" loading={fetcher.state !== "idle"} aria-label={`${as.action}: ${label}`} className="max-md:h-11">
                {as.action}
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
