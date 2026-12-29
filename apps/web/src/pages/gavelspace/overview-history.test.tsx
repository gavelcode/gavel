import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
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
        judged_by_gate: true,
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

function historyOf(totals: number[]) {
  const today = new Date();
  today.setUTCHours(0, 0, 0, 0);
  return {
    items: totals.map((total, index) => {
      const day = new Date(today);
      day.setUTCDate(day.getUTCDate() - (totals.length - 1 - index));
      return { day: day.toISOString().slice(0, 10), total_findings: total };
    }),
  };
}

function historyHandler(totals: number[], requests: URL[] = []) {
  return http.get("/api/v1/findings/history", ({ request }) => {
    requests.push(new URL(request.url));
    return HttpResponse.json(historyOf(totals));
  });
}

describe("OverviewTab — the branch that stands in", () => {
  it("says next to the figure which former branch the history shows until the new one has a run", async () => {
    const answered = historyOf([3, 3, 3, 3, 3, 3, 3]);
    answered.items[6] = { ...answered.items[6], former_branches: ["master"] } as (typeof answered.items)[number];
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      http.get("/api/v1/findings/history", () => HttpResponse.json(answered)),
    );
    renderOverview();

    expect(await screen.findByTestId("history-former-branches")).toHaveTextContent("from master: the followed branch has no run yet");
  });

  it("says which days are of the former branch when the followed one has a run by now", async () => {
    const answered = historyOf([3, 3, 3, 3, 3, 3, 1]);
    for (const day of [0, 1, 2]) {
      answered.items[day] = { ...answered.items[day], former_branches: ["master"] } as (typeof answered.items)[number];
    }
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      http.get("/api/v1/findings/history", () => HttpResponse.json(answered)),
    );
    renderOverview();

    const note = await screen.findByTestId("history-former-branches");
    expect(note).toHaveTextContent("the first days are from master, the branch followed before");
    expect(note).not.toHaveTextContent("has no run yet");
  });

  it("says nothing when every day is the followed branch", async () => {
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      historyHandler([1, 1, 1, 1, 1, 1, 1]),
    );
    const { container } = renderOverview();

    await waitFor(() => expect(container.querySelector("polyline")).not.toBeNull());
    expect(screen.queryByTestId("history-former-branches")).not.toBeInTheDocument();
  });

  it("says next to the verdict of a project which branch it is about when the followed one has no run", async () => {
    server.use(
      http.get("/api/v1/gavelspaces/:name", () =>
        HttpResponse.json({
          name: "acme-corp",
          projects: [{ id: "p1", key: "p1", name: "p1", default_branch: "main", analysed_branch: "master", latest_verdict: "pass", judged_by_gate: true }],
          created_at: "2025-01-15T10:00:00Z",
        }),
      ),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      historyHandler([1, 1, 1, 1, 1, 1, 1]),
    );
    renderOverview();

    expect(await screen.findByTestId("project-strip-branch")).toHaveTextContent("from master: main has no run yet");
  });
});

