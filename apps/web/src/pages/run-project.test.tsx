import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler, wireFindings } from "@/test/paged-handler";
import { AppLayout } from "@/app/layout/sidebar";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { CaseFilesTab } from "./gavelspace/case-files";
import { FindingsTab } from "./gavelspace/findings";
import { ActivityFeed } from "./gavelspace/activity-feed";
import { CaseFileDetailPage } from "./casefile-detail";
import type { CaseFile } from "@/entities/casefile/model";

const run = (id: string, projectKey: string) => ({
  id, project_id: `proj-${projectKey}`, project_key: projectKey, commit_sha: "abc1234", branch: "main",
  started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: 1, new_findings: 0,
  existing_findings: 1, resolved_findings: 0, coverage_percent: 80, absolute: false,
  created_at: "2025-03-01T10:00:00Z",
});

describe("every run says its project", () => {
  it("in the Case Files tab, with a link to the project", async () => {
    server.use(
      http.get("/api/v1/casefiles", () =>
        HttpResponse.json({ items: [run("cf-1", "payments-api"), run("cf-2", "web-store")], next_cursor: null }),
      ),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="case-files" element={<CaseFilesTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/shop/case-files" },
    );
    const link = await screen.findByRole("link", { name: "payments-api" });
    expect(link).toHaveAttribute("href", "/projects/payments-api");
    expect(screen.getByRole("link", { name: "web-store" })).toHaveAttribute("href", "/projects/web-store");
  });

  it("in Recent activity, as a link beside the run and not inside it", () => {
    const casefiles = [
      { id: "cf-1", projectId: "p", projectKey: "payments-api", commitSha: "abc1234", branch: "main", startedAt: "", verdictOutcome: "pass", totalFindings: 0, newFindings: 0, existingFindings: 0, resolvedFindings: 0, coveragePercent: null, absolute: false, createdAt: "2025-03-01T10:00:00Z", scope: null },
    ] satisfies CaseFile[];
    renderApp(<ActivityFeed casefiles={casefiles} />);
    const project = screen.getByRole("link", { name: "payments-api" });
    expect(project).toHaveAttribute("href", "/projects/payments-api");
    expect(project.closest("a[data-testid='activity-feed-row']")).toBeNull();
    expect(screen.getByTestId("activity-feed-row")).toHaveAttribute("href", "/casefiles/cf-1");
  });

  it("in the page of the run, with a link to the project", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id", ({ params }) =>
        HttpResponse.json({ ...run(params.id as string, "payments-api"), evidences: [], rulings: [] }),
      ),
    );
    renderApp(
      <Routes>
        <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
      </Routes>,
      { route: "/casefiles/cf-aaa-111" },
    );
    const link = await screen.findByRole("link", { name: "payments-api" });
    expect(link).toHaveAttribute("href", "/projects/payments-api");
  });

  it("in the Findings tab, in the list and in the details", async () => {
    server.use(
      pagedHandler(
        "/api/v1/findings",
        wireFindings(2).map((finding, index) => ({ ...finding, project_key: index === 0 ? "payments-api" : "web-store" })),
      ),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="findings" element={<FindingsTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/shop/findings" },
    );
    expect((await screen.findAllByText("payments-api")).length).toBeGreaterThanOrEqual(2);
    expect(screen.getByText("web-store")).toBeInTheDocument();
    const details = screen.getByText("Details").parentElement!;
    expect(within(details).getByRole("link", { name: "payments-api" })).toHaveAttribute("href", "/projects/payments-api");
  });

  it("in the search, for a finding and for a run", async () => {
    server.use(
      http.get("/api/v1/search", () =>
        HttpResponse.json({
          results: [
            { type: "finding", id: "fp1", title: "errcheck", subtitle: "handler.go:11", project_key: "payments-api", case_file_id: "cf-1" },
            { type: "casefile", id: "cf-1", title: "abc1234", subtitle: "main · 3 findings", project_key: "payments-api", case_file_id: "cf-1" },
          ],
        }),
      ),
    );
    const user = userEvent.setup();
    renderApp(
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="/" element={<div>Home</div>} />
        </Route>
      </Routes>,
    );
    await user.keyboard("{Meta>}k{/Meta}");
    await user.type(screen.getByPlaceholderText(/search/i), "err");
    const results = await screen.findAllByTestId("search-result");
    expect(results).toHaveLength(2);
    for (const result of results) expect(result).toHaveTextContent("payments-api");
  });
});
