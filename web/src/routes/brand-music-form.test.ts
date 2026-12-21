import { describe, expect, it } from "vitest";

import { invalidLicense, musicFailure, musicStatus, readMusic } from "./brand-music-form";
import { invalidPeriod } from "./rights-format";

function form(fields: Record<string, string>, file: File | null = new File(["RIFF"], "latar.wav", { type: "audio/wav" })): FormData {
  const body = new FormData();
  for (const [name, value] of Object.entries(fields)) body.set(name, value);
  if (file) body.set("file", file);
  return body;
}

const valid = { license: "Lisensi stok #7, media sosial", validFrom: "2026-12-01T00:00", validUntil: "2027-12-01T00:00" };

describe("readMusic", () => {
  it("reads the licence note, the period as ISO times and the file", () => {
    const got = readMusic(form({ ...valid, license: "  Lisensi stok #7, media sosial " }));
    expect(got).toMatchObject({ license: "Lisensi stok #7, media sosial", validFrom: new Date("2026-12-01T00:00").toISOString(), validUntil: new Date("2027-12-01T00:00").toISOString() });
    expect("file" in got && got.file.name).toBe("latar.wav");
  });

  it("refuses a missing or blank licence note, and one over 1000 characters", () => {
    for (const license of ["", "   ", "x".repeat(1001)]) {
      expect(readMusic(form({ ...valid, license }))).toEqual({ error: invalidLicense, field: "license" });
    }
    expect(readMusic(form({ ...valid, license: "x".repeat(1000) }))).toHaveProperty("license");
  });

  it("refuses a missing period and an end that is not after the start", () => {
    for (const period of [{ validFrom: "" }, { validUntil: "" }, { validUntil: valid.validFrom }, { validFrom: "2028-01-01T00:00" }]) {
      expect(readMusic(form({ ...valid, ...period }))).toEqual({ error: invalidPeriod, field: "validFrom" });
    }
  });

  it("asks for a file", () => {
    expect(readMusic(form(valid, null))).toEqual({ error: "Pilih berkas musik terlebih dahulu.", field: "file" });
    expect(readMusic(form(valid, new File([], "kosong.wav")))).toEqual({ error: "Pilih berkas musik terlebih dahulu.", field: "file" });
  });
});

describe("musicFailure", () => {
  it("puts a refused note or period on the note, and a refused file on the file", () => {
    expect(musicFailure("invalid_input")).toEqual({ error: `${invalidLicense} ${invalidPeriod}`, field: "license" });
    expect(musicFailure("invalid_audio")).toEqual({ error: "Audio ditolak: berkas rusak atau tidak berisi suara. Perbaiki berkas, lalu unggah lagi.", field: "file" });
    expect(musicFailure("unsupported_type")).toEqual({ error: "Jenis berkas tidak didukung. Gunakan audio WAV atau MP3.", field: "file" });
  });
});

describe("musicStatus", () => {
  const track = { validFrom: "2026-12-01T00:00:00Z", validUntil: "2027-01-01T00:00:00Z" };
  it("is active from the start up to, not including, the end", () => {
    expect(musicStatus(track, new Date("2026-11-30T23:59:59Z"))).toBe("scheduled");
    expect(musicStatus(track, new Date("2026-12-01T00:00:00Z"))).toBe("active");
    expect(musicStatus(track, new Date("2026-12-31T23:59:59Z"))).toBe("active");
    expect(musicStatus(track, new Date("2027-01-01T00:00:00Z"))).toBe("expired");
  });
});
