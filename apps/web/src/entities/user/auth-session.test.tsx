import { screen, render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { request } from "@/shared/api/client";
import { AuthProvider } from "./auth-provider";
import { useAuth } from "./use-auth";

function Probe() {
  const { user, loading, endReason, unreachable, login, logout } = useAuth();
  if (loading) return <div>loading</div>;
  return (
    <div>
      <span>{user ? `signed in as ${user.email}` : "signed out"}</span>
      <span>{endReason ? `ended: ${endReason}` : "not ended"}</span>
      <span>{unreachable ? "unreachable" : "reachable"}</span>
      <button onClick={() => void login("other@local", "x")}>login other</button>
      <button onClick={() => void logout()}>logout</button>
      <button onClick={() => void request("/api/v1/projects").catch(() => {})}>ask</button>
    </div>
  );
}

function setup() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <AuthProvider>
          <Probe />
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return queryClient;
}

function me(email: string, id = 1) {
  return HttpResponse.json({
    id, email, display_name: "Someone", role: "admin", must_change_password: false, permissions: ["view_results"],
  });
}

describe("what a session leaves in the tab", () => {
  it("empties the query cache on log out", async () => {
    const queryClient = setup();
    await screen.findByText("signed in as admin@local");
    queryClient.setQueryData(["tokens"], { secret: "of the first person" });

    await userEvent.setup().click(screen.getByRole("button", { name: "logout" }));

    await screen.findByText("signed out");
    expect(queryClient.getQueryData(["tokens"])).toBeUndefined();
  });

  it("empties the query cache when somebody else signs in", async () => {
    server.use(
      http.get("/api/v1/me", () => HttpResponse.json({ title: "Unauthorized" }, { status: 401 })),
      http.post("/api/v1/sessions", () => me("other@local", 2)),
    );
    const queryClient = setup();
    await screen.findByText("signed out");
    queryClient.setQueryData(["tokens"], { secret: "left by the person before" });

    await userEvent.setup().click(screen.getByRole("button", { name: "login other" }));

    await screen.findByText("signed in as other@local");
    expect(queryClient.getQueryData(["tokens"])).toBeUndefined();
  });

  it("ends the session and empties the cache when any request answers 401", async () => {
    const queryClient = setup();
    await screen.findByText("signed in as admin@local");
    queryClient.setQueryData(["tokens"], { secret: "of the first person" });
    server.use(http.get("/api/v1/projects", () => HttpResponse.json({ title: "Unauthorized" }, { status: 401 })));

    await userEvent.setup().click(screen.getByRole("button", { name: "ask" }));

    await screen.findByText("signed out");
    expect(screen.getByText("ended: expired")).toBeInTheDocument();
    expect(queryClient.getQueryData(["tokens"])).toBeUndefined();
  });

  it("does not end the session when the current password is refused with a 401", async () => {
    setup();
    await screen.findByText("signed in as admin@local");
    server.use(http.post("/api/v1/me/password", () => HttpResponse.json({ title: "current password is wrong" }, { status: 401 })));

    await request("/api/v1/me/password", { method: "POST", body: "{}" }).catch(() => {});

    await waitFor(() => expect(screen.getByText("signed in as admin@local")).toBeInTheDocument());
    expect(screen.getByText("not ended")).toBeInTheDocument();
  });
});

describe("a server that does not answer is not a sign out", () => {
  it("says unreachable when /me answers 500", async () => {
    server.use(http.get("/api/v1/me", () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    setup();
    expect(await screen.findByText("unreachable")).toBeInTheDocument();
  });

  it("says unreachable when /me gets no answer", async () => {
    server.use(http.get("/api/v1/me", () => HttpResponse.error()));
    setup();
    expect(await screen.findByText("unreachable")).toBeInTheDocument();
  });

  it("says reachable when /me answers 401: nobody is signed in", async () => {
    server.use(http.get("/api/v1/me", () => HttpResponse.json({ title: "Unauthorized" }, { status: 401 })));
    setup();
    expect(await screen.findByText("reachable")).toBeInTheDocument();
    expect(screen.getByText("not ended")).toBeInTheDocument();
  });
});
