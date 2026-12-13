import { describe, expect, it } from "vitest";

import { invitationAction } from "./invitation";

function submit(password: string, confirm: string) {
  const body = new FormData();
  body.set("password", password);
  body.set("confirm", confirm);
  const request = new Request("http://localhost/invitation", { method: "POST", body });
  return invitationAction({ request, params: {}, context: {} } as Parameters<typeof invitationAction>[0]);
}

// Both checks run before the API call, so a weak or mistyped password never leaves the browser.
describe("invitationAction", () => {
  it("asks for at least 12 characters", async () => {
    expect(await submit("short", "short")).toEqual({ field: "Kata sandi minimal 12 karakter." });
  });

  it("asks for the same password twice", async () => {
    expect(await submit("correct horse battery", "correct horse batteyr")).toEqual({
      field: "Kedua kata sandi belum sama. Ketik ulang kata sandi yang sama.",
    });
  });
});
