import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { MemoryRouter, Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { request } from "@/shared/api/client";
import { AuthProvider } from "@/entities/user/auth-provider";
import { ProtectedRoute } from "@/shared/auth/protected-route";
import { LoginPage } from "@/pages/login";
import { ProfilePage } from "@/pages/profile";
import { AppLayout } from "@/app/layout/sidebar";

function Tokens() {
  const { data } = useQuery({ queryKey: ["tokens"], queryFn: () => request<{ n: number }>("/api/v1/tokens-probe") });
  return <div>tokens page {data ? `n=${data.n}` : "loading"}</div>;
}

function renderApp(route: string) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <AuthProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route element={<ProtectedRoute />}>
              <Route element={<AppLayout />}>
                <Route path="/tokens" element={<Tokens />} />
                <Route path="/profile" element={<ProfilePage />} />
              </Route>
            </Route>
          </Routes>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("a session that ended", () => {
  it("takes the person to the sign-in saying so, and back to the page after signing in", async () => {
    server.use(http.get("/api/v1/tokens-probe", () => HttpResponse.json({ title: "Unauthorized" }, { status: 401 })));
    renderApp("/tokens");

    expect(await screen.findByText(/your session has ended/i)).toBeInTheDocument();

    server.use(http.get("/api/v1/tokens-probe", () => HttpResponse.json({ n: 7 })));
    const user = userEvent.setup();
    await user.clear(screen.getByLabelText("Email"));
    await user.type(screen.getByLabelText("Email"), "admin@local");
    await user.clear(screen.getByLabelText("Password"));
    await user.type(screen.getByLabelText("Password"), "admin123!");
    await user.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByText("tokens page n=7")).toBeInTheDocument();
  });

  it("does not say the session ended to somebody who never signed in", async () => {
    server.use(http.get("/api/v1/me", () => HttpResponse.json({ title: "Unauthorized" }, { status: 401 })));
    renderApp("/tokens");
    expect(await screen.findByRole("button", { name: "Sign in" })).toBeInTheDocument();
    expect(screen.queryByText(/your session has ended/i)).not.toBeInTheDocument();
  });

  it("says the server cannot be reached, with Try again, when /me answers 500", async () => {
    server.use(http.get("/api/v1/me", () => HttpResponse.json({ title: "boom" }, { status: 500 }), { once: true }));
    renderApp("/tokens");

    expect(await screen.findByRole("alert")).toHaveTextContent(/cannot be reached/i);
    expect(screen.queryByRole("button", { name: "Sign in" })).not.toBeInTheDocument();

    server.use(http.get("/api/v1/tokens-probe", () => HttpResponse.json({ n: 1 })));
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("tokens page n=1")).toBeInTheDocument();
  });

  it("says the password changed, after a change, through the real protected route", async () => {
    renderApp("/profile");
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText("Current password"), "oldpass12");
    await user.type(screen.getByLabelText("New password"), "newpass123");
    await user.type(screen.getByLabelText("Confirm new password"), "newpass123");
    await user.click(screen.getByRole("button", { name: /change password/i }));

    expect(await screen.findByText("Password changed. Sign in with the new one.")).toBeInTheDocument();
  });

  it("says a log out that failed", async () => {
    server.use(http.delete("/api/v1/sessions/current", () => HttpResponse.json({ detail: "database is down" }, { status: 500 })));
    renderApp("/tokens");
    await userEvent.setup().click(await screen.findByRole("button", { name: "Log out" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Could not log out: database is down");
    expect(screen.getByText(/tokens page/)).toBeInTheDocument();
  });
});
