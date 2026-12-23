import { beforeEach, describe, expect, it, vi } from "vitest";

let answer: () => Promise<Response>;
let sent = 0;
const NodeRequest = globalThis.Request;
vi.stubGlobal("fetch", () => {
  sent++;
  return answer();
});
// Node has no page address to resolve "/api/v1" against.
vi.stubGlobal(
  "Request",
  class extends NodeRequest {
    constructor(url: string, init?: RequestInit) {
      super(new URL(url, "http://studio.test"), init);
    }
  },
);
const { api, ConnectionError } = await import("./client");

describe("api", () => {
  beforeEach(() => {
    sent = 0;
  });

  it("answers a mutation that got no response with an error the form can show, and sends it once", async () => {
    answer = () => Promise.reject(new TypeError("Failed to fetch"));
    const { data, error, response } = await api.POST("/clients", { body: { name: "Lumbung" } });
    expect(data).toBeUndefined();
    expect(error?.error).toBe("connection_lost");
    expect(response.ok).toBe(false);
    expect(sent).toBe(1);
  });

  it("does not take an empty or HTML error from a proxy for success", async () => {
    answer = async () => new Response(null, { status: 502, headers: { "Content-Length": "0" } });
    expect((await api.POST("/clients", { body: { name: "Lumbung" } })).error?.error).toBe("internal_error");
    answer = async () => new Response("<h1>Bad gateway</h1>", { status: 502, headers: { "Content-Type": "text/html" } });
    expect((await api.POST("/clients", { body: { name: "Lumbung" } })).error?.error).toBe("internal_error");
  });

  it("keeps the API's own refusal", async () => {
    answer = async () => Response.json({ error: "name_taken" }, { status: 409 });
    expect((await api.POST("/clients", { body: { name: "Lumbung" } })).error?.error).toBe("name_taken");
  });

  it("throws a ConnectionError when a read gets no response, so the page's error boundary answers", async () => {
    answer = () => Promise.reject(new TypeError("Failed to fetch"));
    await expect(api.GET("/clients")).rejects.toBeInstanceOf(ConnectionError);
  });
});
