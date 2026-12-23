import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LoadMore } from "./load-more";

describe("LoadMore", () => {
  it("renders nothing when there is no more", () => {
    const { container } = render(<LoadMore shown={5} hasMore={false} onLoadMore={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("says how many are shown and loads more on click", async () => {
    const onLoadMore = vi.fn();
    render(<LoadMore shown={50} hasMore onLoadMore={onLoadMore} />);
    expect(screen.getByText("Showing the first 50")).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "Load more" }));
    expect(onLoadMore).toHaveBeenCalledTimes(1);
  });

  it("disables the button while loading", () => {
    render(<LoadMore shown={50} hasMore isLoading onLoadMore={() => {}} />);
    expect(screen.getByRole("button", { name: "Load more" })).toBeDisabled();
  });

  it("tells the user it failed and keeps the button usable", () => {
    render(<LoadMore shown={50} hasMore failed onLoadMore={() => {}} />);
    expect(screen.getByRole("alert")).toHaveTextContent(/could not load more/i);
    expect(screen.getByRole("button", { name: "Load more" })).toBeEnabled();
  });
});
