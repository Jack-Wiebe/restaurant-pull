"use client";

import { useState, type FormEvent } from "react";
import type { CreateSubmissionRequest, SharePayload } from "@/lib/api/client";

interface RealShareFormProps {
  onSubmit: (request: CreateSubmissionRequest) => Promise<void> | void;
  submitting: boolean;
}

export function RealShareForm({ onSubmit, submitting }: RealShareFormProps) {
  const [url, setUrl] = useState("");
  const [caption, setCaption] = useState("");
  const [validationError, setValidationError] = useState<string | null>(null);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setValidationError(null);

    const trimmedUrl = url.trim();
    if (!trimmedUrl) {
      setValidationError("Paste an Instagram post or reel URL.");
      return;
    }

    const payload: SharePayload = { url: trimmedUrl };
    const trimmedCaption = caption.trim();
    if (trimmedCaption) {
      payload.text = trimmedCaption;
    }

    await onSubmit({ payload });
  }

  return (
    <form className="card simulator-form" onSubmit={handleSubmit}>
      <p className="mock-note">
        Real Share fetches a public Instagram caption from its embed page, runs
        deterministic caption-address extraction, attempts linked-profile and
        website fallbacks when needed, and geocodes with
        OpenStreetMap/Nominatim.
      </p>

      <div className="field">
        <label htmlFor="real-share-url">Instagram URL</label>
        <input
          id="real-share-url"
          type="text"
          value={url}
          onChange={(event) => setUrl(event.target.value)}
          placeholder="https://www.instagram.com/p/... or /reel/..."
          disabled={submitting}
        />
      </div>

      <div className="field">
        <label htmlFor="real-share-caption">Caption (optional manual fallback)</label>
        <textarea
          id="real-share-caption"
          rows={4}
          value={caption}
          onChange={(event) => setCaption(event.target.value)}
          placeholder="Leave blank to fetch the caption automatically"
          disabled={submitting}
        />
        <p className="hint">
          Leave blank to fetch the caption automatically from Instagram. If
          fetching fails, paste the caption here and send again to skip the live
          fetch.
        </p>
      </div>

      {validationError ? (
        <p className="error" role="alert">
          {validationError}
        </p>
      ) : null}

      <div className="form-actions">
        <button type="submit" className="primary-button" disabled={submitting}>
          {submitting ? "Sending..." : "Send real share"}
        </button>
        <span className="hint">
          Requires network access to Instagram and OpenStreetMap for live
          caption fetch and geocoding.
        </span>
      </div>
    </form>
  );
}
