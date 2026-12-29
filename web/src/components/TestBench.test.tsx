import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, type ApiClient } from "@/lib/api/client";
import type { PinMarker } from "@/lib/map/pins";
import { TestBench } from "./TestBench";
import {
  makeCaptionFixture,
  makeImageFixture,
  makeMultiFixture,
  makeRealSubmission,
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
    clearSubmissions: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
});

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
    expect(screen.getByRole("heading", { name: "Pipeline stages" })).toBeInTheDocument();
    expect(screen.getByText("classify_evidence")).toBeInTheDocument();
    expect(screen.getByText("1 pin plotted.")).toBeInTheDocument();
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
    expect(screen.getByText("2 pins plotted.")).toBeInTheDocument();
  });

  it("switches to Real Share mode and submits a real URL without simulation", async () => {
    const user = userEvent.setup();
    const real = makeRealSubmission();
    const api = makeFakeApi({
      createSubmission: vi.fn().mockResolvedValue(real),
    });

    renderBench(api);
    await screen.findByLabelText("Fixture scenario");
    await user.click(screen.getByRole("button", { name: "Real Share" }));
    expect(screen.getByLabelText("Instagram URL")).toBeInTheDocument();
    expect(
      screen.queryByLabelText("Fixture scenario"),
    ).not.toBeInTheDocument();

    await user.type(
      screen.getByLabelText("Instagram URL"),
      "https://www.instagram.com/reel/Real123/",
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    await waitFor(() => expect(api.createSubmission).toHaveBeenCalledTimes(1));
    expect(api.createSubmission).toHaveBeenCalledWith({
      payload: { url: "https://www.instagram.com/reel/Real123/" },
    });

    expect(await screen.findByText("Real output")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Real extraction" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Real pin" })).toBeInTheDocument();
    expect(screen.getByText("Fetched caption from Instagram embed")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Initial classifier found 1 restaurant candidate(s): Joe's Pizza; evidence profile: caption",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("fetch_profile")).toBeInTheDocument();
    expect(
      screen.getAllByText(/Lunch at Joe's Pizza, 7 Carmine St/).length,
    ).toBeGreaterThan(0);
    expect(screen.getByText("1 pin plotted.")).toBeInTheDocument();
    const map = screen.getByTestId("fake-map");
    expect(within(map).getByText(/Joe's Pizza/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Joe's Pizza/ })).toBeInTheDocument();
  });

  it("shows caption fetch failure and retries with a manual caption", async () => {
    const user = userEvent.setup();
    const manualCaption =
      "Dinner at Pai Northern Thai Kitchen, 18 Duncan St, Toronto, ON M5H 3G8";
    const real = makeRealSubmission({
      payload: {
        url: "https://www.instagram.com/p/Manual1/",
        text: manualCaption,
      },
      extractions: [
        {
          restaurantName: "Pai Northern Thai Kitchen",
          address: "18 Duncan St, Toronto, ON M5H 3G8",
          evidenceTypeUsed: "caption",
          source: "real",
        },
      ],
      pins: [
        {
          label: "Pai Northern Thai Kitchen",
          address: "18 Duncan St, Toronto, ON M5H 3G8",
          latitude: 43.65,
          longitude: -79.38,
        },
      ],
    });
    const createSubmission = vi
      .fn()
      .mockRejectedValueOnce(
        new ApiError(
          "could not fetch caption from Instagram; paste the caption manually and try again",
          502,
          "caption_fetch_failed",
        ),
      )
      .mockResolvedValueOnce(real);
    const api = makeFakeApi({ createSubmission });

    renderBench(api);
    await screen.findByLabelText("Fixture scenario");
    await user.click(screen.getByRole("button", { name: "Real Share" }));
    await user.type(
      screen.getByLabelText("Instagram URL"),
      "https://www.instagram.com/p/Manual1/",
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("could not fetch caption from Instagram");
    expect(alert).toHaveTextContent("Paste the caption manually");

    await user.type(
      screen.getByLabelText("Caption (optional manual fallback)"),
      manualCaption,
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    await waitFor(() => expect(createSubmission).toHaveBeenCalledTimes(2));
    expect(createSubmission).toHaveBeenNthCalledWith(1, {
      payload: { url: "https://www.instagram.com/p/Manual1/" },
    });
    expect(createSubmission).toHaveBeenNthCalledWith(2, {
      payload: {
        url: "https://www.instagram.com/p/Manual1/",
        text: manualCaption,
      },
    });
    expect(await screen.findByText("Real output")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows multiple extraction cards and multiple map pins for multi fixtures", async () => {
    const user = userEvent.setup();
    const multiFixture = makeMultiFixture();
    const created = makeSubmission(multiFixture, {
      id: "55555555-5555-4555-8555-555555555555",
    });
    const api = makeFakeApi({
      listFixtures: vi.fn().mockResolvedValue([multiFixture]),
      createSubmission: vi.fn().mockResolvedValue(created),
    });

    renderBench(api);
    await screen.findByLabelText("Fixture scenario");
    await user.click(screen.getByRole("button", { name: "Send share" }));

    await waitFor(() => expect(api.createSubmission).toHaveBeenCalledTimes(1));
    expect(
      await screen.findByRole("heading", { name: "Mock extractions" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Mock pins" })).toBeInTheDocument();
    expect(screen.getByText("2 pins plotted.")).toBeInTheDocument();
    expect(screen.getAllByText("Joe's Pizza").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Via Carota").length).toBeGreaterThan(0);
    const map = screen.getByTestId("fake-map");
    expect(within(map).getAllByTestId("fake-pin")).toHaveLength(2);
    const historyButton = screen.getByRole("button", { name: /Joe's Pizza \+1/ });
    expect(historyButton).toHaveTextContent("2 restaurants");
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

  it("clears stored submissions, pins, and latest result after confirmation", async () => {
    const user = userEvent.setup();
    const caption = makeCaptionFixture();
    const image = makeImageFixture();
    const first = makeSubmission(caption, {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const second = makeSubmission(image, {
      id: "22222222-2222-4222-8222-222222222222",
    });
    const clearSubmissions = vi.fn().mockResolvedValue(undefined);
    const api = makeFakeApi({
      listSubmissions: vi.fn().mockResolvedValue([first, second]),
      clearSubmissions,
    });
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(true);

    renderBench(api);
    await screen.findByTestId("fake-map");
    expect(screen.getAllByTestId("fake-pin")).toHaveLength(2);
    expect(screen.getByText("2 pins plotted.")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Clear stored pins" }));

    await waitFor(() => expect(clearSubmissions).toHaveBeenCalledTimes(1));
    expect(confirmSpy).toHaveBeenCalledWith(
      "Clear all stored submissions and pins? This removes the local history and map pins.",
    );
    expect(screen.getByText("No submissions yet.")).toBeInTheDocument();
    expect(screen.getByText("No pins yet.")).toBeInTheDocument();
    expect(screen.queryAllByTestId("fake-pin")).toHaveLength(0);
    expect(
      screen.getByText("Submit a fixture share to see the captured payload and mock result."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Clear stored pins" })).toBeDisabled();
  });

  it("does not clear submissions when confirmation is cancelled", async () => {
    const user = userEvent.setup();
    const first = makeSubmission(makeCaptionFixture(), {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const clearSubmissions = vi.fn().mockResolvedValue(undefined);
    const api = makeFakeApi({
      listSubmissions: vi.fn().mockResolvedValue([first]),
      clearSubmissions,
    });
    vi.spyOn(window, "confirm").mockReturnValue(false);

    renderBench(api);
    await screen.findByTestId("fake-map");
    await user.click(screen.getByRole("button", { name: "Clear stored pins" }));

    expect(clearSubmissions).not.toHaveBeenCalled();
    expect(screen.getAllByTestId("fake-pin")).toHaveLength(1);
    expect(screen.getByRole("button", { name: /Joe's Pizza/ })).toBeInTheDocument();
  });

  it("shows an error and keeps stored data when clearing fails", async () => {
    const user = userEvent.setup();
    const first = makeSubmission(makeCaptionFixture(), {
      id: "11111111-1111-4111-8111-111111111111",
    });
    const api = makeFakeApi({
      listSubmissions: vi.fn().mockResolvedValue([first]),
      clearSubmissions: vi.fn().mockRejectedValue(new Error("Clear failed")),
    });
    vi.spyOn(window, "confirm").mockReturnValue(true);

    renderBench(api);
    await screen.findByTestId("fake-map");
    await user.click(screen.getByRole("button", { name: "Clear stored pins" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Clear failed");
    expect(screen.getAllByTestId("fake-pin")).toHaveLength(1);
    expect(screen.getByRole("button", { name: /Joe's Pizza/ })).toBeInTheDocument();
  });
});
