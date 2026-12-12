import { render, screen, fireEvent } from "@testing-library/react";
import { vi, describe, it, expect } from "vitest";
import { WishlistItemDialog } from "./WishlistItemDialog";

vi.mock("../utils/fetchOgImage", () => ({
  fetchOgImage: vi.fn().mockResolvedValue([]),
}));

const saved = {
  url: "https://example.com/p",
  title: "Initial Item",
  description: "Saved description",
  image_url: "",
  image_urls: [] as string[],
};

function dialog(open: boolean, initialData = { ...saved }) {
  return (
    <WishlistItemDialog
      open={open}
      onOpenChange={() => {}}
      mode="edit"
      initialData={initialData}
      onSubmit={vi.fn()}
    />
  );
}

describe("WishlistItemDialog form state", () => {
  it("starts from the saved item when it opens", async () => {
    render(dialog(true));
    expect(await screen.findByLabelText("Title")).toHaveValue("Initial Item");
    expect(screen.getByLabelText("Description")).toHaveValue("Saved description");
  });

  // The parent builds a new initialData object on every render. Any re-render
  // while the dialog is open (an auth event when the tab regains focus, a toast,
  // a state change elsewhere) used to reset the form to the saved values and
  // throw away what the user had typed.
  it("keeps what the user typed when the parent re-renders with an equal initialData", async () => {
    const { rerender } = render(dialog(true));
    fireEvent.change(await screen.findByLabelText("Title"), {
      target: { value: "Typed by the user" },
    });
    fireEvent.change(screen.getByLabelText("Description"), {
      target: { value: "Typed description" },
    });

    rerender(dialog(true, { ...saved })); // equal content, new object

    expect(screen.getByLabelText("Title")).toHaveValue("Typed by the user");
    expect(screen.getByLabelText("Description")).toHaveValue("Typed description");
  });

  it("starts again from the saved item when it is reopened", async () => {
    const { rerender } = render(dialog(true));
    fireEvent.change(await screen.findByLabelText("Title"), {
      target: { value: "Abandoned edit" },
    });

    rerender(dialog(false));
    rerender(dialog(true));

    expect(await screen.findByLabelText("Title")).toHaveValue("Initial Item");
  });
});
