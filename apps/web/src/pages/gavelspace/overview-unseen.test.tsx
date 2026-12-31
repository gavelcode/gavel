import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { OverviewTab } from "./overview";

function renderOverview() {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route index element={<OverviewTab />} />
      </Route>
    </Routes>,
    { route: "/gavelspaces/acme" },
  );
}

const now = new Date().toISOString();
const project = (key: string, verdict: string, total: number | null) => ({
  id: `id-${key}`, key, name: key, default_branch: "main", latest_verdict: verdict, judged_by_gate: true, total_findings: total, created_at: now,
});
const projectRef = ({ total_findings: _total, created_at: _created, ...rest }: ReturnType<typeof project>) => rest;

function serve(projects: ReturnType<typeof project>[]) {
  server.use(
    http.get("/api/v1/gavelspaces/:name", () => HttpResponse.json({ name: "acme", projects: projects.map(projectRef), created_at: now })),
    http.get("/api/v1/projects", () => HttpResponse.json({ items: projects, next_cursor: null })),
    http.get("/api/v1/casefiles", () =>
      HttpResponse.json({
        items: [{ id: "cf-1", project_id: "id-pay", project_key: "pay", commit_sha: "abc1234", branch: "main", started_at: now, verdict_outcome: "pass", total_findings: 10, new_findings: 0, existing_findings: 10, resolved_findings: 0, absolute: false, incomplete: false, created_at: now }],
        next_cursor: null,
      }),
    ),
  );
}

describe("the findings of the overview", () => {
  it("says next to the total which projects were not measured and which were never analysed", async () => {
    serve([project("pay", "pass", 10), project("auth", "pass", null), project("fresh", "", 0)]);
    renderOverview();
    expect(await screen.findByTestId("overview-findings-total")).toHaveTextContent("10 findings");
    const unseen = screen.getByTestId("overview-findings-unseen");
    expect(unseen).toHaveTextContent("1 project not measured: auth");
    expect(unseen).toHaveTextContent("1 project not analysed yet: fresh");
  });

  it("says nothing when every project was measured", async () => {
    serve([project("pay", "pass", 10), project("auth", "pass", 0)]);
    renderOverview();
    expect(await screen.findByTestId("overview-findings-total")).toHaveTextContent("10 findings");
    expect(screen.queryByTestId("overview-findings-unseen")).not.toBeInTheDocument();
  });

  it("does not say 0 when no project was measured", async () => {
    serve([project("pay", "pass", null)]);
    renderOverview();
    expect(await screen.findByTestId("overview-findings-total")).toHaveTextContent("Findings not measured");
    expect(screen.getByTestId("overview-findings")).not.toHaveTextContent("0 findings");
  });

  it("says that the figures failed with Try again, not 0, and recovers", async () => {
    serve([project("pay", "pass", 10)]);
    let failing = true;
    server.use(http.get("/api/v1/projects", () => (failing ? HttpResponse.json({ title: "boom" }, { status: 500 }) : HttpResponse.json({ items: [project("pay", "pass", 10)], next_cursor: null }))));
    renderOverview();
    const part = await screen.findByTestId("overview-findings");
    const alert = await within(part).findByRole("alert");
    expect(alert).toHaveTextContent("Could not load the findings of the projects.");
    expect(screen.queryByTestId("overview-findings-total")).not.toBeInTheDocument();
    failing = false;
    await userEvent.setup().click(within(alert).getByRole("button", { name: "Try again" }));
    expect(await screen.findByTestId("overview-findings-total")).toHaveTextContent("10 findings");
  });

  it("says that the runs failed in their part, and keeps the rest", async () => {
    serve([project("pay", "pass", 10)]);
    server.use(http.get("/api/v1/casefiles", () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    renderOverview();
    expect(await screen.findByText("Could not load the case files.")).toBeInTheDocument();
    expect(screen.getByTestId("overview-verdict-pill")).toHaveTextContent("Passed");
    expect(screen.queryByText("No case files yet.")).not.toBeInTheDocument();
  });
});

describe("a failing project", () => {
  const failing = { ...project("pay", "fail", 3), analysed_branch: "release" };

  function serveFailing(why: "ok" | "fail") {
    server.use(
      http.get("/api/v1/gavelspaces/:name", () => HttpResponse.json({ name: "acme", projects: [projectRef(failing)], created_at: now })),
      http.get("/api/v1/projects", () => HttpResponse.json({ items: [failing], next_cursor: null })),
      http.get("/api/v1/casefiles", ({ request }) => {
        const branch = new URL(request.url).searchParams.get("branch");
        const items = branch === null || branch === "release"
          ? [{ id: "cf-1", project_id: "id-pay", project_key: "pay", commit_sha: "abc1234", branch: "release", started_at: now, verdict_outcome: "fail", total_findings: 3, new_findings: 1, existing_findings: 2, resolved_findings: 0, absolute: false, incomplete: false, created_at: now }]
          : [];
        return HttpResponse.json({ items, next_cursor: null });
      }),
      http.get("/api/v1/casefiles/:id", () =>
        why === "fail"
          ? HttpResponse.json({ title: "boom" }, { status: 500 })
          : HttpResponse.json({ id: "cf-1", project_id: "id-pay", commit_sha: "abc1234", branch: "release", started_at: now, verdict_outcome: "fail", total_findings: 3, new_findings: 1, existing_findings: 2, resolved_findings: 0, absolute: false, incomplete: false, created_at: now, rulings: [{ subtype: "code_quality", passed: false, state: "failed", detail: "1 new error" }], evidences: [] }),
      ),
    );
  }

  it("shows its card from the branch of its verdict, not from the one the project follows now", async () => {
    serveFailing("ok");
    renderOverview();
    const card = await screen.findByTestId("failing-project-card");
    expect(card).toHaveTextContent("release");
    expect(await within(card).findByText("code_quality")).toBeInTheDocument();
  });

  it("says that the reasons could not be loaded, with Try again", async () => {
    serveFailing("fail");
    renderOverview();
    const card = await screen.findByTestId("failing-project-card");
    expect(await within(card).findByRole("alert")).toHaveTextContent("Could not load the reasons it failed.");
    expect(within(card).getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
