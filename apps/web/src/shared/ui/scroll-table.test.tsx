import { render, screen } from "@testing-library/react";
import { ScrollTable } from "./scroll-table";

describe("ScrollTable", () => {
  it("scrolls inside its card, reachable with the keyboard and named for what it holds", () => {
    render(
      <ScrollTable label="People">
        <tbody>
          <tr>
            <td>x</td>
          </tr>
        </tbody>
      </ScrollTable>,
    );
    const region = screen.getByRole("region", { name: "People" });
    expect(region).toHaveAttribute("tabindex", "0");
    expect(region).toHaveClass("overflow-x-auto");
    expect(region).toContainElement(screen.getByRole("table"));
  });
});