describe("OverviewTab — history", () => {
  it("asks the server for the seven days of the gavelspace and draws what it answers", async () => {
    const requests: URL[] = [];
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      historyHandler([0, 0, 0, 0, 0, 0, 40], requests),
    );
    const { container } = renderOverview();

    await screen.findByTestId("overview-verdict-pill");
    await waitFor(() => expect(container.querySelector("polyline")).not.toBeNull());
    expect(requests).toHaveLength(1);
    expect(requests[0].searchParams.get("gavelspace")).toBe("acme-corp");
    expect(requests[0].searchParams.get("days")).toBe("7");
    const points = container.querySelector("polyline")?.getAttribute("points") ?? "";
    expect(points.split(" ")).toHaveLength(7);
    expect(points.split(" ")[0]).toBe("0.0,38.0");
    expect(points.split(" ")[6]).toBe("200.0,2.0");
  });

  it("draws the value of the day and does not add the runs of the day", async () => {
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [
        run("cf-a", "p1", "pass", daysAgo(0)),
        run("cf-b", "p1", "pass", daysAgo(0)),
        run("cf-c", "p1", "pass", daysAgo(0)),
      ]),
      historyHandler([100, 100, 100, 100, 100, 100, 100]),
    );
    const { container } = renderOverview();

    await waitFor(() => expect(container.querySelector("polyline")).not.toBeNull());
    const ys = (container.querySelector("polyline")?.getAttribute("points") ?? "")
      .split(" ")
      .map((point) => point.split(",")[1]);
    expect(new Set(ys)).toEqual(new Set(["2.0"]));
  });

  it("asks only for the runs it shows and takes the last activity from the first one", async () => {
    const requests: URL[] = [];
    const items = Array.from({ length: 30 }, (_, i) => run(`cf-${i}`, "p1", "pass", daysAgo(i)));
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", items, { requests }),
      historyHandler([1, 1, 1, 1, 1, 1, 1]),
    );
    renderOverview();

    await screen.findByTestId("overview-verdict-pill");
    expect(requests).toHaveLength(1);
    expect(requests[0].searchParams.get("limit")).toBe("5");
    expect(requests[0].searchParams.get("gavelspace")).toBe("acme-corp");
    expect(await screen.findAllByTestId("activity-feed-row")).toHaveLength(5);
    expect(screen.getByTestId("overview-last-activity")).toHaveAttribute("title", items[0].created_at);
  });

  it("shows the rest of the page when the chart fails", async () => {
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      http.get("/api/v1/findings/history", () => HttpResponse.json({ error: "boom" }, { status: 500 })),
    );
    renderOverview();

    expect(await screen.findByTestId("overview-verdict-pill")).toHaveTextContent(/passed/i);
    expect(await screen.findAllByTestId("activity-feed-row")).toHaveLength(1);
    expect(screen.getByTestId("overview-last-activity")).toBeInTheDocument();
    expect(await screen.findByText(/could not load the findings history/i)).toBeInTheDocument();
    expect(screen.getAllByTestId("project-strip-card")).toHaveLength(1);
  });

  it("tries the chart again when asked", async () => {
    let calls = 0;
    server.use(
      gavelspace([{ id: "p1", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "p1", "pass", daysAgo(0))]),
      http.get("/api/v1/findings/history", () => {
        calls += 1;
        if (calls === 1) return HttpResponse.json({ error: "boom" }, { status: 500 });
        return HttpResponse.json(historyOf([3, 3, 3, 3, 3, 3, 3]));
      }),
    );
    const { container } = renderOverview();

    await userEvent.click(await screen.findByRole("button", { name: /try again/i }));

    await waitFor(() => expect(container.querySelector("polyline")).not.toBeNull());
  });
});

describe("OverviewTab — verdict next to the pill", () => {
  it("says Pending and names the projects without a verdict when the others pass", async () => {
    server.use(
      gavelspace([
        { id: "ci", verdict: "pass" },
        { id: "prs", verdict: "" },
      ]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "ci", "pass", daysAgo(0))]),
      historyHandler([1, 1, 1, 1, 1, 1, 1]),
    );
    renderOverview();

    expect(await screen.findByTestId("overview-verdict-pill")).toHaveTextContent(/pending/i);
    expect(screen.getByTestId("overview-pending-note")).toHaveTextContent("1 project without a verdict: prs");
  });

  it("says nothing next to the pill when every project passes", async () => {
    server.use(
      gavelspace([{ id: "ci", verdict: "pass" }]),
      pagedHandler("/api/v1/casefiles", [run("cf-1", "ci", "pass", daysAgo(0))]),
      historyHandler([1, 1, 1, 1, 1, 1, 1]),
    );
    renderOverview();

    expect(await screen.findByTestId("overview-verdict-pill")).toHaveTextContent(/passed/i);
    expect(screen.queryByTestId("overview-pending-note")).not.toBeInTheDocument();
  });
});
