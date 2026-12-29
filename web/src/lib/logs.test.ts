import { describe, expect, it } from "vitest";
import { formatSubmissionLogs } from "./logs";
import { makeRealSubmission } from "@/test-support/fixtures";

describe("formatSubmissionLogs", () => {
  it("formats payload, extractions, pins, and pipeline stages as readable text", () => {
    const submission = makeRealSubmission();
    const logs = formatSubmissionLogs(submission);

    expect(logs).toContain("URL: https://www.instagram.com/reel/Real123/");
    expect(logs).toContain("Caption: Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014");
    expect(logs).toContain("Extractions (1):");
    expect(logs).toContain("1. Joe's Pizza");
    expect(logs).toContain("   Address: 7 Carmine St, New York, NY 10014");
    expect(logs).toContain("   Evidence: caption");
    expect(logs).toContain("Pins (1):");
    expect(logs).toContain("   Coordinates: 40.730556, -74.002490");
    expect(logs).toContain("Pipeline stages (10):");
    expect(logs).toContain("3. classify_evidence\n   real\n   succeeded");
    expect(logs).toContain("Fetched caption from Instagram embed");
  });
});
