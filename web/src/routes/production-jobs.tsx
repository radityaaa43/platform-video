import { ChevronRightIcon } from "lucide-react";
import { useEffect } from "react";
import { useLocation } from "react-router";

import type { components } from "@/api/schema";
import { DataList } from "@/design-system/components/data-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge, type Tone } from "@/design-system/components/status-badge";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/design-system/ui/collapsible";
import { Progress } from "@/design-system/ui/progress";
import { ShotLimit } from "@/routes/generation-limit";
import { jobFailures } from "@/messages";
import { money } from "@/lib/format";
import { failReasons } from "@/routes/qc-form";
import { roleLabels, routeLabels, type Shot } from "@/routes/storyboard-form";
import { inFlight, shotQC } from "@/routes/variant-stage";

type Production = components["schemas"]["StoryboardProduction"];
type RenderJob = components["schemas"]["ProductionRenderJob"];
type CostTotals = components["schemas"]["CostTotals"];


const stepLabels: Record<RenderJob["step"], string> = {
  keyframe: "Gambar awal",
  image_to_video: "Image-to-video",
  motion_transfer: "Motion Transfer",
  voice: "Voice",
  talking_video: "Talking video",
};
const statusLabels: Record<RenderJob["status"], { label: string; tone: Tone }> = {
  queued: { label: "Dalam antrean", tone: "info" },
  submitting: { label: "Mengirim", tone: "info" },
  pending_provider: { label: "Menunggu Provider", tone: "info" },
  processing: { label: "Diproses", tone: "info" },
  needs_reconciliation: { label: "Memeriksa status Provider", tone: "waiting" },
  succeeded: { label: "Selesai", tone: "pass" },
  failed: { label: "Gagal", tone: "fail" },
  cancelled: { label: "Dibatalkan", tone: "neutral" },
};
/** A finished job is not finished work until its Take passed QC. */
const qcStatus: Record<"waiting" | "failed", { label: string; tone: Tone }> = {
  waiting: { label: "Menunggu QC", tone: "waiting" },
  failed: { label: "QC gagal", tone: "fail" },
};
const running: RenderJob["status"][] = ["queued", "submitting", "pending_provider", "processing", "needs_reconciliation"];

/** One row of a Shot's group: what it is on the left, and on the right its Provider, estimate / actual cost and status. On a phone the status stays on the first line and the rest is one muted line under it. `reasons` say why its Take failed QC. */
function Row({ name, detail, status, reasons = [] }: { name: React.ReactNode; detail?: React.ReactNode; status: React.ReactNode; reasons?: string[] }) {
  return (
    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-0.5 py-2.5 md:grid-cols-[minmax(0,1fr)_auto_11rem]">
      <span className="font-medium">{name}</span>
      <span className="justify-self-end md:col-start-3 md:row-start-1">{status}</span>
      {detail ? <span className="col-span-2 flex flex-wrap items-center gap-x-3 text-meta text-muted-foreground tabular-nums md:col-span-1 md:col-start-2 md:row-start-1">{detail}</span> : null}
      {reasons.map((r) => (
        <span key={r} className="col-span-full text-meta break-words">
          {r}
        </span>
      ))}
    </li>
  );
}

