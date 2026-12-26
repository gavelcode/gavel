import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler } from "@/test/paged-handler";
import { viewerPermissions } from "@/test/permissions";
import { GavelspaceDetailPage } from "./gavelspace-detail";
import { GavelspacesPage } from "./gavelspaces";
import { ProjectsTab } from "./gavelspace/projects";

const detail = {
  name: "acme corp/x",
  projects: [{ id: "proj-1", key: "core", name: "Core", default_branch: "main", latest_verdict: "pass" }],
  created_at: "2025-01-15T10:00:00Z",
};

const wireProject = {
  id: "proj-1",
  key: "core",
  name: "Core",
  default_branch: "main",
  latest_verdict: "pass",
  total_findings: 0,
  created_at: "2025-01-01T00:00:00Z",
};

function renderProjects(auth = {}) {
  server.use(
    http.get("/api/v1/gavelspaces/:name", () => HttpResponse.json(detail)),
    pagedHandler("/api/v1/projects", [wireProject]),
  );
  return renderApp(
    <Routes>
      <Route path="/gavelspaces" element={<div>the list</div>} />
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="projects" element={<ProjectsTab />} />
      </Route>
    </Routes>,
    { route: `/gavelspaces/${encodeURIComponent(detail.name)}/projects`, auth },
  );
}

const viewer = {
  user: {
    id: 2,
    email: "viewer@local",
    displayName: "Viewer",
    role: "viewer" as const,
    mustChangePassword: false,
    permissions: viewerPermissions,
  },
};

describe("taking a project out of a gavelspace", () => {
  it("asks first, says what is kept, and sends the delete of that project", async () => {
    const user = userEvent.setup();
    const deleted: string[] = [];
    server.use(
      http.delete("/api/v1/gavelspaces/:name/projects/:id", ({ params }) => {
        deleted.push(`${params.name}/${params.id}`);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderProjects();

    await user.click(await screen.findByRole("button", { name: "Remove from gavelspace" }));
    expect(
      screen.getByText("Its runs are kept. If gavel.yaml still lists it, the next run adds it back."),
    ).toBeInTheDocument();
    expect(deleted).toEqual([]);

    await user.click(screen.getAllByRole("button", { name: "Remove from gavelspace" })[1]);

    await waitFor(() => expect(deleted).toEqual(["acme corp/x/proj-1"]));
  });

  it("does nothing when the question is cancelled", async () => {
    const user = userEvent.setup();
    let called = false;
    server.use(
      http.delete("/api/v1/gavelspaces/:name/projects/:id", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderProjects();

    await user.click(await screen.findByRole("button", { name: "Remove from gavelspace" }));
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(called).toBe(false);
    expect(screen.queryByText(/Its runs are kept/)).not.toBeInTheDocument();
  });

  it("shows the refusal of the server", async () => {
    const user = userEvent.setup();
    server.use(
      http.delete("/api/v1/gavelspaces/:name/projects/:id", () =>
        HttpResponse.json({ title: "project is not in the gavelspace" }, { status: 404 }),
      ),
    );
    renderProjects();

    await user.click(await screen.findByRole("button", { name: "Remove from gavelspace" }));
    await user.click(screen.getAllByRole("button", { name: "Remove from gavelspace" })[1]);

    expect(await screen.findByRole("alert")).toHaveTextContent("project is not in the gavelspace");
  });

  it("offers nothing to someone who cannot administer", async () => {
    renderProjects(viewer);

    await screen.findByRole("link", { name: "Core" });
    expect(screen.queryByRole("button", { name: "Remove from gavelspace" })).not.toBeInTheDocument();
  });

  it("links the project by its encoded key", async () => {
    renderProjects();

    const link = await screen.findByRole("link", { name: "Core" });
    expect(link).toHaveAttribute("href", "/projects/core");
  });
});

describe("deleting a gavelspace", () => {
  it("asks first, says the projects are kept, deletes the encoded name and goes to the list", async () => {
    const user = userEvent.setup();
    const deleted: string[] = [];
    server.use(
      http.delete("/api/v1/gavelspaces/:name", ({ request }) => {
        deleted.push(new URL(request.url).pathname);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderProjects();

    await user.click(await screen.findByRole("button", { name: "Delete gavelspace" }));
    expect(screen.getByText("The projects and their runs are kept.")).toBeInTheDocument();
    expect(deleted).toEqual([]);

    await user.click(screen.getByRole("button", { name: "Delete gavelspace" }));

    expect(await screen.findByText("the list")).toBeInTheDocument();
    expect(deleted).toEqual(["/api/v1/gavelspaces/acme%20corp%2Fx"]);
  });

  it("offers nothing to someone who cannot administer", async () => {
    renderProjects(viewer);

    await screen.findByRole("link", { name: "Core" });
    expect(screen.queryByRole("button", { name: "Delete gavelspace" })).not.toBeInTheDocument();
  });
});

describe("the list of gavelspaces", () => {
  it("links a gavelspace by its encoded name", async () => {
    const user = userEvent.setup();
    server.use(
      pagedHandler("/api/v1/gavelspaces", [{ name: "acme corp/x", project_count: 1, created_at: "2025-01-15T10:00:00Z" }]),
    );
    renderApp(
      <Routes>
        <Route path="/gavelspaces" element={<GavelspacesPage />} />
        <Route path="/gavelspaces/:name" element={<div>detail of the gavelspace</div>} />
      </Routes>,
      { route: "/gavelspaces" },
    );

    await user.click(await screen.findByText("acme corp/x"));

    expect(await screen.findByText("detail of the gavelspace")).toBeInTheDocument();
  });

  it("says that a run registers the first one and which scope the token needs", async () => {
    server.use(pagedHandler("/api/v1/gavelspaces", []));
    renderApp(<GavelspacesPage />);

    expect(await screen.findByText("No gavelspaces found")).toBeInTheDocument();
    expect(screen.getByText("project_sync")).toBeInTheDocument();
    expect(screen.getByText("gavel judge --server")).toBeInTheDocument();
  });
});
