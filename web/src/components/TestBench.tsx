"use client";

import { useEffect, useState, type ComponentType } from "react";
import {
  ApiError,
  defaultApiClient,
  type ApiClient,
  type CreateSubmissionRequest,
  type Fixture,
  type Submission,
} from "@/lib/api/client";
import { pinsFromSubmissions } from "@/lib/map/pins";
import { MapPanel, type MapComponentProps } from "./MapPanel";
import { RealShareForm } from "./RealShareForm";
import { SimulatorForm } from "./SimulatorForm";
import { SubmissionDetail } from "./SubmissionDetail";

interface TestBenchProps {
  api?: ApiClient;
  MapComponent?: ComponentType<MapComponentProps>;
}

type BenchMode = "fixture" | "real";

export function TestBench({
  api = defaultApiClient,
  MapComponent = MapPanel,
}: TestBenchProps) {
  const [fixtures, setFixtures] = useState<Fixture[]>([]);
  const [submissions, setSubmissions] = useState<Submission[]>([]);
  const [selectedFixtureId, setSelectedFixtureId] = useState<string>("");
  const [currentSubmission, setCurrentSubmission] = useState<Submission | null>(null);
  const [mode, setMode] = useState<BenchMode>("fixture");
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [captionFetchFailed, setCaptionFetchFailed] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [clearError, setClearError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;

    async function load() {
      try {
        const [fixtureList, submissionList] = await Promise.all([
          api.listFixtures(),
          api.listSubmissions(),
        ]);
        if (cancelled) return;
        setFixtures(fixtureList);
        setSubmissions(submissionList);
        setSelectedFixtureId((current) => current || fixtureList[0]?.id || "");
        setCurrentSubmission(submissionList[0] ?? null);
        setLoadError(null);
      } catch (error) {
        if (cancelled) return;
        setLoadError(
          error instanceof Error ? error.message : "Unable to load test bench data.",
        );
      } finally {
        if (!cancelled) setLoading(false);
      }
    }

    void load();
    return () => {
      cancelled = true;
    };
  }, [api]);

  function switchMode(nextMode: BenchMode) {
    setMode(nextMode);
    setSubmitError(null);
    setCaptionFetchFailed(false);
  }

  const selectedFixture = fixtures.find((fixture) => fixture.id === selectedFixtureId);
  const pins = pinsFromSubmissions(submissions);

  async function handleClearSubmissions() {
    if (
      !window.confirm(
        "Clear all stored submissions and pins? This removes the local history and map pins.",
      )
    ) {
      return;
    }
    setClearing(true);
    setClearError(null);
    try {
      await api.clearSubmissions();
      setSubmissions([]);
      setCurrentSubmission(null);
    } catch (error) {
      setClearError(
        error instanceof Error ? error.message : "Unable to clear stored pins.",
      );
    } finally {
      setClearing(false);
    }
  }

  async function handleSubmit(request: CreateSubmissionRequest) {
    setSubmitting(true);
    setSubmitError(null);
    setCaptionFetchFailed(false);
    try {
      const created = await api.createSubmission(request);
      setCurrentSubmission(created);
      setSubmissions((current) => [created, ...current]);
    } catch (error) {
      if (error instanceof ApiError) {
        setSubmitError(error.message);
        setCaptionFetchFailed(error.code === "caption_fetch_failed");
      } else {
        setSubmitError(
          error instanceof Error ? error.message : "Unable to submit share.",
        );
      }
    } finally {
      setSubmitting(false);
    }
  }

  if (loading) {
    return <p className="status-message">Loading fixtures and submissions…</p>;
  }

  if (loadError) {
    return (
      <p className="error status-message" role="alert">
        {loadError}
      </p>
    );
  }

  if (!selectedFixture) {
    return (
      <p className="error status-message" role="alert">
        No fixtures were returned by the API.
      </p>
    );
  }

  return (
    <div className="test-bench">
      <header className="page-header">
        <p className="eyebrow">Local share-flow test bench</p>
        <h1>Restaurant Pull</h1>
        <p className="subtitle">
          Simulate fixture-backed shares or submit a real public Instagram post,
          reel, or profile URL for caption/profile extraction,
          linked-profile/website location fallbacks, and OpenStreetMap
          geocoding. Fixture outputs remain mock data; Real Share outputs are
          labeled by provenance.
        </p>
      </header>

      <div className="mode-switch" role="group" aria-label="Share mode">
        <button
          type="button"
          className={mode === "fixture" ? "mode-button active" : "mode-button"}
          aria-pressed={mode === "fixture"}
          onClick={() => switchMode("fixture")}
        >
          Fixture simulator
        </button>
        <button
          type="button"
          className={mode === "real" ? "mode-button active" : "mode-button"}
          aria-pressed={mode === "real"}
          onClick={() => switchMode("real")}
        >
          Real Share
        </button>
      </div>

      <div className="bench-grid">
        <section aria-labelledby="simulator-heading">
          <h2 id="simulator-heading" className="section-heading">
            {mode === "fixture" ? "Send a simulated share" : "Send a real share"}
          </h2>
          {mode === "fixture" ? (
            <SimulatorForm
              key={selectedFixture.id}
              fixtures={fixtures}
              fixture={selectedFixture}
              onSelectFixture={setSelectedFixtureId}
              onSubmit={handleSubmit}
              submitting={submitting}
            />
          ) : (
            <RealShareForm onSubmit={handleSubmit} submitting={submitting} />
          )}
          {submitError ? (
            <div className="error" role="alert">
              <p>{submitError}</p>
              {captionFetchFailed ? (
                <p className="error-hint">
                  Caption fetch failed. Paste the caption manually in the
                  Caption field and send again.
                </p>
              ) : null}
            </div>
          ) : null}
        </section>

        <section className="results-column" aria-label="Results">
          <SubmissionDetail submission={currentSubmission} />

          <div className="card map-card">
            <div className="card-heading">
              <h2>Pins map</h2>
              <span className="hint">
                {pins.length === 0
                  ? "No pins yet."
                  : `${pins.length} pin${pins.length === 1 ? "" : "s"} plotted.`}
              </span>
            </div>
            <p className="hint">
              Free OpenStreetMap tiles. Marker coordinates come from mock
              fixtures or real Nominatim geocoding depending on submission
              provenance.
            </p>
            <MapComponent pins={pins} />
          </div>

          <div className="card">
            <div className="card-heading">
              <h2>Submissions</h2>
              <button
                type="button"
                className="clear-button"
                onClick={handleClearSubmissions}
                disabled={clearing || submissions.length === 0}
              >
                {clearing ? "Clearing…" : "Clear stored pins"}
              </button>
            </div>
            {clearError ? (
              <p className="error" role="alert">
                {clearError}
              </p>
            ) : null}
            {submissions.length === 0 ? (
              <p className="hint">No submissions yet.</p>
            ) : (
              <ul className="submission-list">
                {submissions.map((submission) => (
                  <li key={submission.id}>
                    <button
                      type="button"
                      className={
                        submission.id === currentSubmission?.id
                          ? "submission-button selected"
                          : "submission-button"
                      }
                      onClick={() => setCurrentSubmission(submission)}
                    >
                      <span>
                        {submission.extractions[0]?.restaurantName ?? "Unresolved"}
                        {submission.extractions.length > 1
                          ? ` +${submission.extractions.length - 1}`
                          : ""}
                      </span>
                      <span className="submission-meta">
                        {submission.mode} · {submission.status} ·{" "}
                        {submission.extractions.length} restaurant
                        {submission.extractions.length === 1 ? "" : "s"} ·{" "}
                        {submission.evidenceProfile.join(", ")}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
