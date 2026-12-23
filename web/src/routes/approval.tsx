import { useEffect, useState } from "react";
import { ChevronRightIcon } from "lucide-react";
import { Link, redirect, useFetcher, useLoaderData, useParams, useRouteLoaderData, type ActionFunctionArgs, type FetcherWithComponents, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { PageHeader } from "@/design-system/components/page-header";
import { PublicationStatusBadge } from "@/design-system/components/publication-status-badge";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { VideoPlayer } from "@/design-system/components/video-player";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button } from "@/design-system/ui/button";
import { Checkbox } from "@/design-system/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/design-system/ui/collapsible";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/design-system/ui/dialog";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/design-system/ui/field";
import { toast } from "@/design-system/ui/sonner";
import { Textarea } from "@/design-system/ui/textarea";
import { useIsMobile } from "@/hooks/use-mobile";
import { errorMessage, refusal } from "@/messages";
import type { appLoader } from "@/routes/app-layout";
import { chosen, decisionLabel, policyLabel, readDecision, seenDraft, seenVersion, videoOutcome, type DecisionResult } from "@/routes/approval-form";
import { UnselectedNotice, useUnselected, type BrandMandate } from "@/routes/mandate-selection";
import { accountName, accountNames, byAccount, captionSourceLabel, coverSeconds, listFormat, packageLink, type PublicationPackage } from "@/routes/publication-form";
import { roleLabels } from "@/routes/storyboard-form";

export async function approvalLoader({ params }: LoaderFunctionArgs) {
  const brand = { brandId: Number(params.brandId) };
  const detail = api.GET("/brands/{brandId}/publication-packages/{packageId}", { params: { path: { ...brand, packageId: Number(params.packageId) } } });
  const [{ data, response }, list, mandate] = await Promise.all([
    detail,
    detail.then(({ data }) => (data ? api.GET("/brands/{brandId}/publication-packages", { params: { path: brand, query: { storyboardVersionId: data.storyboardVersionId } } }) : undefined)),
    api.GET("/brands/{brandId}/mandate", { params: { path: brand } }),
  ]);
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  if (!list?.data) throw new Response(null, { status: list?.response.status ?? 500 });
  return { ...data, packages: list.data.packages.filter((p) => p.videoVersionId === data.videoVersionId).sort(byAccount), canManage: list.data.canManage, mandate: mandate.data };
}

/**
 * "Ajukan", "Setujui" and "Minta revisi" post here, each with its own `decision` and the packages it is for as the person read
 * them. A Revision Request without a comment is refused before anything is sent.
 */
export async function approvalAction({ params, request }: ActionFunctionArgs): Promise<DecisionResult> {
  const form = await request.formData();
  const path = { brandId: Number(params.brandId), videoVersionId: Number(form.get("videoVersionId")) };
  const packages = JSON.parse(String(form.get("packages")));
  if (form.get("decision") === "submitted") {
    const { data, error, response } = await api.POST("/brands/{brandId}/video-versions/{videoVersionId}/package-submissions", { params: { path }, body: { packages } });
    if (response.status === 401) throw redirect("/login");
    return data ? videoOutcome("submitted", data.results) : { error: errorMessage(error?.error) };
  }
  const body = readDecision(form);
  if ("error" in body) return { ...body, field: "comment" };
  const { data, error, response } = await api.POST("/brands/{brandId}/video-versions/{videoVersionId}/package-approvals", { params: { path }, body: { ...body, packages } });
  if (response.status === 401) throw redirect("/login");
  return data ? videoOutcome(body.decision, data.results) : refusal(error?.error, "comment");
}

const when = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });

/** One video with every account it is for. The Editor submits all its drafts here and the Brand Approver decides on them once; either may leave an account out. No cost is shown. */
export function ApprovalPage() {
  const { videoVersionId } = useLoaderData<typeof approvalLoader>();
  // The route stays mounted when history moves to another video: what was played, picked and answered belongs to this one.
  return <VideoReview key={videoVersionId} />;
}

