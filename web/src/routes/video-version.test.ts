import { describe, expect, it } from "vitest";

import { failureText, subtitleDownloads } from "@/routes/video-version";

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

describe("subtitleDownloads", () => {
  const video = { id: 7, purgeState: "available", manifest: { subtitles: { cues: 2 } }, srtUrl: "/api/v1/brands/1/video-versions/7/subtitles.srt" } as Parameters<typeof subtitleDownloads>[1];
  it("offers the SRT and WebVTT under the video's file name", () => {
    expect(subtitleDownloads("/base", video)).toEqual([
      { label: "SRT", href: video.srtUrl, file: "video-version-7.srt" },
      { label: "WebVTT", href: "/base/subtitles", file: "video-version-7.vtt" },
    ]);
  });
  it("offers no SRT for a video without one, and nothing for an External Finish or a Purged video", () => {
    expect(subtitleDownloads("/base", { ...video, srtUrl: undefined }).map((d) => d.label)).toEqual(["WebVTT"]);
    expect(subtitleDownloads("/base", { ...video, srtUrl: undefined, manifest: undefined })).toEqual([]);
    expect(subtitleDownloads("/base", { ...video, srtUrl: undefined, manifest: { subtitles: { cues: 0 } } as typeof video.manifest })).toEqual([]);
    expect(subtitleDownloads("/base", { ...video, purgeState: "purged" })).toEqual([]);
  });
});
