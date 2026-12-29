import { AudioLinesIcon, PlusIcon, UserRoundIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { EmptyState } from "@/design-system/components/empty-state";
import { EntityGrid } from "@/design-system/components/entity-card";
import { PageHeader } from "@/design-system/components/page-header";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { StatusBadge } from "@/design-system/components/status-badge";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { Card, CardAction, CardDescription, CardFooter, CardHeader, CardTitle } from "@/design-system/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia } from "@/design-system/ui/empty";
import { errorMessage } from "@/messages";
import { FormDialog, type FieldSpec, type FormResult } from "@/routes/library-dialog";
import { fileFailure, imageMessages, consentFields, pickFile, readConsent, uploadBody } from "@/routes/library-upload";
import { readName } from "@/routes/name-dialog";

const invalidName = "Isi nama Character, paling banyak 100 karakter.";
const invalidPersona = "Deskripsi persona paling banyak 2.000 karakter.";
const maxPersona = 2000;

type CharacterLibrary = components["schemas"]["CharacterLibrary"];

/** The owner is the Brand in the address, or the Agency on /agency/characters, whose address names none. */
export async function charactersLoader({ params }: LoaderFunctionArgs): Promise<Omit<CharacterLibrary, "brand"> & Partial<Pick<CharacterLibrary, "brand">>> {
  const { data, response } = params.brandId
    ? await api.GET("/brands/{brandId}/characters", { params: { path: { brandId: Number(params.brandId) } } })
    : await api.GET("/agency/characters");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  // Whoever may open the Agency's page may also change it (ManageAgencyLibrary).
  return { canManage: true, ...data };
}

export async function charactersAction({ params, request }: ActionFunctionArgs): Promise<FormResult> {
  const form = await request.formData();
  const name = readName(form);
  if (!name) return { error: invalidName, field: "name" };
  const persona = String(form.get("persona") ?? "").trim();
  if ([...persona].length > maxPersona) return { error: invalidPersona, field: "persona" };
  // The portrait is optional: an empty file field sends none.
  const picked = form.get("file");
  const file = picked instanceof File && (picked.name || picked.size > 0) ? pickFile(form, imageMessages) : undefined;
  if (file && !(file instanceof File)) return file;
  // Without a portrait there is nothing to ask about.
  const consent = file ? readConsent(form) : { text: {} };
  if ("error" in consent) return consent;

  // The API reads the text fields before "file", so they go in first.
  const upload = {
    body: { name, file: "" }, // the typed body only names the fields; the serializer sends the real ones
    bodySerializer: () => uploadBody({ name, persona, ...consent.text }, file),
  };
  const { error, response } = params.brandId
    ? await api.POST("/brands/{brandId}/characters", { params: { path: { brandId: Number(params.brandId) } }, ...upload })
    : await api.POST("/agency/characters", upload);
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "name_taken") return { error: errorMessage("name_taken"), field: "name" };
  if (error.error === "invalid_input") return { error: invalidName, field: "name" };
  return fileFailure(error.error, imageMessages);
}

export const characterFields: FieldSpec[] = [
  { type: "text", name: "name", label: "Nama Character" },
  { type: "textarea", name: "persona", label: "Persona", hint: "Deskripsi singkat penampilan dan gaya bicara. Paling banyak 2.000 karakter." },
  { type: "file", name: "file", label: "Potret master (opsional)", accept: "image/png,image/jpeg", hint: "Bisa diunggah atau dibuat nanti. Gambar PNG atau JPEG dengan sisi 256 sampai 8192 px. Ukuran paling besar 50 MB." },
  ...consentFields("Apakah potret ini menampilkan orang asli?", "Dijawab hanya jika Anda memilih potret."),
];

