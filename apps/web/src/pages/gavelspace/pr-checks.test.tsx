import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler, wirePleadings } from "@/test/paged-handler";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { PRChecksTab } from "./pr-checks";

function renderPRChecksTab(route: string) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="pr-checks" element={<PRChecksTab />} />
      </Route>
      <Route path="/pr-checks/:id" element={<div data-testid="pr-detail-stub" />} />
    </Routes>,
    { route },
  );
}

describe("PRChecksTab (Phase 12)", () => {
  it("shows PRs scoped to the current gavelspace", async () => {
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");
    expect(await screen.findByText(/posting pipeline/i)).toBeInTheDocument();
  });

  it("does not leak PRs from other gavelspaces", async () => {
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");
    await screen.findByText(/posting pipeline/i);
    expect(screen.queryByText(/retry logic to payment webhook/i)).not.toBeInTheDocument();
  });

  it("navigates to PR detail when clicking a PR card", async () => {
    const user = userEvent.setup();
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");
    const prTitle = await screen.findByText(/posting pipeline/i);
    await user.click(prTitle.closest("[role='link']")!);
    expect(screen.getByTestId("pr-detail-stub")).toBeInTheDocument();
  });
});

describe("PRChecksTab — what each pull request shows", () => {
  it("shows the verdict, number, project key, author, branches and when it was last amended, without the conditions", async () => {
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    const card = (await screen.findByText(/posting pipeline/i)).closest("[role='link']") as HTMLElement;

    expect(card).toHaveTextContent("Passed");
    expect(card).toHaveTextContent("#482");
    expect(card).toHaveTextContent("posting");
    expect(card).toHaveTextContent("Marek Novák");
    expect(card).toHaveTextContent("fix/posting-sql");
    expect(card).toHaveTextContent("main");
    expect(card).toHaveTextContent(/last amended .* ago/i);
    expect(card).not.toHaveTextContent("No new blocker issues");
  });

  it("keeps a gap between the title and the rest, and the project key in one piece", async () => {
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    const title = await screen.findByText(/posting pipeline/i);
    const key = screen.getByText("posting");

    expect(key).toHaveClass("whitespace-nowrap", "shrink-0");
    expect(title.parentElement).toHaveClass("min-w-0");
    expect(title.parentElement?.parentElement).toHaveClass("gap-4");
  });

  it("leaves room for the title when the branch or the author is long", async () => {
    server.use(
      http.get("/api/v1/pleadings", () =>
        HttpResponse.json({
          items: [{
            id: "pr-1", project_id: "p", project_key: "web-store", number: 77, title: "Update dependency typescript-eslint",
            petitioner: "renovate[bot]", source_branch: "renovate/major-typescript-eslint-monorepo-to-v9", target_branch: "main",
            commit_sha: "abc1234", case_file_id: null, created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          }],
          next_cursor: null,
        }),
      ),
    );
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    const title = await screen.findByText("Update dependency typescript-eslint");
    const branch = screen.getByText("renovate/major-typescript-eslint-monorepo-to-v9");

    expect(title.parentElement?.parentElement).toHaveClass("flex-wrap");
    expect(branch).toHaveClass("truncate");
    expect(branch.className).toMatch(/max-w-/);
    expect(branch).toHaveAttribute("title", "renovate/major-typescript-eslint-monorepo-to-v9");
    expect(title).toHaveAttribute("title", "Update dependency typescript-eslint");
  });

  it("leaves the author out when none is known", async () => {
    server.use(
      http.get("/api/v1/pleadings", () =>
        HttpResponse.json({
          items: [{
            id: "pr-1", project_id: "p", project_key: "posting", number: 3, title: "Anonymous work",
            petitioner: "", source_branch: "feat/x", target_branch: "main", commit_sha: "abc1234",
            case_file_id: null, created_at: "2025-03-01T10:00:00Z", updated_at: "2025-03-01T10:00:00Z",
          }],
          next_cursor: null,
        }),
      ),
    );
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    const card = (await screen.findByText("Anonymous work")).closest("[role='link']") as HTMLElement;

    expect(card).toHaveTextContent("Pending");
    expect(card).toHaveTextContent("feat/x");
  });

  it("explains how a pull request gets here when there is none", async () => {
    server.use(http.get("/api/v1/pleadings", () => HttpResponse.json({ items: [], next_cursor: null })));
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    expect(await screen.findByText(/gavel judge --server/)).toBeInTheDocument();
    expect(screen.getByText(/--pr-number/)).toBeInTheDocument();
  });
});

describe("PRChecksTab — pagination", () => {
  it("reads the list to the end with Load more", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/pleadings", wirePleadings(120)));
    renderPRChecksTab("/gavelspaces/alpha/pr-checks");

    await screen.findByText("Pull request 1");
    expect(screen.getAllByText(/^Pull request \d+$/)).toHaveLength(50);
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByText(/^Pull request \d+$/)).toHaveLength(100));
    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByText(/^Pull request \d+$/)).toHaveLength(120));
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });
});
