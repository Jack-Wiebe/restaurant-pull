import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SubmissionDetail } from "./SubmissionDetail";
import { makeRealSubmission } from "@/test-support/fixtures";

const originalClipboard = navigator.clipboard;

afterEach(() => {
  Object.defineProperty(navigator, "clipboard", {
    value: originalClipboard,
    configurable: true,
  });
  vi.restoreAllMocks();
});

describe("SubmissionDetail logs", () => {
  it("shows a collapsible Logs section and copies readable logs", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    });
    const submission = makeRealSubmission();
    const { container } = render(<SubmissionDetail submission={submission} />);

    expect(screen.getByRole("heading", { name: "Logs" })).toBeInTheDocument();
    expect(screen.getByText("Show readable logs")).toBeInTheDocument();
    const pre = container.querySelector(".logs-output");
    expect(pre?.textContent).toContain("Pipeline stages (10):");
    expect(pre?.textContent).toContain("1. Joe's Pizza");
    expect(pre?.textContent).toContain("Evidence: caption");

    await user.click(screen.getByRole("button", { name: "Copy logs" }));

    expect(writeText).toHaveBeenCalledTimes(1);
    const copied = writeText.mock.calls[0][0] as string;
    expect(copied).toContain("URL: https://www.instagram.com/reel/Real123/");
    expect(copied).toContain("1. Joe's Pizza");
    expect(copied).toContain("Pins (1):");
    expect(copied).toContain("10. create_pin");
    expect(screen.getByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("shows an error when clipboard copy fails", async () => {
    const user = userEvent.setup();
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: vi.fn().mockRejectedValue(new Error("Clipboard denied")) },
      configurable: true,
    });
    render(<SubmissionDetail submission={makeRealSubmission()} />);

    await user.click(screen.getByRole("button", { name: "Copy logs" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Clipboard denied");
    expect(screen.getByRole("button", { name: "Copy logs" })).toBeInTheDocument();
  });
});
