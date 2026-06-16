import { describe, test, expect, afterEach } from "bun:test";
import { api } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = originalFetch;
});

/** Make fetch return a fixed status + body text. */
function stubFetch(status: number, text: string): void {
  globalThis.fetch = (async () => new Response(text, { status })) as typeof fetch;
}

describe("api", () => {
  test("ok + JSON body -> parsed object", async () => {
    stubFetch(200, '{"a":1,"b":"x"}');
    expect(await api("/anything")).toEqual({ a: 1, b: "x" });
  });

  test("ok + non-JSON text -> { error: text }", async () => {
    stubFetch(200, "plain text from server");
    expect(await api("/anything")).toEqual({ error: "plain text from server" });
  });

  test("non-ok + JSON without error -> injects HTTP <status> error", async () => {
    stubFetch(500, '{"x":1}');
    expect(await api("/anything")).toEqual({ x: 1, error: "HTTP 500" });
  });

  test("non-ok + JSON with error -> preserves server error", async () => {
    stubFetch(400, '{"error":"bad request"}');
    expect(await api("/anything")).toEqual({ error: "bad request" });
  });

  test("GET default method, no body / content-type", async () => {
    let captured: { path?: string; init?: RequestInit } = {};
    globalThis.fetch = (async (path: string, init?: RequestInit) => {
      captured = { path, init };
      return new Response("{}", { status: 200 });
    }) as typeof fetch;
    await api("/things");
    expect(captured.path).toBe("/things");
    expect(captured.init?.method).toBe("GET");
    expect(captured.init?.body).toBeUndefined();
    expect(captured.init?.headers).toBeUndefined();
  });

  test("POST stringifies body and sets Content-Type", async () => {
    let captured: { init?: RequestInit } = {};
    globalThis.fetch = (async (_path: string, init?: RequestInit) => {
      captured = { init };
      return new Response("{}", { status: 200 });
    }) as typeof fetch;
    await api("/things", { method: "POST", body: { k: 1 } });
    expect(captured.init?.method).toBe("POST");
    expect(captured.init?.body).toBe(JSON.stringify({ k: 1 }));
    expect((captured.init?.headers as Record<string, string>)?.["Content-Type"]).toBe("application/json");
  });
});
