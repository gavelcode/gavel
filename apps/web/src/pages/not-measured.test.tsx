import { screen, within } from "@testing-library/react";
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

const runBody = (over: Record<string, unknown> = {}) => ({
  id: "cf-1", project_id: "proj-1", project_key: "payments-api", commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "fail", total_findings: 2, new_findings: 0,
  existing_findings: 0, resolved_findings: 0, coverage_percent: null, absolute: false, incomplete: false,
  created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [], ...over,
});

function renderRun() {
  return renderApp(
    <Routes>
      <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
    </Routes>,
    { route: "/casefiles/cf-1" },
  );
}

function card(label: string): HTMLElement {
  return screen.getByText(label).closest("div[class*='rounded']") as HTMLElement;
}

describe("a run says — where nothing was compared", () => {
  it("an absolute run has no new, existing or resolved, only its total", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(runBody({ absolute: true }))));
    renderRun();
    await screen.findByText("abc1234");
    expect(within(card("Total")).getByText("2")).toBeInTheDocument();
    for (const label of ["New", "Existing", "Resolved"]) {
      expect(within(card(label)).getByText("—")).toBeInTheDocument();
    }
  });

  it("a run still open has nothing compared either", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(runBody({ verdict_outcome: "" }))));
    renderRun();
    await screen.findByText("abc1234");
    for (const label of ["New", "Existing", "Resolved"]) {
      expect(within(card(label)).getByText("—")).toBeInTheDocument();
    }
  });

  it("a normal run keeps its zeros, which are measured", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(runBody({ verdict_outcome: "pass" }))));
    renderRun();
    await screen.findByText("abc1234");
    expect(within(card("New")).getByText("0")).toBeInTheDocument();
  });
});

describe("a project says — where nothing was measured", () => {
  const key = "infra";
  const open = () =>
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: `/projects/${key}` },
    );
  const project = (over: Record<string, unknown> = {}) =>
    http.get("/api/v1/projects/:key", () =>
      HttpResponse.json({
        id: "proj-1", key, name: "Infra", default_branch: "main", latest_verdict: "", total_findings: 0,
        created_at: "2025-01-01T00:00:00Z", target_pattern: "//...", languages: [],
        quality_gate_rules: [{ subtype: "coverage", strategy_type: "min_percentage" }],
        quality_gate_decided: true, severity_counts: {}, ...over,
      }),
    );

  it("a project never analysed does not say '0 findings'", async () => {
    server.use(project(), http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [], next_cursor: null })));
    open();
    expect(await screen.findByText(/not analysed yet/i)).toBeInTheDocument();
    expect(screen.queryByText("0 findings")).not.toBeInTheDocument();
    expect(screen.queryByText("0 total findings")).not.toBeInTheDocument();
  });

  it("a project without a quality gate says so instead of passing", async () => {
    server.use(
      project({ latest_verdict: "pass", judged_by_gate: false, quality_gate_rules: [], total_findings: 3 }),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    open();
    expect((await screen.findAllByText(/no quality gate/i)).length).toBeGreaterThan(0);
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
  });

  it("says Incomplete next to the verdict when the analysis did not cover everything", async () => {
    server.use(
      project({ latest_verdict: "pass", total_findings: 1 }),
      http.get("/api/v1/casefiles", () =>
        HttpResponse.json({ items: [runBody({ verdict_outcome: "pass", incomplete: true })], next_cursor: null }),
      ),
      http.get("/api/v1/casefiles/:id", () =>
        HttpResponse.json(
          runBody({
            verdict_outcome: "pass",
            rulings: [{ subtype: "tool_execution", passed: true, state: "incomplete", detail: "archtest analysed nothing" }],
          }),
        ),
      ),
    );
    open();
    expect((await screen.findAllByText("Incomplete")).length).toBeGreaterThanOrEqual(2);
  });
});

describe("the pull request of a project without a gate", () => {
  it("says there is no quality gate, not that it passed", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-1", key: "ledger", name: "Ledger", default_branch: "main", latest_verdict: "pass", total_findings: 0,
          created_at: "2025-01-01T00:00:00Z", target_pattern: "//...", languages: [], quality_gate_rules: [],
          quality_gate_decided: true, severity_counts: {},
        }),
      ),
      http.get("/api/v1/pleadings/:id", () =>
        HttpResponse.json({
          id: "pr-1", project_id: "proj-1", project_key: "ledger", number: 43, title: "Round half even", petitioner: "",
          source_branch: "feat", target_branch: "main", commit_sha: "98c4753", case_file_id: null,
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          gate_result: { passed: true, judged_by_gate: false, conditions: [{ label: "Tests", operator: "", value: "passed", threshold: "", state: "passed" }] },
        }),
      ),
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
});

describe("the overview card of a failing project", () => {
  it("says why it failed when it is not for findings, and does not count '0 new findings' in red", async () => {
    server.use(
      http.get("/api/v1/gavelspaces/:name", () =>
        HttpResponse.json({
          name: "mix", created_at: "2025-01-15T10:00:00Z",
          projects: [{ id: "proj-1", key: "payments-api", name: "Payments", default_branch: "main", latest_verdict: "fail" }],
        }),
      ),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [runBody()], next_cursor: null })),
      http.get("/api/v1/casefiles/:id", () =>
        HttpResponse.json(
          runBody({ rulings: [{ subtype: "coverage", passed: false, state: "failed", detail: "10.0% coverage (min 80.0%)" }] }),
        ),
      ),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route index element={<OverviewTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/mix" },
    );
    const why = await screen.findByText(/10\.0% coverage \(min 80\.0%\)/);
    expect(why).toBeInTheDocument();
    expect(screen.queryByText("0 new findings")).not.toBeInTheDocument();
  });
});

describe("the projects of a gavelspace", () => {
  it("do not count findings of a project that was never analysed", async () => {
    server.use(
      http.get("/api/v1/gavelspaces/:name", () =>
        HttpResponse.json({
          name: "mix", created_at: "2025-01-15T10:00:00Z",
          projects: [{ id: "proj-1", key: "infra", name: "Infra", default_branch: "main", latest_verdict: "" }],
        }),
      ),
      http.get("/api/v1/projects", () =>
        HttpResponse.json({
          items: [{ id: "proj-1", key: "infra", name: "Infra", default_branch: "main", latest_verdict: "", total_findings: 0, created_at: "2025-01-01T00:00:00Z" }],
          next_cursor: null,
        }),
      ),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="projects" element={<ProjectsTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/mix/projects" },
    );
    const row = (await screen.findByRole("link", { name: "Infra" })).closest("tr")!;
    expect(within(row).getByText("—")).toBeInTheDocument();
    expect(within(row).queryByText("0")).not.toBeInTheDocument();
  });
});

describe("the top bar of a project", () => {
  it("shows the default branch as text, not as a button that does nothing", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-1", key: "infra", name: "Infra", default_branch: "main", latest_verdict: "pass", total_findings: 0,
          created_at: "2025-01-01T00:00:00Z", target_pattern: "//...", languages: [],
          quality_gate_rules: [{ subtype: "coverage", strategy_type: "min_percentage" }],
          quality_gate_decided: true, severity_counts: {},
        }),
      ),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: "/projects/infra" },
    );
    await screen.findAllByText("Infra");
    expect(screen.queryByRole("button", { name: "main" })).not.toBeInTheDocument();
    expect(screen.getByText("main")).toBeInTheDocument();
  });
});
