import { LockIcon } from "lucide-react";
import { useState } from "react";
import { useFetcher } from "react-router";

import { GateChecklist } from "@/design-system/components/gate-checklist";
import { Section } from "@/design-system/components/section";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/design-system/ui/dialog";
import { roleLabels, type LockResult, type Shot, type StoryboardPlan } from "@/routes/storyboard-form";

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD" });

/** The Render Jobs a lock implies, Shot by Shot, and the cost estimate when the role may see it. Production starts at the lock, so this only announces what will run. */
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
          Perkiraan biaya {usd.format(plan.estimate.micros / 1_000_000)}. Hanya informasi: biaya tidak pernah menghalangi penguncian atau produksi.
        </p>
      ) : null}
    </div>
  );
}

type Props = { versionId: number; version: number; locked: boolean; lockedAt?: string | null; lockedBy?: string | null; editable: boolean; plan: StoryboardPlan; shots: Shot[] };

/** A draft's lock: the confirmation with its Render Jobs, and the unmet Step 06 conditions as a list. A locked version only reads as locked. */
export function LockPanel({ versionId, version, locked, lockedAt, lockedBy, editable, plan, shots }: Props) {
  const fetcher = useFetcher<LockResult>();
  const [open, setOpen] = useState(false);
  const gaps = fetcher.data && "gaps" in fetcher.data ? fetcher.data.gaps : [];
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;

  if (locked) {
    return (
      <>
        <Alert>
          <LockIcon aria-hidden="true" />
          <AlertTitle>Versi {version} terkunci</AlertTitle>
          <AlertDescription>
            Dikunci oleh <span className="break-all">{lockedBy}</span> pada {dateTime.format(new Date(lockedAt!))}. Versi yang terkunci tidak bisa diubah lagi. Mengubah Shot yang sudah dipakai membuat fork di versi lain.
          </AlertDescription>
        </Alert>
        {editable ? (
          <Section title="Rencana produksi">
            <PlanSummary plan={plan} shots={shots} />
          </Section>
        ) : null}
      </>
    );
  }
  if (!editable) return null;

  return (
    <Section title="Kunci versi">
      <p className="max-w-[70ch] text-muted-foreground">
        Mengunci menetapkan Shot dan urutannya sebagai Storyboard Version {version}, lalu produksinya berjalan otomatis tanpa langkah lanjutan. Setelah terkunci, versi ini tidak bisa diubah lagi. Versi hanya bisa dikunci jika semua syarat Step 06 terpenuhi.
      </p>
      {gaps.length > 0 ? (
        <GateChecklist
          title="Belum bisa dikunci"
          items={gaps.map((g, i) => ({ key: `${g.check}-${g.shotId ?? "all"}-${i}`, text: g.message, to: g.shotId ? `#shot-${g.shotId}` : undefined, toLabel: "Ke Shot" }))}
        />
      ) : null}
      {failure ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : null}
      <Dialog open={open} onOpenChange={setOpen}>
        <div>
          <DialogTrigger
            render={
              <Button loading={fetcher.state !== "idle"} className="max-md:h-11">
                <LockIcon data-icon="inline-start" />
                Kunci Storyboard Version
              </Button>
            }
          />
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
  );
}
