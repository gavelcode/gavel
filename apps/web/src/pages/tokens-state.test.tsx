import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { TokensPage } from "./tokens";

function token(id: string, name: string, extra: Record<string, unknown> = {}) {
  return {
    id, name, prefix: `gav_${id}`, scopes: ["read"], created_at: "2026-12-01T00:00:00Z",
    is_revoked: false, is_expired: false, ...extra,
  };
}

function withTokens() {
  server.use(
    http.get("/api/v1/me/tokens", () =>
      HttpResponse.json({
        items: [
          token("1", "working-one"),
          token("2", "revoked-one", { is_revoked: true }),
          token("3", "expired-one", { is_expired: true }),
        ],
        next_cursor: null,
      }),
    ),
  );
}

function rowOf(name: string) {
  return screen.getByText(name).closest("tr")!;
}

describe("Tokens — what state each one is in", () => {
  it("says working, revoked or expired for each token", async () => {
    withTokens();
    renderApp(<TokensPage />);
    await screen.findByText("working-one");
    expect(within(rowOf("working-one")).getByText("Working")).toBeInTheDocument();
    expect(within(rowOf("revoked-one")).getByText("Revoked")).toBeInTheDocument();
    expect(within(rowOf("expired-one")).getByText("Expired")).toBeInTheDocument();
  });

  it("offers no bin on a token that is dead", async () => {
    withTokens();
    renderApp(<TokensPage />);
    await screen.findByText("working-one");
    expect(within(rowOf("working-one")).getByRole("button", { name: "Revoke working-one" })).toBeInTheDocument();
    expect(within(rowOf("revoked-one")).queryByRole("button")).not.toBeInTheDocument();
    expect(within(rowOf("expired-one")).queryByRole("button")).not.toBeInTheDocument();
  });

  it("says why when revoking fails and keeps the token", async () => {
    withTokens();
    server.use(
      http.delete("/api/v1/me/tokens/:id", () =>
        HttpResponse.json({ detail: "the database is unavailable" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderApp(<TokensPage />);
    await screen.findByText("working-one");
    await user.click(screen.getByRole("button", { name: "Revoke working-one" }));
    await user.click(screen.getByRole("button", { name: "Confirm" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Could not revoke working-one: the database is unavailable");
    expect(within(rowOf("working-one")).getByText("Working")).toBeInTheDocument();
  });
});

describe("Tokens — a list that is only the memory of an earlier one", () => {
  it("says so when the refresh failed, and still shows the list", async () => {
    const { queryClient } = renderApp(<TokensPage />);
    await screen.findByText("ci-token");
    server.use(http.get("/api/v1/me/tokens", () => HttpResponse.json({ detail: "database is down" }, { status: 500 })));

    await act(() => queryClient.invalidateQueries({ queryKey: ["tokens"] }));

    expect(await screen.findByRole("alert")).toHaveTextContent("could not be refreshed");
    expect(screen.getByText("ci-token")).toBeInTheDocument();
  });
});
