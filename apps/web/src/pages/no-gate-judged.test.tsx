import { screen, waitFor } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { CaseFileDetailPage } from "./casefile-detail";
import { ProjectDetailPage } from "./project-detail";
import { PRCheckDetailPage } from "./pr-check-detail";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { OverviewTab } from "./gavelspace/overview";
import { ProjectsTab } from "./gavelspace/projects";
import { CaseFilesTab } from "./gavelspace/case-files";
import { PRChecksTab } from "./gavelspace/pr-checks";

const run = (over: Record<string, unknown> = {}) => ({
  id: "cf-1", project_id: "proj-1", project_key: "ledger", commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", judged_by_gate: false, total_findings: 0,
  new_findings: 0, existing_findings: 0, resolved_findings: 0, coverage_percent: null, absolute: false,
  incomplete: false, created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [], ...over,
});

const project = (over: Record<string, unknown> = {}) => ({
  id: "proj-1", key: "ledger", name: "Ledger", default_branch: "main", latest_verdict: "pass",
  judged_by_gate: false, total_findings: 0, created_at: "2025-01-01T00:00:00Z", ...over,
});

const projectDetail = (over: Record<string, unknown> = {}) =>
  project({ target_pattern: "//...", languages: [], quality_gate_rules: [], quality_gate_decided: true, severity_counts: {}, ...over });

const pull = (gate: Record<string, unknown>) => ({
  id: "pr-1", project_id: "proj-1", project_key: "ledger", number: 43, title: "Round half even", petitioner: "",
  source_branch: "feat", target_branch: "main", commit_sha: "98c4753", case_file_id: null,
  created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
  gate_result: { conditions: [], ...gate },
});

function gavelspaceWith(projects: Record<string, unknown>[]) {
  return http.get("/api/v1/gavelspaces/:name", ({ params }) =>
    HttpResponse.json({ name: params.name, projects, created_at: "2025-01-15T10:00:00Z" }),
  );
}

function renderTab(tab: string, element: React.ReactElement) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path={tab} element={element} />
        <Route index element={element} />
      </Route>
    </Routes>,
    { route: `/gavelspaces/alpha/${tab}` },
  );
}

const list = (items: unknown[]) => HttpResponse.json({ items, next_cursor: null });

describe("a run that no gate judged is never Passed", () => {
  it("PR Checks says No quality gate for a passed pull request nobody judged, and Failed for a failed one", async () => {
    server.use(
      http.get("/api/v1/pleadings", () =>
        list([
          { ...pull({ passed: true, judged_by_gate: false }), id: "pr-1", title: "Round half even" },
          { ...pull({ passed: false, judged_by_gate: false }), id: "pr-2", title: "Break the tests", number: 44 },
        ]),
      ),
    );
    renderTab("pr-checks", <PRChecksTab />);
    const ungated = (await screen.findByText("Round half even")).closest("a") as HTMLElement;
    expect(ungated).toHaveTextContent("No quality gate");
    expect(ungated).not.toHaveTextContent("Passed");
    expect(screen.getByText("Break the tests").closest("a")).toHaveTextContent("Failed");
  });

  it("Case Files says No quality gate for a passed run nobody judged, and Failed for a failed one", async () => {
    server.use(
      http.get("/api/v1/casefiles", () =>
        list([run({ commit_sha: "pass111" }), run({ id: "cf-2", commit_sha: "fail222", verdict_outcome: "fail" })]),
      ),
    );
    renderTab("case-files", <CaseFilesTab />);
    const passed = (await screen.findByText(/pass111/)).closest("tr") as HTMLElement;
    expect(passed).toHaveTextContent("No quality gate");
    expect(passed).not.toHaveTextContent("Passed");
    expect(screen.getByText(/fail222/).closest("tr")).toHaveTextContent("Failed");
  });

  it("Projects says No quality gate for a project whose last run nobody judged", async () => {
    server.use(
      gavelspaceWith([project()]),
      http.get("/api/v1/projects", () => list([project()])),
    );
    renderTab("projects", <ProjectsTab />);
    expect(await screen.findByText("No quality gate")).toBeInTheDocument();
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
  });

  it("the overview pill and the recent activity do not say Passed", async () => {
    server.use(
      gavelspaceWith([project()]),
      http.get("/api/v1/casefiles", () => list([run()])),
    );
    renderTab("", <OverviewTab />);
    await waitFor(() => expect(screen.getByTestId("overview-verdict-pill")).toHaveTextContent("No quality gate"));
    expect((await screen.findAllByText("No quality gate")).length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
  });

  it("the overview pill says how many passing projects had no gate when a gate judged the others", async () => {
    server.use(
      gavelspaceWith([project(), project({ id: "proj-2", key: "core", name: "Core", judged_by_gate: true })]),
      http.get("/api/v1/casefiles", () => list([run({ judged_by_gate: true })])),
    );
    renderTab("", <OverviewTab />);
    await waitFor(() => expect(screen.getByTestId("overview-verdict-pill")).toHaveTextContent("Passed, 1 without a quality gate"));
  });

  it("the header and the recent runs of a project use the runs, not the gate the project has today", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json(projectDetail({ quality_gate_rules: [{ subtype: "coverage", strategy_type: "min_percentage" }] })),
      ),
      http.get("/api/v1/casefiles", () => list([run()])),
    );
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: "/projects/ledger" },
    );
    await waitFor(() => expect(screen.getAllByText("No quality gate")).toHaveLength(2));
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
  });

  it("a project whose last run a gate judged is Passed even if its gate was removed since", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () => HttpResponse.json(projectDetail({ judged_by_gate: true }))),
      http.get("/api/v1/casefiles", () => list([run({ judged_by_gate: true })])),
    );
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: "/projects/ledger" },
    );
    await waitFor(() => expect(screen.getAllByText("Passed")).toHaveLength(2));
  });

  it("the page of a run says No quality gate, and Failed when it failed", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(run())));
    const view = renderApp(
      <Routes>
        <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
      </Routes>,
      { route: "/casefiles/cf-1" },
    );
    expect(await screen.findByText("No quality gate")).toBeInTheDocument();
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
    view.unmount();

    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(run({ verdict_outcome: "fail" }))));
    renderApp(
      <Routes>
        <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
      </Routes>,
      { route: "/casefiles/cf-1" },
    );
    expect(await screen.findByText("Failed")).toBeInTheDocument();
  });

  it("the page of a pull request follows its own run, not the gate the project has", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () => HttpResponse.json(pull({ passed: true, judged_by_gate: false }))),
    );
    renderApp(
      <Routes>
        <Route path="/pr-checks/:id" element={<PRCheckDetailPage />} />
      </Routes>,
      { route: "/pr-checks/pr-1" },
    );
    expect(await screen.findByText("No quality gate")).toBeInTheDocument();
    expect(screen.queryByText("Quality gate passed")).not.toBeInTheDocument();
  });

  it("the page of a pull request whose run failed without a gate says Run failed", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () => HttpResponse.json(pull({ passed: false, judged_by_gate: false }))),
    );
    renderApp(
      <Routes>
        <Route path="/pr-checks/:id" element={<PRCheckDetailPage />} />
      </Routes>,
      { route: "/pr-checks/pr-1" },
    );
    expect(await screen.findByText("Run failed")).toBeInTheDocument();
  });
});
