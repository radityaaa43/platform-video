import { CopyIcon, PencilIcon, Trash2Icon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { data, Link, redirect, useFetcher, useLoaderData, useLocation, useNavigate, useRevalidator, useSearchParams, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { ConfirmDialog } from "@/design-system/components/confirm-dialog";
import { DataList } from "@/design-system/components/data-list";
import { PageHeader } from "@/design-system/components/page-header";
import { ReorderRow } from "@/design-system/components/reorder-row";
import { Section } from "@/design-system/components/section";
import { StageStrip } from "@/design-system/components/stage-strip";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/design-system/ui/tabs";
import { useIsReadOnly } from "@/lib/brand-roles";
import { cn } from "@/lib/utils";
import { errorMessage, termHint } from "@/messages";
import { PackagesSection } from "@/routes/package-panel";
import { ProductionSection } from "@/routes/production-jobs";
import { expressivenessOf, extendLimit, regenerateShot } from "@/routes/generation-limit-form";
import { splitSuperseded } from "@/routes/publication-form";
import { ShotDialog } from "@/routes/shot-dialog";
import { LockPanel } from "@/routes/storyboard-lock";
import { StoryboardTimeline } from "@/routes/storyboard-timeline";
import { TakeSelection } from "@/routes/take-selection";
import { VideoVersionSection } from "@/routes/video-version";
import { lockConditions, variantStage, type StageKey } from "@/routes/variant-stage";
import { audioLabels, draftCostText, duplicateShot, lockStoryboard, removeShot, reorderShots, roleLabels, routeLabels, saveShot, spreadDuration, variantStage as cardStage, type MoveResult, type Shot, type ShotBase } from "@/routes/storyboard-form";

const POLL_MS = 2000;

export async function storyboardLoader({ params, request }: LoaderFunctionArgs) {
  const path = { brandId: Number(params.brandId), campaignId: Number(params.campaignId) };
  const ad = await api.GET("/brands/{brandId}/campaigns/{campaignId}/ads/{adId}", { params: { path: { ...path, adId: Number(params.adId) } } });
  if (ad.response.status === 401) throw redirect("/login");
  if (!ad.data) throw new Response(null, { status: ad.response.status });
  const variants = ad.data.ad.variants;
  const asked = Number(new URL(request.url).searchParams.get("variant"));
  const variant = variants.find((v) => v.id === asked) ?? variants[0];
  if (!variant) throw new Response(null, { status: 404 });
  const version = await api.GET("/brands/{brandId}/storyboard-versions/{versionId}", { params: { path: { brandId: path.brandId, versionId: variant.storyboardVersionId } } });
  if (!version.data) throw new Response(null, { status: version.response.status });
  // Client Viewer may not see packages (403), so the tab is simply absent for them.
  const packages = await api.GET("/brands/{brandId}/publication-packages", { params: { path: { brandId: path.brandId }, query: { storyboardVersionId: variant.storyboardVersionId } } });
  if (!packages.data && packages.response.status !== 403) throw new Response(null, { status: packages.response.status });
  return { ...ad.data, variant, version: version.data, packages: packages.data?.packages ?? [], canManagePackages: packages.data?.canManage ?? false, autoPublication: packages.data?.autoPublication ?? false, autoSubmit: packages.data?.autoSubmit ?? false };
}

/** The form's `intent` says which request this is: save a Shot, duplicate one, remove one, set a new order, spread the duration, or lock the version. */
export async function storyboardAction({ params, request }: ActionFunctionArgs) {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  const versionId = Number(form.get("versionId"));
  switch (form.get("intent")) {
    case "update": {
      const result = await saveShot(brandId, versionId, form);
      // A 4xx keeps the page as it is: reloading a version that was locked meanwhile would take the form away, and the text in it.
      return "errors" in result ? data(result, { status: 400 }) : result;
    }
    case "duplicate":
      return duplicateShot(brandId, versionId, Number(form.get("shotId")));
    case "remove":
      return removeShot(brandId, versionId, Number(form.get("shotId")));
    case "spread":
      return spreadDuration(brandId, versionId, JSON.parse(String(form.get("shots"))) as ShotBase[]);
    case "lock":
      return lockStoryboard(brandId, versionId);
    case "regenerate":
      return regenerateShot(brandId, versionId, Number(form.get("shotId")), expressivenessOf(form));
    case "extend":
      return extendLimit(brandId, Number(form.get("shotId")), (["keyframe", "talking"].includes(String(form.get("step"))) ? (form.get("step") as "keyframe" | "talking") : "action"), Number(form.get("attempts")), expressivenessOf(form));
    case "reorder":
      return reorderShots(brandId, versionId, Number(form.get("baseVersion")), String(form.get("shotIds") ?? "").split(",").map(Number));
    default:
      throw new Response(null, { status: 400 });
  }
}

const tabLabels = { shot: "Shot", produksi: "Produksi", take: "Take", video: "Video", paket: "Paket posting" } as const;
type Tab = keyof typeof tabLabels;

const snippet = (s: string) => (s.length > 90 ? `${s.slice(0, 90)}...` : s);

/** Takes a Shot off the draft after a confirmation. `blockedReasonId` is the id of the text that says why it cannot be. */
function RemoveShot({ shot, label, disabled, loading, blockedReasonId, onRemove }: { shot: Shot; label: string; disabled: boolean; loading: boolean; blockedReasonId?: string; onRemove: () => void }) {
  const [open, setOpen] = useState(false);
  const confirmed = useRef(false);
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={setOpen}
      // Only once the dialog is gone: it lives in the row that goes away, and returns the focus as it closes.
      onOpenChangeComplete={(isOpen) => {
        if (isOpen || !confirmed.current) return;
        confirmed.current = false;
        onRemove();
      }}
      trigger={
        <Button variant="destructive" size="sm" className="max-md:h-11" disabled={disabled || blockedReasonId !== undefined} loading={loading} aria-label={`Hapus ${label}`} aria-describedby={blockedReasonId}>
          <Trash2Icon data-icon="inline-start" />
          Hapus
        </Button>
      }
      title={`Hapus ${label}?`}
      description={
        shot.usedBy > 1
          ? `Shot ini hanya dihapus dari Variant ini. ${shot.usedBy - 1} Variant lain tetap memakainya, dan biaya yang sudah tercatat tidak berubah.`
          : "Shot ini dihapus dari draf dan tidak bisa dikembalikan."
      }
      confirmLabel="Hapus Shot"
      onConfirm={() => (confirmed.current = true)}
    />
  );
}

/** One Ad: a switch between its Variants, the timeline of the chosen Variant's draft and its Shots in order. */
export function StoryboardPage() {
  const { brand, canManage, campaign, ad, variant, version, character, skus, packages, canManagePackages, autoPublication, autoSubmit } = useLoaderData<typeof storyboardLoader>();
  const fetcher = useFetcher<MoveResult>();
  const busy = fetcher.state !== "idle";
  const shots = version.shots;
  const options = version.options;
  const locked = version.lockedAt != null;
  const status = cardStage(variant);
  // A Client Viewer or Brand Approver sees what each Shot says, not how it is produced or shared between Variants.
  const readOnly = useIsReadOnly(brand.id);

  // The page follows production and what comes after it (assembly, Automated QC) from every tab, until nothing is pending.
  const { revalidate, state } = useRevalidator();
  const pending = Boolean(version.production?.pending || version.video?.pending);
  useEffect(() => {
    if (!pending) return;
    const timer = setInterval(() => {
      if (state === "idle") void revalidate();
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [pending, revalidate, state]);

  const move = (index: number, direction: -1 | 1) => {
    const ids = shots.map((s) => s.id);
    [ids[index], ids[index + direction]] = [ids[index + direction]!, ids[index]!];
    void fetcher.submit({ intent: "reorder", versionId: String(version.id), baseVersion: String(version.orderVersion), shotIds: ids.join(",") }, { method: "post" });
  };
  // A removed row takes the keyboard focus with it. It goes to the row that took its place, or the last one; a person who has
  // moved on keeps theirs.
  const removedAt = useRef<number>(null);
  useEffect(() => {
    if (busy || removedAt.current === null) return;
    const next = shots[Math.min(removedAt.current, shots.length - 1)];
    removedAt.current = null;
    const row = next && document.getElementById(`shot-${next.id}`);
    if (row && (document.activeElement === document.body || row.contains(document.activeElement))) row.focus();
  }, [busy, shots]);
  const remove = (index: number) => {
    removedAt.current = index;
    void fetcher.submit({ intent: "remove", versionId: String(version.id), shotId: String(shots[index]!.id) }, { method: "post" });
  };
  const label = (s: Shot) => `Shot ${s.position}, ${roleLabels[s.role]}`;

  // Each job gets its own view. A tab shows only when its content exists; the URL keeps a tab the person picked (?tab=).
  const tabs: Tab[] = ["shot", ...(version.production ? (["produksi", "take"] as const) : []), ...(version.video ? (["video"] as const) : []), ...(packages.length ? (["paket"] as const) : [])];
  const [params] = useSearchParams();
  const { hash } = useLocation();
  const navigate = useNavigate();
  const asked = params.get("tab");
  // A link to #shot-<id> (the bell's) means the Shot, which the Produksi view lists too, so it never lands on Video.
  const toShot = hash.startsWith("#shot-");
  const { stages, open: stage, next } = variantStage({
    locked,
    staff: !readOnly,
    canManage,
    canManagePackages,
    unmet: version.lockGaps ? lockConditions(version.lockGaps).filter((c) => !c.done).length : undefined,
    shots,
    production: version.production,
    video: version.video,
    packages: splitSuperseded(packages).current,
  });
  // Without a pick the page opens on the current stage (a tab that does not exist for this role falls back to Video, then Shot).
  let fallback: Tab = [stage, "video", "shot"].find((t): t is Tab => tabs.includes(t as Tab)) ?? "shot";
  if (toShot) fallback = version.production && locked ? "produksi" : "shot"; // a draft can list the jobs of Shots it shares, but is still authored in Shot
  // Only Shot and Produksi hold the Shot, so a #shot-<id> link overrides a ?tab= that does not.
  const picked = tabs.find((t) => t === asked && (!toShot || t === "shot" || t === "produksi"));
  const tab = picked ?? fallback;
  const open = (next: Tab) => void navigate({ search: `?${new URLSearchParams({ ...Object.fromEntries(params), tab: next })}` }, { replace: true });
  const toTab = (key: StageKey) => `?${new URLSearchParams({ ...Object.fromEntries(params), tab: key })}`;
  const target = next.action?.target;
  // Only a step that leads somewhere else gets a button: the person is already looking at its tab otherwise.
  const nextAction =
    next.action && (target === "lock" || target === "publication" || target !== tab) ? (
      <Link
        to={target === "publication" ? `/brands/${brand.id}/publication` : target === "lock" ? { search: toTab("shot"), hash: "#kunci-versi" } : toTab(target!)}
        className={cn(buttonVariants(), "max-md:h-11")}
      >
        {next.action.label}
      </Link>
    ) : undefined;
  // The router does not scroll to a #shot-<id> link, and its Shot may sit in a tab that has just opened.
  useEffect(() => {
    if (hash) document.getElementById(hash.slice(1))?.scrollIntoView();
  }, [hash, tab]);

  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}/campaigns/${campaign.id}`, label: campaign.name }}
        title={ad.coreMessage}
        actions={readOnly ? <StatusBadge tone={status.tone}>{status.label}</StatusBadge> : locked ? undefined : <StatusBadge tone="waiting">{`Versi ${version.version}, draf`}</StatusBadge>}
        description={`Storyboard, ${ad.variants.length} Variant, target ${campaign.targetDurationSeconds} detik.`}
      />

      <nav aria-label="Variant" className="flex flex-wrap gap-2">
        {ad.variants.map((v) => (
          <Link
            key={v.id}
            to={`?variant=${v.id}`}
            aria-current={v.id === variant.id ? "page" : undefined}
            className={cn(buttonVariants({ variant: v.id === variant.id ? "default" : "outline" }), "max-md:h-11")}
          >
            Variant {v.position}
            <span className="font-normal">{v.totalSeconds} detik</span>
          </Link>
        ))}
      </nav>

      {readOnly ? null : <StageStrip stages={stages ?? undefined} label="Tahap Variant" next={{ ...next, action: nextAction }} />}

      {version.draftedByAi && !locked ? (
        <Alert role="status">
          <AlertTitle>Draf dari AI</AlertTitle>
          <AlertDescription>
            Periksa setiap Shot dan klaimnya. Versi ini baru bisa masuk produksi setelah Editor mengunci.
            {version.draft ? ` Biaya draf ${draftCostText(version.draft)}. Hanya informasi.` : null}
          </AlertDescription>
        </Alert>
      ) : null}

      <Tabs value={tab} onValueChange={(next) => open(next as Tab)} className="gap-6">
        {tabs.length > 1 ? (
          <TabsList variant="line" aria-label="Tampilan Variant" className="w-full justify-start gap-4 border-b md:gap-5 px-0 group-data-horizontal/tabs:h-auto">
            {tabs.map((t) => (
              // A click on the tab already open pins it in the URL, so a stage change while polling never moves the view away.
              <TabsTrigger key={t} value={t} onClick={() => t === tab && t !== picked && open(t)} className="flex-none px-0 max-md:h-11 max-md:min-w-11">
                {tabLabels[t]}
              </TabsTrigger>
            ))}
          </TabsList>
        ) : null}

        <TabsContent value="shot" className="flex flex-col gap-6">
          {/* The lock notice sits only where a Shot can be edited; the other tabs keep their first screen for their own content. */}
          {locked && !readOnly ? <LockPanel versionId={version.id} version={version.version} locked lockedAt={version.lockedAt} lockedBy={version.lockedBy} editable={canManage} plan={version.plan} shots={shots} /> : null}
          <StoryboardTimeline key={`linimasa-${version.id}`} versionId={version.id} shots={shots} targetSeconds={campaign.targetDurationSeconds} editable={canManage && !locked} />

          <Section title="Shot">
            <p className="max-w-[70ch] text-meta text-muted-foreground">{termHint.shot} {termHint.variant}</p>
            {fetcher.data?.error ? (
              <Alert variant="destructive" role="alert">
                <AlertDescription>{fetcher.data.error}</AlertDescription>
              </Alert>
            ) : null}
            <DataList>
              {shots.map((s, i) => (
                <ReorderRow
                  key={s.position} // a fork takes its original's place, so the form that saved it stays mounted to say so
                  id={`shot-${s.id}`}
                  position={s.position}
                  count={shots.length}
                  label={label(s)}
                  disabled={busy}
                  onMove={canManage && !locked ? (d) => move(i, d) : undefined}
                  title={
                    <span className="flex flex-wrap items-center gap-2">
                      {roleLabels[s.role]}
                      {readOnly || s.usedBy <= 1 ? null : <StatusBadge tone="info">{`Dibagikan ke ${s.usedBy} Variant`}</StatusBadge>}
                      {s.parentShotId ? <StatusBadge tone="neutral">Fork</StatusBadge> : null}
                    </span>
                  }
                  meta={
                    <>
                      <span className="block">{s.action ? snippet(s.action) : "Aksi belum ditulis"}</span>
                      {s.dialogue ? <span className="block">&ldquo;{snippet(s.dialogue)}&rdquo;</span> : null}
                      {s.claims.length > 0 ? <span className="block">Mengutip: {s.claims.map((c) => snippet(c.text)).join("; ")}</span> : null}
                      <span className="block">
                        {s.sku ? `${s.sku.productName} / ${s.sku.name}${s.skuAsset ? `, aset versi ${s.skuAsset.version}` : ""}` : "SKU belum dipilih"}
                        {s.scene ? `, Scene ${s.scene.name} versi ${s.scene.version}` : ""}
                      </span>
                    </>
                  }
                  trailing={
                    <>
                      <span className="font-semibold text-foreground">{s.durationSeconds} detik</span>
                      <span>{audioLabels[s.audioMode]}</span>
                      {readOnly ? null : (
                        <StatusBadge tone={s.routeChosen ? "info" : "neutral"}>
                          {routeLabels[s.productionRoute]}
                          {s.routeChosen ? "" : ", saran"}
                        </StatusBadge>
                      )}
                    </>
                  }
                  actions={
                    canManage && options ? (
                      <>
                        <ShotDialog
                          shot={s}
                          shots={shots}
                          versionId={version.id}
                          options={options}
                          trigger={
                            <Button variant="outline" size="sm" className="max-md:h-11" aria-label={`Ubah ${label(s)}`}>
                              <PencilIcon data-icon="inline-start" />
                              Ubah
                            </Button>
                          }
                        />
                        <Button
                          variant="outline"
                          size="sm"
                          className="max-md:h-11"
                          disabled={busy}
                          aria-label={`Duplikat ${label(s)}`}
                          onClick={() => void fetcher.submit({ intent: "duplicate", versionId: String(version.id), shotId: String(s.id) }, { method: "post" })}
                        >
                          <CopyIcon data-icon="inline-start" />
                          Duplikat
                        </Button>
                        <RemoveShot
                          shot={s}
                          label={label(s)}
                          disabled={busy}
                          loading={fetcher.formData?.get("intent") === "remove" && fetcher.formData.get("shotId") === String(s.id)}
                          blockedReasonId={shots.length === 1 ? "last-shot" : undefined}
                          onRemove={() => remove(i)}
                        />
                      </>
                    ) : undefined
                  }
                />
              ))}
            </DataList>
            {canManage && options && shots.length === 1 ? (
              <p id="last-shot" className="text-meta text-muted-foreground">
                {errorMessage("last_shot")}
              </p>
            ) : null}
          </Section>

          {!locked ? <LockPanel key={version.id} versionId={version.id} version={version.version} locked={false} editable={canManage} plan={version.plan} shots={shots} lockGaps={version.lockGaps} /> : null}

          <Section title="Dipakai semua Variant">
            <p className="text-meta text-muted-foreground">
              Character {character.name}, versi {character.version}. SKU: {skus.map((k) => `${k.productName} / ${k.name}`).join(", ")}.
            </p>
          </Section>
        </TabsContent>
        {version.production ? (
          <>
            <TabsContent value="produksi">
              <ProductionSection production={version.production} shots={shots} versionId={version.id} canManage={canManage} cost={variant.cost} sharedCost={ad.cost?.sharedShots} />
            </TabsContent>
            <TabsContent value="take">
              <TakeSelection brandId={brand.id} versionId={version.id} production={version.production} shots={shots} canManage={canManage} />
            </TabsContent>
          </>
        ) : null}
        {version.video ? (
          <TabsContent value="video">
            <VideoVersionSection brandId={brand.id} versionId={version.id} video={version.video} production={version.production} shots={shots} />
          </TabsContent>
        ) : null}
        {packages.length ? (
          <TabsContent value="paket">
            <PackagesSection brandId={brand.id} packages={packages} canManage={canManagePackages} autoPublication={autoPublication} autoSubmit={autoSubmit} />
          </TabsContent>
        ) : null}
      </Tabs>
    </div>
  );
}
