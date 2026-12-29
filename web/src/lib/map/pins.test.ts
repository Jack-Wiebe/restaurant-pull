import { describe, expect, it } from "vitest";
import {
  makeCaptionFixture,
  makeImageFixture,
  makeMultiFixture,
  makeSubmission,
} from "@/test-support/fixtures";
import { pinsFromSubmissions } from "./pins";

describe("pinsFromSubmissions", () => {
  it("flattens multiple pins per submission with unique IDs and skips submissions without pins", () => {
    const caption = makeSubmission(makeCaptionFixture(), {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const image = makeSubmission(makeImageFixture(), {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const multi = makeSubmission(makeMultiFixture(), {
      id: "33333333-3333-4333-8333-333333333333",
    });
    const unresolved = makeSubmission(makeCaptionFixture(), {
      id: "44444444-4444-4444-8444-444444444444",
      status: "queued",
      pins: [],
      extractions: [],
    });

    const pins = pinsFromSubmissions([caption, unresolved, multi, image]);

    expect(pins).toHaveLength(4);
    expect(new Set(pins.map((pin) => pin.id)).size).toBe(4);
    expect(pins[0]).toMatchObject({
      id: `${caption.id}-0`,
      submissionId: caption.id,
      label: "Joe's Pizza",
      latitude: 40.730556,
      longitude: -74.00249,
    });
    expect(pins[1]).toMatchObject({
      id: `${multi.id}-0`,
      submissionId: multi.id,
      label: "Joe's Pizza",
    });
    expect(pins[2]).toMatchObject({
      id: `${multi.id}-1`,
      submissionId: multi.id,
      label: "Via Carota",
      address: "51 Grove St, New York, NY 10014",
    });
    expect(pins[3]).toMatchObject({
      id: `${image.id}-0`,
      label: "Lucali",
      address: "575 Henry St, Brooklyn, NY 11231",
    });
  });
});
