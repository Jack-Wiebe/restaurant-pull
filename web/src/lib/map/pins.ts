import type { MapPin, Submission } from "@/lib/api/client";

export interface PinMarker extends MapPin {
  id: string;
  submissionId: string;
}

export function pinsFromSubmissions(submissions: Submission[]): PinMarker[] {
  const pins: PinMarker[] = [];
  for (const submission of submissions) {
    (submission.pins ?? []).forEach((pin, index) => {
      pins.push({
        ...pin,
        id: `${submission.id}-${index}`,
        submissionId: submission.id,
      });
    });
  }
  return pins;
}
