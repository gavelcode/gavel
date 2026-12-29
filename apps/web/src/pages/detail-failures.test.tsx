import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { http, HttpResponse, delay } from "msw";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { ProjectDetailPage } from "./project-detail";
import { CaseFileDetailPage } from "./casefile-detail";

const boom = (detail = "the database is unavailable") =>
  HttpResponse.json({ detail }, { status: 500 });
const gone = () => HttpResponse.json({ title: "Not Found" }, { status: 404 });

function renderAt(route: string, routePath: string, element: React.ReactElement) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <Routes>
          <Route path={routePath} element={element} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

const retry = async () => userEvent.setup().click(await screen.findByRole("button", { name: "Try again" }));

describe("a gavelspace that cannot be read", () => {
  const open = () => renderAt("/gavelspaces/alpha", "/gavelspaces/:name", <GavelspaceDetailPage />);

  it("says it failed, and why, when the server fails; it is not 'not found'", async () => {
    server.use(http.get("/api/v1/gavelspaces/:name", () => boom(), { once: true }));
    open();
    expect(await screen.findByRole("alert")).toHaveTextContent("Could not load the gavelspace.");
    expect(screen.getByRole("alert")).toHaveTextContent("the database is unavailable");
    expect(screen.queryByText(/not found/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByRole("heading", { name: "alpha" })).toBeInTheDocument();
  });

  it("says not found for a 404", async () => {
    server.use(http.get("/api/v1/gavelspaces/:name", gone));
    open();
    expect(await screen.findByText("Gavelspace not found.")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});

describe("a project that cannot be read", () => {
  const route = `/projects/${encodeURIComponent("//services/payment/...")}`;
  const open = () => renderAt(route, "/projects/:key", <ProjectDetailPage />);

  it("says it failed when the server fails, instead of loading for ever", async () => {
    server.use(http.get("/api/v1/projects/:key", () => boom(), { once: true }));
    open();
    expect(await screen.findByRole("alert")).toHaveTextContent("Could not load the project.");
    await retry();
    expect(await screen.findByRole("heading", { name: "Payment" })).toBeInTheDocument();
  });

  it("says not found for a 404", async () => {
    server.use(http.get("/api/v1/projects/:key", gone));
    open();
    expect(await screen.findByText("Project not found.")).toBeInTheDocument();
  });

  it("does not say there are no case files when they could not be read", async () => {
    server.use(http.get("/api/v1/casefiles", () => boom("case files are unavailable"), { once: true }));
    open();
    expect(await screen.findByText(/Could not load the recent case files/)).toBeInTheDocument();
    expect(screen.queryByText("No case files yet")).not.toBeInTheDocument();
  });
});

describe("a run that cannot be read", () => {
  const open = () => renderAt("/casefiles/cf-aaa-111", "/casefiles/:id", <CaseFileDetailPage />);

  it("says the run failed to load, and why, when the server fails", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => boom("runs are unavailable"), { once: true }));
    open();
    expect(await screen.findByText(/Could not load the case file/)).toBeInTheDocument();
    expect(screen.getByText("runs are unavailable")).toBeInTheDocument();
    expect(screen.queryByText(/no longer there/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("abc1234")).toBeInTheDocument();
  });

  it("does not say '0 finding(s)' while the findings are still loading", async () => {
    server.use(
      http.get("/api/v1/findings", async () => {
        await delay("infinite");
        return HttpResponse.json({ items: [], next_cursor: null });
      }),
    );
    open();
    expect(await screen.findByText("Loading...")).toBeInTheDocument();
    expect(screen.queryByText(/finding\(s\)/)).not.toBeInTheDocument();
  });
});
