import { SparklesIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useFetcher, useRevalidator } from "react-router";

import type { components } from "@/api/schema";
import { CostLabel } from "@/design-system/components/cost-label";
import { DetailList } from "@/design-system/components/detail-list";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { MediaGrid, MediaTile } from "@/design-system/components/media-tile";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { jobFailures } from "@/messages";
import { estimateText, maxStudies, studyDetails, studySources } from "@/routes/character-study-form";
import { type FieldSpec, FormDialog, type FormResult } from "@/routes/library-dialog";

type Studies = components["schemas"]["CharacterStudies"];
type Study = Studies["studies"][number];

const POLL_MS = 2000;

/**
 * What a Study's draft must have for each source: the description; a master portrait with subject and pronouns for
 * Option 3 and 4; a master portrait for the angles, the cross-scene test and the Scene placements. The lip-sync test
 * needs a Voice Version with its ElevenLabs voice ID and a still: a Scene test image, or the master portrait ("0").
 */
export type StudyReadiness = { description: boolean; fromPortrait: boolean; fromMaster: boolean; voices: Option[]; stills: Option[] };

type Source = (typeof studySources)[number];
type Option = { value: string; label: string };

const sourceOf = (s: Study) => studySources.find((o) => o.value === s.source);

/** What choosing a Study makes of it, by its source's group; a Brand's cross-scene Study is only compared. */
const chosenAs: Record<string, { badge: string; action: string }> = {
  master: { badge: "Potret master", action: "Pilih sebagai potret master" },
  angle: { badge: "Sudut referensi", action: "Pilih sebagai sudut referensi" },
  scene: { badge: "Bukti uji Scene", action: "Pilih sebagai bukti uji Scene" },
  lip_sync: { badge: "Bukti lip-sync", action: "Pilih sebagai bukti lip-sync" },
};

const skinAction = "Pilih bukti tekstur kulit";

/** The Agency has no Scenes: the setting of a cross-scene Study (kafe, pantai) is its Character's Scene test. */
const crossAsSetting = { badge: "Bukti uji latar", action: "Pilih sebagai bukti uji latar" };

/**
 * The Character Studies of a draft (ADR-0014): master portraits, the reference angles and cross-scene test from the
 * master portrait, Step 03 placements into a Brand Scene, and Step 05 lip-sync clips. Generate 1 to 4 with the estimate shown first, compare them
 * side by side and choose one into the draft or its gate. The API leaves Studies out for Client roles, so then nothing
 * shows. The costs of an Agency-owned Character's Studies are Agency Overhead.
 */
