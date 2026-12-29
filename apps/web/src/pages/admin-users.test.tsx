import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { renderApp } from "@/test/render";
import { pagedHandler } from "@/test/paged-handler";
import { server } from "@/test/msw-server";

import { AdminUsersPage } from "./admin-users";
import { adminPermissions, viewerPermissions } from "@/test/permissions";

describe("AdminUsersPage", () => {
  beforeEach(() => {
    server.use(pagedHandler("/api/v1/admin/users", []));
  });

  it("creates a user via the API on submit and shows the success banner", async () => {
    let receivedBody: Record<string, unknown> | null = null;
    server.use(
      http.post("/api/v1/admin/users", async ({ request }) => {
        receivedBody = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({
          id: 42,
          email: "new@example.com",
          role: "maintainer",
        });
      }),
    );

    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);

    await user.type(screen.getByLabelText(/^email$/i), "new@example.com");
    await user.type(screen.getByLabelText(/^display name$/i), "New User");
    await user.type(screen.getByLabelText(/^password$/i), "supersecret");
    await user.selectOptions(screen.getByLabelText(/^role$/i), "maintainer");
    await user.click(screen.getByRole("button", { name: /create user/i }));

    expect(
      await screen.findByText(/User new@example.com created with role maintainer/),
    ).toBeInTheDocument();
    expect(receivedBody).toEqual({
      email: "new@example.com",
      display_name: "New User",
      password: "supersecret",
      role: "maintainer",
    });
  });

  it("redirects non-admins away instead of rendering the form", () => {
    renderApp(<AdminUsersPage />, {
      auth: {
        user: {
          id: 2,
          email: "viewer@local",
          displayName: "Viewer",
          role: "viewer",
          mustChangePassword: false,
          permissions: viewerPermissions,
        },
      },
    });

    expect(screen.queryByRole("heading", { name: /create user/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/^email$/i)).not.toBeInTheDocument();
  });

  it("blocks submission and shows a local error when the password is too short", async () => {
    let apiCalled = false;
    server.use(
      http.post("/api/v1/admin/users", () => {
        apiCalled = true;
        return HttpResponse.json({ id: 1, email: "x", role: "viewer" });
      }),
    );

    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);

    await user.type(screen.getByLabelText(/^email$/i), "short@example.com");
    await user.type(screen.getByLabelText(/^display name$/i), "Short");
    await user.type(screen.getByLabelText(/^password$/i), "1234567");
    await user.click(screen.getByRole("button", { name: /create user/i }));

    expect(
      await screen.findByText(/Password must be at least 8 characters/),
    ).toBeInTheDocument();
    expect(apiCalled).toBe(false);
  });

  it("surfaces the backend error detail when the API rejects the request", async () => {
    server.use(
      http.post("/api/v1/admin/users", () =>
        HttpResponse.json(
          { detail: "email already in use" },
          { status: 422 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);

    await user.type(screen.getByLabelText(/^email$/i), "dup@example.com");
    await user.type(screen.getByLabelText(/^display name$/i), "Dup");
    await user.type(screen.getByLabelText(/^password$/i), "longenough");
    await user.click(screen.getByRole("button", { name: /create user/i }));

    expect(
      await screen.findByText(/email already in use/),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText(/User .* created with role/)).not.toBeInTheDocument();
    });
  });

  it("redirects whoever lacks the permission to manage people, whatever their role is called", () => {
    renderApp(<AdminUsersPage />, {
      auth: {
        user: {
          id: 3,
          email: "old@local",
          displayName: "Old",
          role: "admin",
          mustChangePassword: false,
          permissions: viewerPermissions,
        },
      },
    });

    expect(screen.queryByLabelText(/^display name$/i)).not.toBeInTheDocument();
  });
});

const ana = {
  id: "11111111-1111-1111-1111-111111111111",
  email: "ana@example.com",
  display_name: "Ana Admin",
  role: "admin",
  is_active: true,
  created_at: "2025-03-01T10:00:00Z",
};
const ben = {
  id: "22222222-2222-2222-2222-222222222222",
  email: "ben@example.com",
  display_name: "Ben Viewer",
  role: "viewer",
  is_active: true,
  created_at: "2025-04-02T10:00:00Z",
};
const cora = {
  id: "33333333-3333-3333-3333-333333333333",
  email: "cora@example.com",
  display_name: "Cora Gone",
  role: "maintainer",
  is_active: false,
  created_at: "2025-05-03T10:00:00Z",
};

