import { ImagePlusIcon, LockIcon, PencilIcon, PlusIcon } from "lucide-react";
import { useState } from "react";
import { Link, redirect, useFetcher, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { ConfirmDialog } from "@/design-system/components/confirm-dialog";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { DetailList } from "@/design-system/components/detail-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { StatusBadge } from "@/design-system/components/status-badge";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { useIsReadOnly } from "@/lib/brand-roles";
import { dateTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { errorMessage, refusal, termHint } from "@/messages";
import { pronounOptions, saveIdentity } from "@/routes/character-identity-form";
import { versionRoute, type VersionPath } from "@/routes/character-path";
import { PromptPanel } from "@/routes/character-prompts";
import { StudyPanel } from "@/routes/character-studies";
import { extractTraits, generateStudies, generateVoiceStudies, saveStudyVoice } from "@/routes/character-study-form";
import { ExtractTraitsDialog, TraitExtractions } from "@/routes/character-traits";
import { VoiceStudyPanel } from "@/routes/character-voice-studies";
import { charactersLoader } from "@/routes/characters";
import { FormDialog, type FieldSpec, type FormResult } from "@/routes/library-dialog";
import { consentFields, evidenceMessages, fileFailure, imageMessages, pickFile, readConsent, uploadBody } from "@/routes/library-upload";

type GateKey = "skin_texture" | "reference_angles" | "scene_test" | "voice_version" | "lip_sync";

type Gate = { key: GateKey; step: string; title: string; hint: string };

// Workflow V2 Steps 01 to 05. `hint` says what evidence to attach.
const gate: Gate[] = [
  { key: "skin_texture", step: "01", title: "Tekstur kulit realistis", hint: "Gambar close-up wajah yang menunjukkan tekstur kulit alami." },
  { key: "reference_angles", step: "02", title: "Sudut referensi", hint: "Gambar atau video yang menunjukkan wajah tetap konsisten dari beberapa sudut." },
  { key: "scene_test", step: "03", title: "Uji di dua Scene berbeda", hint: "Catat satu uji per Scene. Perlu sedikitnya dua Scene yang berbeda." },
  { key: "voice_version", step: "04", title: "Voice Version tersimpan", hint: "Pilih Voice Version yang sudah disimpan untuk Character ini." },
  { key: "lip_sync", step: "05", title: "Uji lip-sync", hint: "Video pendek yang menunjukkan gerak bibir mengikuti suara." },
];

// The Agency has no Scenes, so the Scene test of its Characters names a setting (ADR-0008).
const settingGate: Gate = { key: "scene_test", step: "03", title: "Uji di dua latar berbeda", hint: "Catat satu uji per latar, misalnya kafe dan pantai. Perlu sedikitnya dua latar yang berbeda." };

/** The owner is the Brand in the address, or the Agency on /agency/characters, whose address names none. */
const ownerId = (params: LoaderFunctionArgs["params"]) => (params.brandId ? Number(params.brandId) : undefined);

export async function characterLoader(args: LoaderFunctionArgs) {
  const brandId = ownerId(args.params);
  const [library, scenes, voices] = await Promise.all([
    charactersLoader(args),
    brandId === undefined ? undefined : api.GET("/brands/{brandId}/scenes", { params: { path: { brandId } } }), // the Agency has none
    brandId === undefined ? api.GET("/agency/voices") : api.GET("/brands/{brandId}/voices", { params: { path: { brandId } } }),
  ]);
  const character = library.characters.find((c) => c.id === Number(args.params.characterId));
  if (!character) throw new Response(null, { status: 404 });
  // Studies are internal production notes: a Client role gets 403, and the page shows none.
  const path: VersionPath = { brandId, characterId: character.id, version: character.versions[0]!.version };
  const studies = await api.GET(`${versionRoute(path)}/studies` as const, { params: { path } });
  return { brand: library.brand, canManage: library.canManage, character, scenes: scenes?.data?.scenes ?? [], voices: voices.data?.voices ?? [], studies: studies.data };
}

export type GateResult = FormResult | { gate: { check: string; message: string }[] };

const invalidScene = "Pilih Scene yang diuji.";
const invalidSetting = "Isi latar yang diuji, paling banyak 100 karakter.";
const invalidVoice = "Pilih Voice Version yang sudah disimpan.";

/** The form's `intent` says which request this is: set the identity, add an image, record a gate check, or lock the version. */
export async function characterAction({ params, request }: ActionFunctionArgs): Promise<GateResult> {
  const form = await request.formData();
  const intent = form.get("intent");
  const path: VersionPath = { brandId: ownerId(params), characterId: Number(params.characterId), version: Number(form.get("version")) };
  const route = versionRoute(path);
  const versionLocked = { error: errorMessage("version_locked") };

  if (intent === "identity") return saveIdentity(path, form);

  if (intent === "traits") return extractTraits(path, form);
  if (intent === "studies") return generateStudies(path, form);
  if (intent === "voice-studies") return generateVoiceStudies(path, form);
  if (intent === "save-voice") return saveStudyVoice(path, form);

  if (intent === "choose-study") {
    const { error, response } = await api.POST(`${route}/studies/{studyId}/choose` as const, {
      params: { path: { ...path, studyId: Number(form.get("studyId")) }, query: form.get("as") === "skin_texture" ? { as: "skin_texture" } : undefined },
    });
    if (response.status === 401) throw redirect("/login");
    return error ? { error: errorMessage(error.error) } : { ok: true };
  }

  if (intent === "lock") {
    const { error, response } = await api.POST(`${route}/lock` as const, { params: { path } });
    if (response.status === 401) throw redirect("/login");
    if (!error) return { ok: true };
    if (error.error === "gate_failed") return { gate: "missing" in error ? (error.missing ?? []) : [] };
    return { error: errorMessage(error.error) };
  }

  if (intent === "check" && form.get("check") === "voice_version") {
    const voiceVersionId = Number(form.get("voiceVersionId"));
    if (!voiceVersionId) return { error: invalidVoice, field: "voiceVersionId" };
    const { error, response } = await api.POST(`${route}/checks/{check}` as const, {
      params: { path: { ...path, check: "voice_version" } },
      body: { voiceVersionId },
    });
    if (response.status === 401) throw redirect("/login");
    if (!error) return { ok: true };
    return error.error === "version_locked" ? versionLocked : refusal(error.error, "voiceVersionId");
  }

  const file = pickFile(form, intent === "check" ? evidenceMessages : imageMessages);
  if (!(file instanceof File)) return file;
  if (intent === "image") {
    const kind = form.get("kind") === "master" ? "master" : "angle";
    const consent = kind === "master" ? readConsent(form) : { text: {} };
    if ("error" in consent) return consent;
    const { error, response } = await api.POST(`${route}/images` as const, {
      params: { path },
      body: { kind, file: "" },
      bodySerializer: () => uploadBody({ kind, ...consent.text }, file),
    });
    if (response.status === 401) throw redirect("/login");
    if (!error) return { ok: true };
    return error.error === "version_locked" ? versionLocked : fileFailure(error.error, imageMessages);
  }

  const check = String(form.get("check")) as GateKey;
  const text: Record<string, string> = {};
  // The API reads the Scene or the setting before the file.
  if (check === "scene_test" && path.brandId === undefined) {
    text.setting = String(form.get("setting") ?? "").trim();
    if (!text.setting || [...text.setting].length > 100) return { error: invalidSetting, field: "setting" };
  } else if (check === "scene_test") {
    if (!form.get("sceneId")) return { error: invalidScene, field: "sceneId" };
    text.sceneId = String(form.get("sceneId"));
  }
  const { error, response } = await api.POST(`${route}/checks/{check}` as const, {
    params: { path: { ...path, check } },
    body: { file: "" },
    bodySerializer: () => uploadBody(text, file),
  });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "version_locked") return versionLocked;
  return error.error === "not_found" && check === "scene_test" ? { error: invalidScene, field: "sceneId" } : fileFailure(error.error, evidenceMessages);
}

type Loaded = Awaited<ReturnType<typeof characterLoader>>;

/** One Character: its draft or locked version, the five gate checks with their evidence, and the lock. */
export function CharacterPage() {
  const { brand, canManage, character, scenes, voices, studies } = useLoaderData<typeof characterLoader>();
  const v = character.versions[0]!;
  const editable = canManage && !v.locked;
  const readOnly = useIsReadOnly(brand?.id ?? 0); // a role on the Brand; the Agency's library has none
  const library = brand ? `/brands/${brand.id}/characters` : "/agency/characters";
  const base = `/api/v1${library}/${character.id}/versions/${v.version}`;
  const image = (id: number) => `${base}/images/${id}/preview`;
  const images = [...(v.master ? [v.master] : []), ...v.angles];
  const hidden = { version: String(v.version) };
  const hasMaster = v.master?.purgeState === "available"; // a Purged one has no file to send
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={{ to: library, label: "Character" }}
        title={character.name}
        description={character.persona || "Belum ada deskripsi persona."}
        actions={
          <StatusBadge tone={v.locked ? "pass" : "waiting"}>
            {v.locked ? `Versi ${v.version} terkunci` : `Versi ${v.version}, draf`}
          </StatusBadge>
        }
      />

      <IdentitySection v={v} studies={studies} editable={editable} hidden={hidden} />

      <Section
        title="Potret dan sudut referensi"
        action={
          editable ? (
            <div className="flex flex-wrap gap-2">
              {v.master ? <MasterDialog title="Ganti potret master" description="Potret baru menggantikan potret master pada draf ini." hidden={hidden} /> : null}
              <FormDialog
                title="Tambah sudut referensi"
                description="Gambar sudut baru ditambahkan ke draf ini."
                submitLabel="Simpan sudut"
                savedMessage="Sudut referensi tersimpan."
                hidden={{ ...hidden, intent: "image", kind: "angle" }}
                fields={[imageField("Sudut referensi")]}
                trigger={
                  <Button variant="outline" size="sm" className="max-md:h-11">
                    <PlusIcon data-icon="inline-start" />
                    Tambah sudut
                  </Button>
                }
              />
            </div>
          ) : undefined
        }
      >
        {v.master ? null : (
          <EmptyState
            title="Belum ada potret master"
            description={
              editable
                ? "Versi ini baru bisa dikunci setelah punya potret master: unggah potret, atau isi deskripsi fisik lalu pilih salah satu gambar uji potret master di bagian Gambar uji Character."
                : "Potret master akan tampil di sini setelah diunggah atau dibuat."
            }
            action={editable ? <MasterDialog title="Unggah potret master" description="Potret ini menjadi potret master draf." hidden={hidden} /> : undefined}
          />
        )}
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-3">
          {images.map((img) => (
            <li key={img.id} className="flex flex-col gap-1.5">
              <AspectRatio ratio={4 / 5} className="overflow-hidden rounded-lg bg-muted">
                {img.purgeState === "available" ? (
                  <img
                    src={image(img.id)}
                    alt={img.kind === "master" ? `Potret master ${character.name}` : `Sudut referensi ${character.name}: ${img.filename}`}
                    className="absolute inset-0 size-full object-cover"
                  />
                ) : (
                  <PurgedMedia />
                )}
              </AspectRatio>
              <span className="text-meta text-muted-foreground break-words">{img.kind === "master" ? "Potret master" : img.filename}</span>
            </li>
          ))}
        </ul>
        {v.master ? (
          <DetailList
            stacked
            items={[
              { label: "Potret master menampilkan orang asli", value: v.master.showsRealPerson === undefined ? "Belum dicatat" : v.master.showsRealPerson ? "Ya" : "Tidak" },
              ...(v.master.licenseNote ? [{ label: "Catatan lisensi atau persetujuan", value: v.master.licenseNote }] : []),
            ]}
          />
        ) : null}
      </Section>

      <StudyPanel
        studies={studies}
        agency={!brand}
        base={base}
        editable={editable}
        ready={{
          description: Boolean(v.physicalDescription?.trim()),
          fromPortrait: Boolean(hasMaster && v.subject && v.pronouns),
          fromMaster: hasMaster,
          voices: voices.flatMap((vo) => vo.versions.filter((ver) => ver.providerVoiceId).map((ver) => ({ value: String(ver.id), label: `${vo.name}, versi ${ver.version} (${ver.language})` }))),
          stills: [
            ...v.checks
              .filter((k) => k.check === "scene_test" && k.purgeState === "available" && k.contentType?.startsWith("image/"))
              .map((k) => ({ value: String(k.id), label: k.setting ? `Uji latar: ${k.setting}` : `Uji Scene: ${k.sceneName ?? k.filename}` })),
            ...(v.master?.purgeState === "available" ? [{ value: "0", label: "Potret master" }] : []),
          ],
        }}
        hidden={hidden}
        scenes={scenes.map((s) => ({ value: String(s.id), label: s.name }))}
        nextScene={untestedScene(v, scenes)}
      />

      {studies ? (
        <div id="desain-suara" className="scroll-mt-20">
          <VoiceStudyPanel studies={studies.studies} descriptionEstimate={studies.voiceDescriptionEstimateMicros} designEstimatePerKChar={studies.voiceDesignEstimateMicrosPerKChar} base={base} editable={editable} hasMaster={hasMaster} characterName={character.name} hidden={hidden} />
        </div>
      ) : null}

      <PromptPanel prompts={v.prompts} />

      {readOnly ? null : (
        <Section title="Pemeriksaan sebelum dikunci">
          <DataList>
            {(brand ? gate : gate.map((g) => (g.key === "scene_test" ? settingGate : g))).map((g) => (
              <GateRow key={g.key} g={g} v={v} brandId={brand?.id} base={base} editable={editable} hidden={hidden} scenes={scenes} voices={voices} />
            ))}
          </DataList>
        </Section>
      )}

      <LockPanel v={v} editable={editable} />
      {brand && !canManage ? <p className="text-meta text-muted-foreground">Anda hanya bisa melihat Character milik {brand.name}.</p> : null}
    </div>
  );
}

