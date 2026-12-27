import type { MapPin, Submission } from "@/lib/api/client";

export interface PinMarker extends MapPin {
  id: string;
  submissionId: string;
}

export function pinsFromSubmissions(submissions: Submission[]): PinMarker[] {
  const pins: PinMarker[] = [];
  for (const submission of submissions) {
    if (!submission.pin) continue;
    pins.push({
      ...submission.pin,
      id: submission.id,
      submissionId: submission.id,
    });
  }
  return pins;
}
