import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { pagedHandler, wireCaseFiles, wireFindings } from "@/test/paged-handler";
import { ProjectDetailPage } from "./project-detail";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthContext } from "@/entities/user/use-auth";
import { ThemeProvider } from "@/shared/lib/theme";
import { render } from "@testing-library/react";
import { adminPermissions } from "@/test/permissions";

function renderDetailPage(key = "//services/payment/...") {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <AuthContext.Provider value={{
        user: { id: 1, email: "admin@local", displayName: "Admin", role: "admin", mustChangePassword: false, permissions: adminPermissions },
        loading: false,
        login: async () => {},
        logout: async () => {},
      }}>
        <ThemeProvider>
          <MemoryRouter initialEntries={[`/projects/${encodeURIComponent(key)}`]}>
            <Routes>
              <Route path="/projects/:key" element={<ProjectDetailPage />} />
              <Route path="/casefiles/:id" element={<div>CaseFile Detail</div>} />
            </Routes>
          </MemoryRouter>
        </ThemeProvider>
      </AuthContext.Provider>
    </QueryClientProvider>,
  );
}

describe("Project Detail — the branch that stands in", () => {
  it("says next to the figure which former branch it is of until the followed one has a run", async () => {
    server.use(
      http.get("/api/v1/projects/:key", () =>
        HttpResponse.json({
          id: "proj-aaa-111", key: "//services/payment/...", name: "Payment", default_branch: "main", analysed_branch: "master",
          latest_verdict: "pass", judged_by_gate: true, total_findings: 3, created_at: "2025-01-01T00:00:00Z",
          target_pattern: "//services/payment/...", languages: ["go"], quality_gate_rules: [], quality_gate_decided: true, severity_counts: { error: 3 },
        }),
      ),
    );
    renderDetailPage();

    expect(await screen.findByTestId("project-branch-note")).toHaveTextContent("from master: main has no run yet");
  });

  it("says nothing when the figure is of the followed branch", async () => {
    renderDetailPage();

    await screen.findAllByText("Payment");
    expect(screen.queryByTestId("project-branch-note")).not.toBeInTheDocument();
  });
});

describe("Project Detail", () => {
  it("should load project data from API", async () => {
    renderDetailPage();
    const headings = await screen.findAllByText("Payment");
    expect(headings.length).toBeGreaterThanOrEqual(1);
  });

  it("should show project name and key", async () => {
    renderDetailPage();
    await screen.findAllByText("Payment");
    const keyElements = screen.getAllByText(/\/\/services\/payment/);
    expect(keyElements.length).toBeGreaterThanOrEqual(1);
  });

  it("should show recent case files section", async () => {
    renderDetailPage();
    expect(await screen.findByText("Recent Case Files")).toBeInTheDocument();
    expect(await screen.findByText("abc1234")).toBeInTheDocument();
  });

  it("marks an absolute run among the recent case files", async () => {
    server.use(
      http.get("/api/v1/casefiles", () =>
        HttpResponse.json({
          items: [
            { ...wireCaseFiles(2)[0], commit_sha: "plain00", absolute: false },
            { ...wireCaseFiles(2)[1], commit_sha: "whole00", absolute: true },
          ],
          total: 2,
        }),
      ),
    );

    renderDetailPage();

    await screen.findByText("whole00");
    expect(screen.getAllByText("absolute")).toHaveLength(1);
  });

  it("should show findings section", async () => {
    renderDetailPage();
    expect(await screen.findByText("UnusedVariable")).toBeInTheDocument();
  });

  it("should show coverage trend chart when coverage data exists", async () => {
    renderDetailPage();
    expect(await screen.findByText("Coverage trend")).toBeInTheDocument();
  });

  it("asks for the coverage trend of the default branch and lists the runs of every branch", async () => {
    const asked: URLSearchParams[] = [];
    server.use(
      http.get("/api/v1/casefiles", ({ request }) => {
        asked.push(new URL(request.url).searchParams);
        return HttpResponse.json({ items: [], total: 0 });
      }),
    );

    renderDetailPage();

    await waitFor(() => {
      expect(asked.find((query) => query.get("limit") === "20")?.get("branch")).toBe("main");
    });
    expect(asked.find((query) => query.get("limit") === "20")?.get("only_state")).toBe("true");
    expect(asked.find((query) => query.get("limit") === "5")?.get("branch")).toBeNull();
    expect(asked.find((query) => query.get("limit") === "5")?.get("only_state")).toBeNull();
  });

  it("should navigate to casefile detail on click", async () => {
    renderDetailPage();
    await screen.findByText("abc1234");

    const casefileLinks = screen.getAllByRole("link");
    const casefileLink = casefileLinks.find((l) => l.getAttribute("href")?.startsWith("/casefiles/"));
    expect(casefileLink).toBeDefined();
  });
});