function imageField(label: string): FieldSpec {
  return { type: "file", name: "file", label, accept: "image/png,image/jpeg", hint: "Gambar PNG atau JPEG dengan sisi 256 sampai 8192 px. Ukuran paling besar 50 MB." };
}

/** Uploads the master portrait, or replaces it. */
function MasterDialog({ title, description, hidden }: { title: string; description: string; hidden: Record<string, string> }) {
  return (
    <FormDialog
      title={title}
      description={description}
      submitLabel="Simpan potret"
      savedMessage="Potret master tersimpan."
      hidden={{ ...hidden, intent: "image", kind: "master" }}
      fields={[imageField("Potret master"), ...consentFields("Apakah foto ini menampilkan orang asli?")]}
      trigger={
        <Button variant="outline" size="sm" className="max-md:h-11">
          <ImagePlusIcon data-icon="inline-start" />
          {title}
        </Button>
      }
    />
  );
}

type Version = Loaded["character"]["versions"][number];

/** The Scene the next Scene test should use: the first one without a recorded test. */
const untestedScene = (v: Version, scenes: Loaded["scenes"]) => scenes.find((s) => !v.checks.some((k) => k.check === "scene_test" && k.sceneId === s.id))?.id.toString();

function GateRow({ g, v, brandId, base, editable, hidden, scenes, voices }: { g: Gate; brandId?: number; v: Version; base: string; editable: boolean; hidden: Record<string, string>; scenes: Loaded["scenes"]; voices: Loaded["voices"] }) {
  const recorded = v.checks.filter((k) => k.check === g.key);
  const satisfied = g.key === "scene_test" ? recorded.length >= 2 : recorded.length >= 1;
  const evidence = (k: Version["checks"][number], name: string) =>
    k.purgeState === "available" ? (
      <a href={`${base}/checks/${k.id}/evidence`} target="_blank" rel="noreferrer" className="underline underline-offset-2">
        {name}
      </a>
    ) : (
      <>
        {name} <StatusBadge tone="neutral">Media sudah dihapus permanen</StatusBadge>
      </>
    );
  const voiceOptions = voices.flatMap((vo) => vo.versions.map((ver) => ({ value: String(ver.id), label: `${vo.name}, versi ${ver.version} (${ver.language})` })));
  const sceneOptions = scenes.map((s) => ({ value: String(s.id), label: s.name }));
  const choices = g.key === "voice_version" ? voiceOptions : g.key === "scene_test" && brandId !== undefined ? sceneOptions : null;
  const tested: FieldSpec =
    brandId === undefined
      ? { type: "text", name: "setting", label: "Latar yang diuji", hint: "Tempat pada gambar, misalnya kafe atau pantai. Paling banyak 100 karakter. Latar yang sama menggantikan catatan sebelumnya." }
      : { type: "select", name: "sceneId", label: "Scene yang diuji", options: sceneOptions, defaultValue: untestedScene(v, scenes), hint: termHint.scene };
  const fields: FieldSpec[] =
    g.key === "voice_version"
      ? [{ type: "select", name: "voiceVersionId", label: "Voice Version", options: voiceOptions, hint: g.hint }]
      : [
          ...(g.key === "scene_test" ? [tested] : []),
          { type: "file", name: "file", label: "Berkas bukti", accept: "image/png,image/jpeg,video/mp4", hint: `${g.hint} Gambar PNG atau JPEG, atau video MP4. Paling besar 50 MB.` },
        ];
  const missingPrerequisite = editable && choices !== null && choices.length === 0;
  return (
    <DataListRow
      title={
        <span className="flex flex-wrap items-center gap-2">
          <span className="text-meta font-normal text-muted-foreground">Langkah {g.step}</span>
          {g.title}
        </span>
      }
      meta={
        recorded.length === 0 ? (
          g.hint
        ) : (
          <>
            {recorded.map((k) => (
              <span key={k.id} className="block break-words">
                {k.sceneName ?? k.setting ? `${k.sceneName ?? k.setting}: ` : ""}
                {k.filename ? evidence(k, k.filename) : `${k.voiceName}, versi ${k.voiceVersion}`}
                {" · "}
                dicatat oleh <span className="break-all">{k.recordedBy}</span> pada {dateTime(k.recordedAt)}
              </span>
            ))}
          </>
        )
      }
      trailing={
        <>
          <StatusBadge tone={satisfied ? "pass" : "waiting"}>
            {g.key === "scene_test" ? `${Math.min(recorded.length, 2)} dari 2 ${brandId === undefined ? "latar" : "Scene"}` : satisfied ? "Tercatat" : "Belum"}
          </StatusBadge>
          {missingPrerequisite && g.key === "voice_version" ? (
            <a href="#desain-suara" className={cn(buttonVariants({ variant: "outline", size: "sm" }), "max-md:h-11")}>
              Desain suara dulu
            </a>
          ) : missingPrerequisite ? (
            <Button variant="outline" size="sm" className="max-md:h-11" render={<Link to={`/brands/${brandId}/scenes`} />}>
              Tambah Scene dulu
            </Button>
          ) : editable ? (
            <FormDialog
              title={`${g.title}`}
              description={recorded.length > 0 && g.key !== "scene_test" ? "Mencatat ulang menggantikan catatan sebelumnya." : g.hint}
              submitLabel="Catat pemeriksaan"
              savedMessage="Pemeriksaan tercatat."
              hidden={{ ...hidden, intent: "check", check: g.key }}
              fields={fields}
              trigger={
                <Button variant="outline" size="sm" aria-label={`${recorded.length > 0 ? "Catat ulang" : "Catat"} ${g.title}`} className="max-md:h-11">
                  {recorded.length > 0 ? "Catat ulang" : "Catat"}
                </Button>
              }
            />
          ) : null}
        </>
      }
    />
  );
}

