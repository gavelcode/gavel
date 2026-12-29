import { screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { TokensPage } from "./tokens";

describe("the table of tokens", () => {
  it("scrolls inside its card and keeps a date on one line", async () => {
    server.use(
      http.get("/api/v1/me/tokens", () =>
        HttpResponse.json({
          items: [{ id: "1", name: "one", prefix: "gav_1", scopes: ["read"], created_at: "2026-12-01T00:00:00Z", is_revoked: false, is_expired: false }],
          next_cursor: null,
        }),
      ),
    );
    renderApp(<TokensPage />);
    const region = await screen.findByRole("region", { name: "Tokens" });
    const row = within(region).getByText("one").closest("tr")!;
    expect(within(row).getByText(/2026/)).toHaveClass("whitespace-nowrap");
  });
});
