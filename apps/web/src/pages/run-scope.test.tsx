import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { CaseFileDetailPage } from "./casefile-detail";
import { ProjectDetailPage } from "./project-detail";
import { RunScopeText } from "@/entities/casefile/ui/run-scope";

const run = (over: Record<string, unknown> = {}) => ({
  id: "cf-1", project_id: "proj-1", project_key: "payments", commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", judged_by_gate: true, total_findings: 2, new_findings: 0,
  existing_findings: 2, resolved_findings: 0, coverage_percent: null, absolute: false, incomplete: false,
  created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [], ...over,
});

describe("RunScopeText", () => {
  it("says that it is not known for a run without scope, not // nor all", () => {
    renderApp(<RunScopeText scope={null} />);
    expect(screen.getByText("Not known what it looked at")).toBeInTheDocument();
    expect(screen.queryByText("//...")).not.toBeInTheDocument();
    expect(screen.queryByText(/\ball\b/i)).not.toBeInTheDocument();
  });

  it("says the pattern and the excludes", () => {
    renderApp(<RunScopeText scope={{ pattern: "//app/...", excludes: ["//app/gen/..."] }} />);
    expect(screen.getByText("//app/...")).toBeInTheDocument();
    expect(screen.getByText("excluding //app/gen/...")).toBeInTheDocument();
  });
});

describe("the page of a run", () => {
  it("says that it is not known what a run without scope looked at", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(run())));
    renderApp(<Routes><Route path="/casefiles/:id" element={<CaseFileDetailPage />} /></Routes>, { route: "/casefiles/cf-1" });
    expect(await screen.findByTestId("run-scope")).toHaveTextContent("Not known what it looked at");
  });

  it("says the Incomplete badge for a run whose tool failed", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json(run({ verdict_outcome: "fail", rulings: [{ subtype: "tool_execution", passed: false, state: "failed", detail: "semgrep failed" }] }))));
    renderApp(<Routes><Route path="/casefiles/:id" element={<CaseFileDetailPage />} /></Routes>, { route: "/casefiles/cf-1" });
    expect(await screen.findByText("Incomplete")).toBeInTheDocument();
  });
});

describe("the page of a project", () => {
  function serveProject(runs: Record<string, unknown>[]) {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-1", key: "payments", name: "Payments", default_branch: "main", latest_verdict: "pass", judged_by_gate: true,
          total_findings: 2, created_at: "2025-01-01T00:00:00Z", target_pattern: "//payments/...", languages: [], quality_gate_rules: [], severity_counts: {},
        }),
      ),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: runs, next_cursor: null })),
    );
  }

  it("says that it is not known what the last run looked at when it has no scope, and the same in its recent runs", async () => {
    serveProject([run()]);
    renderApp(<Routes><Route path="/projects/:key" element={<ProjectDetailPage />} /></Routes>, { route: "/projects/payments" });
    expect(await screen.findByTestId("project-scope")).toHaveTextContent("Not known what it looked at");
    expect((await screen.findAllByTestId("recent-run-scope"))[0]).toHaveTextContent("Not known what it looked at");
  });

  it("shows the scope of the last run", async () => {
    serveProject([run({ scope: { pattern: "//app/...", excludes: ["//app/gen/..."] } })]);
    renderApp(<Routes><Route path="/projects/:key" element={<ProjectDetailPage />} /></Routes>, { route: "/projects/payments" });
    expect(await screen.findByText("//app/...", { selector: "dd" })).toBeInTheDocument();
    expect(screen.getByText("//app/gen/...", { selector: "dd" })).toBeInTheDocument();
    expect(screen.queryByTestId("project-scope")).not.toBeInTheDocument();
  });
});
