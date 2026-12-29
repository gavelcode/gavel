import { screen } from "@testing-library/react";
import { render } from "@testing-library/react";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthContext } from "@/entities/user/use-auth";
import { ThemeProvider } from "@/shared/lib/theme";
import userEvent from "@testing-library/user-event";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler, wireGavelspaces } from "@/test/paged-handler";
import { GavelspacesPage } from "./gavelspaces";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { OverviewTab } from "./gavelspace/overview";
import { adminPermissions } from "@/test/permissions";

function renderDetailPage(name = "acme-corp") {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <AuthContext.Provider
        value={{
          user: {
            id: 1,
            email: "admin@local",
            displayName: "Admin",
            role: "admin",
            mustChangePassword: false,
            permissions: adminPermissions,
          },
          loading: false,
          login: async () => {},
          logout: async () => {},
        }}
      >
        <ThemeProvider>
          <MemoryRouter initialEntries={[`/gavelspaces/${name}`]}>
            <Routes>
              <Route
                path="/gavelspaces/:name"
                element={<GavelspaceDetailPage />}
              >
                <Route index element={<OverviewTab />} />
              </Route>
              <Route
                path="/projects/:key"
                element={<div>Project Detail</div>}
              />
            </Routes>
          </MemoryRouter>
        </ThemeProvider>
      </AuthContext.Provider>
    </QueryClientProvider>,
  );
}

describe("GavelspacesPage", () => {
  it("should display gavelspaces list", async () => {
    renderApp(<GavelspacesPage />);
    expect(await screen.findByText("acme-corp")).toBeInTheDocument();
    expect(screen.getByText("platform")).toBeInTheDocument();
  });

  it("should show project counts", async () => {
    renderApp(<GavelspacesPage />);
    expect(await screen.findByText("3 projects")).toBeInTheDocument();
    expect(screen.getByText("1 project")).toBeInTheDocument();
  });

  it("should navigate to detail on click", async () => {
    const user = userEvent.setup();
    renderApp(<GavelspacesPage />, { route: "/gavelspaces" });
    const card = await screen.findByText("acme-corp");
    await user.click(card);
  });
});

describe("GavelspacesPage — the cards are links", () => {
  it("each gavelspace is a real link that can be opened in a new tab", async () => {
    renderApp(<GavelspacesPage />);
    const link = await screen.findByRole("link", { name: /acme-corp/ });
    expect(link).toHaveAttribute("href", "/gavelspaces/acme-corp");
    expect(link.tagName).toBe("A");
  });
});

describe("GavelspacesPage — pagination", () => {
  it("reads every gavelspace with Load more", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/gavelspaces", wireGavelspaces(75)));
    renderApp(<GavelspacesPage />);

    await screen.findByText("space-000");
    await user.click(screen.getByRole("button", { name: /load more/i }));
    expect(await screen.findByText("space-074")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });
});

describe("GavelspaceDetailPage", () => {
  it("should display gavelspace with projects", async () => {
    renderDetailPage("acme-corp");
    expect(await screen.findByText("Payment")).toBeInTheDocument();
    expect(screen.getByText("Auth")).toBeInTheDocument();
  });

  it("should show verdict badges for projects", async () => {
    renderDetailPage("acme-corp");
    expect(await screen.findByText("Passed")).toBeInTheDocument();
    expect(screen.getByText("Failed")).toBeInTheDocument();
  });
});
