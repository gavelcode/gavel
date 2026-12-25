import { screen } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { PRCheckDetailPage } from "./pr-check-detail";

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
          commit_sha: "e8c1d2f4a3b", status: "open",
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
          commit_sha: "e8c1d2f4a3b", status: "open",
          created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          gate_result: {
            passed: false,
            conditions: [
              { label: "Coverage", operator: ">=", value: "88.0%", threshold: "90.0%", passed: false },
              { label: "Coverage change", operator: ">=", value: "-1.0%", threshold: "0.0%", passed: false },
              { label: "Tests", operator: "", value: "tests failed", threshold: "", passed: false },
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
