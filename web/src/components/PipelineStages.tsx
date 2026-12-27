"use client";

import type { PipelineStage } from "@/lib/api/client";

interface PipelineStagesProps {
  stages: PipelineStage[];
}

export function PipelineStages({ stages }: PipelineStagesProps) {
  return (
    <section className="pipeline-section" aria-label="Pipeline stages">
      <h3>Pipeline stages</h3>
      {stages.length === 0 ? (
        <p className="hint">No stages recorded.</p>
      ) : (
        <ol className="stage-list">
          {stages.map((stage, index) => (
            <li key={stage.name} className="stage-item">
              <span className="stage-index" aria-hidden="true">
                {index + 1}
              </span>
              <div>
                <div className="stage-heading">
                  <span className="stage-name">{stage.name}</span>
                  <span className="stage-badges">
                    <span className={`source-badge source-${stage.source}`}>
                      {stage.source}
                    </span>
                    <span className={`stage-status stage-status-${stage.status}`}>
                      {stage.status}
                    </span>
                  </span>
                </div>
                <p className="stage-summary">{stage.summary}</p>
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
