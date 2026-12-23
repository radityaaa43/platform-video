import { LockIcon } from "lucide-react";
import { useState } from "react";
import { useFetcher } from "react-router";

import { GateChecklist } from "@/design-system/components/gate-checklist";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { money } from "@/lib/money";
import { lockConditions } from "@/routes/variant-stage";
import { roleLabels, type GateGap, type LockResult, type Shot, type StoryboardPlan } from "@/routes/storyboard-form";

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

/** The Render Jobs a lock implies, Shot by Shot, and the cost estimate for the roles that may lock. Production starts at the lock, so this only announces what will run. */
export function PlanSummary({ plan, shots }: { plan: StoryboardPlan; shots: Shot[] }) {
  return (
    <div className="flex flex-col gap-3">
      <p>
        <span className="font-semibold">{plan.renderJobs} Render Job baru</span> untuk Storyboard Version ini.
      </p>
      <ul className="flex flex-col divide-y border-y">
        {plan.shots.map((p) => {
          const shot = shots.find((s) => s.id === p.shotId);
          return (
            <li key={p.shotId} className="flex flex-wrap justify-between gap-x-4 gap-y-1 py-2">
              <span className="font-medium">{shot ? `Shot ${p.position}, ${roleLabels[shot.role]}` : `Shot ${p.position}`}</span>
              <span className="text-muted-foreground">{p.notChargedAgain ? "Sudah diproduksi untuk Variant lain, tidak dikenakan biaya lagi" : `${p.renderJobs} Render Job baru`}</span>
            </li>
          );
        })}
      </ul>
      {plan.estimate ? (
        <p className="text-meta text-muted-foreground">
          Perkiraan biaya {money(plan.estimate.micros)}. Hanya informasi: biaya tidak pernah menghalangi penguncian atau produksi.
        </p>
      ) : null}
    </div>
  );
}

type Props = { versionId: number; version: number; locked: boolean; lockedAt?: string | null; lockedBy?: string | null; editable: boolean; plan: StoryboardPlan; shots: Shot[]; lockGaps?: GateGap[] };

/** A draft's lock: the unmet lock conditions as a list before any click, and the confirmation with its Render Jobs once there are none. The server checks again on the lock and stays the authority. A locked version only reads as locked. */
export function LockPanel({ versionId, version, locked, lockedAt, lockedBy, editable, plan, shots, lockGaps = [] }: Props) {
  const fetcher = useFetcher<LockResult>();
  const [open, setOpen] = useState(false);
  // The lock action revalidates the page, so a refused lock (a race) brings the server's fresh list here as lockGaps too.
  const gaps = lockGaps;
  const conditions = lockConditions(gaps);
  const unmet = conditions.filter((c) => !c.done).length;
  // The checklist stays neutral until a lock was tried and refused: by a click on the Lock button while it was unmet, or by the server.
  const [attempted, setAttempted] = useState(false);
  const refused = Boolean(fetcher.data && "gaps" in fetcher.data);
  if (attempted && gaps.length === 0) setAttempted(false); // fixed since: a later gap starts neutral again
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;

  if (locked) {
    return (
      <Alert>
        <LockIcon aria-hidden="true" />
        <AlertTitle>Versi {version} dikunci pada {dateTime.format(new Date(lockedAt!))}</AlertTitle>
        <AlertDescription>
          Oleh <span className="break-all">{lockedBy}</span>. Versi yang terkunci tidak bisa diubah lagi. Mengubah Shot yang sudah dipakai membuat fork di versi lain.
        </AlertDescription>
      </Alert>
    );
  }
  if (!editable) return null;

  return (
    <div id="kunci-versi" className="scroll-mt-20">
      <Section title="Kunci versi">
        <p className="max-w-[70ch] text-muted-foreground">
          Mengunci menetapkan Shot dan urutannya sebagai Storyboard Version {version}, lalu produksinya berjalan otomatis tanpa langkah lanjutan. Setelah terkunci, versi ini tidak bisa diubah lagi. Versi hanya bisa dikunci jika semua syarat penguncian terpenuhi.
        </p>
        <GateChecklist
          title="Syarat penguncian"
          failed={gaps.length > 0 && (attempted || refused)}
          items={conditions.map((c) => ({
            key: c.check,
            text: c.label,
            done: c.done,
            details: c.gaps.map((g, i) => ({ key: `${g.shotId ?? "all"}-${i}`, text: g.message, to: g.shotId ? `#shot-${g.shotId}` : undefined, toLabel: "Ke Shot" })),
          }))}
        />
        {failure ? (
          <Alert variant="destructive" role="alert">
            <AlertDescription>{failure}</AlertDescription>
          </Alert>
        ) : null}
        <Dialog open={open} onOpenChange={(next) => (next && gaps.length > 0 ? setAttempted(true) : setOpen(next))}>
          <div>
            <DialogTrigger
              render={
                <Button loading={fetcher.state !== "idle"} aria-describedby={gaps.length > 0 ? "lock-blocked" : undefined} className="max-md:h-11">
                  <LockIcon data-icon="inline-start" />
                  Kunci Storyboard Version
                </Button>
              }
            />
            {gaps.length > 0 ? (
              <p id="lock-blocked" className="mt-2 text-meta text-muted-foreground">
                Selesaikan {unmet} syarat penguncian di atas dulu.
              </p>
            ) : null}
          </div>
          <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
            <DialogHeader>
              <DialogTitle>Kunci Storyboard Version {version}?</DialogTitle>
              <DialogDescription>Setelah dikunci, versi ini tidak bisa diubah lagi. Berikut yang akan berjalan.</DialogDescription>
            </DialogHeader>
            <PlanSummary plan={plan} shots={shots} />
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <DialogClose render={<Button variant="outline" className="max-md:h-11" />}>Batal</DialogClose>
              <Button
                className="max-md:h-11"
                onClick={() => {
                  void fetcher.submit({ intent: "lock", versionId: String(versionId) }, { method: "post" });
                  setOpen(false);
                }}
              >
                Kunci versi
              </Button>
            </div>
          </DialogContent>
        </Dialog>
      </Section>
    </div>
  );
}
