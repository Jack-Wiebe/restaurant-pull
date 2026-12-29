"use client";

import { useState, type FormEvent } from "react";
import type {
  CreateSubmissionRequest,
  EvidenceType,
  Fixture,
  SharePayload,
} from "@/lib/api/client";
import { publicApiUrl } from "@/lib/api/client";

export const EVIDENCE_TYPES: EvidenceType[] = [
  "caption",
  "linked_profile",
  "website",
  "image",
  "audio",
  "name_city_search",
];

interface SimulatorFormProps {
  fixtures: Fixture[];
  fixture: Fixture;
  onSelectFixture: (fixtureId: string) => void;
  onSubmit: (request: CreateSubmissionRequest) => Promise<void> | void;
  submitting: boolean;
}

export function SimulatorForm({
  fixtures,
  fixture,
  onSelectFixture,
  onSubmit,
  submitting,
}: SimulatorFormProps) {
  const [url, setUrl] = useState(fixture.payload.url ?? "");
  const [text, setText] = useState(fixture.payload.text ?? "");
  const [evidenceProfile, setEvidenceProfile] = useState<EvidenceType[]>([
    ...fixture.evidenceProfile,
  ]);
  const [validationError, setValidationError] = useState<string | null>(null);

  const media = fixture.payload.media ?? [];

  function toggleEvidence(evidence: EvidenceType) {
    setEvidenceProfile((current) =>
      current.includes(evidence)
        ? current.filter((item) => item !== evidence)
        : [...current, evidence],
    );
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setValidationError(null);

    if (evidenceProfile.length === 0) {
      setValidationError("Select at least one evidence type.");
      return;
    }

    const trimmedUrl = url.trim();
    const trimmedText = text.trim();
    if (!trimmedUrl && !trimmedText && media.length === 0) {
      setValidationError("Add a URL or caption to share.");
      return;
    }

    const payload: SharePayload = {};
    if (trimmedUrl) payload.url = trimmedUrl;
    if (trimmedText) payload.text = trimmedText;
    if (media.length > 0) payload.media = media;

    await onSubmit({
      payload,
      simulation: {
        fixtureId: fixture.id,
        evidenceProfile,
      },
    });
  }

  return (
    <form className="card simulator-form" onSubmit={handleSubmit}>
      <div className="field">
        <label htmlFor="fixture-select">Fixture scenario</label>
        <select
          id="fixture-select"
          value={fixture.id}
          onChange={(event) => onSelectFixture(event.target.value)}
          disabled={submitting}
        >
          {fixtures.map((item) => (
            <option key={item.id} value={item.id}>
              {item.title} ({item.id})
            </option>
          ))}
        </select>
        <p className="hint">{fixture.description}</p>
      </div>

      <div className="field">
        <label htmlFor="share-url">Shared URL</label>
        <input
          id="share-url"
          type="text"
          value={url}
          onChange={(event) => setUrl(event.target.value)}
          placeholder="https://www.instagram.com/p/..."
          disabled={submitting}
        />
      </div>

      <div className="field">
        <label htmlFor="share-text">Caption / shared text</label>
        <textarea
          id="share-text"
          rows={4}
          value={text}
          onChange={(event) => setText(event.target.value)}
          placeholder="Paste caption text here"
          disabled={submitting}
        />
      </div>

      {media.length > 0 ? (
        <div className="field">
          <span className="label">Fixture media</span>
          <div className="media-list">
            {media.map((ref) => {
              const asset = fixture.media.find(
                (item) => item.assetId === ref.fixtureAssetId,
              );
              if (!asset) return null;
              const src = publicApiUrl(asset.url);
              return (
                <figure key={ref.fixtureAssetId} className="media-item">
                  {asset.kind === "image" ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={src} alt={asset.label} width={96} height={96} />
                  ) : (
                    <audio controls src={src} aria-label={asset.label} />
                  )}
                  <figcaption>{asset.label}</figcaption>
                </figure>
              );
            })}
          </div>
        </div>
      ) : null}

      <fieldset className="field evidence-fieldset">
        <legend>Evidence profile (mock)</legend>
        <div className="checkbox-grid">
          {EVIDENCE_TYPES.map((evidence) => (
            <label key={evidence} className="checkbox-label">
              <input
                type="checkbox"
                checked={evidenceProfile.includes(evidence)}
                onChange={() => toggleEvidence(evidence)}
                disabled={submitting}
              />
              <span>{evidence}</span>
            </label>
          ))}
        </div>
      </fieldset>

      {validationError ? (
        <p className="error" role="alert">
          {validationError}
        </p>
      ) : null}

      <div className="form-actions">
        <button type="submit" className="primary-button" disabled={submitting}>
          {submitting ? "Sending..." : "Send share"}
        </button>
        <span className="hint">
          Runs the deterministic mock pipeline. Edited fields change the stored
          payload; extraction results remain fixture-defined mock data.
        </span>
      </div>
    </form>
  );
}
