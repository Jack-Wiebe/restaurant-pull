import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { PipelineStage } from "@/lib/api/client";
import { PipelineStages } from "./PipelineStages";

const stages: PipelineStage[] = [
  { name: "capture", status: "succeeded", source: "mock", summary: "Captured payload types: url, text" },
  { name: "classify_evidence", status: "succeeded", source: "mock", summary: "Mock evidence profile: caption" },
  { name: "extract_candidate", status: "succeeded", source: "mock", summary: "Mock extraction: Joe's Pizza" },
  { name: "resolve_restaurant", status: "succeeded", source: "mock", summary: "Mock resolution: 7 Carmine St" },
  { name: "geocode", status: "succeeded", source: "mock", summary: "Mock coordinates: 40.73, -74.00" },
  { name: "create_pin", status: "succeeded", source: "mock", summary: "Mock pin created: Joe's Pizza" },
];

describe("PipelineStages", () => {
  it("renders each stage in order with source, status, and summary", () => {
    render(<PipelineStages stages={stages} />);

    expect(
      screen.getByRole("heading", { name: "Pipeline stages" }),
    ).toBeInTheDocument();
    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(6);
    stages.forEach((stage, index) => {
      expect(items[index]).toHaveTextContent(stage.name);
      expect(items[index]).toHaveTextContent(stage.source);
      expect(items[index]).toHaveTextContent(stage.status);
      expect(items[index]).toHaveTextContent(stage.summary);
    });
  });

  it("renders real provenance badges on real stages", () => {
    render(
      <PipelineStages
        stages={[
          {
            name: "fetch_caption",
            status: "succeeded",
            source: "real",
            summary: "Fetched caption from Instagram embed",
          },
        ]}
      />,
    );
    const item = screen.getByRole("listitem");
    expect(item).toHaveTextContent("fetch_caption");
    expect(item).toHaveTextContent("real");
    expect(item).toHaveTextContent("succeeded");
  });

  it("shows an empty note when there are no stages", () => {
    render(<PipelineStages stages={[]} />);
    expect(screen.getByText("No stages recorded.")).toBeInTheDocument();
  });
});
