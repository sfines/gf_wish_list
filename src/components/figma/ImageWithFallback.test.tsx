import { render, screen, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi, afterEach } from "vitest";
import { ImageWithFallback } from "./ImageWithFallback";

const SIZE = { width: "100px", height: "100px", minWidth: "100px", minHeight: "100px" };

describe("ImageWithFallback", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("shows the placeholder and no image when there is no src", () => {
    render(<ImageWithFallback alt="Socks" />);

    expect(screen.getByText("No Image")).toBeInTheDocument();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("renders the image with its alt text when src is present", () => {
    render(<ImageWithFallback src="https://example.com/a.jpg" alt="Socks" />);

    const img = screen.getByAltText("Socks");
    expect(img).toHaveAttribute("src", "https://example.com/a.jpg");
    expect(screen.queryByText("No Image")).toBeNull();
  });

  it("swaps a failed image for the placeholder and logs the failure", () => {
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
    render(<ImageWithFallback src="https://example.com/broken.jpg" alt="Socks" />);

    fireEvent.error(screen.getByAltText("Socks"));

    expect(screen.queryByAltText("Socks")).toBeNull();
    expect(screen.getByText("No Image")).toBeInTheDocument();
    expect(consoleError).toHaveBeenCalledWith(
      "Failed to load image:",
      "https://example.com/broken.jpg",
    );
  });

  it("clears the error and retries when src changes", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { rerender } = render(
      <ImageWithFallback src="https://example.com/broken.jpg" alt="Socks" />,
    );
    fireEvent.error(screen.getByAltText("Socks"));
    expect(screen.getByText("No Image")).toBeInTheDocument();

    rerender(<ImageWithFallback src="https://example.com/fixed.jpg" alt="Socks" />);

    expect(screen.getByAltText("Socks")).toHaveAttribute("src", "https://example.com/fixed.jpg");
    expect(screen.queryByText("No Image")).toBeNull();
  });

  it("gives the placeholder the caller's size so the layout does not shift", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { rerender } = render(
      <ImageWithFallback src="https://example.com/a.jpg" alt="Socks" style={SIZE} className="rounded-md" />,
    );
    const img = screen.getByAltText("Socks");
    const imageSize = { width: img.style.width, height: img.style.height };

    fireEvent.error(img);
    const afterError = screen.getByText("No Image").closest("div")!;
    expect({ width: afterError.style.width, height: afterError.style.height }).toEqual(imageSize);
    expect(afterError).toHaveClass("rounded-md");

    rerender(<ImageWithFallback alt="Socks" style={SIZE} className="rounded-md" />);
    const missing = screen.getByText("No Image").closest("div")!;
    expect({ width: missing.style.width, height: missing.style.height }).toEqual(imageSize);
  });

  it("fills its container when the caller sets no size", () => {
    render(<ImageWithFallback alt="Option 1" className="h-full w-full object-contain" />);

    const placeholder = screen.getByText("No Image").closest("div")!;
    expect(placeholder).toHaveClass("h-full", "w-full");
    expect(placeholder.style.width).toBe("");
  });
});
