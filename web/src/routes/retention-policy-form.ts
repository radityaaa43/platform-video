import { redirect } from "react-router";

import { api } from "@/api/client";
import type { components } from "@/api/schema";
import { errorMessage } from "@/messages";

type ClientUpdate = components["schemas"]["ClientUpdate"];

export type RetentionPolicyField = "contractEndDate" | "retentionMonths";
/** What the Client route action answers the Retention Policy form with; `form` is a message that belongs to no single field. */
export type RetentionPolicyResult = { ok: true } | { errors: Partial<Record<RetentionPolicyField | "form", string>> };

const fieldMessages: Record<RetentionPolicyField, string> = {
  contractEndDate: "Isi tanggal akhir kontrak dengan tanggal yang valid.",
  retentionMonths: "Isi masa simpan dengan bilangan bulat positif, dalam bulan.",
};

const day = /^\d{4}-\d{2}-\d{2}$/;
const maxMonths = 2 ** 31 - 1; // the API stores a 32-bit integer
const text = (form: FormData, name: string) => String(form.get(name) ?? "").trim();

/**
 * The Retention Policy the form holds: an empty field clears that value (null), otherwise a real calendar day and a positive whole
 * number of months. A message for each field that is wrong. The server checks again.
 */
export function readRetentionPolicy(form: FormData): { body: { contractEndDate: string | null; retentionMonths: number | null } } | { errors: Partial<Record<RetentionPolicyField, string>> } {
  const date = text(form, "contractEndDate");
  const months = text(form, "retentionMonths");
  const errors: Partial<Record<RetentionPolicyField, string>> = {};
  const real = date === "" || (day.test(date) && new Date(`${date}T00:00:00Z`).toISOString().slice(0, 10) === date); // refuses 2027-02-30
  if (!real) errors.contractEndDate = fieldMessages.contractEndDate;
  const count = Number(months);
  if (months !== "" && !(/^\d+$/.test(months) && count >= 1 && count <= maxMonths)) errors.retentionMonths = fieldMessages.retentionMonths;
  if (Object.keys(errors).length > 0) return { errors };
  return { body: { contractEndDate: date === "" ? null : date, retentionMonths: months === "" ? null : count } };
}

/** Saves the Retention Policy of a Client from the form. */
export async function saveRetentionPolicy(clientId: number, form: FormData): Promise<RetentionPolicyResult> {
  const read = readRetentionPolicy(form);
  if ("errors" in read) return read;
  const body: ClientUpdate = read.body;
  const { error, response } = await api.PATCH("/clients/{clientId}", { params: { path: { clientId } }, body });
  if (response.status === 401) throw redirect("/login");
  if (!error) return { ok: true };
  const fields = ("fields" in error ? error.fields : undefined)?.filter((f): f is RetentionPolicyField => f in fieldMessages) ?? [];
  if (error.error === "invalid_input" && fields.length > 0) return { errors: Object.fromEntries(fields.map((f) => [f, fieldMessages[f]])) };
  return { errors: { form: errorMessage(error.error) } };
}
