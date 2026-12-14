import { useEffect } from "react";
import { useRevalidator } from "react-router";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { Section } from "@/design-system/components/section";
import { StatusBadge, type Tone } from "@/design-system/components/status-badge";
import { roleLabels, routeLabels, type Shot } from "@/routes/storyboard-form";

type Production = components["schemas"]["StoryboardProduction"];
type RenderJob = components["schemas"]["ProductionRenderJob"];

const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 4 });
const money = (micros: number) => usd.format(micros / 1_000_000);

const stepLabels: Record<RenderJob["step"], string> = { keyframe: "Keyframe", image_to_video: "Image-to-video", motion_transfer: "Motion Transfer" };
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
const POLL_MS = 2000;

/** Production starts at the lock, so this only reads it: each Render Job's status, Provider, estimate and actual cost. Agency staff only (the API leaves it out for other roles). */
export function ProductionSection({ production, shots }: { production: Production; shots: Shot[] }) {
  const { revalidate, state } = useRevalidator();
  useEffect(() => {
    if (!production.pending) return;
    const timer = setInterval(() => {
      if (state === "idle") void revalidate();
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [production.pending, revalidate, state]);

  const done = production.renderJobs.filter((j) => j.status === "succeeded").length;
  return (
    <Section title="Produksi">
      <p role="status" className="text-meta text-muted-foreground">
        {production.renderJobs.length === 0 ? "Belum ada Render Job." : `${done} dari ${production.renderJobs.length} Render Job selesai.`} Produksi berjalan otomatis sejak versi dikunci. Biaya hanya informasi dan tidak pernah menghentikan pekerjaan.
      </p>
      <DataList>
        {shots.map((shot) => {
          const jobs = production.renderJobs.filter((j) => j.shotId === shot.id);
          const name = `Shot ${shot.position}, ${roleLabels[shot.role]}`;
          if (shot.productionRoute === "real_footage") {
            const takes = production.takes.filter((t) => t.shotId === shot.id).length;
            return (
              <DataListRow
                key={shot.id}
                title={`${name}: ${routeLabels.real_footage}`}
                meta="Tanpa Render Job. Klip berlisensi yang diimpor menjadi Take."
                trailing={<StatusBadge tone={takes > 0 ? "pass" : "waiting"}>{takes > 0 ? `${takes} Take` : "Menunggu klip"}</StatusBadge>}
              />
            );
          }
          if (jobs.length === 0) return null;
          return jobs.map((j) => {
            const stills = jobs.filter((x) => x.step === "keyframe");
            const step = j.step === "keyframe" ? `${stepLabels.keyframe} ${stills.indexOf(j) + 1}` : stepLabels[j.step];
            const status = statusLabels[j.status];
            return (
              <DataListRow
                key={j.id}
                title={`${name}: ${step}`}
                meta={
                  <>
                    <span className="block">Provider {j.provider}</span>
                    <span className="block">
                      Perkiraan {money(j.estimatedMicros)}
                      {j.actualMicros != null ? `, aktual ${money(j.actualMicros)}` : ", aktual belum ada"}
                    </span>
                  </>
                }
                trailing={<StatusBadge tone={status.tone}>{status.label}</StatusBadge>}
              />
            );
          });
        })}
      </DataList>
    </Section>
  );
}
