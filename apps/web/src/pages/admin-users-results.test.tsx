import { screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { AdminUsersPage } from "./admin-users";

const person = (id: string, email: string, name: string, active = true) => ({
  id, email, display_name: name, role: "viewer", is_active: active, created_at: "2025-04-02T10:00:00Z",
});
const ana = person("11111111-1111-1111-1111-111111111111", "ana@example.com", "Ana Admin");
const ben = person("22222222-2222-2222-2222-222222222222", "ben@example.com", "Ben Viewer");
const cora = person("33333333-3333-3333-3333-333333333333", "cora@example.com", "Cora Gone", false);

const rowOf = (email: string) => screen.getByRole("row", { name: new RegExp(email) });
const rowAbove = (element: HTMLElement) => element.closest("tr")!.previousElementSibling;

function working(count: number) {
  return Array.from({ length: count }, (_, index) => ({
    id: `00000000-0000-0000-0000-${String(index).padStart(12, "0")}`, name: `t${index}`, prefix: "gav_abc",
    scopes: ["read"], created_at: "2025-01-01T00:00:00Z", is_revoked: false, is_expired: false,
  }));
}

beforeEach(() => {
  server.use(
    pagedHandler("/api/v1/admin/users", [ana, ben, cora]),
    http.get("/api/v1/admin/users/:id/tokens", () => HttpResponse.json({ items: working(2), next_cursor: null })),
    http.post("/api/v1/admin/users/:id/password", () => new HttpResponse(null, { status: 204 })),
    http.delete("/api/v1/admin/users/:id/tokens", () => HttpResponse.json({ revoked: 2 })),
  );
});

async function giveTemporaryPassword(email: string, first: string) {
  const user = userEvent.setup();
  await user.click(within(rowOf(email)).getByRole("button", { name: new RegExp(`temporary password for ${first}`, "i") }));
  const generated = (screen.getByLabelText(/temporary password$/i) as HTMLInputElement).value;
  await user.click(screen.getByRole("button", { name: /confirm/i }));
  return { user, generated };
}

describe("AdminUsersPage — what an action leaves, next to the person it is of", () => {
  it("shows the temporary password under the row of the person", async () => {
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    const { generated } = await giveTemporaryPassword("ben@example.com", "ben");

    const shown = await screen.findByText(generated);
    expect(rowAbove(shown)).toBe(rowOf("ben@example.com"));
  });

  it("does not lose it when another action begins on somebody else", async () => {
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");
    const { user, generated } = await giveTemporaryPassword("ben@example.com", "ben");
    await screen.findByText(generated);

    await user.click(within(rowOf("ana@example.com")).getByRole("button", { name: /revoke tokens of ana/i }));

    expect(screen.getByText(generated)).toBeInTheDocument();
  });

  it("says that somebody deactivated cannot sign in until they are activated", async () => {
    renderApp(<AdminUsersPage />);
    await screen.findByText("cora@example.com");

    const { generated } = await giveTemporaryPassword("cora@example.com", "cora");

    await screen.findByText(generated);
    expect(screen.getByText(/cannot sign in until you activate them/i)).toBeInTheDocument();
  });

  it("says nothing of activation for somebody who is active", async () => {
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");
    const { generated } = await giveTemporaryPassword("ben@example.com", "ben");
    await screen.findByText(generated);
    expect(screen.queryByText(/cannot sign in until you activate them/i)).not.toBeInTheDocument();
  });

  it("shows 'Revoked N tokens' under the row of the person and keeps it through another action", async () => {
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));
    await user.click(await screen.findByRole("button", { name: /confirm/i }));
    const notice = await screen.findByText("Revoked 2 tokens.");
    expect(rowAbove(notice)).toBe(rowOf("ben@example.com"));

    await user.click(within(rowOf("ana@example.com")).getByRole("button", { name: /deactivate ana/i }));

    expect(screen.getByText("Revoked 2 tokens.")).toBeInTheDocument();
  });

  it("lets the person who reads it dismiss it", async () => {
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");
    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));
    await user.click(await screen.findByRole("button", { name: /confirm/i }));
    await screen.findByText("Revoked 2 tokens.");

    await user.click(screen.getByRole("button", { name: /dismiss/i }));

    await waitFor(() => expect(screen.queryByText("Revoked 2 tokens.")).not.toBeInTheDocument());
  });
});

describe("AdminUsersPage — columns that can be read", () => {
  it("does not let the role box shrink to nothing, nor the date break over lines", async () => {
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");
    const select = within(rowOf("ben@example.com")).getByRole("combobox");
    expect(select.className).toMatch(/min-w-\[?\d/);
    expect(within(rowOf("ben@example.com")).getByText("Apr 2, 2025").className).toMatch(/whitespace-nowrap/);
  });
});
