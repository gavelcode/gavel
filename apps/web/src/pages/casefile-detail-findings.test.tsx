import { screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { pagedHandler, wireFindings } from "@/test/paged-handler";
import { CaseFileDetailPage } from "./casefile-detail";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthContext } from "@/entities/user/use-auth";
import { ThemeProvider } from "@/shared/lib/theme";
import { render } from "@testing-library/react";
import { adminPermissions } from "@/test/permissions";

function renderDetailPage(id = "cf-aaa-111") {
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
          <MemoryRouter initialEntries={[`/casefiles/${id}`]}>
            <Routes>
              <Route path="/casefiles/:id" element={<CaseFileDetailPage />} />
            </Routes>
          </MemoryRouter>
        </ThemeProvider>
      </AuthContext.Provider>
    </QueryClientProvider>,
  );
}

describe("CaseFile Detail — what the run looked at", () => {
  const detailWith = (scope?: { pattern: string; excludes?: string[] }) =>
    http.get("/api/v1/casefiles/:id", ({ params }) =>
      HttpResponse.json({
        id: params.id, project_id: "proj-aaa-111", commit_sha: "abc1234", branch: "main",
        started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: 3,
        new_findings: 1, existing_findings: 2, resolved_findings: 0, coverage_percent: 82.5,
        absolute: false, created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [],
        ...(scope ? { scope } : {}),
      }),
    );

  it("shows the pattern and the excludes next to the commit and the branch", async () => {
    server.use(detailWith({ pattern: "//new/...", excludes: ["//new/gen/..."] }));

    renderDetailPage();

    expect(await screen.findByText("//new/...")).toBeInTheDocument();
    expect(screen.getByText(/excluding \/\/new\/gen\/\.\.\./)).toBeInTheDocument();
  });

  it("says that it is not known what a run that did not say its scope looked at", async () => {
    server.use(detailWith());

    renderDetailPage();

    await screen.findByText("abc1234");
    expect(screen.getByTitle("What the run looked at")).toHaveTextContent("Not known what it looked at");
  });
});

describe("CaseFile Detail — absolute run", () => {
  it("shows no badge for a normal run", async () => {
    renderDetailPage();
    await screen.findByText("UnusedVariable");
    expect(screen.queryByText("absolute")).not.toBeInTheDocument();
  });

  it("marks an absolute run beside its verdict", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id", ({ params }) =>
        HttpResponse.json({
          id: params.id, project_id: "proj-aaa-111", commit_sha: "abc1234", branch: "main",
          started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", total_findings: 3,
          new_findings: 1, existing_findings: 2, resolved_findings: 0, coverage_percent: 82.5,
          absolute: true, created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [],
        }),
      ),
    );

    renderDetailPage();

    expect(await screen.findByText("absolute")).toBeInTheDocument();
  });
});

function serveRulings(rulings: { subtype: string; passed: boolean; detail: string; state?: string }[]) {
  server.use(
    http.get("/api/v1/casefiles/:id", ({ params }) =>
      HttpResponse.json({
        id: params.id, project_id: "proj-aaa-111", commit_sha: "abc1234", branch: "main",
        started_at: "2025-03-01T09:59:00Z", verdict_outcome: "fail", total_findings: 3,
        new_findings: 1, existing_findings: 2, resolved_findings: 0, coverage_percent: null,
        absolute: false, created_at: "2025-03-01T10:00:00Z", evidences: [], rulings,
      }),
    ),
  );
}

describe("CaseFile Detail — rulings", () => {
  it("says why a failed run failed", async () => {
    serveRulings([
      { subtype: "coverage", passed: false, detail: "coverage was not measured: no data" },
      { subtype: "code_quality", passed: true, detail: "" },
    ]);

    renderDetailPage();

    const rulings = await screen.findByRole("region", { name: "Quality gate rulings" });
    expect(within(rulings).getByText("coverage")).toBeInTheDocument();
    expect(within(rulings).getByText("Failed")).toBeInTheDocument();
    expect(within(rulings).getByText("coverage was not measured: no data")).toBeInTheDocument();
    expect(within(rulings).getByText("code_quality")).toBeInTheDocument();
    expect(within(rulings).getByText("Passed")).toBeInTheDocument();
  });

  it("does not call an incomplete analysis passed", async () => {
    serveRulings([
      { subtype: "tool_execution", passed: true, state: "incomplete", detail: "archtest (typescript): analysed nothing in this project" },
    ]);

    renderDetailPage();

    const rulings = await screen.findByRole("region", { name: "Quality gate rulings" });
    expect(within(rulings).getByText("Incomplete")).toBeInTheDocument();
    expect(within(rulings).queryByText("Passed")).not.toBeInTheDocument();
    expect(within(rulings).getByText(/analysed nothing in this project/)).toBeInTheDocument();
  });

  it("does not call a rule that was not evaluated passed", async () => {
    serveRulings([
      { subtype: "coverage", passed: true, state: "not_evaluated", detail: "" },
    ]);

    renderDetailPage();

    const rulings = await screen.findByRole("region", { name: "Quality gate rulings" });
    expect(within(rulings).getByText("Not evaluated")).toBeInTheDocument();
    expect(within(rulings).queryByText("Passed")).not.toBeInTheDocument();
  });

  it("reads the state and not the text of the detail", async () => {
    serveRulings([
      { subtype: "tool_execution", passed: true, state: "passed", detail: "incomplete analysis is only text here" },
    ]);

    renderDetailPage();

    const rulings = await screen.findByRole("region", { name: "Quality gate rulings" });
    expect(within(rulings).getByText("Passed")).toBeInTheDocument();
  });

  it("shows no rulings card when the run has none", async () => {
    serveRulings([]);

    renderDetailPage();

    await screen.findByText("UnusedVariable");
    expect(screen.queryByRole("region", { name: "Quality gate rulings" })).not.toBeInTheDocument();
  });
});

