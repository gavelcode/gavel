import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server } from "@/test/msw-server";
import { pagedHandler, wireFindings } from "@/test/paged-handler";
import { CaseFileDiffPage } from "./casefile-diff";
import { Routes, Route, MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AuthContext } from "@/entities/user/use-auth";
import { ThemeProvider } from "@/shared/lib/theme";
import { render } from "@testing-library/react";
import { adminPermissions } from "@/test/permissions";

function renderDiffPage(baseId = "cf-aaa-111", compareId = "cf-bbb-222") {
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
          <MemoryRouter initialEntries={[`/casefiles/${baseId}/diff/${compareId}`]}>
            <Routes>
              <Route path="/casefiles/:id/diff/:compareId" element={<CaseFileDiffPage />} />
              <Route path="/casefiles/:id" element={<div>CaseFile Detail</div>} />
            </Routes>
          </MemoryRouter>
        </ThemeProvider>
      </AuthContext.Provider>
    </QueryClientProvider>,
  );
}

describe("CaseFileDiffPage", () => {
  beforeEach(() => {
    server.use(
      http.get("/api/v1/casefiles/:id", ({ params }) => {
        if (params.id === "cf-aaa-111") {
          return HttpResponse.json({
            id: "cf-aaa-111", project_id: "proj-aaa-111", commit_sha: "abc1234",
            branch: "main", started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass",
            total_findings: 3, new_findings: 1, existing_findings: 2, resolved_findings: 0,
            coverage_percent: 82.5, created_at: "2025-03-01T10:00:00Z",
          });
        }
        return HttpResponse.json({
          id: "cf-bbb-222", project_id: "proj-aaa-111", commit_sha: "def5678",
          branch: "main", started_at: "2025-02-28T09:59:00Z", verdict_outcome: "fail",
          total_findings: 5, new_findings: 3, existing_findings: 1, resolved_findings: 1,
          coverage_percent: 78.3, created_at: "2025-02-28T10:00:00Z",
        });
      }),
      http.get("/api/v1/findings", ({ request }) => {
        const url = new URL(request.url);
        const casefileId = url.searchParams.get("casefile_id");
        if (casefileId === "cf-aaa-111") {
          return HttpResponse.json({
            items: [
              { tool: "pmd", rule_id: "UnusedVariable", severity: "warning", file_path: "handler.go", line: 42, message: "Variable x unused", fingerprint: "fp1", status: "existing", source: "lint" },
              { tool: "pmd", rule_id: "EmptyCatch", severity: "error", file_path: "handler.go", line: 87, message: "Empty catch block", fingerprint: "fp2", status: "existing", source: "lint" },
            ],
            total: 2,
          });
        }
        return HttpResponse.json({
          items: [
            { tool: "pmd", rule_id: "UnusedVariable", severity: "warning", file_path: "handler.go", line: 42, message: "Variable x unused", fingerprint: "fp1", status: "existing", source: "lint" },
            { tool: "spotbugs", rule_id: "NullPointer", severity: "error", file_path: "login.go", line: 18, message: "Possible null dereference", fingerprint: "fp3", status: "new", source: "lint" },
          ],
          total: 2,
        });
      }),
    );
  });

  it("should render diff summary with correct counts", async () => {
    renderDiffPage();
    expect(await screen.findByText("Run Diff")).toBeInTheDocument();
    expect(await screen.findByText("Only in the compare run")).toBeInTheDocument();
    expect(await screen.findByText("Only in the base run")).toBeInTheDocument();
    expect(await screen.findByText("In both")).toBeInTheDocument();

    const summaryCards = screen.getAllByText("1").filter(
      (el) => el.classList.contains("text-2xl"),
    );
    expect(summaryCards).toHaveLength(3);
  });

  it("never calls resolved what is only absent from the other run", async () => {
    renderDiffPage();
    await screen.findByText("Run Diff");
    await screen.findByText("NullPointer");
    expect(screen.queryByText(/resolved/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/added/i)).not.toBeInTheDocument();
  });

  it("should show the findings only in the compare run", async () => {
    renderDiffPage();
    expect(await screen.findByText("Findings only in the compare run")).toBeInTheDocument();
    expect(await screen.findByText("NullPointer")).toBeInTheDocument();
  });

  it("should show the findings only in the base run", async () => {
    renderDiffPage();
    expect(await screen.findByText("Findings only in the base run")).toBeInTheDocument();
    expect(await screen.findByText("EmptyCatch")).toBeInTheDocument();
  });

  it("should show the findings in both runs", async () => {
    renderDiffPage();
    expect(await screen.findByText("Findings in both runs")).toBeInTheDocument();
    expect(await screen.findByText("UnusedVariable")).toBeInTheDocument();
  });
});

