import { useEffect } from "react";
import { Link, redirect, useFetcher, useLoaderData, useParams, type ActionFunctionArgs, type FetcherWithComponents, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { useBrandRoles } from "@/lib/brand-roles";
import { errorMessage } from "@/messages";
import { approvalLabel, approvalTone, decisionLabel, policyLabel, readDecision, type DecisionResult, type PackageApproval } from "@/routes/approval-form";
import { captionSourceLabel, channelLabel, coverSeconds } from "@/routes/publication-form";
import { roleLabels } from "@/routes/storyboard-form";

export async function approvalLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId), packageId: Number(params.packageId) };
  const { data, response } = await api.GET("/brands/{brandId}/publication-packages/{packageId}", { params: { path } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** "Setujui" and "Minta revisi" post here, each with its own `decision`. A Revision Request without a comment is refused before anything is sent. */
export async function approvalAction({ params, request }: ActionFunctionArgs): Promise<DecisionResult> {
  const body = readDecision(await request.formData());
  if ("error" in body) return body;
  const path = { brandId: Number(params.brandId), packageId: Number(params.packageId) };
  const { error, response } = await api.POST("/brands/{brandId}/publication-packages/{packageId}/approvals", { params: { path }, body });
  if (response.status === 401) throw redirect("/login");
  if (error) return { error: errorMessage(error.error) };
  return { ok: true, message: body.decision === "approved" ? "Persetujuan Anda tercatat." : "Permintaan revisi tercatat. Editor akan membuat versi baru." };
}

const when = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

/** One package as a Brand Approver reads it: the video, caption, Approved Claims, script, account and channel, then the decision. No cost is shown. */
export function ApprovalPage() {
  const p = useLoaderData<typeof approvalLoader>();
  const approval = p.approval;
  const brandId = Number(useParams().brandId);
  const base = `/api/v1/brands/${brandId}/publication-packages/${p.id}`;
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={{ to: `/brands/${brandId}/approvals`, label: "Persetujuan" }}
        title={p.variant.coreMessage}
        description={`${p.variant.campaignName}, Variant ${p.variant.position}, versi ${p.version}`}
        actions={approval ? <StatusBadge tone={approvalTone[approval.state]}>{approvalLabel[approval.state]}</StatusBadge> : undefined}
      />
      <div className="grid gap-8 lg:grid-cols-[minmax(0,18rem)_minmax(0,1fr)]">
        <VideoPlayer src={`${base}/video`} captions={`${base}/subtitles`} label={`Video ${p.variant.coreMessage}`} className="mx-auto max-w-72 lg:mx-0" />
        <div className="flex min-w-0 flex-col gap-8">
          <Section title="Package">
            <DetailList
              items={[
                { label: "Akun dan channel", value: `${channelLabel[p.account.channel]} @${p.account.handle}` },
                { label: "Video Version", value: `Versi ${p.videoVersionNumber}` },
                { label: "Cover", value: `Detik ke-${coverSeconds(p.coverMs)}` },
                { label: "AI Disclosure", value: "Aktif" },
              ]}
            />
          </Section>
          <Section title="Caption">
            <p className="whitespace-pre-line break-words">{p.caption}</p>
            <p className="text-meta text-muted-foreground">{captionSourceLabel[p.captionSource]}</p>
          </Section>
          <Section title="Approved Claim yang dikutip">
            {p.claims.length === 0 ? (
              <p className="text-muted-foreground">Caption ini tidak mengutip Approved Claim.</p>
            ) : (
              <ul className="flex list-disc flex-col gap-1 pl-5">
                {p.claims.map((c) => (
                  <li key={c.id}>{c.text}</li>
                ))}
              </ul>
            )}
          </Section>
          <Section title="Script">
            {p.script.length === 0 ? (
              <p className="text-muted-foreground">Video ini tidak punya dialog.</p>
            ) : (
              <ol className="flex flex-col gap-3">
                {p.script.map((l) => (
                  <li key={l.position} className="flex flex-col gap-0.5">
                    <span className="text-meta text-muted-foreground">{`Shot ${l.position}, ${roleLabels[l.role] ?? l.role}`}</span>
                    <span className="break-words">{l.text}</span>
                  </li>
                ))}
              </ol>
            )}
          </Section>
          {approval ? <Decision brandId={brandId} approval={approval} /> : null}
        </div>
      </div>
    </div>
  );
}

function Decision({ brandId, approval }: { brandId: number; approval: PackageApproval }) {
  const isApprover = useBrandRoles(brandId).includes("brand_approver");
  // Owned here, not by the form: a decision takes the form away while the page reloads, and its answer must still be heard.
  const fetcher = useFetcher<DecisionResult>();
  const done = fetcher.data && "ok" in fetcher.data ? fetcher.data : undefined;
  useEffect(() => {
    if (done) toast(done.message);
  }, [done]);
  return (
    <Section title="Keputusan">
      <p className="text-muted-foreground">
        {approval.state === "not_required"
          ? "Brand Mandate saat package ini diajukan tidak mewajibkan persetujuan Brand."
          : `Aturan: ${policyLabel[approval.policy]} (Brand Mandate versi ${approval.mandateVersion}).`}
      </p>
      {approval.decisions.length > 0 ? (
        <DataList>
          {approval.decisions.map((d) => (
            <DataListRow
              key={`${d.approver}-${d.decidedAt}`}
              title={d.approver}
              meta={d.comment ? `${d.comment} (${when.format(new Date(d.decidedAt))})` : when.format(new Date(d.decidedAt))}
              trailing={<StatusBadge tone={d.decision === "approved" ? "pass" : "fail"}>{decisionLabel[d.decision]}</StatusBadge>}
            />
          ))}
        </DataList>
      ) : null}
      {approval.canDecide ? (
        <DecisionForm fetcher={fetcher} />
      ) : (
        <>
          {isApprover && approval.state === "pending" ? (
            <Alert>
              <AlertDescription>Anda sudah memutuskan package ini, atau Brand Mandate belum menunjuk Anda sebagai Brand Approver. Hubungi Account Manager jika ini keliru.</AlertDescription>
            </Alert>
          ) : null}
          <div>
            <Button variant="outline" className="max-md:h-11" render={<Link to={`/brands/${brandId}/approvals`} />}>
              Kembali ke Persetujuan
            </Button>
          </div>
        </>
      )}
    </Section>
  );
}

function DecisionForm({ fetcher }: { fetcher: FetcherWithComponents<DecisionResult> }) {
  const sending = fetcher.state !== "idle" ? String(fetcher.formData?.get("decision")) : null;
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  return (
    <fetcher.Form method="post" noValidate className="flex flex-col gap-4">
      <Field data-invalid={error ? true : undefined}>
        <FieldLabel htmlFor="decision-comment">Komentar</FieldLabel>
        <Textarea id="decision-comment" name="comment" rows={4} {...(error ? { "aria-invalid": true, "aria-describedby": "decision-comment-error" } : { "aria-describedby": "decision-comment-hint" })} />
        <FieldDescription id="decision-comment-hint">Wajib saat Anda meminta revisi. Editor membacanya sebelum membuat versi baru.</FieldDescription>
        {error ? <FieldError id="decision-comment-error">{error}</FieldError> : null}
      </Field>
      <div className="flex flex-col gap-2 sm:flex-row sm:justify-end">
        <Button type="submit" name="decision" value="revision_requested" variant="outline" loading={sending === "revision_requested"} disabled={sending !== null} className="max-md:h-11">
          Minta revisi
        </Button>
        <Button type="submit" name="decision" value="approved" loading={sending === "approved"} disabled={sending !== null} className="max-md:h-11">
          Setujui
        </Button>
      </div>
    </fetcher.Form>
  );
}