function VideoReview() {
  const p = useLoaderData<typeof approvalLoader>();
  const brandId = Number(useParams().brandId);
  const base = `/api/v1/brands/${brandId}/publication-packages/${p.id}`;
  // Owned here, not by the form: a decision takes the form away while the page reloads, and its answer must still be heard.
  const fetcher = useFetcher<DecisionResult>();
  const done = fetcher.data && "ok" in fetcher.data ? fetcher.data : undefined;
  const refused = done?.refused ?? [];
  useEffect(() => {
    if (done?.message) toast(done.message);
    if (done?.refused.length) document.getElementById("refused")?.focus(); // it may be off screen
  }, [done]);
  const sending = fetcher.state !== "idle" ? String(fetcher.formData?.get("decision")) : null;
  const [played, setPlayed] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [picks, setPicks] = useState<Record<number, boolean>>({});

  const drafts = p.canManage ? p.packages.filter((x) => x.status === "draft") : [];
  const ready = drafts.filter((x) => x.caption !== "");
  const toSubmit = chosen(ready, picks);
  const decidable = p.packages.filter((x) => x.approval?.canDecide);
  const toDecide = chosen(decidable, picks);
  const left = decidable.filter((x) => x.approval?.state === "pending" && !toDecide.includes(x));

  const submitAll = () => {
    const form = new FormData();
    form.set("decision", "submitted");
    form.set("videoVersionId", String(p.videoVersionId));
    form.set("packages", JSON.stringify(toSubmit.map(seenDraft)));
    void fetcher.submit(form, { method: "post" });
  };
  const askApproval = () => setConfirming(true);
  const approve = () => {
    const form = new FormData(document.getElementById("decision-form") as HTMLFormElement);
    form.set("decision", "approved");
    void fetcher.submit(form, { method: "post" });
    setConfirming(false);
  };
  const buttons = { sending, count: toDecide.length, onApprove: askApproval };
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader back={{ to: `/brands/${brandId}/approvals`, label: "Persetujuan" }} title={p.variant.coreMessage} description={`${p.variant.campaignName}, Variant ${p.variant.position}, Video Version ${p.videoVersionNumber}. AI Disclosure aktif.`} />
      {refused.length > 0 ? (
        <Alert id="refused" tabIndex={-1} variant="destructive" className="scroll-mt-20">
          <AlertTitle>{refused.length === 1 ? "Satu akun tidak ikut dicatat" : `${refused.length} akun tidak ikut dicatat`}</AlertTitle>
          <AlertDescription>
            <ul className="flex flex-col gap-1 break-words">
              {refused.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}
      <div className="grid gap-8 lg:grid-cols-[minmax(0,18rem)_minmax(0,1fr)]">
        <VideoPlayer src={`${base}/video`} captions={`${base}/subtitles`} label={`Video ${p.variant.coreMessage}`} onPlay={() => setPlayed(true)} className="mx-auto max-w-72 lg:mx-0" />
        <div className="flex min-w-0 flex-col gap-10">
          {p.packages.map((x) => (
            <Account
              key={x.id}
              pack={x}
              picked={toSubmit.includes(x) || toDecide.includes(x)}
              // With one account to act on there is nothing to leave out, unless it was left out before.
              onPick={[ready, decidable].some((list) => list.includes(x) && (list.length > 1 || x.id in picks)) ? (picked) => setPicks({ ...picks, [x.id]: picked }) : undefined}
            />
          ))}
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
          {drafts.length > 0 ? <Submission brandId={brandId} drafts={drafts} packages={toSubmit} error={fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined} sending={sending} onSubmit={submitAll} /> : null}
          {decidable.length > 0 ? (
            <Section title="Keputusan">
              {/* A recorded decision changes who is left to decide on: the form starts afresh, so its comment is not sent for them too. */}
              <DecisionForm key={decidable.map((x) => x.id).join()} fetcher={fetcher} videoVersionId={p.videoVersionId} packages={toDecide} {...buttons} />
            </Section>
          ) : (
            <Undecidable brandId={brandId} packages={p.packages} mandate={p.mandate} />
          )}
        </div>
      </div>
      {/* On a phone the decision stays at the bottom of the screen, so it never waits below the Script. It lives here, not in the form, so it can stick for the whole page. */}
      {decidable.length > 0 ? (
        <div className="sticky bottom-0 z-10 -mx-4 flex gap-2 border-t bg-background px-4 py-3 md:hidden">
          <DecisionButtons {...buttons} />
        </div>
      ) : null}
      <Dialog open={confirming} onOpenChange={setConfirming}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{toDecide.length > 1 ? `Setujui ${toDecide.length} paket posting ini?` : "Setujui paket posting ini?"}</DialogTitle>
            <DialogDescription>
              {`Anda menyetujui ${listFormat.format(toDecide.map((x) => `versi ${x.version} untuk ${accountName(x)}`))}. Keputusan ini tidak bisa dibatalkan.`}
              {left.length > 0 ? ` ${accountNames(left)} tidak ikut dan tetap menunggu keputusan.` : null}
            </DialogDescription>
          </DialogHeader>
          {played ? null : (
            <Alert>
              <AlertDescription>Anda belum memutar video ini. Sebaiknya tonton dulu sebelum menyetujui.</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" className="max-md:h-11" onClick={() => setConfirming(false)}>
              Batal
            </Button>
            {/* Off as soon as the dialog closes: a second tap during its fade-out must not send the approval again. */}
            <Button type="button" disabled={!confirming} className="max-md:h-11" onClick={approve}>
              Setujui paket posting
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

/** What one account posts and where it stands. With `onPick` the person may leave the account out of what they are about to do. */
function Account({ pack, picked, onPick }: { pack: PublicationPackage; picked: boolean; onPick?: (picked: boolean) => void }) {
  const approval = pack.approval;
  const mobile = useIsMobile();
  return (
    <Section title={accountName(pack)} action={<PublicationStatusBadge status={pack.publicationStatus} version={pack.version} />}>
      {onPick ? (
        <Field orientation="horizontal" className="max-md:min-h-11">
          <Checkbox id={`pick-${pack.id}`} checked={picked} onCheckedChange={onPick} />
          <FieldLabel htmlFor={`pick-${pack.id}`} className="font-normal">{`Ikutkan ${accountName(pack)}`}</FieldLabel>
        </Field>
      ) : null}
      <p className={pack.caption ? "whitespace-pre-line break-words" : "text-muted-foreground"}>{pack.caption || "Belum ada caption"}</p>
      <DetailList
        items={[
          { label: "Cover", value: `Detik ke-${coverSeconds(pack.coverMs)}` },
          { label: "Sumber caption", value: captionSourceLabel[pack.captionSource] },
          { label: "Approved Claim yang dikutip", value: pack.claims.length ? pack.claims.map((c) => c.text).join("; ") : "Tidak ada" },
          ...(approval
            ? [
                {
                  label: "Aturan",
                  value: approval.state === "not_required" ? "Tidak wajib disetujui Brand saat diajukan" : `${policyLabel[approval.policy]} (Brand Mandate versi ${approval.mandateVersion})`,
                },
              ]
            : []),
        ]}
      />
      {approval?.decisions.length ? (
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
    </Section>
  );
}

/** The Editor's side: every draft of the video goes to the Brand in one action. */
function Submission({ brandId, drafts, packages, error, sending, onSubmit }: { brandId: number; drafts: PublicationPackage[]; packages: PublicationPackage[]; error: string | undefined; sending: string | null; onSubmit: () => void }) {
  const empty = drafts.filter((p) => p.caption === "");
  return (
    <Section title="Pengajuan">
      {error ? (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      ) : null}
      <p className="text-muted-foreground">{packages.length > 0 ? `Yang diajukan: ${accountNames(packages)}. Setelah diajukan, isinya hanya bisa diubah lewat versi baru.` : "Belum ada akun yang bisa diajukan atau dipilih."}</p>
      {empty.length > 0 ? <p className="text-muted-foreground">{`Caption masih kosong, jadi belum bisa diajukan: ${accountNames(empty)}.`}</p> : null}
      <div className="flex flex-col gap-2 sm:flex-row sm:justify-end">
        <Button variant="outline" className="max-md:h-11" render={<Link to={packageLink(brandId, drafts[0]!)} />}>
          Ubah caption atau cover
        </Button>
        <Button type="button" onClick={onSubmit} loading={sending === "submitted"} disabled={sending !== null || packages.length === 0} className="max-md:h-11">
          {packages.length > 1 ? `Ajukan ${packages.length} akun` : "Ajukan"}
        </Button>
      </div>
    </Section>
  );
}

/** Why the person cannot decide on a video that still waits for a decision, and the way back to the ones they can. */
function Undecidable({ brandId, packages, mandate }: { brandId: number; packages: PublicationPackage[]; mandate: BrandMandate | undefined }) {
  const unselected = useUnselected(brandId, "brand_approver", mandate);
  const me = useRouteLoaderData<typeof appLoader>("app")?.user.email;
  const pending = packages.filter((p) => p.approval?.state === "pending");
  return (
    <>
      {pending.some((p) => p.approval!.decisions.some((d) => d.approver === me)) ? (
        <Alert role="status">
          <AlertDescription>Anda sudah memutuskan paket posting ini. Keputusan Brand Approver lain masih ditunggu.</AlertDescription>
        </Alert>
      ) : pending.length > 0 && unselected && mandate ? (
        <UnselectedNotice role="brand_approver" accountManagers={mandate.accountManagers} />
      ) : null}
      <div>
        <Button variant="outline" className="max-md:h-11" render={<Link to={`/brands/${brandId}/approvals`} />}>
          Kembali ke Persetujuan
        </Button>
      </div>
    </>
  );
}

type DecisionProps = {
  sending: string | null;
  /** How many accounts the decision is for. */
  count: number;
  /** Opens the confirmation; the approval itself is sent from there. */
  onApprove: () => void;
};

/** "Minta revisi", wired to the form by id so the phone's sticky bar can hold it outside, and "Setujui". No wrapper: the caller's flex row lays them out. */
function DecisionButtons({ sending, count, onApprove }: DecisionProps) {
  return (
    <>
      <Button type="submit" form="decision-form" name="decision" value="revision_requested" variant="outline" loading={sending === "revision_requested"} disabled={sending !== null || count === 0} className="max-md:h-11 max-md:flex-1">
        Minta revisi
      </Button>
      <Button type="button" onClick={onApprove} loading={sending === "approved"} disabled={sending !== null || count === 0} className="max-md:h-11 max-md:flex-1">
        {count > 1 ? `Setujui ${count} akun` : "Setujui"}
      </Button>
    </>
  );
}

function DecisionForm({ fetcher, videoVersionId, packages, ...buttons }: DecisionProps & { fetcher: FetcherWithComponents<DecisionResult>; videoVersionId: number; packages: PublicationPackage[] }) {
  const result = fetcher.state === "idle" ? fetcher.data : undefined;
  const failure = result && "error" in result ? result : undefined;
  const error = failure?.field ? failure.error : undefined;
  const formError = failure?.field ? undefined : failure?.error;
  // The refusal shows at or just above the comment field, which may be off screen when the decision came from the sticky bar.
  useEffect(() => {
    if (failure) document.getElementById("decision-comment")?.focus();
  }, [failure]);
  return (
    <fetcher.Form id="decision-form" method="post" noValidate className="flex flex-col gap-4">
      <input type="hidden" name="videoVersionId" value={videoVersionId} />
      <input type="hidden" name="packages" value={JSON.stringify(packages.map(seenVersion))} />
      <p className="text-muted-foreground">{packages.length > 0 ? `Keputusan Anda berlaku untuk ${accountNames(packages)}.` : "Pilih minimal satu akun yang ingin Anda putuskan."}</p>
      {formError ? (
        <Alert variant="destructive">
          <AlertDescription>{formError}</AlertDescription>
        </Alert>
      ) : null}
      <Field data-invalid={error ? true : undefined}>
        <FieldLabel htmlFor="decision-comment">Komentar</FieldLabel>
        <Textarea id="decision-comment" name="comment" rows={4} {...(error ? { "aria-invalid": true, "aria-describedby": "decision-comment-error" } : { "aria-describedby": "decision-comment-hint" })} />
        <FieldDescription id="decision-comment-hint">Wajib saat Anda meminta revisi. Editor membacanya sebelum membuat versi baru.</FieldDescription>
        {error ? <FieldError id="decision-comment-error">{error}</FieldError> : null}
      </Field>
      <div className="flex justify-end gap-2 max-md:hidden">
        <DecisionButtons {...buttons} />
      </div>
    </fetcher.Form>
  );
}
