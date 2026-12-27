import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { ApiClient } from "@/lib/api/client";
import type { PinMarker } from "@/lib/map/pins";
import { TestBench } from "./TestBench";
import {
  makeCaptionFixture,
  makeImageFixture,
  makeSubmission,
} from "@/test-support/fixtures";

function FakeMap({ pins }: { pins: PinMarker[] }) {
  return (
    <div data-testid="fake-map">
      {pins.map((pin) => (
        <div key={pin.id} data-testid="fake-pin">
          {pin.label} {pin.latitude},{pin.longitude}
        </div>
      ))}
    </div>
  );
}

function renderBench(api: ApiClient) {
  return render(<TestBench api={api} MapComponent={FakeMap} />);
}

function makeFakeApi(overrides: Partial<ApiClient> = {}): ApiClient {
  return {
    listFixtures: vi.fn().mockResolvedValue([makeCaptionFixture(), makeImageFixture()]),
    listSubmissions: vi.fn().mockResolvedValue([]),
    createSubmission: vi.fn().mockResolvedValue(makeSubmission(makeCaptionFixture())),
    ...overrides,
  };
}

describe("TestBench", () => {
  it("loads fixtures and shows the simulator and empty submissions state", async () => {
    const api = makeFakeApi();
    renderBench(api);

    const select = await screen.findByLabelText("Fixture scenario");
    expect(select).toHaveValue("caption-address");
    expect(screen.getByRole("option", { name: /Address in caption/ })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: /Restaurant only visible in image/ })).toBeInTheDocument();
    expect(screen.getByText("No submissions yet.")).toBeInTheDocument();
    expect(api.listFixtures).toHaveBeenCalledTimes(1);
    expect(api.listSubmissions).toHaveBeenCalledTimes(1);
  });

  it("submits a share and displays mock result and history entry", async () => {
    const user = userEvent.setup();
    const imageFixture = makeImageFixture();
    const created = makeSubmission(imageFixture, {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const api = makeFakeApi({
      createSubmission: vi.fn().mockResolvedValue(created),
    });

    renderBench(api);
    const select = await screen.findByLabelText("Fixture scenario");
    await user.selectOptions(select, "image-only");
    expect(screen.getByLabelText("Caption / shared text")).toHaveValue(
      imageFixture.payload.text,
    );

    const caption = screen.getByLabelText("Caption / shared text");
    await user.clear(caption);
    await user.type(caption, "Edited image caption");
    await user.click(screen.getByRole("button", { name: "Send share" }));

    await waitFor(() => expect(api.createSubmission).toHaveBeenCalledTimes(1));
    expect(api.createSubmission).toHaveBeenCalledWith({
      payload: {
        url: imageFixture.payload.url,
        text: "Edited image caption",
        media: imageFixture.payload.media,
      },
      simulation: {
        fixtureId: "image-only",
        evidenceProfile: ["image"],
      },
    });

    expect(await screen.findByRole("heading", { name: "Mock extraction" })).toBeInTheDocument();
    expect(screen.getByText("Mock output")).toBeInTheDocument();
    expect(screen.getAllByText("Lucali").length).toBeGreaterThan(0);
    expect(
      screen.getAllByText("575 Henry St, Brooklyn, NY 11231").length,
    ).toBeGreaterThan(0);
    expect(
      screen.getByRole("button", { name: /Lucali/ }),
    ).toBeInTheDocument();
    expect(screen.getByText("Mock pipeline stages")).toBeInTheDocument();
    expect(screen.getByText("classify_evidence")).toBeInTheDocument();
    expect(screen.getByText("1 mock pin plotted.")).toBeInTheDocument();
    const map = screen.getByTestId("fake-map");
    expect(within(map).getByText(/Lucali/)).toBeInTheDocument();
  });

  it("plots pins for resolved submissions on the map seam", async () => {
    const caption = makeCaptionFixture();
    const image = makeImageFixture();
    const first = makeSubmission(caption, {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const second = makeSubmission(image, {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const api = makeFakeApi({
      listSubmissions: vi.fn().mockResolvedValue([first, second]),
    });

    renderBench(api);

    const map = await screen.findByTestId("fake-map");
    expect(within(map).getAllByTestId("fake-pin")).toHaveLength(2);
    expect(screen.getByText("2 mock pins plotted.")).toBeInTheDocument();
  });

  it("shows submission errors returned by the API", async () => {
    const user = userEvent.setup();
    const api = makeFakeApi({
      createSubmission: vi.fn().mockRejectedValue(new Error("Pipeline exploded")),
    });

    renderBench(api);
    await screen.findByLabelText("Fixture scenario");
    await user.click(screen.getByRole("button", { name: "Send share" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Pipeline exploded");
  });

  it("shows a load error when initial API calls fail", async () => {
    const api = makeFakeApi({
      listFixtures: vi.fn().mockRejectedValue(new Error("API offline")),
    });

    renderBench(api);

    expect(await screen.findByRole("alert")).toHaveTextContent("API offline");
  });

  it("switches the displayed result when selecting a history entry", async () => {
    const user = userEvent.setup();
    const captionFixture = makeCaptionFixture();
    const imageFixture = makeImageFixture();
    const first = makeSubmission(captionFixture, {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const second = makeSubmission(imageFixture, {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const api = makeFakeApi({
      listSubmissions: vi.fn().mockResolvedValue([first, second]),
    });

    renderBench(api);
    await screen.findByLabelText("Fixture scenario");
    expect(
      screen.getAllByText("7 Carmine St, New York, NY 10014").length,
    ).toBeGreaterThan(0);

    await user.click(screen.getByRole("button", { name: /Lucali/ }));
    expect(
      screen.getAllByText("575 Henry St, Brooklyn, NY 11231").length,
    ).toBeGreaterThan(0);
  });
});
