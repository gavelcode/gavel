import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { ProjectsTab } from "./projects";

function wireProjects(count: number) {
  return Array.from({ length: count }, (_, i) => ({
    id: `proj-${i}`,
    key: `//svc/p${i}/...`,
    name: `Project ${i}`,
    default_branch: "main",
    latest_verdict: "pass",
    total_findings: 0,
    created_at: "2025-01-01T00:00:00Z",
  }));
}

describe("ProjectsTab — the branch that stands in", () => {
  function renderTab(items: object[]) {
    server.use(
      http.get("/api/v1/gavelspaces/:name", ({ params }) =>
        HttpResponse.json({
          name: params.name,
          projects: [{ id: "proj-0", key: "//svc/p0/...", name: "Project 0", latest_verdict: "pass" }],
          created_at: "2025-01-15T10:00:00Z",
        }),
      ),
      pagedHandler("/api/v1/projects", items),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="projects" element={<ProjectsTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/acme-corp/projects" },
    );
  }

  it("says which former branch the figure is of until the followed one has a run", async () => {
    renderTab([{ ...wireProjects(1)[0], analysed_branch: "master" }]);

    expect(await screen.findByText("from master: main has no run yet")).toBeInTheDocument();
  });

  it("says nothing when the figure is of the followed branch", async () => {
    renderTab(wireProjects(1));

    await screen.findByRole("link", { name: "Project 0" });
    expect(screen.queryByText(/has no run yet/)).not.toBeInTheDocument();
  });
});

describe("ProjectsTab", () => {
  it("lists a project of the gavelspace that is beyond the first 200 of the server", async () => {
    server.use(
      http.get("/api/v1/gavelspaces/:name", ({ params }) =>
        HttpResponse.json({
          name: params.name,
          projects: [{ id: "proj-249", key: "//svc/p249/...", name: "Project 249", latest_verdict: "pass" }],
          created_at: "2025-01-15T10:00:00Z",
        }),
      ),
      pagedHandler("/api/v1/projects", wireProjects(250)),
    );

    renderApp(
      <Routes>
        <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
          <Route path="projects" element={<ProjectsTab />} />
        </Route>
      </Routes>,
      { route: "/gavelspaces/acme-corp/projects" },
    );

    expect(await screen.findByRole("link", { name: "Project 249" })).toBeInTheDocument();
    expect(screen.queryByText("Project 3")).not.toBeInTheDocument();
  });
});