export function StudyPanel({ studies, agency, base, editable, ready, hidden, scenes, nextScene }: { studies?: Studies; agency: boolean; base: string; editable: boolean; ready: StudyReadiness; hidden: Record<string, string>; scenes: Option[]; nextScene?: string }) {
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
  const lipSync = ready.voices.length > 0 && ready.stills.length > 0 ? studySources.filter((s) => s.group === "lip_sync") : [];
  const estimate = studies.estimateMicros;
  const dialog = { estimate, hidden };
  const anything = masters.length + references.length + placements.length > 0;
  // Voice Studies have their own panel (VoiceStudyPanel), trait extractions sit with the identity; this one compares images.
  const portraits = studies.studies.filter((s) => s.source !== "voice_description" && s.source !== "voice_design" && s.source !== "traits");
  return (
    <Section
      title="Gambar uji Character"
      action={
        editable && (anything || lipSync.length > 0) ? (
          <div className="flex flex-wrap gap-2">
            {masters.length > 0 ? <GenerateDialog {...dialog} title="Buat gambar uji potret master" trigger="Potret master" sources={masters} /> : null}
            {references.length > 0 ? <GenerateDialog {...dialog} title="Buat gambar uji sudut dan lintas Scene" trigger="Sudut dan lintas Scene" sources={references} /> : null}
            {placements.length > 0 ? (
              <GenerateDialog
                {...dialog}
                title="Tempatkan Character di Scene"
                trigger="Tempatkan di Scene"
                sources={placements}
                extra={[
                  { type: "select", name: "sceneId", label: "Scene (gambar 2)", options: scenes, defaultValue: nextScene ?? scenes[0]!.value },
                  { type: "text", name: "setting", label: "Latar", hint: "Wajib untuk Place (misalnya podcast) dan Street (misalnya new york street), dalam bahasa Inggris seperti Prompt Template; diabaikan untuk Recreate." },
                ]}
              />
            ) : null}
            {lipSync.length > 0 ? (
              <GenerateDialog
                estimate={studies.lipSyncEstimateMicros}
                hidden={hidden}
                title="Buat uji lip-sync"
                noun="video uji"
                intro="ElevenLabs mengucapkan kalimat uji Langkah 05 dalam bahasa Voice Version, lalu HeyGen Avatar IV menggerakkan gambarnya dengan suara itu."
                trigger="Uji lip-sync"
                sources={lipSync}
                extra={[
                  { type: "select", name: "voiceVersionId", label: "Voice Version", options: ready.voices, defaultValue: ready.voices[0]!.value, hint: "Hanya Voice Version yang punya ID suara ElevenLabs." },
                  { type: "select", name: "sceneCheckId", label: "Gambar", options: ready.stills, defaultValue: ready.stills[0]!.value, hint: agency ? "Gambar uji latar, atau potret master." : "Gambar uji Scene, atau potret master." },
                ]}
              />
            ) : null}
          </div>
        ) : undefined
      }
    >
      <p className="max-w-[70ch] text-muted-foreground">
        {editable && !anything
          ? ready.fromMaster
            ? "Isi deskripsi fisik, atau subjek dan kata ganti, agar gambar uji bisa dibuat."
            : "Isi deskripsi fisik, atau unggah potret master, agar gambar uji bisa dibuat."
          : agency
            ? "Potret master dari deskripsi fisik atau dengan Option 3 dan Option 4, lalu dari potret master: tiga sudut referensi dan uji lintas Scene di kafe atau pantai, serta klip uji lip-sync. Bandingkan hasilnya, lalu pilih yang dipakai sebagai potret master, sudut referensi, bukti uji latar, bukti lip-sync atau bukti tekstur kulit."
            : "Potret master dari deskripsi fisik atau dengan Option 3 dan Option 4, lalu dari potret master: tiga sudut referensi, uji lintas Scene dan penempatan di Scene Brand, serta klip uji lip-sync. Bandingkan hasilnya, lalu pilih yang dipakai sebagai potret master, sudut referensi, bukti uji Scene, bukti lip-sync atau bukti tekstur kulit."}
      </p>
      {editable && !ready.fromMaster ? (
        <p className="max-w-[70ch] text-muted-foreground">
          {agency
            ? "Option 3 dan Option 4, sudut referensi, dan uji lintas Scene memerlukan potret master."
            : "Option 3 dan Option 4, sudut referensi, uji lintas Scene, dan penempatan di Scene memerlukan potret master."}
        </p>
      ) : null}
      {agency ? (
        <p className="max-w-[70ch] text-muted-foreground">Biaya gambar uji, video uji, dan desain suara Character ini dicatat sebagai Overhead Agency, bukan biaya Brand.</p>
      ) : null}
      {portraits.length > 0 ? (
        <MediaGrid>
          {portraits.map((s, i) => (
            <StudyTile key={s.id} s={s} n={portraits.length - i} agency={agency} base={base} editable={editable} hidden={hidden} />
          ))}
        </MediaGrid>
      ) : null}
    </Section>
  );
}