/** Who the Prompt Templates describe: subject, pronouns and, for Agency staff only, the physical description. */
function IdentitySection({ v, studies, editable, hidden }: { v: Version; studies: Loaded["studies"]; editable: boolean; hidden: Record<string, string> }) {
  const pronouns = pronounOptions.find((o) => o.value === v.pronouns)?.label;
  const description = v.physicalDescription;
  // Client roles get no Studies, so none of this shows for them.
  const extractions = studies?.studies.filter((s) => s.source === "traits") ?? [];
  const estimate = studies?.traitsEstimateMicros;
  return (
    <Section
      title="Identitas untuk prompt"
      action={
        editable ? (
          <div className="flex flex-wrap gap-2">
            {estimate !== undefined ? <ExtractTraitsDialog estimate={estimate} hidden={hidden} /> : null}
            <FormDialog
              title="Ubah identitas"
              description="Subjek dan kata ganti mengisi setiap Prompt Template. Keduanya wajib diisi sebelum versi dikunci."
              submitLabel="Simpan identitas"
              savedMessage="Identitas tersimpan."
              hidden={{ ...hidden, intent: "identity" }}
              fields={[
                { type: "text", name: "subject", label: "Subjek", defaultValue: v.subject, hint: 'Kata benda bahasa Inggris, misalnya "woman", "man", atau "older man". Paling banyak 100 karakter.' },
                { type: "select", name: "pronouns", label: "Kata ganti", options: [...pronounOptions], defaultValue: v.pronouns || undefined },
                {
                  type: "textarea",
                  name: "physicalDescription",
                  label: "Deskripsi fisik",
                  defaultValue: description ?? "",
                  hint: "Wajah, kulit, rambut, dan ciri khas. Paling banyak 4000 karakter. Tidak terlihat oleh Brand Approver dan Client Viewer.",
                },
              ]}
              trigger={
                <Button variant="outline" size="sm" className="max-md:h-11">
                  <PencilIcon data-icon="inline-start" />
                  Ubah identitas
                </Button>
              }
            />
          </div>
        ) : undefined
      }
    >
      <DetailList
        items={[
          { label: "Subjek", value: v.subject || "Belum diisi" },
          { label: "Kata ganti", value: pronouns ?? "Belum dipilih" },
          ...(description !== undefined ? [{ label: "Deskripsi fisik", value: <span className="whitespace-pre-line">{description || "Belum diisi"}</span> }] : []),
        ]}
      />
      {editable && !(v.subject && v.pronouns) ? <p className="max-w-[70ch] text-muted-foreground">Isi subjek dan kata ganti agar deskripsi fisik bisa diekstrak dari foto.</p> : null}
      {(editable && estimate !== undefined) || extractions.length > 0 ? (
        <p className="max-w-[70ch] text-muted-foreground">Ekstraksi dari foto menggambarkan orang dewasa fiktif baru, bukan orang di foto.</p>
      ) : null}
      <TraitExtractions studies={extractions} current={description ?? ""} editable={editable} hidden={{ ...hidden, subject: v.subject, pronouns: v.pronouns }} />
    </Section>
  );
}

