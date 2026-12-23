import { AudioLinesIcon, MicIcon, PlusIcon } from "lucide-react";
import { Link, redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button, buttonVariants } from "@/design-system/ui/button";
import { dateTime, fileSize } from "@/lib/format";
import { FormDialog, type FieldSpec, type FormResult } from "@/routes/library-dialog";
import { audioMessages, fileFailure, pickFile, uploadBody } from "@/routes/library-upload";
import { NameDialog, invalidNameResult, nameFailure, readName, type NameResult } from "@/routes/name-dialog";

type VoiceLibrary = components["schemas"]["VoiceLibrary"];

/** The owner is the Brand in the address, or the Agency on /agency/voices, whose address names none. */
export async function voicesLoader({ params }: LoaderFunctionArgs): Promise<Omit<VoiceLibrary, "brand"> & Partial<Pick<VoiceLibrary, "brand">>> {
  const { data, response } = params.brandId
    ? await api.GET("/brands/{brandId}/voices", { params: { path: { brandId: Number(params.brandId) } } })
    : await api.GET("/agency/voices");
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  // Whoever may open the Agency's page may also change it (ManageAgencyLibrary).
  return { canManage: true, ...data };
}

/** The form's `intent` says which request this is: create a Voice, or save a Voice Version of the Voice in `voiceId`. */
export async function voicesAction({ params, request }: ActionFunctionArgs): Promise<FormResult | NameResult> {
  const form = await request.formData();
  const brandId = params.brandId ? Number(params.brandId) : undefined;
  if (form.get("intent") === "create") {
    const name = readName(form);
    if (!name) return invalidNameResult;
    const { error, response } = brandId !== undefined
      ? await api.POST("/brands/{brandId}/voices", { params: { path: { brandId } }, body: { name } })
      : await api.POST("/agency/voices", { body: { name } });
    if (response.status === 401) throw redirect("/login");
    return error ? nameFailure(error.error) : { ok: true };
  }

  const language = String(form.get("language") ?? "").trim();
  if (!/^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(language)) return fileFailure("invalid_input", audioMessages, "language");
  const providerVoiceId = String(form.get("providerVoiceId") ?? "").trim();
  if (!/^[A-Za-z0-9_-]{16,64}$/.test(providerVoiceId)) return { error: voiceIdMessage, field: "providerVoiceId" };
  const file = pickFile(form, audioMessages);
  if (!(file instanceof File)) return file;
  const voiceId = Number(form.get("voiceId"));
  const upload = {
    body: { language, providerVoiceId, file: "" },
    bodySerializer: () => uploadBody({ language, providerVoiceId }, file), // the API reads the text fields before "file"
  };
  const { error, response } = brandId !== undefined
    ? await api.POST("/brands/{brandId}/voices/{voiceId}/versions", { params: { path: { brandId, voiceId } }, ...upload })
    : await api.POST("/agency/voices/{voiceId}/versions", { params: { path: { voiceId } }, ...upload });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  return error.error === "invalid_input" ? fileFailure("invalid_input", audioMessages, "language") : fileFailure(error.error, audioMessages);
}

const voiceIdMessage = "Isi ElevenLabs voice ID dengan minimal 16 huruf, angka, - atau _ tanpa spasi, misalnya 21m00Tcm4TlvDq8ikWAM.";

const versionFields: FieldSpec[] = [
  { type: "text", name: "language", label: "Bahasa", defaultValue: "id-ID", hint: "Kode bahasa, misalnya id-ID atau en-US." },
  { type: "text", name: "providerVoiceId", label: "ElevenLabs voice ID", hint: "Kode suara yang mengucapkan Shot, bukan nama Voice. Di ElevenLabs, buka My Voices, klik More actions (tiga titik), lalu Copy voice ID." },
  { type: "file", name: "file", label: "Audio pratinjau", accept: "audio/wav,audio/x-wav,audio/mpeg", hint: "Audio WAV atau MP3. Ukuran paling besar 50 MB." },
];