/** A Brand's Characters, or the Agency's, as a gallery; without `canManage` it is read-only. */
export function CharactersPage() {
  const { brand, canManage, characters } = useLoaderData<typeof charactersLoader>();
  const home = brand ? `/brands/${brand.id}` : "/agency"; // the page's address, and the API's under /api/v1
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={brand && { to: home, label: brand.name }}
        title="Character"
        description={
          !brand
            ? "Presenter sintetis milik Agency. Brand hanya bisa memakainya lewat izin pakai yang dicatat di Brand tersebut. Versi Character baru bisa dikunci setelah lulus lima pemeriksaan."
            : canManage
              ? `Presenter sintetis milik ${brand.name}. Versi Character baru bisa dikunci setelah lulus lima pemeriksaan.`
              : `Anda hanya bisa melihat Character milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <>
              {brand ? null : (
                <Link to="/agency/voices" className={buttonVariants({ variant: "outline", className: "max-md:h-11" })}>
                  <AudioLinesIcon data-icon="inline-start" />
                  Voice milik Agency
                </Link>
              )}
              <FormDialog
                title="Tambah Character"
                description={`Character baru dibuat di ${brand?.name ?? "Library Agency"} dengan Character Version 1 berstatus draf.`}
                submitLabel="Simpan Character"
                savedMessage="Character tersimpan."
                hidden={{ intent: "create" }}
                fields={characterFields}
                trigger={
                  <Button className="max-md:h-11">
                    <PlusIcon data-icon="inline-start" />
                    Tambah Character
                  </Button>
                }
              />
            </>
          ) : undefined
        }
      />

      {characters.length === 0 ? (
        <EmptyState
          title="Belum ada Character"
          description={
            canManage
              ? "Tambahkan Character dengan deskripsi persona, lalu unggah atau buat potret master, supaya satu presenter yang sama bisa muncul di banyak video."
              : "Character yang ditambahkan Editor akan tampil di sini."
          }
        />
      ) : (
        <EntityGrid>
          {characters.map((c) => {
            const latest = c.versions[0]!;
            return (
              <li key={c.id} className="flex">
                <Card className="w-full pt-0">
                  <AspectRatio ratio={4 / 5} className="bg-muted">
                    {latest.master && latest.master.purgeState !== "available" ? (
                      <PurgedMedia />
                    ) : latest.master ? (
                      <img
                        src={`/api/v1${home}/characters/${c.id}/versions/${latest.version}/images/${latest.master.id}/preview`}
                        alt={`Potret master ${c.name}`}
                        className="absolute inset-0 size-full object-cover"
                      />
                    ) : (
                      <Empty className="absolute inset-0 rounded-none">
                        <EmptyHeader>
                          <EmptyMedia variant="icon">
                            <UserRoundIcon aria-hidden="true" />
                          </EmptyMedia>
                          <EmptyDescription>Belum ada potret master</EmptyDescription>
                        </EmptyHeader>
                      </Empty>
                    )}
                  </AspectRatio>
                  <CardHeader>
                    <CardTitle className="break-words">{c.name}</CardTitle>
                    <CardDescription className="line-clamp-2">{c.persona || "Belum ada deskripsi persona."}</CardDescription>
                    <CardAction>
                      <StatusBadge tone={latest.locked ? "pass" : "waiting"}>{latest.locked ? "Terkunci" : "Draf"}</StatusBadge>
                    </CardAction>
                  </CardHeader>
                  <CardFooter className="mt-auto flex-wrap items-center gap-2">
                    <Button variant="outline" size="sm" className="max-md:h-11" aria-label={`Buka ${c.name}`} render={<Link to={`${home}/characters/${c.id}`} />}>
                      Buka
                    </Button>
                    <span className="text-meta text-muted-foreground">
                      {latest.locked ? `Versi ${latest.version} terkunci` : `${5 - latest.missing.filter((g) => !["subject", "pronouns", "master_portrait"].includes(g.check)).length} dari 5 pemeriksaan tercatat`}
                    </span>
                  </CardFooter>
                </Card>
              </li>
            );
          })}
        </EntityGrid>
      )}
    </div>
  );
}
