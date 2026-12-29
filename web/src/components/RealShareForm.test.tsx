import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { RealShareForm } from "./RealShareForm";

describe("RealShareForm", () => {
  it("renders URL and optional caption fallback fields", () => {
    render(<RealShareForm onSubmit={vi.fn()} submitting={false} />);
    expect(screen.getByLabelText("Instagram URL")).toBeInTheDocument();
    expect(
      screen.getByLabelText("Caption (optional manual fallback)"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Leave blank to fetch the caption automatically/),
    ).toBeInTheDocument();
  });

  it("submits a real URL without simulation and omits blank caption", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<RealShareForm onSubmit={onSubmit} submitting={false} />);

    await user.type(
      screen.getByLabelText("Instagram URL"),
      "  https://www.instagram.com/p/ABC123/  ",
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit).toHaveBeenCalledWith({
      payload: { url: "https://www.instagram.com/p/ABC123/" },
    });
  });

  it("submits a direct profile URL without simulation", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<RealShareForm onSubmit={onSubmit} submitting={false} />);

    await user.type(
      screen.getByLabelText("Instagram URL"),
      "https://www.instagram.com/lambosdeli/",
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit).toHaveBeenCalledWith({
      payload: { url: "https://www.instagram.com/lambosdeli/" },
    });
  });

  it("submits URL plus manual caption when provided", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<RealShareForm onSubmit={onSubmit} submitting={false} />);

    await user.type(
      screen.getByLabelText("Instagram URL"),
      "https://www.instagram.com/reel/XYZ/",
    );
    await user.type(
      screen.getByLabelText("Caption (optional manual fallback)"),
      "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014",
    );
    await user.click(screen.getByRole("button", { name: "Send real share" }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledTimes(1));
    expect(onSubmit).toHaveBeenCalledWith({
      payload: {
        url: "https://www.instagram.com/reel/XYZ/",
        text: "Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014",
      },
    });
  });

  it("validates missing URL locally", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<RealShareForm onSubmit={onSubmit} submitting={false} />);

    await user.click(screen.getByRole("button", { name: "Send real share" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Paste an Instagram post, reel, or profile URL.",
    );
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("disables controls while submitting", () => {
    render(<RealShareForm onSubmit={vi.fn()} submitting />);
    expect(screen.getByRole("button", { name: "Sending..." })).toBeDisabled();
    expect(screen.getByLabelText("Instagram URL")).toBeDisabled();
  });
});
