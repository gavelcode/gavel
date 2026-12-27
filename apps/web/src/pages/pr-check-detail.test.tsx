import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { PRCheckDetailPage } from "./pr-check-detail";
import userEvent from "@testing-library/user-event";

function renderDetail(id = "pr-aaa-111") {
  return renderApp(
    <Routes>
      <Route path="/pr-checks/:id" element={<PRCheckDetailPage />} />
    </Routes>,
    { route: `/pr-checks/${id}` },
  );
}

describe("PRCheckDetailPage", () => {
  it("shows loading skeleton before data arrives", () => {
    renderDetail();
    expect(screen.getByText("...")).toBeInTheDocument();
  });

  it("renders PR details after loading", async () => {
    renderDetail();
    expect(await screen.findByText("Use parameterized queries in posting pipeline")).toBeInTheDocument();
    expect(screen.getByText("Marek Novák")).toBeInTheDocument();
    expect(screen.getByText("fix/posting-sql")).toBeInTheDocument();
  });

  it("shows quality gate banner with pass status", async () => {
    renderDetail();
    await screen.findByText("Use parameterized queries in posting pipeline");
    expect(screen.getByText("Quality gate passed")).toBeInTheDocument();
    expect(screen.getByText("2 of 2 conditions met.")).toBeInTheDocument();
    expect(screen.queryByText(/wants to merge/i)).not.toBeInTheDocument();
  });

  it("renders quality gate conditions as check rows", async () => {
    renderDetail();
    await screen.findByText("Use parameterized queries in posting pipeline");
    expect(screen.getByText("No new blocker issues")).toBeInTheDocument();
    expect(screen.getByText("Coverage on new code")).toBeInTheDocument();
  });

  it("shows commit SHA truncated to 7 chars", async () => {
    renderDetail();
    await screen.findByText("Use parameterized queries in posting pipeline");
    expect(screen.getByText("e8c1d2f")).toBeInTheDocument();
  });
});

describe("PRCheckDetailPage conditions without numbers", () => {
  it("says Pending in a neutral banner when the pleading has no verdict, not that the gate failed", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () =>
        HttpResponse.json({
          id: "pr-aaa-111", project_id: "proj-aaa-111", number: 482,
          title: "Use parameterized queries in posting pipeline",
          petitioner: "Marek Novák", source_branch: "fix/posting-sql", target_branch: "main",
          commit_sha: "e8c1d2f4a3b", project_key: "posting", case_file_id: null,
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          gate_result: null,
        }),
      ),
    );
    renderDetail();

    const title = await screen.findByText("Pending");
    expect(screen.getByText("The quality gate has no verdict for this pull request yet.")).toBeInTheDocument();

    const banner = title.closest("div[class*='rounded-xl']")!;
    expect(banner).not.toHaveClass("border-danger/30");
    expect(screen.queryByText(/failed/i)).not.toBeInTheDocument();
    expect(screen.queryByText("No quality gate result")).not.toBeInTheDocument();
  });

  it("prints only the value of a condition with no operator and keeps rows of one rule apart", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () =>
        HttpResponse.json({
          id: "pr-aaa-111", project_id: "proj-aaa-111", number: 482,
          title: "Use parameterized queries in posting pipeline",
          petitioner: "Marek Novák", source_branch: "fix/posting-sql", target_branch: "main",
          commit_sha: "e8c1d2f4a3b", project_key: "posting", case_file_id: null,
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          gate_result: {
            passed: false,
            conditions: [
              { label: "Coverage", operator: ">=", value: "88.0%", threshold: "90.0%", state: "failed" },
              { label: "Coverage change", operator: ">=", value: "-1.0%", threshold: "0.0%", state: "failed" },
              { label: "Tests", operator: "", value: "tests failed", threshold: "", state: "failed" },
            ],
          },
        }),
      ),
    );
    renderDetail();
    expect(await screen.findByText("88.0% >= 90.0%")).toBeInTheDocument();
    expect(screen.getByText("-1.0% >= 0.0%")).toBeInTheDocument();
    expect(screen.getByText("tests failed")).toBeInTheDocument();
  });
});

describe("PRCheckDetailPage links, states and counts", () => {
  it("links to the project and to the run with its findings", async () => {
    renderDetail();
    await screen.findByText("Use parameterized queries in posting pipeline");

    expect(screen.getByRole("link", { name: "posting" })).toHaveAttribute("href", "/projects/posting");
    expect(screen.getByRole("link", { name: "See the run and its findings" })).toHaveAttribute(
      "href",
      "/casefiles/11111111-1111-1111-1111-111111111111",
    );
  });

  it("shows no link to a run when the pleading has none", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () =>
        HttpResponse.json({
          id: "pr-aaa-111", project_id: "proj-aaa-111", project_key: "posting", number: 482,
          title: "Open work", petitioner: "", source_branch: "fix/a", target_branch: "main",
          commit_sha: "e8c1d2f4a3b", case_file_id: null,
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
        }),
      ),
    );
    renderDetail();

    await screen.findByText("Open work");
    expect(screen.queryByRole("link", { name: /see the run/i })).not.toBeInTheDocument();
  });

  it("counts as met only what passed and names each of the four states like the rulings of a run", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () =>
        HttpResponse.json({
          id: "pr-aaa-111", project_id: "proj-aaa-111", project_key: "posting", number: 482,
          title: "Mixed", petitioner: "Ana", source_branch: "fix/a", target_branch: "main",
          commit_sha: "e8c1d2f4a3b", case_file_id: null,
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          gate_result: {
            passed: false,
            conditions: [
              { label: "Quality", operator: "", value: "ok", threshold: "", state: "passed" },
              { label: "Coverage", operator: "", value: "low", threshold: "", state: "failed" },
              { label: "Tool execution", operator: "", value: "partial", threshold: "", state: "incomplete" },
              { label: "Architecture", operator: "", value: "not run", threshold: "", state: "not_evaluated" },
            ],
          },
        }),
      ),
    );
    renderDetail();

    expect(await screen.findByText("1 of 4 conditions met, 1 incomplete, 1 not evaluated.")).toBeInTheDocument();
    for (const word of ["Passed", "Failed", "Incomplete", "Not evaluated"]) {
      expect(screen.getByText(word)).toBeInTheDocument();
    }
  });

  it("says the pull request does not exist when the server has none", async () => {
    server.use(
      http.get("/api/v1/pleadings/:id", () => HttpResponse.json({ title: "pleading not found" }, { status: 404 })),
    );
    renderDetail();

    expect(await screen.findByText(/this pull request does not exist/i)).toBeInTheDocument();
    expect(screen.queryByText("Try again")).not.toBeInTheDocument();
  });

  it("says it could not load and retries when the server fails", async () => {
    let calls = 0;
    server.use(
      http.get("/api/v1/pleadings/:id", () => {
        calls += 1;
        return calls === 1
          ? HttpResponse.json({ title: "boom" }, { status: 500 })
          : HttpResponse.json({
              id: "pr-aaa-111", project_id: "p", project_key: "posting", number: 1, title: "Back again",
              petitioner: "Ana", source_branch: "a", target_branch: "main", commit_sha: "abcdef0123",
              case_file_id: null, created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
            });
      }),
    );
    renderDetail();

    expect(await screen.findByText(/could not load the pull request/i)).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: /try again/i }));
    expect(await screen.findByText("Back again")).toBeInTheDocument();
  });
});
