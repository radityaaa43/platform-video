import { PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { EmptyState } from "@/design-system/components/empty-state";
import { EntityGrid } from "@/design-system/components/entity-card";
import { PageHeader } from "@/design-system/components/page-header";
import { PurgedMedia } from "@/design-system/components/purged-media";
import { StatusBadge } from "@/design-system/components/status-badge";
import { AspectRatio } from "@/design-system/ui/aspect-ratio";
import { Button } from "@/design-system/ui/button";
import { Card, CardAction, CardDescription, CardFooter, CardHeader, CardTitle } from "@/design-system/ui/card";
import { errorMessage } from "@/messages";
import { FormDialog, type FieldSpec, type FormResult } from "@/routes/library-dialog";
import { fileFailure, imageMessages, pickFile, uploadBody } from "@/routes/library-upload";
import { readName } from "@/routes/name-dialog";

const invalidName = "Isi nama Character, paling banyak 100 karakter.";
const invalidPersona = "Deskripsi persona paling banyak 2.000 karakter.";
const maxPersona = 2000;

export async function charactersLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/characters", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

export async function charactersAction({ params, request }: ActionFunctionArgs): Promise<FormResult> {
  const form = await request.formData();
  const name = readName(form);
  if (!name) return { error: invalidName, field: "name" };
  const persona = String(form.get("persona") ?? "").trim();
  if ([...persona].length > maxPersona) return { error: invalidPersona, field: "persona" };
  const file = pickFile(form, imageMessages);
  if (!(file instanceof File)) return file;

  // The API reads "name" and "persona" before "file", so the text goes in first.
  const upload = uploadBody({ name, persona }, file);
  const { error, response } = await api.POST("/brands/{brandId}/characters", {
    params: { path: { brandId: Number(params.brandId) } },
    body: { name, file: "" }, // the typed body only names the fields; the serializer sends the real ones
    bodySerializer: () => upload,
  });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "name_taken") return { error: errorMessage("name_taken"), field: "name" };
  if (error.error === "invalid_input") return { error: invalidName, field: "name" };
  return fileFailure(error.error, imageMessages);
}

export const characterFields: FieldSpec[] = [
  { type: "text", name: "name", label: "Nama Character" },
  { type: "textarea", name: "persona", label: "Persona", hint: "Deskripsi singkat penampilan dan gaya bicara. Paling banyak 2.000 karakter." },
  { type: "file", name: "file", label: "Potret master", accept: "image/png,image/jpeg", hint: "Gambar PNG atau JPEG dengan sisi 256 sampai 8192 px. Ukuran paling besar 50 MB." },
];

/** A Brand's Characters as a gallery; without `canManage` it is read-only. */
export function CharactersPage() {
  const { brand, canManage, characters } = useLoaderData<typeof charactersLoader>();
  return (
    <div className="flex w-full flex-col gap-6">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Character"
        description={
          canManage
            ? `Presenter sintetis milik ${brand.name}. Versi Character baru bisa dikunci setelah lolos lima pemeriksaan.`
            : `Anda hanya bisa melihat Character milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <FormDialog
              title="Tambah Character"
              description={`Character baru dibuat di ${brand.name} dengan Character Version 1 berstatus draf.`}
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
          ) : undefined
        }
      />

      {characters.length === 0 ? (
        <EmptyState
          title="Belum ada Character"
          description={
            canManage
              ? "Tambahkan Character dengan deskripsi persona dan potret master, supaya satu presenter yang sama bisa muncul di banyak video."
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
                        src={`/api/v1/brands/${brand.id}/characters/${c.id}/versions/${latest.version}/images/${latest.master.id}/preview`}
                        alt={`Potret master ${c.name}`}
                        className="absolute inset-0 size-full object-cover"
                      />
                    ) : null}
                  </AspectRatio>
                  <CardHeader>
                    <CardTitle className="break-words">{c.name}</CardTitle>
                    <CardDescription className="line-clamp-2">{c.persona || "Belum ada deskripsi persona."}</CardDescription>
                    <CardAction>
                      <StatusBadge tone={latest.locked ? "pass" : "waiting"}>{latest.locked ? "Terkunci" : "Draf"}</StatusBadge>
                    </CardAction>
                  </CardHeader>
                  <CardFooter className="mt-auto flex-wrap items-center gap-2">
                    <Button variant="outline" size="sm" className="max-md:h-11" aria-label={`Buka ${c.name}`} render={<Link to={`/brands/${brand.id}/characters/${c.id}`} />}>
                      Buka
                    </Button>
                    <span className="text-meta text-muted-foreground">
                      {latest.locked ? `Versi ${latest.version} terkunci` : `${5 - latest.missing.filter((g) => g.check !== "subject" && g.check !== "pronouns").length} dari 5 pemeriksaan tercatat`}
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
