import { render, screen, fireEvent } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { Calendar } from "./calendar";

const january = new Date(2026, 0, 1);

describe("Calendar wrapper", () => {
  it("renders the month grid with its days", () => {
    render(<Calendar mode="single" defaultMonth={january} />);
    expect(screen.getByRole("grid")).toBeInTheDocument();
    expect(screen.getByText(/January 2026/)).toBeInTheDocument();
    expect(screen.getByRole("gridcell", { name: "15" })).toBeInTheDocument();
  });

  it("styles the selected day", () => {
    render(<Calendar mode="single" defaultMonth={january} selected={new Date(2026, 0, 15)} />);
    const cell = screen.getByRole("gridcell", { name: "15" });
    expect(cell).toHaveAttribute("aria-selected", "true");
    expect(cell.className).toContain("bg-primary");
  });

  it("navigates with the previous and next buttons, which show lucide chevrons", () => {
    const { container } = render(<Calendar mode="single" defaultMonth={january} />);
    const next = screen.getByRole("button", { name: /next month/i });
    const prev = screen.getByRole("button", { name: /previous month/i });
    expect(next.querySelector("svg.lucide-chevron-right")).not.toBeNull();
    expect(prev.querySelector("svg.lucide-chevron-left")).not.toBeNull();
    expect(container.querySelector("svg.size-4")).not.toBeNull();

    fireEvent.click(next);
    expect(screen.getByText(/February 2026/)).toBeInTheDocument();
    fireEvent.click(prev);
    fireEvent.click(prev);
    expect(screen.getByText(/December 2025/)).toBeInTheDocument();
  });

  it("marks the days of a range", () => {
    render(
      <Calendar
        mode="range"
        defaultMonth={january}
        selected={{ from: new Date(2026, 0, 10), to: new Date(2026, 0, 12) }}
      />
    );
    for (const d of ["10", "11", "12"]) {
      expect(screen.getByRole("gridcell", { name: d })).toHaveAttribute("aria-selected", "true");
    }
    expect(screen.getByRole("gridcell", { name: "13" })).not.toHaveAttribute("aria-selected", "true");
  });
});
