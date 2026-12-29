import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, createApiClient, publicApiUrl } from "./client";
import { makeCaptionFixture, makeSubmission } from "@/test-support/fixtures";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("api client", () => {
  it("lists fixtures via the generated client", async () => {
    const fixture = makeCaptionFixture();
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ fixtures: [fixture] }));
    vi.stubGlobal("fetch", fetchMock);

    const api = createApiClient("http://localhost:3000/api");
    const fixtures = await api.listFixtures();

    expect(fixtures).toHaveLength(1);
    expect(fixtures[0].id).toBe("caption-address");
    const request = fetchMock.mock.calls[0][0] as Request;
    expect(request.method).toBe("GET");
    expect(request.url).toBe("http://localhost:3000/api/v1/fixtures");
  });

  it("creates a submission and posts the JSON request body", async () => {
    const fixture = makeCaptionFixture();
    const created = makeSubmission(fixture);
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(created, 201));
    vi.stubGlobal("fetch", fetchMock);

    const api = createApiClient("http://localhost:3000/api");
    const result = await api.createSubmission({
      payload: { text: "hello" },
      simulation: { fixtureId: fixture.id },
    });

    expect(result.id).toBe(created.id);
    const request = fetchMock.mock.calls[0][0] as Request;
    expect(request.method).toBe("POST");
    expect(await request.json()).toEqual({
      payload: { text: "hello" },
      simulation: { fixtureId: fixture.id },
    });
  });

  it("clears stored submissions with DELETE", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);

    const api = createApiClient("http://localhost:3000/api");
    await api.clearSubmissions();

    const request = fetchMock.mock.calls[0][0] as Request;
    expect(request.method).toBe("DELETE");
    expect(request.url).toBe("http://localhost:3000/api/v1/submissions");
  });

  it("throws ApiError with code and message from error responses", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse(
        { error: { code: "empty_payload", message: "payload must include content" } },
        400,
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    const api = createApiClient("http://localhost:3000/api");
    const error = await api
      .createSubmission({ payload: {}, simulation: { fixtureId: "caption-address" } })
      .catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      status: 400,
      code: "empty_payload",
      message: "payload must include content",
    });
  });

  it("prefixes fixture media URLs for the web proxy", () => {
    expect(publicApiUrl("/v1/fixtures/image-only/media/storefront.png")).toBe(
      "/api/v1/fixtures/image-only/media/storefront.png",
    );
    expect(publicApiUrl("https://example.com/a.png")).toBe("https://example.com/a.png");
  });
});
