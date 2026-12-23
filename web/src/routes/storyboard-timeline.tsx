import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useFetcher, useFetchers } from "react-router";

import { DurationField } from "@/design-system/components/duration-field";
import { DurationTimeline } from "@/design-system/components/duration-timeline";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { toast } from "@/design-system/ui/sonner";
import { durationForm, roleLabels, staleShotMessage, type MoveResult, type Shot, type ShotBase, type ShotResult } from "@/routes/storyboard-form";

type Props = { versionId: number; shots: Shot[]; targetSeconds: number; editable: boolean };

/** The timeline of a Storyboard Version against the Campaign target; in a draft the durations are edited here, one by one or all at once. */
export function StoryboardTimeline({ versionId, shots, targetSeconds, editable }: Props) {
  const fetcher = useFetcher<MoveResult>();
  const spreading = fetcher.state !== "idle";
  const offTarget = shots.reduce((sum, s) => sum + s.durationSeconds, 0) !== targetSeconds;
  const result = fetcher.data;
  useEffect(() => {
    if (result && !result.error) toast("Durasi Shot disesuaikan dengan target.");
  }, [result]);
  const spread = () => {
    const base: ShotBase[] = shots.map((s) => ({ shotId: s.id, baseVersion: s.version }));
    void fetcher.submit({ intent: "spread", versionId: String(versionId), shots: JSON.stringify(base) }, { method: "post" });
  };
  // Pressing the button while a duration is being typed saves that duration first. The spread waits for it, or it would be
  // based on the Shot before that save, and is dropped when the save is refused.
  const edits = useFetchers().filter((f) => f.formData?.get("intent") === "update");
  const editing = edits.length > 0;
  const refused = edits.some((f) => f.state === "loading" && f.data && !("ok" in f.data)); // the latest version is on its way
  const asked = useRef(false); // a ref: a refusal and the end of its save can arrive in one render, the field's effect first
  const [waiting, setWaiting] = useState(false); // what the button and the fields show meanwhile
  if (waiting && !editing) setWaiting(false);
  const onEdited = useEffectEvent(() => {
    if (asked.current && offTarget) spread();
    asked.current = false;
  });
  const onSpread = () => {
    if (!editing) return spread();
    asked.current = true;
    setWaiting(true);
  };
  useEffect(() => {
    if (!editing) onEdited();
  }, [editing]);
  return (
    <Section
      title="Linimasa"
      action={
        editable && offTarget ? (
          <Button variant="outline" size="sm" className="max-md:h-11" disabled={refused} loading={spreading || waiting} onClick={onSpread}>
            Sebar selisih ke Shot
          </Button>
        ) : undefined
      }
    >
      {result?.error && offTarget ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{result.error}</AlertDescription>
        </Alert>
      ) : null}
      <DurationTimeline segments={shots.map((s) => ({ id: s.id, label: `${roleLabels[s.role]}`, seconds: s.durationSeconds }))} targetSeconds={targetSeconds} />
      {editable ? (
        <>
          <div className="grid grid-cols-[repeat(auto-fit,minmax(10rem,1fr))] items-start gap-3">
            {shots.map((s) => (
              <ShotDuration key={s.parentShotId ?? s.id} versionId={versionId} shot={s} busy={spreading || waiting} onRefused={() => (asked.current = false)} /> // follows the Shot when it moves or its fork takes its place
            ))}
          </div>
          {shots.some((s) => s.usedBy > 1) ? (
            <p className="text-meta text-muted-foreground">
              Durasi Shot yang dibagikan berubah di semua Variant, kecuali Shot itu sudah dipakai versi yang terkunci.{offTarget ? " Sebar selisih lebih dulu mengubah Shot yang hanya dipakai Variant ini." : null}
            </p>
          ) : null}
        </>
      ) : null}
    </Section>
  );
}

function ShotDuration({ versionId, shot, busy, onRefused }: { versionId: number; shot: Shot; busy: boolean; onRefused: () => void }) {
  const fetcher = useFetcher<ShotResult>();
  const [sent, setSent] = useState(0);
  const result = fetcher.data;
  useEffect(() => {
    if (result && "ok" in result && result.forked) toast("Shot sudah dipakai versi yang terkunci, jadi perubahan Anda disimpan sebagai fork.");
  }, [result]);
  const refused = useEffectEvent(onRefused);
  useEffect(() => {
    if (result && !("ok" in result)) refused();
  }, [result]);
  // The page has reloaded behind a stale save, so the field keeps what was typed until the person asks for the latest.
  const stale = result && "stale" in result;
  const errors = result && "errors" in result ? result.errors : {};
  return (
    <DurationField
      label={`Shot ${shot.position}, ${roleLabels[shot.role]}`}
      seconds={fetcher.formData || stale ? sent : shot.durationSeconds}
      min={1}
      max={60}
      saving={busy || fetcher.state !== "idle"}
      error={stale ? `${staleShotMessage}.` : errors.durationSeconds ?? errors.form ?? Object.values(errors)[0]}
      onSave={(seconds) => {
        setSent(seconds);
        void fetcher.submit(durationForm(versionId, shot, seconds), { method: "post", flushSync: true }); // so a click that follows sees the save
      }}
      onReload={stale ? () => fetcher.reset() : undefined}
    />
  );
}
