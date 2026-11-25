import { afterEach, describe, expect, it, vi } from "vitest";
import { apiRequest } from "./api";

afterEach(() => vi.restoreAllMocks());

describe("apiRequest", () => {
  it("adds bearer authentication and parses success", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ bots: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(apiRequest<{ bots: unknown[] }>("/v1/admin/bots", "test-token")).resolves.toEqual({ bots: [] });
    expect(fetch).toHaveBeenCalledWith(
      expect.stringContaining("/v1/admin/bots"),
      expect.objectContaining({
        headers: expect.any(Headers),
      }),
    );
  });

  it("maps backend error envelopes", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ error: { code: "unauthorized", message: "Authentication is required." } }), {
        status: 401,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(apiRequest("/v1/admin/bots", "bad-token")).rejects.toMatchObject({
      status: 401,
      code: "unauthorized",
    });
  });
});
