import { useState } from "react";
import { screen } from "@testing-library/react";
import { AuthContext, type AuthState } from "@/entities/user/use-auth";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { Routes, Route } from "react-router-dom";
import { LoginPage } from "./login";
import { ProfilePage } from "./profile";
import { adminPermissions } from "@/test/permissions";

const settled = { id: 1, email: "admin@local", displayName: "Admin", role: "admin", mustChangePassword: false, permissions: adminPermissions };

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

  it("should end the session and go to the login that says the password changed", async () => {
    const sessionEnded = vi.fn();
    const logout = vi.fn(async () => {});
    const user = userEvent.setup();
    function Providing() {
      const [who, setWho] = useState<typeof settled | null>(settled);
      const value: AuthState = {
        user: who,
        loading: false,
        login: async () => {},
        logout,
        sessionEnded: () => {
          sessionEnded();
          setWho(null);
        },
      };
      return (
        <AuthContext.Provider value={value}>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/profile" element={<ProfilePage />} />
          </Routes>
        </AuthContext.Provider>
      );
    }
    renderApp(<Providing />, { route: "/profile" });

    await user.type(screen.getByLabelText("Current password"), "oldpass12");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Password changed. Sign in with the new one.")).toBeInTheDocument();
    expect(sessionEnded).toHaveBeenCalledTimes(1);
    expect(logout).not.toHaveBeenCalled();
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
  const mustChange = { id: 1, email: "new@local", displayName: "New", role: "admin", mustChangePassword: true, permissions: adminPermissions };

  it("should say the password must be changed first", () => {
    renderApp(<ProfilePage />, { auth: { user: mustChange } });
    expect(screen.getByText(/you must change your password before you can continue/i)).toBeInTheDocument();
  });

  it("should go to the login after the password is changed, without asking the server to end a session it already ended", async () => {
    const logout = vi.fn(async () => {});
    const sessionEnded = vi.fn();
    const user = userEvent.setup();
    renderApp(
      <Routes>
        <Route path="/login" element={<div>Login page</div>} />
        <Route path="/profile" element={<ProfilePage />} />
      </Routes>,
      { auth: { user: mustChange, logout, sessionEnded }, route: "/profile" },
    );

    await user.type(screen.getByLabelText("Current password"), "temporary1");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Login page")).toBeInTheDocument();
    expect(sessionEnded).toHaveBeenCalledTimes(1);
    expect(logout).not.toHaveBeenCalled();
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