describe("CaseFileDiffPage — more findings than a page", () => {
  it("compares every finding, not the first page of each run", async () => {
    server.use(
      http.get("/api/v1/casefiles/:id", ({ params }) =>
        HttpResponse.json({
          id: params.id, project_id: "proj-aaa-111", commit_sha: `${params.id}`.slice(0, 7),
          branch: "main", started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass",
          total_findings: 250, new_findings: 0, existing_findings: 250, resolved_findings: 0,
          coverage_percent: 80, created_at: "2025-03-01T10:00:00Z",
        }),
      ),
      pagedHandler("/api/v1/findings", (url) =>
        url.searchParams.get("casefile_id") === "cf-aaa-111"
          ? wireFindings(250)
          : wireFindings(251),
      ),
    );
    renderDiffPage();

    await screen.findByText("Run Diff");
    await screen.findByText("Only in the compare run");
    const numbers = screen
      .getAllByText(/^\d+$/)
      .filter((el) => el.classList.contains("text-2xl"))
      .map((el) => el.textContent);
    expect(numbers).toEqual(["1", "0", "250"]);
  });
});

describe("CaseFileDiffPage — what the page does not see", () => {
  const run = (id: string, over: Record<string, unknown> = {}) => ({
    id, project_id: "p1", project_key: "payments", commit_sha: `${id}abcdef`.slice(0, 7), branch: "main",
    started_at: "2025-03-01T09:59:00Z", verdict_outcome: "pass", judged_by_gate: true, total_findings: 1,
    new_findings: 0, existing_findings: 1, resolved_findings: 0, coverage_percent: 80, absolute: false,
    incomplete: false, created_at: "2025-03-01T10:00:00Z", evidences: [], rulings: [], ...over,
  });

  function serve(runs: Record<string, Record<string, unknown> | "gone">) {
    server.use(
      http.get("/api/v1/casefiles/:id", ({ params }) => {
        const found = runs[String(params.id)];
        if (found === "gone" || found === undefined) return HttpResponse.json({ title: "not found" }, { status: 404 });
        return HttpResponse.json(found);
      }),
      http.get("/api/v1/findings", ({ request }) => {
        const id = new URL(request.url).searchParams.get("casefile_id") ?? "";
        if (runs[id] === "gone" || runs[id] === undefined) return HttpResponse.json({ title: "not found" }, { status: 404 });
        return HttpResponse.json({ items: [], total: 0 });
      }),
    );
  }

  it("names the run that is no longer there and counts nothing", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111"), "cf-bbb-222": "gone" });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-missing")).toHaveTextContent("The compare run (#cf-bbb-2) is no longer there.");
    expect(screen.queryByText("In both")).not.toBeInTheDocument();
    expect(screen.queryByText(/No findings/)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("names both when both are gone", async () => {
    serve({ "cf-aaa-111": "gone", "cf-bbb-222": "gone" });
    renderDiffPage();
    await screen.findAllByTestId("compare-run-missing");
    expect(screen.getAllByTestId("compare-run-missing")).toHaveLength(2);
  });

  it("keeps the error with Try again for a failure that is not a 404", async () => {
    server.use(http.get("/api/v1/casefiles/:id", () => HttpResponse.json({ title: "boom" }, { status: 500 })));
    renderDiffPage();
    expect(await screen.findByText("Could not load the findings to compare.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByTestId("compare-run-missing")).not.toBeInTheDocument();
  });

  it("says that nobody looked for findings and shows no counts", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111"), "cf-bbb-222": run("cf-bbb-222", { total_findings: null }) });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-unmeasured")).toHaveTextContent("Nobody looked for findings in the compare run");
    expect(screen.queryByText("Only in the base run")).not.toBeInTheDocument();
    expect(screen.queryByText(/No findings only in/)).not.toBeInTheDocument();
  });

  it("warns next to the run that analysed only part, and next to no other", async () => {
    serve({
      "cf-aaa-111": run("cf-aaa-111"),
      "cf-bbb-222": run("cf-bbb-222", { rulings: [{ subtype: "tool_execution", passed: false, state: "failed", detail: "semgrep: out of memory" }] }),
    });
    renderDiffPage();
    const compare = await screen.findByTestId("compare-run-compare");
    expect(compare).toHaveTextContent("may be not seen");
    expect(compare).toHaveTextContent("semgrep: out of memory");
    expect(screen.getByTestId("compare-run-base")).not.toHaveTextContent("may be not seen");
  });

  it("says what each run looked at when they differ, and says not known for a run without scope", async () => {
    serve({
      "cf-aaa-111": run("cf-aaa-111", { scope: { pattern: "//app/..." } }),
      "cf-bbb-222": run("cf-bbb-222", { scope: { pattern: "//app/api/...", excludes: ["//app/api/gen/..."] } }),
    });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-base")).toHaveTextContent("//app/...");
    expect(screen.getByTestId("compare-run-compare")).toHaveTextContent("excluding //app/api/gen/...");
    expect(screen.queryByTestId("compare-same-scope")).not.toBeInTheDocument();
  });

  it("says the scope once when both runs looked at the same", async () => {
    serve({
      "cf-aaa-111": run("cf-aaa-111", { scope: { pattern: "//app/..." } }),
      "cf-bbb-222": run("cf-bbb-222", { scope: { pattern: "//app/..." } }),
    });
    renderDiffPage();
    const same = await screen.findByTestId("compare-same-scope");
    expect(same).toHaveTextContent("Both looked at");
    expect(same).toHaveTextContent("//app/...");
    expect(screen.getAllByText("//app/...")).toHaveLength(1);
  });

  it("says it is not known for a run without scope", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111", { scope: { pattern: "//app/..." } }), "cf-bbb-222": run("cf-bbb-222") });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-compare")).toHaveTextContent("Not known what it looked at");
    expect(screen.getByTestId("compare-run-base")).not.toHaveTextContent("Not known");
  });

  it("says that a run without a verdict is not finished, next to that run", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111"), "cf-bbb-222": run("cf-bbb-222", { verdict_outcome: "" }) });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-compare-unfinished")).toHaveTextContent("Not finished");
    expect(screen.queryByTestId("compare-run-base-unfinished")).not.toBeInTheDocument();
  });

  it("does not say that nobody looked in a run that may still send its findings", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111"), "cf-bbb-222": run("cf-bbb-222", { verdict_outcome: "", total_findings: null }) });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-unmeasured")).toHaveTextContent("The compare run has not sent its findings yet, so there is nothing to compare.");
    expect(screen.queryByText(/Nobody looked/)).not.toBeInTheDocument();
    expect(screen.queryByText("Only in the base run")).not.toBeInTheDocument();
  });

  it("says the project, commit and branch of each run, and that the projects differ", async () => {
    serve({ "cf-aaa-111": run("cf-aaa-111"), "cf-bbb-222": run("cf-bbb-222", { project_key: "ledger", branch: "feature/x" }) });
    renderDiffPage();
    expect(await screen.findByTestId("compare-run-base")).toHaveTextContent("payments");
    expect(screen.getByTestId("compare-run-compare")).toHaveTextContent("ledger");
    expect(screen.getByTestId("compare-run-compare")).toHaveTextContent("feature/x");
    expect(screen.getByTestId("compare-different-projects")).toHaveTextContent("payments");
    expect(screen.getByTestId("compare-different-projects")).toHaveTextContent("ledger");
  });
});
