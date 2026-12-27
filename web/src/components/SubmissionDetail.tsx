"use client";

import type { Submission } from "@/lib/api/client";
import { PipelineStages } from "./PipelineStages";

interface SubmissionDetailProps {
  submission: Submission | null;
}

export function SubmissionDetail({ submission }: SubmissionDetailProps) {
  if (!submission) {
    return (
      <div className="card empty-state">
        <h2>Latest submission</h2>
        <p>Submit a fixture share to see the captured payload and mock result.</p>
      </div>
    );
  }

  const { extraction, pin } = submission;

  return (
    <div className="card submission-detail">
      <div className="card-heading">
        <h2>Latest submission</h2>
        {submission.mock ? <span className="badge mock-badge">Mock output</span> : null}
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
          <h3>Mock extraction</h3>
          {extraction ? (
            <dl className="detail-list">
              <div>
                <dt>Restaurant</dt>
                <dd>{extraction.restaurantName}</dd>
              </div>
              <div>
                <dt>Address</dt>
                <dd>{extraction.address}</dd>
              </div>
              <div>
                <dt>Evidence used</dt>
                <dd>{extraction.evidenceTypeUsed}</dd>
              </div>
            </dl>
          ) : (
            <p>No extraction result.</p>
          )}
        </section>

        <section>
          <h3>Mock pin</h3>
          {pin ? (
            <dl className="detail-list">
              <div>
                <dt>Label</dt>
                <dd>{pin.label}</dd>
              </div>
              <div>
                <dt>Address</dt>
                <dd>{pin.address}</dd>
              </div>
              <div>
                <dt>Coordinates</dt>
                <dd className="mono">
                  {pin.latitude.toFixed(6)}, {pin.longitude.toFixed(6)}
                </dd>
              </div>
            </dl>
          ) : (
            <p>No pin result.</p>
          )}
        </section>
      </div>

      <PipelineStages stages={submission.stages} />
    </div>
  );
}
