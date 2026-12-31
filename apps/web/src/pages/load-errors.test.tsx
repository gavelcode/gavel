import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { CaseFilesTab } from "./gavelspace/case-files";
import { PRChecksTab } from "./gavelspace/pr-checks";
import { FindingsTab } from "./gavelspace/findings";
import { ProjectsTab } from "./gavelspace/projects";
import { OverviewTab } from "./gavelspace/overview";
import { GavelspacesPage } from "./gavelspaces";
import { HomePage } from "./home";
import { ProjectDetailPage } from "./project-detail";
import { CaseFileDetailPage } from "./casefile-detail";
import { CaseFileDiffPage } from "./casefile-diff";

const fail = (path: string, options?: { once?: boolean }) =>
  http.get(path, () => HttpResponse.json({ error: "boom" }, { status: 500 }), options);

function renderTab(path: string, element: React.ReactElement) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route index element={element} />
        <Route path={path} element={element} />
      </Route>
    </Routes>,
    { route: `/gavelspaces/alpha/${path}` },
  );
}

function renderPlain(route: string, routePath: string, element: React.ReactElement) {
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

async function expectLoadError(what: string) {
  const alerts = await screen.findAllByRole("alert");
  expect(alerts.some((alert) => alert.textContent?.includes(`Could not load the ${what}.`))).toBe(true);
}

async function retry() {
  await userEvent.setup().click(await screen.findByRole("button", { name: "Try again" }));
}

function casefile(id: string) {
  return {
    id, project_id: "proj-aaa-111", commit_sha: "abc1234", branch: "main",
    started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: 1,
    new_findings: 0, existing_findings: 1, resolved_findings: 0, coverage_percent: 80,
    created_at: "2025-03-01T10:00:00Z",
  };
}

describe("a failed load is not an empty list", () => {
  it("case files", async () => {
    server.use(fail("/api/v1/casefiles"));
    renderTab("case-files", <CaseFilesTab />);
    await expectLoadError("case files");
    expect(screen.queryByText(/no case files yet/i)).not.toBeInTheDocument();
  });

  it("case files recover on Try again", async () => {
    server.use(fail("/api/v1/casefiles", { once: true }));
    renderTab("case-files", <CaseFilesTab />);
    await expectLoadError("case files");
    await retry();
    expect(await screen.findByText(/abc1234/)).toBeInTheDocument();
  });

  it("pull requests", async () => {
    server.use(fail("/api/v1/pleadings", { once: true }));
    renderTab("pr-checks", <PRChecksTab />);
    await expectLoadError("pull requests");
    expect(screen.queryByText(/no pull requests found/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText(/posting pipeline/i)).toBeInTheDocument();
  });

  it("findings of a gavelspace", async () => {
    server.use(fail("/api/v1/findings", { once: true }));
    renderTab("findings", <FindingsTab />);
    await expectLoadError("findings");
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
    await retry();
    expect((await screen.findAllByText("Variable 'x' is never used")).length).toBeGreaterThan(0);
  });

  it("gavelspaces", async () => {
    server.use(fail("/api/v1/gavelspaces", { once: true }));
    renderApp(<GavelspacesPage />);
    await expectLoadError("gavelspaces");
    expect(screen.queryByText(/no gavelspaces found/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("acme-corp")).toBeInTheDocument();
  });

  it("home", async () => {
    server.use(fail("/api/v1/gavelspaces", { once: true }));
    renderApp(<HomePage />);
    await expectLoadError("gavelspaces");
    expect(screen.queryByText(/no gavelspaces yet/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("acme-corp")).toBeInTheDocument();
  });

  it("findings of a project", async () => {
    server.use(fail("/api/v1/findings", { once: true }));
    renderPlain(
      `/projects/${encodeURIComponent("//services/payment/...")}`,
      "/projects/:key",
      <ProjectDetailPage />,
    );
    await expectLoadError("findings");
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("Variable 'x' is never used")).toBeInTheDocument();
  });

  it("projects of a gavelspace", async () => {
    server.use(fail("/api/v1/projects", { once: true }));
    renderTab("projects", <ProjectsTab />);
    await expectLoadError("projects");
    expect(screen.queryByText(/no projects yet/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByRole("link", { name: "Payment" })).toBeInTheDocument();
  });

  it("overview", async () => {
    server.use(fail("/api/v1/casefiles", { once: true }));
    renderTab("overview", <OverviewTab />);
    await expectLoadError("case files");
    expect(screen.queryByText(/no case files yet/i)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByTestId("overview-verdict-pill")).toBeInTheDocument();
  });

  it("the card of a failing project", async () => {
    server.use(
      http.get("/api/v1/casefiles", ({ request }) => {
        if (new URL(request.url).searchParams.get("project_id")) {
          return HttpResponse.json({ error: "boom" }, { status: 500 });
        }
        return HttpResponse.json({ items: [casefile("cf-x")], next_cursor: null });
      }),
    );
    renderTab("overview", <OverviewTab />);
    expect(await screen.findByText("Could not load the case files of Auth.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("case file detail", async () => {
    server.use(fail("/api/v1/findings", { once: true }));
    renderPlain("/casefiles/cf-aaa-111", "/casefiles/:id", <CaseFileDetailPage />);
    await expectLoadError("findings");
    expect(screen.queryByText(/finding\(s\)/)).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("UnusedVariable")).toBeInTheDocument();
  });
});

describe("a failed load in the diff shows no numbers", () => {
  const route = "/casefiles/cf-aaa-111/diff/cf-bbb-222";
  const path = "/casefiles/:id/diff/:compareId";

  it("when the findings of one side fail", async () => {
    server.use(
      http.get("/api/v1/findings", ({ request }) => {
        if (new URL(request.url).searchParams.get("casefile_id") === "cf-bbb-222") {
          return HttpResponse.json({ error: "boom" }, { status: 500 });
        }
        return HttpResponse.json({ items: [], next_cursor: null });
      }),
    );
    renderPlain(route, path, <CaseFileDiffPage />);
    await expectLoadError("findings to compare");
    expect(screen.queryByText("Only in the compare run")).not.toBeInTheDocument();
    expect(screen.queryByText("In both")).not.toBeInTheDocument();
  });

  it("when a case file fails, and Try again recovers", async () => {
    server.use(
      fail("/api/v1/casefiles/cf-aaa-111", { once: true }),
      http.get("/api/v1/casefiles/:id", ({ params }) => HttpResponse.json(casefile(params.id as string))),
    );
    renderPlain(route, path, <CaseFileDiffPage />);
    await expectLoadError("findings to compare");
    expect(screen.queryByText("Only in the compare run")).not.toBeInTheDocument();
    await retry();
    expect(await screen.findByText("Only in the compare run")).toBeInTheDocument();
  });
});

describe("a list that comes from memory says so", () => {
  it("gavelspaces after a refresh that failed", async () => {
    const { queryClient } = renderApp(<GavelspacesPage />);
    expect(await screen.findByText("acme-corp")).toBeInTheDocument();
    server.use(fail("/api/v1/gavelspaces"));

    await act(() => queryClient.invalidateQueries({ queryKey: ["gavelspaces"] }));

    expect(await screen.findByRole("alert")).toHaveTextContent("could not be refreshed");
    expect(screen.getByText("acme-corp")).toBeInTheDocument();
  });
});
