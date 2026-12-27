import { describe, expect, it } from "vitest";
import { makeCaptionFixture, makeImageFixture, makeSubmission } from "@/test-support/fixtures";
import { pinsFromSubmissions } from "./pins";

describe("pinsFromSubmissions", () => {
  it("returns pin markers for resolved submissions and skips missing pins", () => {
    const caption = makeSubmission(makeCaptionFixture(), {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const image = makeSubmission(makeImageFixture(), {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const unresolved = makeSubmission(makeCaptionFixture(), {
      id: "33333333-3333-4333-8333-333333333333",
      status: "queued",
      pin: undefined,
      extraction: undefined,
    });

    const pins = pinsFromSubmissions([caption, unresolved, image]);

    expect(pins).toHaveLength(2);
    expect(pins[0]).toMatchObject({
      id: caption.id,
      submissionId: caption.id,
      label: "Joe's Pizza",
      latitude: 40.730556,
      longitude: -74.00249,
    });
    expect(pins[1]).toMatchObject({
      id: image.id,
      label: "Lucali",
      address: "575 Henry St, Brooklyn, NY 11231",
    });
  });
});
