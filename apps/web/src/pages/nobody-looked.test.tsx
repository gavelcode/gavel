import { screen, waitFor, within } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { CaseFileDetailPage } from "./casefile-detail";
import { ProjectDetailPage } from "./project-detail";
import { ExpandedProjectCard } from "./gavelspace/expanded-project-card";
import type { CaseFile } from "@/entities/casefile/model";

const runBody = (over: Record<string, unknown> = {}) => ({
  id: "cf-1", project_id: "proj-1", project_key: "payments-api", commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: null, new_findings: 0,
  existing_findings: 0, resolved_findings: 0, coverage_percent: null, absolute: false, incomplete: false,
  created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [], ...over,
});

const card = (label: string) => screen.getByText(label).closest("div[class*='rounded']") as HTMLElement;

describe("a run where nobody looked for findings", () => {
  it("shows a dash in every card, not a zero", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id", () => HttpResponse.json(runBody())),
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    renderApp(
      <Routes>
        <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
      </Routes>,
      { route: "/casefiles/cf-1" },
    );
    await screen.findByText("abc1234");
    for (const label of ["Total", "New", "Existing", "Resolved"]) {
      expect(within(card(label)).getByText("—")).toBeInTheDocument();
    }
    await screen.findByRole("heading", { name: "Nobody looked for findings in this run" });
    expect(screen.getAllByText("Nobody looked for findings in this run")).toHaveLength(1);
    expect(screen.queryByText(/0 finding\(s\)/)).not.toBeInTheDocument();
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
  });
});

describe("the expanded card of a run where nobody looked", () => {
  const latest: CaseFile = {
    id: "cf-1", projectId: "p", projectKey: "k", commitSha: "abc1234", branch: "main", startedAt: "",
    verdictOutcome: "fail", totalFindings: null, newFindings: 0, existingFindings: 0, resolvedFindings: 0,
    coveragePercent: null, absolute: false, incomplete: false, createdAt: "", scope: null,
  };

  it("says new findings — and not 0 new findings", () => {
    renderApp(<ExpandedProjectCard projectName="Pay" latest={latest} previous={null} />);
    expect(screen.getByText("new findings —")).toBeInTheDocument();
    expect(screen.queryByText("0 new findings")).not.toBeInTheDocument();
  });
});

describe("a project where nobody looked for findings", () => {
  it("says so in the list of findings and of recent case files", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-1", key: "infra", name: "Infra", default_branch: "main", latest_verdict: "pass", total_findings: null,
          created_at: "2025-01-01T00:00:00Z", target_pattern: "//...", languages: [],
          quality_gate_rules: [{ subtype: "coverage", strategy_type: "min_percentage" }],
          quality_gate_decided: true, severity_counts: {},
        }),
      ),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [runBody()], next_cursor: null })),
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: "/projects/infra" },
    );
    expect((await screen.findAllByText("Nobody looked for findings in this run")).length).toBe(2);
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
    expect(screen.queryByText("— findings")).not.toBeInTheDocument();
  });
});

describe("a project never analysed", () => {
  it("says not analysed yet in its list of findings, as at the top", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-1", key: "infra", name: "Infra", default_branch: "main", latest_verdict: "", total_findings: null,
          created_at: "2025-01-01T00:00:00Z", target_pattern: "//...", languages: [],
          quality_gate_rules: [{ subtype: "coverage", strategy_type: "min_percentage" }],
          quality_gate_decided: true, severity_counts: {},
        }),
      ),
      http.get("/api/v1/casefiles", () => HttpResponse.json({ items: [], next_cursor: null })),
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [], next_cursor: null })),
    );
    renderApp(
      <Routes>
        <Route path="/projects/:key" element={<ProjectDetailPage />} />
      </Routes>,
      { route: "/projects/infra" },
    );
    await waitFor(() => expect(screen.getAllByText("Not analysed yet")).toHaveLength(2));
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
  });
});