function LockPanel({ v, editable }: { v: Version; editable: boolean }) {
  const fetcher = useFetcher<GateResult>();
  const [open, setOpen] = useState(false);
  const gaps = fetcher.data && "gate" in fetcher.data ? fetcher.data.gate : [];
  const failure = fetcher.data && "error" in fetcher.data ? fetcher.data.error : undefined;
  if (v.locked) {
    return (
      <Alert>
        <LockIcon aria-hidden="true" />
        <AlertTitle>Versi {v.version} terkunci</AlertTitle>
        <AlertDescription>
          Dikunci {v.lockedBy ? <>oleh <span className="break-all">{v.lockedBy}</span> </> : null}pada {dateTime(v.lockedAt!)}. Versi yang terkunci tidak bisa diubah lagi.
        </AlertDescription>
      </Alert>
    );
  }
  if (!editable) return null;
  return (
    <Section title="Kunci versi">
      <p className="max-w-[70ch] text-muted-foreground">
        Mengunci menetapkan potret dan sudut referensi ini sebagai Character Version {v.version}. Setelah terkunci, versi ini tidak bisa diubah lagi, dan hanya bisa dikunci jika subjek dan kata ganti sudah diisi, potret master sudah ada, dan kelima pemeriksaan sudah tercatat.
      </p>
      {gaps.length > 0 ? (
        <Alert variant="destructive" role="alert">
          <AlertTitle>Belum bisa dikunci</AlertTitle>
          <AlertDescription>
            <ul className="list-disc pl-5">
              {gaps.map((g) => (
                <li key={g.check}>{g.message}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}
      {failure ? (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{failure}</AlertDescription>
        </Alert>
      ) : null}
      <div>
        <ConfirmDialog
          open={open}
          onOpenChange={setOpen}
          trigger={
            <Button loading={fetcher.state !== "idle"} className="max-md:h-11">
              <LockIcon data-icon="inline-start" />
              Kunci Character Version
            </Button>
          }
          title={`Kunci Character Version ${v.version}?`}
          description="Setelah dikunci, identitas, potret, sudut referensi, dan catatan pemeriksaan versi ini tidak bisa diubah lagi."
          confirmLabel="Kunci versi"
          onConfirm={() => void fetcher.submit({ intent: "lock", version: String(v.version) }, { method: "post" })}
        />
      </div>
    </Section>
  );
}
