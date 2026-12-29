"use client";

import { useState } from "react";
import type { Submission } from "@/lib/api/client";
import { formatSubmissionLogs } from "@/lib/logs";
import { PipelineStages } from "./PipelineStages";

interface SubmissionDetailProps {
  submission: Submission | null;
}

function SubmissionLogs({ submission }: { submission: Submission }) {
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);
  const logs = formatSubmissionLogs(submission);

  async function handleCopy() {
    setCopyError(null);
    try {
      if (!navigator.clipboard?.writeText) {
        throw new Error("Clipboard is not available in this browser.");
      }
      await navigator.clipboard.writeText(logs);
      setCopied(true);
    } catch (error) {
      setCopied(false);
      setCopyError(
        error instanceof Error ? error.message : "Unable to copy logs.",
      );
    }
  }

  return (
    <section className="logs-section" aria-labelledby="logs-heading">
      <div className="section-heading-row">
        <h3 id="logs-heading">Logs</h3>
        <button type="button" className="copy-logs-button" onClick={handleCopy}>
          {copied ? "Copied" : "Copy logs"}
        </button>
      </div>
      {copyError ? (
        <p className="error" role="alert">
          {copyError}
        </p>
      ) : null}
      <details className="logs-details">
        <summary>Show readable logs</summary>
        <pre className="logs-output">{logs}</pre>
      </details>
    </section>
  );
}

const MODE_LABELS: Record<Submission["mode"], string> = {
  mock: "Mock output",
  hybrid: "Hybrid output",
  real: "Real output",
};

export function SubmissionDetail({ submission }: SubmissionDetailProps) {
  if (!submission) {
    return (
      <div className="card empty-state">
        <h2>Latest submission</h2>
        <p>Submit a fixture share to see the captured payload and mock result.</p>
      </div>
    );
  }

  const extractions = submission.extractions ?? [];
  const pins = submission.pins ?? [];
  const pinSource =
    submission.stages.find((stage) => stage.name === "create_pin")?.source ??
    (submission.mode === "mock" ? "mock" : "real");
  const allMockExtractions = extractions.every((item) => item.source === "mock");
  const extractionTitle = allMockExtractions
    ? extractions.length > 1
      ? "Mock extractions"
      : "Mock extraction"
    : extractions.length > 1
      ? "Real extractions"
      : "Real extraction";
  const pinTitle = pinSource === "real"
    ? pins.length > 1
      ? "Real pins"
      : "Real pin"
    : pins.length > 1
      ? "Mock pins"
      : "Mock pin";

  return (
    <div className="card submission-detail">
      <div className="card-heading">
        <h2>Latest submission</h2>
        <span className={`badge mode-badge mode-${submission.mode}`}>
          {MODE_LABELS[submission.mode]}
        </span>
      </div>

      <dl className="meta-grid">
        <div>
          <dt>Status</dt>
          <dd>{submission.status}</dd>
        </div>
        <div>
          <dt>Submission ID</dt>
          <dd className="mono">{submission.id}</dd>
        </div>
        <div>
          <dt>Captured</dt>
          <dd>{submission.createdAt}</dd>
        </div>
      </dl>

      <section className="payload-section">
        <h3>Captured payload</h3>
        <dl className="detail-list">
          <div>
            <dt>URL</dt>
            <dd className="mono">{submission.payload.url ?? "—"}</dd>
          </div>
          <div>
            <dt>Caption / text</dt>
            <dd className="payload-caption">
              {submission.payload.text?.trim() ? submission.payload.text : "—"}
            </dd>
          </div>
        </dl>
      </section>

      <div className="chips-row">
        <div>
          <span className="label">Payload types</span>
          <div className="chips">
            {submission.payloadTypes.map((type) => (
              <span key={type} className="chip">
                {type}
              </span>
            ))}
          </div>
        </div>
        <div>
          <span className="label">Evidence profile</span>
          <div className="chips">
            {submission.evidenceProfile.map((evidence) => (
              <span key={evidence} className="chip evidence-chip">
                {evidence}
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="result-grid">
        <section>
          <div className="section-heading-row">
            <h3>{extractions.length > 0 ? extractionTitle : "Extracted restaurants"}</h3>
            {extractions.length > 0 ? (
              <span className="count-badge">{extractions.length}</span>
            ) : null}
          </div>
          {extractions.length > 0 ? (
            <ul className="result-list">
              {extractions.map((extraction, index) => (
                <li
                  key={`${extraction.restaurantName}-${extraction.address}-${index}`}
                  className="result-item"
                >
                  <div className="result-item-heading">
                    <strong>{extraction.restaurantName}</strong>
                    <span className={`source-badge source-${extraction.source}`}>
                      {extraction.source}
                    </span>
                  </div>
                  <p className="result-address">{extraction.address}</p>
                  <p className="result-meta">
                    Evidence: {extraction.evidenceTypeUsed}
                  </p>
                </li>
              ))}
            </ul>
          ) : (
            <p>No extraction results.</p>
          )}
        </section>

        <section>
          <div className="section-heading-row">
            <h3>{pins.length > 0 ? pinTitle : "Map pins"}</h3>
            {pins.length > 0 ? (
              <>
                <span className={`source-badge source-${pinSource}`}>{pinSource}</span>
                <span className="count-badge">{pins.length}</span>
              </>
            ) : null}
          </div>
          {pins.length > 0 ? (
            <ul className="result-list">
              {pins.map((pin, index) => (
                <li
                  key={`${pin.label}-${pin.address}-${index}`}
                  className="result-item"
                >
                  <strong>{pin.label}</strong>
                  <p className="result-address">{pin.address}</p>
                  <p className="result-meta mono">
                    {pin.latitude.toFixed(6)}, {pin.longitude.toFixed(6)}
                  </p>
                </li>
              ))}
            </ul>
          ) : (
            <p>No pin results.</p>
          )}
        </section>
      </div>

      <PipelineStages stages={submission.stages} />
      <SubmissionLogs key={submission.id} submission={submission} />
    </div>
  );
}