/** Production starts at the lock, so this only reads it: each Render Job's status, Provider, estimate and actual cost, grouped by Shot. Agency staff only (the API leaves it out for other roles). */
export function ProductionSection({ production, shots, versionId, canManage, cost, sharedCost }: { production: Production; shots: Shot[]; versionId: number; canManage: boolean; cost?: CostTotals; sharedCost?: CostTotals }) {
  // A link to #shot-<id> (the bell's) lands on that Shot's group: focusing it scrolls it into view.
  const { hash } = useLocation();
  useEffect(() => {
    if (hash.startsWith("#shot-")) document.getElementById(hash.slice(1))?.focus();
  }, [hash]);

  const total = production.renderJobs.length;
  const done = production.renderJobs.filter((j) => j.status === "succeeded").length;
  return (
    <Section
      title="Produksi"
      action={
        <span role="status" className="text-meta text-muted-foreground tabular-nums">
          {total === 0 ? "Belum ada proses pembuatan" : `${done} dari ${total} proses pembuatan selesai`}
        </span>
      }
    >
      {total > 0 ? <Progress value={Math.round((done / total) * 100)} aria-label="Kemajuan produksi" /> : null}
      <p className="text-meta text-muted-foreground">
        {cost && sharedCost ? `Biaya Shot milik Variant ini: aktual ${money(cost.actualMicros)}, perkiraan ${money(cost.estimatedMicros)}. Shot bersama ${money(sharedCost.actualMicros)}, dicatat sekali di Ad dan tidak dihitung ke Variant mana pun. ` : ""}Produksi berjalan otomatis sejak versi dikunci. Biaya hanya informasi dan tidak pernah menghentikan pekerjaan. Di setiap baris: Provider, lalu perkiraan / aktual.
      </p>
      <div className="flex flex-col gap-5">
        {shots.map((shot) => {
          const jobs = production.renderJobs.filter((j) => j.shotId === shot.id);
          const real = shot.productionRoute === "real_footage";
          if (!real && jobs.length === 0) return null;
          const takes = production.takes.filter((t) => t.shotId === shot.id && t.kind !== "audio").length; // the speech is not the clip
          const nth = (j: RenderJob) => jobs.filter((x) => x.step === j.step).indexOf(j) + 1;
          const limit = production.shots.find((s) => s.shotId === shot.id);
          const failed = jobs.filter((j) => j.status === "failed").length;
          const qc = shotQC(production.takes, shot.id);
          const active = jobs.filter((j) => running.includes(j.status)).length;
          return (
            <Collapsible key={shot.id} defaultOpen={qc === "failed"} id={`shot-${shot.id}`} tabIndex={-1} className="scroll-mt-20 flex flex-col gap-1 outline-none md:grid md:grid-cols-[minmax(0,1fr)_auto] md:items-center">
              <div className="flex min-w-0 flex-col">
                <h3 className="font-semibold">
                  <CollapsibleTrigger className="group flex min-h-11 w-full items-center gap-2 rounded-md text-left md:min-h-9">
                    <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[panel-open]:rotate-90" aria-hidden="true" />
                    {`Shot ${shot.position}, ${roleLabels[shot.role]}`}
                  </CollapsibleTrigger>
                </h3>
                <p className="flex flex-wrap items-center gap-x-2 gap-y-1 pl-6 text-meta text-muted-foreground tabular-nums">
                  {real ? (takes > 0 ? `${takes} Take` : "Menunggu klip") : `${jobs.filter((j) => j.status === "succeeded").length} dari ${jobs.length} proses selesai`}
                  {failed > 0 ? <StatusBadge tone="fail">{`${failed} gagal`}</StatusBadge> : null}
                  {active > 0 ? <StatusBadge tone="info">{`${active} berjalan`}</StatusBadge> : null}
                  {qc === "waiting" || qc === "failed" ? <StatusBadge tone={qcStatus[qc].tone}>{qcStatus[qc].label}</StatusBadge> : null}
                </p>
              </div>
              {limit ? (
                <ShotLimit
                  label={`Shot ${shot.position}, ${roleLabels[shot.role]}`}
                  shot={limit}
                  versionId={versionId}
                  canRegenerate={canManage && !(limit.step === "keyframe" && qc === "waiting")} // nothing failed yet: another keyframe would only cost money
                  canExtend={production.canExtendLimit}
                  inFlight={inFlight(jobs, shot.id)}
                />
              ) : null}
              <CollapsibleContent className="md:col-span-2">
                <DataList>
                  {real ? (
                    <Row
                      name={routeLabels.real_footage}
                      detail={`${jobs.length === 0 ? "Tanpa proses pembuatan." : "Hanya suara yang dibuat."} Klip berlisensi yang diimpor menjadi Take.`}
                      status={<StatusBadge tone={takes > 0 ? "pass" : "waiting"}>{takes > 0 ? `${takes} Take` : "Menunggu klip"}</StatusBadge>}
                    />
                  ) : null}
                  {jobs.map((j) => {
                    const take = production.takes.find((t) => t.renderJobId === j.id && t.kind !== "audio");
                    const status = take && take.qc !== "PASS" ? qcStatus[take.qc ? "failed" : "waiting"]
                      : j.failureCode === "needs_operator" ? { label: "Menunggu operator", tone: "waiting" as const } : statusLabels[j.status];
                    const est = money(j.estimatedMicros);
                    const act = j.actualMicros != null ? money(j.actualMicros) : null;
                    return (
                      <Row
                        key={j.id}
                        name={jobs.filter((x) => x.step === j.step).length > 1 ? `${stepLabels[j.step]} ${nth(j)}` : stepLabels[j.step]}
                        detail={
                          <>
                            <span>Provider {j.provider}</span>
                            <span aria-hidden="true">{`${est} / ${act ?? "—"}`}</span>
                            <span className="sr-only">{act ? `Perkiraan ${est}, aktual ${act}` : `Perkiraan ${est}, aktual belum ada`}</span>
                          </>
                        }
                        status={<StatusBadge tone={status.tone}>{status.label}</StatusBadge>}
                        reasons={j.failureCode ? [jobFailures[j.failureCode]] : take && failReasons(take)}
                      />
                    );
                  })}
                </DataList>
              </CollapsibleContent>
            </Collapsible>
          );
        })}
      </div>
    </Section>
  );
}
