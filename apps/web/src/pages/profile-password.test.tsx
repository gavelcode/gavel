import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { Routes, Route } from "react-router-dom";
import { ProfilePage } from "./profile";

describe("Profile — Change Password", () => {
  it("should show current user info (email, name, role)", () => {
    renderApp(<ProfilePage />);
    expect(screen.getByText("admin@local")).toBeInTheDocument();
    expect(screen.getByText("Admin")).toBeInTheDocument();
    expect(screen.getByText("admin")).toBeInTheDocument();
  });

  it("should validate passwords match before submit", async () => {
    const user = userEvent.setup();
    renderApp(<ProfilePage />);

    await user.type(screen.getByLabelText("Current password"), "oldpass1");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "different1");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(screen.getByText("Passwords do not match")).toBeInTheDocument();
  });

  it("should validate minimum password length", async () => {
    const user = userEvent.setup();
    renderApp(<ProfilePage />);

    await user.type(screen.getByLabelText("Current password"), "oldpass1");
    await user.type(screen.getByLabelText("New password"), "short");
    await user.type(screen.getByLabelText("Confirm new password"), "short");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(screen.getByText("New password must be at least 8 characters")).toBeInTheDocument();
  });

  it("should show success message after change", async () => {
    const user = userEvent.setup();
    renderApp(<ProfilePage />);

    await user.type(screen.getByLabelText("Current password"), "oldpass12");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Password changed successfully")).toBeInTheDocument();
  });

  it("should show error on API failure", async () => {
    server.use(
      http.post("/api/v1/me/password", () =>
        HttpResponse.json({ error: "Current password is incorrect" }, { status: 400 }),
      ),
    );

    const user = userEvent.setup();
    renderApp(<ProfilePage />);

    await user.type(screen.getByLabelText("Current password"), "wrongold1");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Current password is incorrect")).toBeInTheDocument();
  });

  it("should clear form after successful change", async () => {
    const user = userEvent.setup();
    renderApp(<ProfilePage />);

    await user.type(screen.getByLabelText("Current password"), "oldpass12");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    await screen.findByText("Password changed successfully");
    expect(screen.getByLabelText("Current password")).toHaveValue("");
    expect(screen.getByLabelText("New password")).toHaveValue("");
    expect(screen.getByLabelText("Confirm new password")).toHaveValue("");
  });
});

describe("Profile — tokens that survive a password change", () => {
  const wire = (id: string, extra: Record<string, unknown> = {}) => ({
    id,
    name: `token-${id}`,
    prefix: `gav_${id}`,
    scopes: ["read"],
    created_at: "2025-01-01T00:00:00Z",
    is_revoked: false,
    is_expired: false,
    ...extra,
  });

  it("should say how many tokens stay valid, next to the button, with a link to the tokens", async () => {
    server.use(
      http.get("/api/v1/me/tokens", () =>
        HttpResponse.json({
          items: [wire("1"), wire("2"), wire("3", { is_revoked: true }), wire("4", { is_expired: true })],
          next_cursor: null,
        }),
      ),
    );
    renderApp(<ProfilePage />);

    const note = await screen.findByText(/2 API tokens stay valid/i);

    expect(note).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /api tokens/i })).toHaveAttribute("href", "/tokens");
  });

  it("should say it in the singular for one token", async () => {
    server.use(
      http.get("/api/v1/me/tokens", () => HttpResponse.json({ items: [wire("1")], next_cursor: null })),
    );
    renderApp(<ProfilePage />);

    expect(await screen.findByText(/1 API token stays valid/i)).toBeInTheDocument();
  });

  it("should say nothing when no token still works", async () => {
    server.use(
      http.get("/api/v1/me/tokens", () =>
        HttpResponse.json({ items: [wire("1", { is_revoked: true })], next_cursor: null }),
      ),
    );
    renderApp(<ProfilePage />);

    await screen.findByRole("button", { name: /change password/i });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(screen.queryByText(/stay valid|stays valid/i)).not.toBeInTheDocument();
  });

  it("should count the tokens of every page", async () => {
    server.use(
      http.get("/api/v1/me/tokens", ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        return cursor
          ? HttpResponse.json({ items: [wire("2")], next_cursor: null })
          : HttpResponse.json({ items: [wire("1")], next_cursor: "page-2" });
      }),
    );
    renderApp(<ProfilePage />);

    expect(await screen.findByText(/2 API tokens stay valid/i)).toBeInTheDocument();
  });
});

describe("Profile — who must change the password", () => {
  const mustChange = { id: 1, email: "new@local", displayName: "New", role: "admin", mustChangePassword: true };

  it("should say the password must be changed first", () => {
    renderApp(<ProfilePage />, { auth: { user: mustChange } });
    expect(screen.getByText(/you must change your password before you can continue/i)).toBeInTheDocument();
  });

  it("should end the session and go to the login after the password is changed", async () => {
    const logout = vi.fn(async () => {});
    const user = userEvent.setup();
    renderApp(
      <Routes>
        <Route path="/login" element={<div>Login page</div>} />
        <Route path="/profile" element={<ProfilePage />} />
      </Routes>,
      { auth: { user: mustChange, logout }, route: "/profile" },
    );

    await user.type(screen.getByLabelText("Current password"), "temporary1");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Login page")).toBeInTheDocument();
    expect(logout).toHaveBeenCalledTimes(1);
  });

  it("should stay on the form when the change fails", async () => {
    server.use(
      http.post("/api/v1/me/password", () =>
        HttpResponse.json({ error: "Current password is incorrect" }, { status: 400 }),
      ),
    );
    const logout = vi.fn(async () => {});
    const user = userEvent.setup();
    renderApp(<ProfilePage />, { auth: { user: mustChange, logout } });

    await user.type(screen.getByLabelText("Current password"), "wrong");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Current password is incorrect")).toBeInTheDocument();
    expect(logout).not.toHaveBeenCalled();
  });
});
