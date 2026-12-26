import { screen } from "@testing-library/react";
import "@/test/msw-server";
import { renderApp } from "@/test/render";
import { ProtectedRoute } from "./protected-route";
import { Routes, Route } from "react-router-dom";
import { adminPermissions } from "@/test/permissions";

describe("ProtectedRoute", () => {
  it("should render children when authenticated", () => {
    renderApp(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<div>Protected content</div>} />
        </Route>
      </Routes>,
    );
    expect(screen.getByText("Protected content")).toBeInTheDocument();
  });

  it("should redirect to /login when not authenticated", () => {
    renderApp(
      <Routes>
        <Route path="/login" element={<div>Login page</div>} />
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<div>Protected content</div>} />
        </Route>
      </Routes>,
      { auth: { user: null, loading: false } },
    );
    expect(screen.getByText("Login page")).toBeInTheDocument();
    expect(screen.queryByText("Protected content")).not.toBeInTheDocument();
  });

  it("should show spinner while auth is loading", () => {
    renderApp(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<div>Protected content</div>} />
        </Route>
      </Routes>,
      { auth: { user: null, loading: true } },
    );
    expect(screen.getByText("Loading...")).toBeInTheDocument();
    expect(screen.queryByText("Protected content")).not.toBeInTheDocument();
  });

  it("should take who must change the password to the profile form, whatever they asked for", () => {
    renderApp(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<div>Protected content</div>} />
          <Route path="/profile" element={<div>Profile form</div>} />
        </Route>
      </Routes>,
      {
        auth: {
          user: { id: 1, email: "a@b.c", displayName: "A", role: "admin", mustChangePassword: true, permissions: adminPermissions },
          loading: false,
        },
      },
    );
    expect(screen.getByText("Profile form")).toBeInTheDocument();
    expect(screen.queryByText("Protected content")).not.toBeInTheDocument();
  });

  it("should leave who must change the password on the profile form", () => {
    renderApp(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/profile" element={<div>Profile form</div>} />
        </Route>
      </Routes>,
      {
        route: "/profile",
        auth: {
          user: { id: 1, email: "a@b.c", displayName: "A", role: "admin", mustChangePassword: true, permissions: adminPermissions },
          loading: false,
        },
      },
    );
    expect(screen.getByText("Profile form")).toBeInTheDocument();
  });
});
