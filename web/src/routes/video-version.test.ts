import { describe, expect, it } from "vitest";

import { failureText } from "@/routes/video-version";

describe("failureText", () => {
  it("names the Take that could not be read", () => {
    expect(failureText({ code: "unreadable_take", takeId: 4 }, "Take 2 pada Shot 1")).toBe("Take 2 pada Shot 1 tidak bisa dibaca sebagai video.");
  });
  it("says what failed for the other codes, and never shows a code", () => {
    expect(failureText({ code: "encode_failed" }, "")).toBe("FFmpeg gagal menyusun video.");
    expect(failureText({ code: "timeout" }, "")).toBe("Perakitan melewati batas waktu.");
    expect(failureText({ code: "unexpected" }, "")).toBe("Terjadi kesalahan yang tidak terduga.");
  });
});