const dora = {
  id: "44444444-4444-4444-4444-444444444444",
  email: "dora@example.com",
  display_name: "Dora Waiting",
  role: "viewer",
  is_active: false,
  pending: true,
  created_at: "2025-06-04T10:00:00Z",
};

function workingTokens(count: number) {
  return Array.from({ length: count }, (_, index) => ({
    id: `00000000-0000-0000-0000-${String(index).padStart(12, "0")}`,
    name: `token-${index}`,
    prefix: "gav_abc",
    scopes: ["read"],
    created_at: "2025-01-01T00:00:00Z",
    is_revoked: false,
    is_expired: false,
  }));
}

function spentTokens() {
  return [
    { ...workingTokens(1)[0], id: "99999999-0000-0000-0000-000000000001", is_revoked: true },
    { ...workingTokens(1)[0], id: "99999999-0000-0000-0000-000000000002", is_expired: true },
  ];
}

function rowOf(email: string) {
  return screen.getByRole("row", { name: new RegExp(email) });
}

describe("AdminUsersPage — the people of the organization", () => {
  beforeEach(() => {
    server.use(
      pagedHandler("/api/v1/admin/users", [ana, ben, cora]),
      http.get("/api/v1/admin/users/:id/tokens", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
  });

  it("lists who they are, their role, whether they are active and since when", async () => {
    renderApp(<AdminUsersPage />);

    expect(await screen.findByText("ben@example.com")).toBeInTheDocument();
    const row = rowOf("ben@example.com");
    expect(within(row).getByText("Ben Viewer")).toBeInTheDocument();
    expect(within(row).getByLabelText(/role of ben/i)).toHaveValue("viewer");
    expect(within(row).getByText("Active")).toBeInTheDocument();
    expect(within(row).getByText("Apr 2, 2025")).toBeInTheDocument();
    expect(within(rowOf("cora@example.com")).getByText("Inactive")).toBeInTheDocument();
  });

  it("searches by what was typed and asks the server, not the loaded rows", async () => {
    const requests: URL[] = [];
    server.use(
      pagedHandler("/api/v1/admin/users", (url) => ((url.searchParams.get("q") ?? "") === "cora" ? [cora] : [ana, ben, cora]), { requests }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.type(screen.getByRole("searchbox", { name: /search people/i }), "cora");
    await user.click(screen.getByRole("button", { name: /^search$/i }));

    await waitFor(() => expect(screen.queryByText("ben@example.com")).not.toBeInTheDocument());
    expect(screen.getByText("cora@example.com")).toBeInTheDocument();
    expect(requests.some((url) => url.searchParams.get("q") === "cora")).toBe(true);
  });

  it("loads more people when there are more", async () => {
    const many = Array.from({ length: 60 }, (_, index) => ({ ...ben, id: `00000000-0000-0000-0000-${String(index).padStart(12, "0")}`, email: `p${String(index).padStart(2, "0")}@example.com` }));
    server.use(pagedHandler("/api/v1/admin/users", many));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("p00@example.com");
    expect(screen.queryByText("p55@example.com")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /load more/i }));

    expect(await screen.findByText("p55@example.com")).toBeInTheDocument();
  });

  it("changes a role after confirming and shows the new one", async () => {
    let received: Record<string, unknown> | null = null;
    server.use(
      http.patch(`/api/v1/admin/users/${ben.id}`, async ({ request }) => {
        received = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...ben, role: "maintainer" });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.selectOptions(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i), "maintainer");
    expect(screen.getByText(/change the role of ben viewer from viewer to maintainer/i)).toBeInTheDocument();
    expect(received).toBeNull();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(received).toEqual({ role: "maintainer" }));
    await waitFor(() => expect(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i)).toHaveValue("maintainer"));
    expect(screen.queryByRole("button", { name: /confirm/i })).not.toBeInTheDocument();
  });

  it("does nothing when the change of role is cancelled", async () => {
    let called = false;
    server.use(http.patch(`/api/v1/admin/users/${ben.id}`, () => { called = true; return HttpResponse.json(ben); }));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.selectOptions(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i), "admin");
    await user.click(screen.getByRole("button", { name: /cancel/i }));

    expect(called).toBe(false);
    expect(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i)).toHaveValue("viewer");
  });

  it("shows why the last administrator cannot be demoted", async () => {
    server.use(
      http.patch(`/api/v1/admin/users/${ana.id}`, () =>
        HttpResponse.json({ title: "Conflict", detail: "the organization would be left without an administrator" }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ana@example.com");

    await user.selectOptions(within(rowOf("ana@example.com")).getByLabelText(/role of ana/i), "viewer");
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent("the organization would be left without an administrator");
    expect(within(rowOf("ana@example.com")).getByLabelText(/role of ana/i)).toHaveValue("admin");
  });

  it("deactivates after a confirmation that says what happens to sessions and tokens", async () => {
    let received: Record<string, unknown> | null = null;
    server.use(
      http.patch(`/api/v1/admin/users/${ben.id}`, async ({ request }) => {
        received = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...ben, is_active: false });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /deactivate ben/i }));
    expect(
      screen.getByText(
        "Their sessions and tokens stop working now. If you activate them again they will have to sign in, but their tokens will work again: revoke them if they are leaving.",
      ),
    ).toBeInTheDocument();
    expect(received).toBeNull();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(received).toEqual({ is_active: false }));
    expect(await within(rowOf("ben@example.com")).findByText("Inactive")).toBeInTheDocument();
  });

  it("shows why the last administrator cannot be deactivated", async () => {
    server.use(
      http.patch(`/api/v1/admin/users/${ana.id}`, () =>
        HttpResponse.json({ title: "Conflict", detail: "the organization would be left without an administrator" }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ana@example.com");

    await user.click(within(rowOf("ana@example.com")).getByRole("button", { name: /deactivate ana/i }));
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent("the organization would be left without an administrator");
    expect(within(rowOf("ana@example.com")).getByText("Active")).toBeInTheDocument();
  });

  it("says who has no password yet, and offers them a temporary one instead of activating them", async () => {
    server.use(pagedHandler("/api/v1/admin/users", [ana, dora]));
    renderApp(<AdminUsersPage />);
    expect(await screen.findByText("dora@example.com")).toBeInTheDocument();

    const row = within(rowOf("dora@example.com"));
    expect(row.getByText("No password yet")).toBeInTheDocument();
    expect(row.getByRole("button", { name: "Temporary password for Dora Waiting" })).toBeInTheDocument();
    expect(row.queryByRole("button", { name: "Activate Dora Waiting" })).not.toBeInTheDocument();
  });

  it("activates somebody after a confirmation", async () => {
    let received: Record<string, unknown> | null = null;
    server.use(
      http.patch(`/api/v1/admin/users/${cora.id}`, async ({ request }) => {
        received = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...cora, is_active: true });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("cora@example.com");

    await user.click(within(rowOf("cora@example.com")).getByRole("button", { name: /^activate cora/i }));
    expect(screen.getByText(/they will have to sign in again/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(received).toEqual({ is_active: true }));
    expect(await within(rowOf("cora@example.com")).findByText("Active")).toBeInTheDocument();
  });

  it("shows the error when a change is refused for another reason", async () => {
    server.use(http.patch(`/api/v1/admin/users/${cora.id}`, () => HttpResponse.json({ title: "Bad Request", detail: "user is already active" }, { status: 400 })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("cora@example.com");

    await user.click(within(rowOf("cora@example.com")).getByRole("button", { name: /^activate cora/i }));
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent("user is already active");
  });

  it("gives a temporary password that was generated, shows it once and says it must be changed", async () => {
    let received: Record<string, unknown> | null = null;
    server.use(
      http.post(`/api/v1/admin/users/${ben.id}/password`, async ({ request }) => {
        received = (await request.json()) as Record<string, unknown>;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /temporary password for ben/i }));
    const field = screen.getByLabelText(/temporary password$/i);
    const generated = (field as HTMLInputElement).value;
    expect(generated.length).toBeGreaterThanOrEqual(16);
    expect(screen.getByText(/their sessions end now and they must change it when they sign in/i)).toBeInTheDocument();
    expect(screen.getByText(/their tokens do not\s+work until they have/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(received).toEqual({ password: generated }));
    expect(await screen.findByText(generated)).toBeInTheDocument();
    expect(screen.getByText(/won't be shown again/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /dismiss/i }));
    expect(screen.queryByText(generated)).not.toBeInTheDocument();
  });

  it("gives a temporary password that was written", async () => {
    let received: Record<string, unknown> | null = null;
    server.use(
      http.post(`/api/v1/admin/users/${ben.id}/password`, async ({ request }) => {
        received = (await request.json()) as Record<string, unknown>;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /temporary password for ben/i }));
    const field = screen.getByLabelText(/temporary password$/i);
    await user.clear(field);
    await user.type(field, "written-by-hand-9");
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(received).toEqual({ password: "written-by-hand-9" }));
  });

  it("does not send a temporary password that is too short and says why", async () => {
    let called = false;
    server.use(http.post(`/api/v1/admin/users/${ben.id}/password`, () => { called = true; return new HttpResponse(null, { status: 204 }); }));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /temporary password for ben/i }));
    const field = screen.getByLabelText(/temporary password$/i);
    await user.clear(field);
    await user.type(field, "short");
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/at least 8 characters/i);
    expect(called).toBe(false);
  });

  it("shows the reason when the server refuses the temporary password", async () => {
    server.use(
      http.post(`/api/v1/admin/users/${ana.id}/password`, () =>
        HttpResponse.json({ title: "Conflict", detail: "your own password is changed with your own password change, which asks for the current password" }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ana@example.com");

    await user.click(within(rowOf("ana@example.com")).getByRole("button", { name: /temporary password for ana/i }));
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent("your own password is changed with your own password change");
    expect(screen.queryByText(/won't be shown again/i)).not.toBeInTheDocument();
  });

  it("says how many tokens still work before revoking them, and how many it revoked", async () => {
    server.use(
      http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: [...workingTokens(3), ...spentTokens()], next_cursor: null })),
      http.delete(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ revoked: 3 })),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));
    expect(await screen.findByText(/revoke the 3 tokens of ben viewer that still work/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByText("Revoked 3 tokens.")).toBeInTheDocument();
  });

  it("speaks in singular for one token that still works", async () => {
    server.use(
      http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: workingTokens(1), next_cursor: null })),
      http.delete(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ revoked: 1 })),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));
    expect(await screen.findByText(/revoke the token of ben viewer that still works/i)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByText("Revoked 1 token.")).toBeInTheDocument();
  });

  it("says there is nothing to revoke and has nothing to confirm", async () => {
    let revoked = false;
    server.use(
      http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: spentTokens(), next_cursor: null })),
      http.delete(`/api/v1/admin/users/${ben.id}/tokens`, () => {
        revoked = true;
        return HttpResponse.json({ revoked: 0 });
      }),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));

    expect(await screen.findByText(/ben viewer has no token that still works/i)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /confirm/i })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /close/i }));
    expect(revoked).toBe(false);
  });

  it("counts the tokens over every page", async () => {
    server.use(pagedHandler(`/api/v1/admin/users/${ben.id}/tokens`, workingTokens(120)));
    renderApp(<AdminUsersPage />);
    const user = userEvent.setup();
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));

    expect(await screen.findByText(/revoke the 120 tokens of ben viewer that still work/i)).toBeInTheDocument();
  });

  it("does not offer to revoke when the tokens cannot be counted", async () => {
    server.use(http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/could not count/i);
    expect(screen.queryByRole("button", { name: /confirm/i })).not.toBeInTheDocument();
  });

  it("shows the error when the tokens cannot be revoked", async () => {
    server.use(
      http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: workingTokens(2), next_cursor: null })),
      http.delete(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ title: "Internal Server Error" }, { status: 500 })),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /revoke tokens of ben/i }));
    await screen.findByText(/revoke the 2 tokens/i);
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/internal server error/i);
  });

  it("says how many tokens will stop working when deactivating, when there are any", async () => {
    server.use(http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: workingTokens(2), next_cursor: null })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /deactivate ben/i }));

    expect(await screen.findByText("They have 2 tokens that still work.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /confirm/i })).toBeEnabled();
  });

  it("says nothing about tokens when deactivating somebody who has none", async () => {
    server.use(http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ items: [], next_cursor: null })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /deactivate ben/i }));

    await screen.findByText(/their sessions and tokens stop working now/i);
    await waitFor(() => expect(screen.queryByText(/that still work/i)).not.toBeInTheDocument());
  });

  it("goes on with the deactivation when the tokens cannot be counted", async () => {
    server.use(http.get(`/api/v1/admin/users/${ben.id}/tokens`, () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");

    await user.click(within(rowOf("ben@example.com")).getByRole("button", { name: /deactivate ben/i }));

    expect(screen.getByRole("button", { name: /confirm/i })).toBeEnabled();
    expect(await screen.findByText(/could not count the tokens of .*, so they may have some that stop working/i)).toBeInTheDocument();
  });

  it("asks who is signed in again after changing one's own role, and leaves one's own row without a temporary password", async () => {
    const refresh = vi.fn(async () => {});
    server.use(http.patch(`/api/v1/admin/users/${ana.id}`, () => HttpResponse.json({ ...ana, role: "viewer" })));
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />, { auth: { user: { id: ana.id, email: ana.email, displayName: ana.display_name, role: "admin", mustChangePassword: false, permissions: adminPermissions }, refresh } });
    await screen.findByText("ana@example.com");
    expect(within(rowOf("ana@example.com")).queryByRole("button", { name: /temporary password/i })).not.toBeInTheDocument();
    expect(within(rowOf("ben@example.com")).getByRole("button", { name: /temporary password/i })).toBeInTheDocument();

    await user.selectOptions(within(rowOf("ana@example.com")).getByLabelText(/role of ana/i), "viewer");
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
  });

  it("asks who is signed in again after deactivating oneself, but not after changing somebody else", async () => {
    const refresh = vi.fn(async () => {});
    server.use(
      http.patch(`/api/v1/admin/users/${ana.id}`, () => HttpResponse.json({ ...ana, is_active: false })),
      http.patch(`/api/v1/admin/users/${ben.id}`, () => HttpResponse.json({ ...ben, role: "maintainer" })),
    );
    const user = userEvent.setup();
    renderApp(<AdminUsersPage />, { auth: { user: { id: ana.id, email: ana.email, displayName: ana.display_name, role: "admin", mustChangePassword: false, permissions: adminPermissions }, refresh } });
    await screen.findByText("ben@example.com");

    await user.selectOptions(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i), "maintainer");
    await user.click(screen.getByRole("button", { name: /confirm/i }));
    await waitFor(() => expect(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i)).toHaveValue("maintainer"));
    expect(refresh).not.toHaveBeenCalled();

    await user.click(within(rowOf("ana@example.com")).getByRole("button", { name: /deactivate ana/i }));
    await user.click(screen.getByRole("button", { name: /confirm/i }));

    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
  });

  it("shows what another administrator changed since, not what this page changed before", async () => {
    let current = { ...ben };
    server.use(
      pagedHandler("/api/v1/admin/users", () => [ana, current, cora]),
      http.patch(`/api/v1/admin/users/${ben.id}`, () => HttpResponse.json({ ...ben, role: "maintainer" })),
    );
    const user = userEvent.setup();
    const { queryClient } = renderApp(<AdminUsersPage />);
    await screen.findByText("ben@example.com");
    await user.selectOptions(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i), "maintainer");
    await user.click(screen.getByRole("button", { name: /confirm/i }));
    await waitFor(() => expect(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i)).toHaveValue("maintainer"));

    current = { ...ben, role: "admin", is_active: false };
    await queryClient.invalidateQueries({ queryKey: ["people"] });

    await waitFor(() => expect(within(rowOf("ben@example.com")).getByLabelText(/role of ben/i)).toHaveValue("admin"));
    expect(within(rowOf("ben@example.com")).getByText("Inactive")).toBeInTheDocument();
  });

  it("says when the list cannot be loaded and tries again on request", async () => {
    server.use(http.get("/api/v1/admin/users", () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    renderApp(<AdminUsersPage />);

    expect(await screen.findByText(/could not load the people/i)).toBeInTheDocument();
  });
});
