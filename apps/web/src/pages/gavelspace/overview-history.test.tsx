import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { OverviewTab } from "./overview";

function renderOverview() {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route index element={<OverviewTab />} />
      </Route>
    </Routes>,
    { route: "/gavelspaces/acme-corp" },
  );
}

function gavelspace(projects: { id: string; verdict: string }[]) {
  return http.get("/api/v1/gavelspaces/:name", () =>
    HttpResponse.json({
      name: "acme-corp",
      projects: projects.map((p) => ({
        id: p.id,
        key: p.id,
        name: p.id,
        latest_verdict: p.verdict,
      })),
      created_at: "2025-01-15T10:00:00Z",
    }),
  );
}

function run(id: string, projectId: string, verdict: string, startedAt: string, sha = id) {
  return {
    id,
    project_id: projectId,
    commit_sha: sha,
    branch: "main",
    started_at: startedAt,
    verdict_outcome: verdict,
    total_findings: 1,
    new_findings: 1,
    existing_findings: 0,
    resolved_findings: 0,
    coverage_percent: 80,
    created_at: startedAt,
  };
}

const daysAgo = (n: number) => new Date(Date.now() - n * 86400000).toISOString();

describe("OverviewTab — verdict of the gavelspace", () => {
  it("passes when every project passes now, even if an older run failed", async () => {
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [
        run("cf-new", "p1", "pass", daysAgo(0)),
        run("cf-old", "p1", "fail", daysAgo(1)),
      ]),
    );
    renderOverview();

    expect(await screen.findByTestId("overview-verdict-pill")).toHaveTextContent(/passed/i);
    expect(screen.queryByTestId("overview-red-banner")).not.toBeInTheDocument();
  });

  it("shows the banner and the card of a failing project whose last run is not in the first page", async () => {
    const others = Array.from({ length: 250 }, (_, i) => run(`cf-o${i}`, "p2", "pass", daysAgo(0)));
    server.use(
      gavelspace([
        { id: "p1", verdict: "fail" },
        { id: "p2", verdict: "pass" },
      ]),
      pagedHandler("/api/v1/casefiles", (url) => {
        if (url.searchParams.get("project_id") === "p1") {
          return [
            run("cf-p1-last", "p1", "fail", daysAgo(30), "failsha1"),
            run("cf-p1-prev", "p1", "pass", daysAgo(31)),
          ];
        }
        return others;
      }),
    );
    renderOverview();

    expect(await screen.findByTestId("overview-red-banner")).toHaveTextContent("p1");
    expect(await screen.findByText(/failsha/)).toBeInTheDocument();
    expect(screen.getByTestId("overview-verdict-pill")).toHaveTextContent(/failed/i);
  });
});

describe("OverviewTab — history", () => {
  it("follows pages only until a run older than the first day of the series", async () => {
    const requests: URL[] = [];
    const items = [
      ...Array.from({ length: 250 }, (_, i) => run(`cf-n${i}`, "p1", "pass", daysAgo(0))),
      ...Array.from({ length: 200 }, (_, i) => run(`cf-x${i}`, "p1", "pass", daysAgo(40))),
    ];
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", items, { requests }),
    );
    renderOverview();

    await screen.findByTestId("overview-verdict-pill");
    expect(requests).toHaveLength(2);
  });
});
