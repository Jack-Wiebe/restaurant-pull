import type { Submission } from "./api/client";

export function formatSubmissionLogs(submission: Submission): string {
  const lines: string[] = [
    `Submission: ${submission.id}`,
    `Status: ${submission.status}`,
    `Mode: ${submission.mode}`,
    `Captured: ${submission.createdAt}`,
  ];
  if (submission.payload.url) {
    lines.push(`URL: ${submission.payload.url}`);
  }
  const caption = submission.payload.text?.trim();
  if (caption) {
    lines.push(`Caption: ${caption}`);
  }

  const extractions = submission.extractions ?? [];
  lines.push("", `Extractions (${extractions.length}):`);
  if (extractions.length === 0) {
    lines.push("  (none)");
  } else {
    extractions.forEach((extraction, index) => {
      lines.push(`${index + 1}. ${extraction.restaurantName}`);
      lines.push(`   Address: ${extraction.address}`);
      lines.push(`   Evidence: ${extraction.evidenceTypeUsed}`);
      lines.push(`   Source: ${extraction.source}`);
    });
  }

  const pins = submission.pins ?? [];
  lines.push("", `Pins (${pins.length}):`);
  if (pins.length === 0) {
    lines.push("  (none)");
  } else {
    pins.forEach((pin, index) => {
      lines.push(`${index + 1}. ${pin.label}`);
      lines.push(`   Address: ${pin.address}`);
      lines.push(
        `   Coordinates: ${pin.latitude.toFixed(6)}, ${pin.longitude.toFixed(6)}`,
      );
    });
  }

  lines.push("", `Pipeline stages (${submission.stages.length}):`);
  if (submission.stages.length === 0) {
    lines.push("  (none)");
  } else {
    submission.stages.forEach((stage, index) => {
      lines.push(`${index + 1}. ${stage.name}`);
      lines.push(`   ${stage.source}`);
      lines.push(`   ${stage.status}`);
      lines.push(`   ${stage.summary}`);
      if (index < submission.stages.length - 1) {
        lines.push("");
      }
    });
  }
  return lines.join("\n");
}
