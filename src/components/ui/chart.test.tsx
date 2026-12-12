import { render, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import {
  ChartContainer,
  ChartLegendContent,
  ChartTooltipContent,
  type ChartConfig,
} from "./chart";

// jsdom has no layout, so ResponsiveContainer measures zero and renders nothing.
// Render its children directly; what is under test is the wrapper's own markup.
vi.mock("recharts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("recharts")>()),
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const config = {
  visits: { label: "Visits", color: "#2563eb" },
  sales: { label: "Sales", color: "#16a34a" },
} satisfies ChartConfig;

function inChart(ui: React.ReactNode) {
  return render(<ChartContainer config={config}>{ui as React.ReactElement}</ChartContainer>);
}

describe("chart wrappers", () => {
  it("shows the series labels, colours and values in the tooltip", () => {
    inChart(
      <ChartTooltipContent
        active
        label="January"
        payload={[
          { graphicalItemId: "visits", dataKey: "visits", name: "visits", value: 1234, color: "#2563eb", payload: { fill: "#2563eb" } },
          { graphicalItemId: "sales", dataKey: "sales", name: "sales", value: 56, color: "#16a34a", payload: { fill: "#16a34a" } },
        ]}
      />
    );
    expect(screen.getByText("January")).toBeInTheDocument();
    expect(screen.getByText("Visits")).toBeInTheDocument();
    expect(screen.getByText("Sales")).toBeInTheDocument();
    expect(screen.getByText((1234).toLocaleString())).toBeInTheDocument();
    expect(screen.getByText("56")).toBeInTheDocument();
  });

  it("renders nothing for an inactive tooltip", () => {
    inChart(
      <ChartTooltipContent
        active={false}
        label="January"
        payload={[{ graphicalItemId: "visits", dataKey: "visits", name: "visits", value: 1, color: "#2563eb" }]}
      />
    );
    expect(screen.queryByText("January")).toBeNull();
    expect(screen.queryByText("Visits")).toBeNull();
  });

  it("lists each series in the legend", () => {
    inChart(
      <ChartLegendContent
        payload={[
          { dataKey: "visits", value: "visits", color: "#2563eb", type: "square" },
          { dataKey: "sales", value: "sales", color: "#16a34a", type: "square" },
        ]}
      />
    );
    expect(screen.getByText("Visits")).toBeInTheDocument();
    expect(screen.getByText("Sales")).toBeInTheDocument();
  });

  it("defines the series colours as CSS variables for the chart", () => {
    const { container } = inChart(<div />);
    expect(container.querySelector("style")?.textContent).toContain("--color-visits: #2563eb");
  });
});
