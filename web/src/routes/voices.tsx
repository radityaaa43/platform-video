import { MicIcon, PlusIcon } from "lucide-react";
import { redirect, useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from "react-router";

import { api } from "@/api/client";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { EmptyState } from "@/design-system/components/empty-state";
import { PageHeader } from "@/design-system/components/page-header";
import { Section } from "@/design-system/components/section";
import { StatusBadge } from "@/design-system/components/status-badge";
import { Button } from "@/design-system/ui/button";
import { FormDialog, type FieldSpec, type FormResult } from "@/routes/library-dialog";
import { audioMessages, fileFailure, pickFile, uploadBody } from "@/routes/library-upload";
import { NameDialog, invalidNameResult, nameFailure, readName, type NameResult } from "@/routes/name-dialog";

export async function voicesLoader({ params }: LoaderFunctionArgs) {
  const { data, response } = await api.GET("/brands/{brandId}/voices", { params: { path: { brandId: Number(params.brandId) } } });
  if (response.status === 401) throw redirect("/login");
  if (!data) throw new Response(null, { status: response.status });
  return data;
}

/** The form's `intent` says which request this is: create a Voice, or save a Voice Version of the Voice in `voiceId`. */
export async function voicesAction({ params, request }: ActionFunctionArgs): Promise<FormResult | NameResult> {
  const form = await request.formData();
  const brandId = Number(params.brandId);
  if (form.get("intent") === "create") {
    const name = readName(form);
    if (!name) return invalidNameResult;
    const { error, response } = await api.POST("/brands/{brandId}/voices", { params: { path: { brandId } }, body: { name } });
    if (response.status === 401) throw redirect("/login");
    return error ? nameFailure(error.error) : { ok: true };
  }

  const language = String(form.get("language") ?? "").trim();
  if (!/^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$/.test(language)) return fileFailure("invalid_input", audioMessages, "language");
  const providerVoiceId = String(form.get("providerVoiceId") ?? "").trim();
  if (!/^[A-Za-z0-9_-]{1,64}$/.test(providerVoiceId)) return { error: voiceIdMessage, field: "providerVoiceId" };
  const file = pickFile(form, audioMessages);
  if (!(file instanceof File)) return file;
  const { error, response } = await api.POST("/brands/{brandId}/voices/{voiceId}/versions", {
    params: { path: { brandId, voiceId: Number(form.get("voiceId")) } },
    body: { language, providerVoiceId, file: "" },
    bodySerializer: () => uploadBody({ language, providerVoiceId }, file), // the API reads the text fields before "file"
  });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  return error.error === "invalid_input" ? fileFailure("invalid_input", audioMessages, "language") : fileFailure(error.error, audioMessages);
}

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const number = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });
const formatSize = (bytes: number) => (bytes < 1024 * 1024 ? `${number.format(bytes / 1024)} KB` : `${number.format(bytes / 1024 / 1024)} MB`);

const voiceIdMessage = "Isi ElevenLabs voice ID dengan huruf, angka, - atau _, misalnya 21m00Tcm4TlvDq8ikWAM.";

const versionFields: FieldSpec[] = [
  { type: "text", name: "language", label: "Bahasa", defaultValue: "id-ID", hint: "Kode bahasa, misalnya id-ID atau en-US." },
  { type: "text", name: "providerVoiceId", label: "ElevenLabs voice ID", hint: "ID voice di ElevenLabs yang mengucapkan Voice Version ini. Ucapan Shot memakai voice ini." },
  { type: "file", name: "file", label: "Audio pratinjau", accept: "audio/wav,audio/x-wav,audio/mpeg", hint: "Audio WAV atau MP3. Ukuran paling besar 50 MB." },
];

/** A Brand's Voices, each with its locked versions and their preview audio. Without `canManage` it is read-only. */
export function VoicesPage() {
  const { brand, canManage, voices } = useLoaderData<typeof voicesLoader>();
  return (
    <div className="flex w-full flex-col gap-8">
      <PageHeader
        back={{ to: `/brands/${brand.id}`, label: brand.name }}
        title="Voice"
        description={
          canManage
            ? `Suara sintetis milik ${brand.name}. Setiap Voice Version terkunci sejak disimpan; perubahan menjadi versi baru.`
            : `Anda hanya bisa melihat Voice milik ${brand.name}.`
        }
        actions={
          canManage ? (
            <NameDialog
              title="Tambah Voice"
              description={`Voice baru dibuat di ${brand.name}. Simpan Voice Version pertamanya setelah itu.`}
              label="Nama Voice"
              submitLabel="Simpan Voice"
              savedMessage="Voice tersimpan."
              hidden={{ intent: "create" }}
              trigger={
                <Button className="max-md:h-11">
                  <PlusIcon data-icon="inline-start" />
                  Tambah Voice
                </Button>
              }
            />
          ) : undefined
        }
      />

      {voices.length === 0 ? (
        <EmptyState
          title="Belum ada Voice"
          description={
            canManage ? "Tambahkan Voice, lalu simpan Voice Version dengan audio pratinjau supaya Talking Shot memakai suara yang tetap." : "Voice yang ditambahkan Editor akan tampil di sini."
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
                  description="Voice Version terkunci sejak disimpan dan tidak bisa diubah. Perubahan berarti versi baru."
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
                          Bahasa {ver.language}, <span className="break-words">{ver.filename}</span>, {formatSize(ver.size)}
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
                          Disimpan {ver.createdBy ? <>oleh <span className="break-all">{ver.createdBy}</span> </> : null}pada {dateTime.format(new Date(ver.createdAt))}
                        </span>
                        {ver.purgeState === "available" ? (
                          <audio
                            controls
                            preload="none"
                            aria-label={`Pratinjau ${voice.name}, versi ${ver.version}`}
                            src={`/api/v1/brands/${brand.id}/voices/${voice.id}/versions/${ver.version}/audio`}
                            className="mt-2 w-full max-w-md"
                          />
                        ) : (
                          <span className="mt-2 block">
                            <StatusBadge tone="neutral">Media sudah di-Purge</StatusBadge>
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