function GenerateDialog({ title, intro, noun = "gambar uji", trigger, sources, extra = [], estimate, hidden }: { title: string; intro?: string; noun?: string; trigger: string; sources: readonly Source[]; extra?: FieldSpec[]; estimate?: number; hidden: Record<string, string> }) {
  return (
    <FormDialog
      title={title}
      description={
        (intro ? `${intro} ` : "") +
        (estimate !== undefined
          ? `${estimateText(estimate, noun)} Biaya hanya informasi dan tidak membatasi pembuatan.`
          : `Setiap ${noun} menjadi satu proses pembuatan dan biayanya dicatat.`)
      }
      submitLabel={`Buat ${noun}`}
      savedMessage={`${noun[0]!.toUpperCase()}${noun.slice(1)} sedang dibuat.`}
      hidden={{ ...hidden, intent: "studies" }}
      fields={[
        { type: "select", name: "source", label: "Sumber", options: sources.map(({ value, label }) => ({ value, label })), defaultValue: sources[0]!.value },
        ...extra,
        {
          type: "select",
          name: "count",
          label: `Jumlah ${noun}`,
          options: Array.from({ length: maxStudies }, (_, i) => ({ value: String(i + 1), label: `${i + 1} ${noun}` })),
          defaultValue: "1",
          hint: `Satu tindakan membuat 1 sampai ${maxStudies} ${noun}.`,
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

/** A Study without a result: an uncertain one may still have been made and paid for, so it does not read as failed. */
export function StudyFailureBadge({ code }: { code: Study["failureCode"] }) {
  if (code === "needs_operator") return <StatusBadge tone="waiting">Menunggu operator</StatusBadge>;
  if (code === "checking") return <StatusBadge tone="waiting">Memeriksa status Provider</StatusBadge>;
  return <StatusBadge tone="fail">Gagal</StatusBadge>;
}

/** A Study's prompt, model and settings, folded; nothing when its record holds none. */
export function StudyDetails({ study, label }: { study: Study; label: string }) {
  const items = studyDetails(study);
  return items.length > 0 ? (
    <FoldedGroup title={`Detail ${label}`}>
      <DetailList stacked items={items} />
    </FoldedGroup>
  ) : null;
}

function StudyTile({ s, n, agency, base, editable, hidden }: { s: Study; n: number; agency: boolean; base: string; editable: boolean; hidden: Record<string, string> }) {
  const fetcher = useFetcher<FormResult>();
  const [playing, setPlaying] = useState(false);
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  const src = sourceOf(s);
  const as = src && (agency && src.group === "cross" ? crossAsSetting : chosenAs[src.group]);
  const clip = src?.group === "lip_sync"; // an MP4 that plays in place; every other Study here is a still
  const label = `${clip ? "Video" : "Gambar"} uji ${n}`;
  const media = `${base}/studies/${s.id}/image`;
  const purged = s.purgeState !== "available";
  const forSkin = !s.skinEvidence && (src?.group === "master" || src?.group === "angle");
  const state =
    s.chosen && as ? (
      <StatusBadge tone="pass">{as.badge}</StatusBadge>
    ) : s.status === "pending" ? (
      <StatusBadge tone="waiting">Sedang dibuat</StatusBadge>
    ) : s.status === "failed" ? (
      <StudyFailureBadge code={s.failureCode} />
    ) : null;
  const busy = fetcher.state !== "idle";
  const skinBusy = busy && fetcher.formData?.get("as") === "skin_texture";
  return (
    <MediaTile
      label={label}
      poster={s.status === "succeeded" && !clip && !purged ? media : undefined}
      ratio={src?.group === "master" || src?.group === "angle" ? 3 / 4 : 9 / 16}
      playable={clip && s.status === "succeeded" && !purged}
      onPlay={() => setPlaying(true)}
      player={playing ? <VideoPlayer src={media} label={label} autoPlay /> : undefined}
      selected={s.chosen}
      meta={
        <>
          <span className="block">
            {src?.label ?? s.source}
            {s.templateId ? ` · ${s.templateId}@${s.templateVersion}` : ""}
          </span>
          {s.status === "failed" ? <span className="block text-foreground">{jobFailures[s.failureCode ?? "failed"]}</span> : null}
          <span className="block">
            <CostLabel totals={{ estimatedMicros: s.estimatedMicros, actualMicros: s.actualMicros ?? 0 }} />
          </span>
          <StudyDetails study={s} label={label} />
        </>
      }
      badges={
        state || s.skinEvidence || purged ? (
          <>
            {state}
            {s.skinEvidence ? <StatusBadge tone="pass">Bukti tekstur kulit</StatusBadge> : null}
            {purged ? <StatusBadge tone="neutral">Dihapus permanen</StatusBadge> : null}
          </>
        ) : null
      }
      actions={
        editable && !purged && s.status === "succeeded" && as && (!s.chosen || forSkin) ? (
          <>
            <fetcher.Form method="post" className="flex flex-wrap gap-2">
              {Object.entries(hidden).map(([k, v]) => (
                <input key={k} type="hidden" name={k} value={v} />
              ))}
              <input type="hidden" name="intent" value="choose-study" />
              <input type="hidden" name="studyId" value={s.id} />
              {s.chosen ? null : (
                <Button type="submit" size="sm" variant="outline" loading={busy && !skinBusy} disabled={skinBusy} aria-label={`${as.action}: ${label}`} className="max-md:h-11">
                  {as.action}
                </Button>
              )}
              {forSkin ? (
                <Button type="submit" name="as" value="skin_texture" size="sm" variant="outline" loading={skinBusy} disabled={busy && !skinBusy} aria-label={`${skinAction}: ${label}`} className="h-auto min-h-7 max-w-full shrink whitespace-normal max-md:min-h-11">
                  {skinAction}
                </Button>
              ) : null}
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
