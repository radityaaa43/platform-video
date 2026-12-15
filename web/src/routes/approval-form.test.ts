import { describe, expect, it } from "vitest";

import { commentTooLong, maxComment, readDecision, revisionNeedsComment } from "@/routes/approval-form";

const form = (decision: string, comment = "") => {
  const f = new FormData();
  f.set("decision", decision);
  f.set("comment", comment);
  return f;
};

describe("readDecision", () => {
  it("approves with or without a comment, trimming it", () => {
    expect(readDecision(form("approved"))).toEqual({ decision: "approved", comment: "" });
    expect(readDecision(form("approved", "  Sudah sesuai  "))).toEqual({ decision: "approved", comment: "Sudah sesuai" });
  });

  it("refuses a Revision Request without a comment, in Indonesian", () => {
    expect(readDecision(form("revision_requested"))).toEqual({ error: revisionNeedsComment });
    expect(readDecision(form("revision_requested", "   "))).toEqual({ error: revisionNeedsComment });
    expect(revisionNeedsComment).toBe("Isi komentar agar Editor tahu apa yang perlu diperbaiki.");
    expect(readDecision(form("revision_requested", "Ganti klaim"))).toEqual({ decision: "revision_requested", comment: "Ganti klaim" });
  });

  it("refuses a comment past the limit and an unknown decision", () => {
    expect(readDecision(form("approved", "a".repeat(maxComment + 1)))).toEqual({ error: commentTooLong });
    expect(readDecision(form("approved", "a".repeat(maxComment)))).toMatchObject({ decision: "approved" });
    expect(readDecision(form("maybe"))).toHaveProperty("error");
  });
});
