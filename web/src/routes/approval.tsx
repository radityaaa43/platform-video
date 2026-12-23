import { useEffect } from "react";
import { ChevronRightIcon } from "lucide-react";
import { Link, redirect, useFetcher, useLoaderData, useParams, useRouteLoaderData, type ActionFunctionArgs, type FetcherWithComponents, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/design-system/ui/collapsible";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { useIsMobile } from "@/hooks/use-mobile";
import { errorMessage } from "@/messages";
import type { appLoader } from "@/routes/app-layout";
import { approvalLabel, approvalTone, decisionLabel, policyLabel, readDecision, type DecisionResult, type PackageApproval } from "@/routes/approval-form";
import { UnselectedNotice, useUnselected, type BrandMandate } from "@/routes/mandate-selection";
import { captionSourceLabel, channelLabel, coverSeconds } from "@/routes/publication-form";
import { roleLabels } from "@/routes/storyboard-form";

export async function approvalLoader({ params }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId), packageId: Number(params.packageId) };
  const [{ data, response }, mandate] = await Promise.all([
    api.GET("/brands/{brandId}/publication-packages/{packageId}", { params: { path } }),
    api.GET("/brands/{brandId}/mandate", { params: { path: { brandId: path.brandId } } }),
  ]);
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return { ...data, mandate: mandate.data };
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
  // Owned here, not by the form: a decision takes the form away while the page reloads, and its answer must still be heard.
  const fetcher = useFetcher<DecisionResult>();
  const done = fetcher.data && "ok" in fetcher.data ? fetcher.data : undefined;
  useEffect(() => {
    if (done) toast(done.message);
  }, [done]);
  const sending = fetcher.state !== "idle" ? String(fetcher.formData?.get("decision")) : null;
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
          {approval ? <Decision brandId={brandId} approval={approval} mandate={p.mandate} fetcher={fetcher} sending={sending} /> : null}
        </div>
      </div>
      {/* On a phone the decision stays at the bottom of the screen, so it never waits below the Script. It lives here, not in the form, so it can stick for the whole page. */}
      {approval?.canDecide ? (
        <div className="sticky bottom-0 z-10 -mx-4 flex gap-2 border-t bg-background px-4 py-3 md:hidden">
          <DecisionButtons sending={sending} />
        </div>
      ) : null}
    </div>
  );
}

function Decision({ brandId, approval, mandate, fetcher, sending }: { brandId: number; approval: PackageApproval; mandate: BrandMandate | undefined; fetcher: FetcherWithComponents<DecisionResult>; sending: string | null }) {
  const unselected = useUnselected(brandId, "brand_approver", mandate);
  const me = useRouteLoaderData<typeof appLoader>("app")?.user.email;
  const mobile = useIsMobile();
  return (
    <Section title="Keputusan">
      <p className="text-muted-foreground">
        {approval.state === "not_required"
          ? "Brand Mandate saat package ini diajukan tidak mewajibkan persetujuan Brand."
          : `Aturan: ${policyLabel[approval.policy]} (Brand Mandate versi ${approval.mandateVersion}).`}
      </p>
      {approval.decisions.length > 0 ? (
        // Folded on a phone, where the decision matters more than the history.
        <Collapsible defaultOpen={!mobile} className="flex flex-col gap-2">
          <h3 className="font-semibold">
            <CollapsibleTrigger className="group flex min-h-11 items-center gap-2 rounded-md text-left md:min-h-9">
              <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[panel-open]:rotate-90" aria-hidden="true" />
              Riwayat
            </CollapsibleTrigger>
          </h3>
          <CollapsibleContent>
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
          </CollapsibleContent>
        </Collapsible>
      ) : null}
      {approval.canDecide ? (
        <DecisionForm fetcher={fetcher} sending={sending} />
      ) : (
        <>
          {approval.state !== "pending" ? null : approval.decisions.some((d) => d.approver === me) ? (
            <Alert role="status">
              <AlertDescription>Anda sudah memutuskan paket posting ini. Keputusan Brand Approver lain masih ditunggu.</AlertDescription>
            </Alert>
          ) : unselected && mandate ? (
            <UnselectedNotice role="brand_approver" accountManagers={mandate.accountManagers} />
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

/** "Minta revisi" and "Setujui", wired to the form by id so the phone's sticky bar can hold them outside it. */
function DecisionButtons({ sending, className }: { sending: string | null; className?: string }) {
  return (
    <div className={className}>
      <Button type="submit" form="decision-form" name="decision" value="revision_requested" variant="outline" loading={sending === "revision_requested"} disabled={sending !== null} className="max-md:h-11 max-md:flex-1">
        Minta revisi
      </Button>
      <Button type="submit" form="decision-form" name="decision" value="approved" loading={sending === "approved"} disabled={sending !== null} className="max-md:h-11 max-md:flex-1">
        Setujui
      </Button>
    </div>
  );
}

function DecisionForm({ fetcher, sending }: { fetcher: FetcherWithComponents<DecisionResult>; sending: string | null }) {
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const error = result && "error" in result ? result.error : undefined;
  // The refusal shows at the comment field, which may be off screen when the decision came from the sticky bar.
  useEffect(() => {
    if (error) document.getElementById("decision-comment")?.focus();
  }, [result, error]);
  return (
    <fetcher.Form id="decision-form" method="post" noValidate className="flex flex-col gap-4">
      <Field data-invalid={error ? true : undefined}>
        <FieldLabel htmlFor="decision-comment">Komentar</FieldLabel>
        <Textarea id="decision-comment" name="comment" rows={4} {...(error ? { "aria-invalid": true, "aria-describedby": "decision-comment-error" } : { "aria-describedby": "decision-comment-hint" })} />
        <FieldDescription id="decision-comment-hint">Wajib saat Anda meminta revisi. Editor membacanya sebelum membuat versi baru.</FieldDescription>
        {error ? <FieldError id="decision-comment-error">{error}</FieldError> : null}
      </Field>
      <DecisionButtons sending={sending} className="flex justify-end gap-2 max-md:hidden" />
    </fetcher.Form>
  );
}
