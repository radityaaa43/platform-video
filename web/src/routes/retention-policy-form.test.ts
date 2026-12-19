import { describe, expect, it } from "vitest";

import { readRetentionPolicy } from "@/routes/retention-policy-form";

const read = (date: string, months: string) => {
  const form = new FormData();
  form.set("contractEndDate", date);
  form.set("retentionMonths", months);
  return readRetentionPolicy(form);
};

describe("readRetentionPolicy", () => {
  it("reads a date and whole months", () => {
    expect(read("2027-06-30", "12")).toEqual({ body: { contractEndDate: "2027-06-30", retentionMonths: 12 } });
  });

  it("reads an empty field as a clear, each field on its own", () => {
    expect(read("", "")).toEqual({ body: { contractEndDate: null, retentionMonths: null } });
    expect(read(" 2027-06-30 ", "")).toEqual({ body: { contractEndDate: "2027-06-30", retentionMonths: null } });
  });

  it.each(["0", "-3", "1.5", "dua belas", "2147483648"])("refuses %s months", (months) => {
    expect(read("", months)).toEqual({ errors: { retentionMonths: "Isi masa simpan dengan bilangan bulat positif, dalam bulan." } });
  });

  it.each(["30/06/2027", "2027-02-30", "besok"])("refuses the date %s", (date) => {
    expect(read(date, "")).toEqual({ errors: { contractEndDate: "Isi tanggal akhir kontrak dengan tanggal yang valid." } });
  });

  it("names every field that is wrong", () => {
    const result = read("besok", "0");
    expect("errors" in result && Object.keys(result.errors)).toEqual(["contractEndDate", "retentionMonths"]);
  });
});
