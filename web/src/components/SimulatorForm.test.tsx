import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { Fixture } from "@/lib/api/client";
import { SimulatorForm } from "./SimulatorForm";
import { makeCaptionFixture, makeImageFixture } from "@/test-support/fixtures";

function renderForm(fixture: Fixture, onSubmit = vi.fn()) {
  const fixtures = [fixture];
  render(
    <SimulatorForm
      fixtures={fixtures}
      fixture={fixture}
      onSelectFixture={vi.fn()}
      onSubmit={onSubmit}
      submitting={false}
    />,
  );
  return onSubmit;
}

describe("SimulatorForm", () => {
  it("renders the selected fixture payload, media, and evidence profile", () => {
    const fixture = makeImageFixture();
    renderForm(fixture);

    expect(screen.getByLabelText("Shared URL")).toHaveValue(fixture.payload.url);
    expect(screen.getByLabelText("Caption / shared text")).toHaveValue(
      fixture.payload.text,
    );
    expect(screen.getByRole("checkbox", { name: "image" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "caption" })).not.toBeChecked();
    expect(screen.getByRole("checkbox", { name: "name_city_search" })).toBeInTheDocument();
    const image = screen.getByRole("img", { name: "Fixture storefront image" });
    expect(image).toHaveAttribute(
      "src",
      "/api/v1/fixtures/image-only/media/storefront.png",
    );
  });

  it("submits edited payload and selected evidence profile", async () => {
    const user = userEvent.setup();
    const fixture = makeCaptionFixture();
    const onSubmit = renderForm(fixture);

    const caption = screen.getByLabelText("Caption / shared text");
    await user.clear(caption);
    await user.type(caption, "Dinner at Via Carota");
    await user.click(screen.getByRole("checkbox", { name: "caption" }));
    await user.click(screen.getByRole("checkbox", { name: "linked_profile" }));
    await user.click(screen.getByRole("button", { name: "Send share" }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit).toHaveBeenCalledWith({
      payload: {
        url: fixture.payload.url,
        text: "Dinner at Via Carota",
      },
      simulation: {
        fixtureId: "caption-address",
        evidenceProfile: ["linked_profile"],
      },
    });
  });

  it("validates empty payload content and empty evidence profile", async () => {
    const user = userEvent.setup();
    const fixture = makeCaptionFixture();
    const onSubmit = renderForm(fixture);

    await user.clear(screen.getByLabelText("Shared URL"));
    await user.clear(screen.getByLabelText("Caption / shared text"));
    await user.click(screen.getByRole("button", { name: "Send share" }));

    expect(screen.getByRole("alert")).toHaveTextContent("Add a URL or caption to share.");
    expect(onSubmit).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText("Shared URL"), "https://instagram.com/p/x");
    await user.click(screen.getByRole("checkbox", { name: "caption" }));
    await user.click(screen.getByRole("button", { name: "Send share" }));

    expect(screen.getByRole("alert")).toHaveTextContent("Select at least one evidence type.");
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("allows media-only fixtures without URL or text", async () => {
    const user = userEvent.setup();
    const fixture = makeImageFixture();
    const onSubmit = renderForm(fixture);

    await user.clear(screen.getByLabelText("Shared URL"));
    await user.clear(screen.getByLabelText("Caption / shared text"));
    await user.click(screen.getByRole("button", { name: "Send share" }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit).toHaveBeenCalledWith({
      payload: {
        media: fixture.payload.media,
      },
      simulation: {
        fixtureId: "image-only",
        evidenceProfile: ["image"],
      },
    });
  });

  it("disables controls while submitting", () => {
    const fixture = makeCaptionFixture();
    render(
      <SimulatorForm
        fixtures={[fixture]}
        fixture={fixture}
        onSelectFixture={vi.fn()}
        onSubmit={vi.fn()}
        submitting
      />,
    );

    expect(screen.getByRole("button", { name: "Sending..." })).toBeDisabled();
    expect(screen.getByLabelText("Shared URL")).toBeDisabled();
  });
});