describe("Project Detail — what the project analyses", () => {
  const stateRun = (scope?: { pattern: string; excludes?: string[] }, commit = "state00") => ({
    ...wireCaseFiles(1)[0],
    commit_sha: commit,
    ...(scope ? { scope } : {}),
  });

  function answerTrend(items: unknown[]) {
    server.use(
      http.get("/api/v1/casefiles", ({ request }) => {
        const only = new URL(request.url).searchParams.get("only_state");
        return HttpResponse.json({ items: only === "true" ? items : [], total: items.length });
      }),
    );
  }

  it("shows the pattern and the excludes of the latest run that is the state of the default branch", async () => {
    answerTrend([stateRun({ pattern: "//new/...", excludes: ["//new/gen/...", "//new/old/..."] })]);

    renderDetailPage();

    expect(await screen.findByText("//new/...")).toBeInTheDocument();
    expect(screen.getByText("//new/gen/..., //new/old/...")).toBeInTheDocument();
    expect(screen.queryByText("//services/payment/...", { selector: "dd" })).not.toBeInTheDocument();
  });

  it("takes the latest run that says its scope when the newest one does not", async () => {
    answerTrend([stateRun(undefined, "silent0"), stateRun({ pattern: "//older/..." }, "older00")]);

    renderDetailPage();

    expect(await screen.findByText("//older/...")).toBeInTheDocument();
  });

  it("shows the pattern of the project only when no run says it", async () => {
    answerTrend([stateRun(undefined)]);

    renderDetailPage();

    expect(await screen.findByText("//services/payment/...", { selector: "dd" })).toBeInTheDocument();
    expect(screen.queryByText("Excludes")).not.toBeInTheDocument();
  });

  it("shows the pattern of the project while there is no run at all", async () => {
    answerTrend([]);

    renderDetailPage();

    expect(await screen.findByText("//services/payment/...", { selector: "dd" })).toBeInTheDocument();
  });
});

describe("Project Detail — findings", () => {
  it("titles the list with the project total and reads it to the end", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/findings", wireFindings(120)));
    renderDetailPage();

    expect(await screen.findByText("Findings (12)")).toBeInTheDocument();
    await screen.findByText("message 0");
    expect(screen.getAllByText(/^message \d+$/)).toHaveLength(50);

    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByText(/^message \d+$/)).toHaveLength(100));
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByText(/^message \d+$/)).toHaveLength(120));
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });
});

describe("Project Detail — finding status", () => {
  it("says a finding of a run that was not compared is `not compared`, in the neutral tone", async () => {
    server.use(
      pagedHandler("/api/v1/findings", wireFindings(1).map((finding) => ({ ...finding, status: "not_compared" }))),
    );
    renderDetailPage();

    const badge = await screen.findByText("not compared");

    expect(badge).toHaveClass("bg-muted");
  });

  it("keeps new in the danger tone and existing in the warning one", async () => {
    server.use(
      pagedHandler("/api/v1/findings", [
        ...wireFindings(1).map((finding) => ({ ...finding, status: "new" })),
        ...wireFindings(1, "pmd", 1).map((finding) => ({ ...finding, status: "existing" })),
      ]),
    );
    renderDetailPage();

    expect(await screen.findByText("new")).toHaveClass("text-danger");
    expect(await screen.findByText("existing")).toHaveClass("text-warning");
  });
});