describe("CaseFile Detail — Findings", () => {
  it("should load casefile and findings from API", async () => {
    renderDetailPage();
    expect(await screen.findByText("UnusedVariable")).toBeInTheDocument();
    expect(screen.getByText("NP_NULL_ON_SOME_PATH")).toBeInTheDocument();
    expect(screen.getByText("EmptyCatchBlock")).toBeInTheDocument();
  });

  it("should show commit SHA, branch, verdict in header", async () => {
    renderDetailPage();
    expect(await screen.findByText("abc1234")).toBeInTheDocument();
    expect(screen.getByText("main")).toBeInTheDocument();
    expect(screen.getByText("Passed")).toBeInTheDocument();
  });

  it("should show findings table with severity badges", async () => {
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    const warningBadges = screen.getAllByText("warning");
    expect(warningBadges.length).toBeGreaterThanOrEqual(1);
    const errorBadges = screen.getAllByText("error");
    expect(errorBadges.length).toBeGreaterThanOrEqual(2);
  });

  it("should filter findings by severity", async () => {
    const user = userEvent.setup();
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    const severityDropdown = screen.getByLabelText("Filter by severity");
    await user.selectOptions(severityDropdown, "error");

    expect(screen.queryByText("UnusedVariable")).not.toBeInTheDocument();
    expect(screen.getByText("NP_NULL_ON_SOME_PATH")).toBeInTheDocument();
    expect(screen.getByText("EmptyCatchBlock")).toBeInTheDocument();
  });

  it("should filter findings by tool", async () => {
    const user = userEvent.setup();
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    const toolDropdown = screen.getByLabelText("Filter by tool");
    await user.selectOptions(toolDropdown, "spotbugs");

    expect(screen.queryByText("UnusedVariable")).not.toBeInTheDocument();
    expect(screen.getByText("NP_NULL_ON_SOME_PATH")).toBeInTheDocument();
    expect(screen.queryByText("EmptyCatchBlock")).not.toBeInTheDocument();
  });

  it("should show finding count and stats", async () => {
    renderDetailPage();
    await screen.findByText("UnusedVariable");
    expect(screen.getByText("3 finding(s)")).toBeInTheDocument();
  });

  it("should filter findings by file path input", async () => {
    const user = userEvent.setup();
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    const fileInput = screen.getByLabelText("Filter by file path");
    await user.type(fileInput, "auth");

    expect(screen.queryByText("UnusedVariable")).not.toBeInTheDocument();
    expect(screen.getByText("NP_NULL_ON_SOME_PATH")).toBeInTheDocument();
  });
});

describe("CaseFile Detail — more findings than a page", () => {
  const many = [
    ...wireFindings(240, "pmd"),
    ...wireFindings(1, "rare-tool", 240),
    ...wireFindings(9, "pmd", 241),
  ];

  it("counts, lists tools and filters over every finding, rendering 200 rows at a time", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/findings", many));
    renderDetailPage();

    await waitFor(() => expect(screen.getByText("250 finding(s)")).toBeInTheDocument());
    expect(screen.getAllByRole("row")).toHaveLength(201);
    expect(screen.getByText("Showing the first 200")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(251));
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();

    const toolSelect = screen.getByLabelText("Filter by tool");
    expect(within(toolSelect).getByRole("option", { name: "rare-tool" })).toBeInTheDocument();
    await user.selectOptions(toolSelect, "rare-tool");
    expect(screen.getByText("1 finding(s)")).toBeInTheDocument();
    expect(screen.getAllByRole("row")).toHaveLength(2);
  });

  it("goes back to the first 200 when a filter changes", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/findings", many));
    renderDetailPage();

    await waitFor(() => expect(screen.getByText("250 finding(s)")).toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(251));

    await user.selectOptions(screen.getByLabelText("Filter by severity"), "warning");
    expect(screen.getAllByRole("row")).toHaveLength(201);
    expect(screen.getByText("Showing the first 200")).toBeInTheDocument();
  });
});

describe("CaseFile Detail — a run that is no longer there", () => {
  it("says the run is gone instead of counting zero findings", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id", () => HttpResponse.json({ title: "case file not found" }, { status: 404 })),
      http.get("/api/v1/findings", () => HttpResponse.json({ title: "case file not found" }, { status: 404 })),
    );

    renderDetailPage();

    expect(await screen.findByText(/this run is no longer there/i)).toBeInTheDocument();
    expect(screen.queryByText(/0 finding/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/no findings/i)).not.toBeInTheDocument();
  });
});

describe("CaseFile Detail — the file path filter", () => {
  it("matches any part of the path, whatever the case", async () => {
    const user = userEvent.setup();
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    await user.type(screen.getByLabelText("Filter by file path"), "PAYMENT/HAND");

    expect(screen.getAllByText(/services\/payment\/handler\.go/).length).toBeGreaterThan(0);
    expect(screen.queryByText(/services\/auth\/login\.go/)).not.toBeInTheDocument();
  });

  it("says no finding matches the filter, not that there are none", async () => {
    const user = userEvent.setup();
    renderDetailPage();
    await screen.findByText("UnusedVariable");

    await user.type(screen.getByLabelText("Filter by file path"), "nothing-like-this");

    expect(await screen.findByText("No finding matches this filter")).toBeInTheDocument();
    expect(screen.queryByText("No findings")).not.toBeInTheDocument();
  });
});