/** A Brand's Voices, or the Agency's, each with its locked versions and their preview audio. Without `canManage` it is read-only. */
export function VoicesPage() {
  const { brand, canManage, voices } = useLoaderData<typeof voicesLoader>();
  const charactersPath = brand && `/brands/${brand.id}/characters`; // a voice is designed on a Character's draft; the Agency has no Character page
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={brand && { to: `/brands/${brand.id}`, label: brand.name }}
        title="Voice"
        description={
          !brand
            ? "Suara sintetis milik Agency. Brand hanya bisa memakainya lewat izin pakai yang dicatat di Brand tersebut. Setiap Voice Version terkunci sejak disimpan; perubahan menjadi versi baru."
            : canManage
              ? `Suara sintetis milik ${brand.name}. Setiap Voice Version terkunci sejak disimpan; perubahan menjadi versi baru.`
              : `Anda hanya bisa melihat Voice milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <>
              {charactersPath ? (
                <Link to={charactersPath} className={buttonVariants({ className: "max-md:h-11" })}>
                  <AudioLinesIcon data-icon="inline-start" />
                  Desain suara di Character
                </Link>
              ) : null}
              <NameDialog
                title="Tambah Voice"
                description={`Voice baru dibuat di ${brand?.name ?? "Library Agency"}. Simpan Voice Version pertamanya setelah itu.`}
                label="Nama Voice"
                submitLabel="Simpan Voice"
                savedMessage="Voice tersimpan."
                hidden={{ intent: "create" }}
                trigger={
                  <Button variant={brand ? "outline" : "default"} className="max-md:h-11">
                    <PlusIcon data-icon="inline-start" />
                    Tambah Voice
                  </Button>
                }
              />
            </>
          ) : undefined
        }
      />

      {voices.length === 0 ? (
        <EmptyState
          title="Belum ada Voice"
          description={
            !brand
              ? "Jika Anda sudah punya suara di ElevenLabs, tambahkan Voice lalu simpan Voice Version dengan ID-nya."
              : canManage
                ? "Desain suara dari potret master di halaman Character. Jika Anda sudah punya suara di ElevenLabs, tambahkan Voice lalu simpan Voice Version dengan ID-nya."
                : "Voice yang ditambahkan Editor akan tampil di sini."
          }
        />
      ) : (
        voices.map((voice) => (
          <Section
            key={voice.id}
            title={voice.name}
            action={
              canManage ? (
                <FormDialog
                  title={`Simpan Voice Version untuk ${voice.name}`}
                  description={
                    <>
                      {charactersPath ? (
                        <>
                          Belum punya suara di ElevenLabs?{" "}
                          <Link to={charactersPath} className="font-medium text-primary underline underline-offset-4">
                            Desain suara di Character
                          </Link>
                          , lalu Studio mengisi ID-nya.{" "}
                        </>
                      ) : null}
                      Voice Version terkunci sejak disimpan dan tidak bisa diubah; perubahan berarti versi baru.
                    </>
                  }
                  submitLabel="Simpan Voice Version"
                  savedMessage="Voice Version tersimpan."
                  hidden={{ intent: "version", voiceId: String(voice.id) }}
                  fields={versionFields}
                  trigger={
                    <Button variant="outline" size="sm" aria-label={`Simpan Voice Version untuk ${voice.name}`} className="max-md:h-11">
                      <MicIcon data-icon="inline-start" />
                      Simpan Voice Version
                    </Button>
                  }
                />
              ) : undefined
            }
          >
            {voice.versions.length === 0 ? (
              <p className="text-muted-foreground">Belum ada Voice Version.</p>
            ) : (
              <DataList>
                {voice.versions.map((ver) => (
                  <DataListRow
                    key={ver.id}
                    title={
                      <span className="flex flex-wrap items-center gap-2">
                        Versi {ver.version}
                        <StatusBadge tone="pass">Terkunci</StatusBadge>
                      </span>
                    }
                    meta={
                      <>
                        <span className="block">
                          Bahasa {ver.language}, <span className="break-words">{ver.filename}</span>, {fileSize(ver.size)}
                        </span>
                        <span className="block">
                          {ver.providerVoiceId ? (
                            <>
                              ElevenLabs voice ID <span className="break-all">{ver.providerVoiceId}</span>
                            </>
                          ) : (
                            "Tanpa ElevenLabs voice ID: tidak dipakai untuk ucapan baru."
                          )}
                        </span>
                        <span className="block">
                          Disimpan {ver.createdBy ? <>oleh <span className="break-all">{ver.createdBy}</span> </> : null}pada {dateTime(ver.createdAt)}
                        </span>
                        {ver.purgeState === "available" ? (
                          <audio
                            controls
                            preload="none"
                            aria-label={`Pratinjau ${voice.name}, versi ${ver.version}`}
                            src={`/api/v1${brand ? `/brands/${brand.id}` : "/agency"}/voices/${voice.id}/versions/${ver.version}/audio`}
                            className="mt-2 w-full max-w-md"
                          />
                        ) : (
                          <span className="mt-2 block">
                            <StatusBadge tone="neutral">Media sudah dihapus permanen</StatusBadge>
                          </span>
                        )}
                      </>
                    }
                  />
                ))}
              </DataList>
            )}
          </Section>
        ))
      )}
    </div>
  );
}

