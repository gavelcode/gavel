import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { FindingDetailPage } from "./finding-detail";
import { FindingsTab } from "./findings";

const twin = (projectKey: string, message: string) => ({
  tool: "golangci-lint", rule_id: "errcheck", severity: "error", file_path: `${projectKey}/handler.go`,
  line: 7, message, fingerprint: "fp-shared", status: "new", source: "lint", commit_sha: "abc1234",
  project_key: projectKey, casefile_id: `cf-${projectKey}`,
});

function withTwins() {
  server.use(
    http.get("/api/v1/findings", () =>
      HttpResponse.json({
        items: [twin("payments-api", "message of the payments"), twin("web-store", "message of the store")],
        next_cursor: null,
      }),
    ),
    http.get("/api/v1/casefiles/:id/source", () => new HttpResponse("no", { status: 404 })),
  );
}

function renderTwins(route: string) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="findings" element={<FindingsTab />} />
        <Route path="findings/:findingId" element={<FindingDetailPage />} />
      </Route>
    </Routes>,
    { route },
  );
}

describe("two projects that report the same fingerprint", () => {
  it("each opens its own finding page", async () => {
    withTwins();
    renderTwins("/gavelspaces/shop/findings/fp-shared?project=web-store");
    expect(await screen.findByRole("heading", { name: "message of the store" })).toBeInTheDocument();
    expect(screen.queryByText("message of the payments")).not.toBeInTheDocument();
  });

  it("the list links each one with its project", async () => {
    withTwins();
    renderTwins("/gavelspaces/shop/findings");
    const rows = await screen.findAllByRole("link", { name: /message of the/ });
    expect(rows[0]).toHaveAttribute("href", "/gavelspaces/shop/findings/fp-shared?project=payments-api");
    expect(rows[1]).toHaveAttribute("href", "/gavelspaces/shop/findings/fp-shared?project=web-store");
  });

  it("opening the second from the list shows the second, not the first", async () => {
    withTwins();
    const user = userEvent.setup();
    renderTwins("/gavelspaces/shop/findings");
    const rows = await screen.findAllByRole("link", { name: /message of the/ });
    await user.click(rows[1]);
    expect(await screen.findByRole("heading", { name: "message of the store" })).toBeInTheDocument();
    expect(screen.getByText(/web-store\/handler\.go/)).toBeInTheDocument();
  });

  it("only the selected one is marked in the list", async () => {
    withTwins();
    renderTwins("/gavelspaces/shop/findings");
    const details = (await screen.findByText("Details")).parentElement!;
    expect(within(details).getByText("payments-api/handler.go")).toBeInTheDocument();
    expect(within(details).queryByText("web-store/handler.go")).not.toBeInTheDocument();
  });
});
