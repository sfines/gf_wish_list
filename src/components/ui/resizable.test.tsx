import { render } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import {
  ResizableHandle,
  ResizablePanel,
  ResizablePanelGroup,
} from "./resizable";

function layout(orientation: "horizontal" | "vertical") {
  return render(
    <ResizablePanelGroup orientation={orientation}>
      <ResizablePanel defaultSize={50}>One</ResizablePanel>
      <ResizableHandle withHandle />
      <ResizablePanel defaultSize={50}>Two</ResizablePanel>
    </ResizablePanelGroup>
  );
}

describe("resizable wrappers", () => {
  it("renders a group, two panels and a separator", () => {
    const { container } = layout("horizontal");
    expect(container.querySelector("[data-group]")).not.toBeNull();
    expect(container.querySelectorAll("[data-panel]")).toHaveLength(2);
    expect(container.querySelectorAll("[role=separator]")).toHaveLength(1);
    expect(container.textContent).toContain("One");
    expect(container.textContent).toContain("Two");
  });

  it("lays a group out as a row or a column according to its orientation", () => {
    const row = layout("horizontal").container.querySelector("[data-group]") as HTMLElement;
    const col = layout("vertical").container.querySelector("[data-group]") as HTMLElement;
    expect(row.style.flexFlow).toBe("row");
    expect(col.style.flexFlow).toBe("column");
  });

  // The wrapper styles key off these attributes to lay the group out as a row or
  // a column and to turn the handle into a horizontal or vertical line.
  it("exposes the orientation attributes its styles rely on", () => {
    const row = layout("horizontal").container;
    const col = layout("vertical").container;
    expect(row.querySelector("[role=separator]")?.getAttribute("aria-orientation")).toBe("vertical");
    expect(col.querySelector("[role=separator]")?.getAttribute("aria-orientation")).toBe("horizontal");
  });
});
