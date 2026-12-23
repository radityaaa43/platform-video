// Shared by the Campaign list and detail pages: reading and checking the brief form, saving it, and its labels.
import { redirect } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { errorMessage } from "@/messages";

export type Campaign = components["schemas"]["Campaign"];
export type CampaignOptions = components["schemas"]["CampaignOptions"];
type CampaignInput = components["schemas"]["CampaignInput"];

export type CampaignField = keyof CampaignInput;
/** What a Campaign route action answers the form with; `form` is a message that belongs to no single field. */
export type CampaignResult = { ok: true } | { errors: Partial<Record<CampaignField | "form", string>> };

export const channelLabels: Record<string, string> = { instagram: "Instagram", tiktok: "TikTok" };
export const languageLabels: Record<string, string> = { id: "Bahasa Indonesia", en: "English" };

const fieldMessages: Record<CampaignField, string> = {
  name: "Isi nama Campaign, paling banyak 100 karakter.",
  goal: "Isi tujuan Campaign, paling banyak 1.000 karakter.",
  audience: "Isi audiens target, paling banyak 1.000 karakter.",
  channels: "Pilih sedikitnya satu channel.",
  targetDurationSeconds: "Isi durasi target antara 5 dan 180 detik.",
  language: "Pilih bahasa video.",
  tone: "Isi tone, paling banyak 300 karakter.",
  cta: "Isi CTA, paling banyak 300 karakter.",
  deadline: "Isi tenggat dengan tanggal yang valid.",
  deliverableTarget: "Isi jumlah Deliverable antara 1 dan 1.000.",
  defaultCharacterVersionId: "Pilih Character yang sudah terkunci.",
  skuIds: "Pilih sedikitnya satu SKU, paling banyak 50.",
};

const text = (form: FormData, name: string) => String(form.get(name) ?? "").trim();

/** The brief the form holds, or a message for each field that is empty or out of range. The server checks again. */
export function readCampaign(form: FormData): { body: CampaignInput } | { errors: Partial<Record<CampaignField, string>> } {
  const body = {
    name: text(form, "name"),
    goal: text(form, "goal"),
    audience: text(form, "audience"),
    channels: form.getAll("channel").map(String) as CampaignInput["channels"],
    targetDurationSeconds: Number(text(form, "targetDurationSeconds")),
    language: text(form, "language") as CampaignInput["language"],
    tone: text(form, "tone"),
    cta: text(form, "cta"),
    deadline: text(form, "deadline"),
    deliverableTarget: Number(text(form, "deliverableTarget")),
    defaultCharacterVersionId: Number(text(form, "defaultCharacterVersionId")),
    skuIds: form.getAll("skuId").map(Number),
  };
  const within = (n: number, min: number, max: number) => Number.isInteger(n) && n >= min && n <= max;
  const ok: Record<CampaignField, boolean> = {
    name: body.name !== "" && body.name.length <= 100,
    goal: body.goal !== "" && body.goal.length <= 1000,
    audience: body.audience !== "" && body.audience.length <= 1000,
    channels: body.channels.length > 0,
    targetDurationSeconds: within(body.targetDurationSeconds, 5, 180),
    language: body.language === "id" || body.language === "en",
    tone: body.tone !== "" && body.tone.length <= 300,
    cta: body.cta !== "" && body.cta.length <= 300,
    deadline: /^\d{4}-\d{2}-\d{2}$/.test(body.deadline) && !Number.isNaN(Date.parse(body.deadline)),
    deliverableTarget: within(body.deliverableTarget, 1, 1000),
    defaultCharacterVersionId: body.defaultCharacterVersionId > 0,
    skuIds: within(body.skuIds.length, 1, 50),
  };
  const bad = (Object.keys(ok) as CampaignField[]).filter((f) => !ok[f]);
  return bad.length === 0 ? { body } : { errors: Object.fromEntries(bad.map((f) => [f, fieldMessages[f]])) };
}

const noOptions: CampaignOptions = { characters: [], skus: [] };

/** The form's choices; only someone who may change Campaigns asks for them (and gets them). */
export async function loadCampaignOptions(brandId: number, canManage: boolean): Promise<CampaignOptions> {
  if (!canManage) return noOptions;
  const { data, response } = await api.GET("/brands/{brandId}/campaigns/options", { params: { path: { brandId } } });
  if (!data) throw new Response(null, { status: response.status }); // "no options" would read as a Brand that is not set up
  return data;
}

/** Creates the Campaign, or saves the one in `campaignId`, from the form. */
export async function saveCampaign(brandId: number, form: FormData, campaignId?: number): Promise<CampaignResult> {
  const read = readCampaign(form);
  if ("errors" in read) return read;
  const path = { brandId };
  const { error, response } =
    campaignId === undefined
      ? await api.POST("/brands/{brandId}/campaigns", { params: { path }, body: read.body })
      : await api.PUT("/brands/{brandId}/campaigns/{campaignId}", { params: { path: { ...path, campaignId } }, body: read.body });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  if (error.error === "name_taken") return { errors: { name: errorMessage("name_taken") } };
  const fields = ("fields" in error ? error.fields : undefined)?.filter((f): f is CampaignField => f in fieldMessages) ?? [];
  if (error.error === "invalid_input" && fields.length > 0) return { errors: Object.fromEntries(fields.map((f) => [f, fieldMessages[f]])) };
  return { errors: { form: errorMessage(error.error) } };
}

const day = new Intl.DateTimeFormat("id-ID", { dateStyle: "long", timeZone: "UTC" });

/** A deadline such as "2027-01-31", written for people. */
export const formatDeadline = (date: string) => day.format(new Date(`${date}T00:00:00Z`));

export const channelsText = (channels: string[]) => channels.map((c) => channelLabels[c] ?? c).join(", ");

export const characterLabel = (c: { name: string; version: number; agencyOwned: boolean }) => `${c.name}, versi ${c.version}${c.agencyOwned ? " (milik Agency)" : ""}`;
