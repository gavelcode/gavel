import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { TokensPage } from "./tokens";

function wireTokens(count: number) {
  return Array.from({ length: count }, (_, i) => ({
    id: `tok-${String(i).padStart(3, "0")}`,
    name: `token-${String(i).padStart(3, "0")}`,
    prefix: "gav_abc",
    scopes: ["read"],
    created_at: "2025-01-01T00:00:00Z",
    is_revoked: false,
    is_expired: false,
  }));
}

describe("TokensPage — pagination", () => {
  it("shows 50 tokens, then 60 and drops the button", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/me/tokens", wireTokens(60)));
    renderApp(<TokensPage />);

    await screen.findByText("token-000");
    expect(screen.getAllByRole("row")).toHaveLength(51);
    expect(screen.getByText(/showing the first 50/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(61));
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });

  it("shows the load error and not the empty message when the list fails", async () => {
    server.use(
      http.get("/api/v1/me/tokens", () => HttpResponse.json({ error: "boom" }, { status: 500 })),
    );
    renderApp(<TokensPage />);

    expect(await screen.findByText(/could not load the api tokens/i)).toBeInTheDocument();
    expect(screen.queryByText(/no api tokens yet/i)).not.toBeInTheDocument();
  });

  it("drops a revoked token from the list with two pages loaded", async () => {
    const user = userEvent.setup();
    let tokens = wireTokens(60);
    server.use(
      pagedHandler("/api/v1/me/tokens", () => tokens),
      http.delete("/api/v1/me/tokens/:id", ({ params }) => {
        tokens = tokens.filter((token) => token.id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderApp(<TokensPage />);
    await screen.findByText("token-000");
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(61));

    await user.click(screen.getAllByRole("button", { name: /^Revoke / })[0]);
    await user.click(screen.getByRole("button", { name: "Confirm" }));

    await waitFor(() => expect(screen.queryByText("token-000")).not.toBeInTheDocument());
    expect(screen.getAllByRole("row")).toHaveLength(60);
  });
});
