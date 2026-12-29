import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Routes, Route } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { FindingDetailPage } from "./finding-detail";
import { FindingsTab } from "./findings";
import { KeyboardShortcutsOverlay } from "@/shared/ui/keyboard-shortcuts";
import { render } from "@testing-library/react";

const finding = (over: Record<string, unknown> = {}) => ({
  tool: "golangci-lint", rule_id: "errcheck", severity: "error", file_path: "internal/handler.go",
  line: 7, message: "Error is not checked", fingerprint: "fp-1", status: "new", source: "lint",
  commit_sha: "abc1234", project_key: "payments-api", casefile_id: "cf-1", ...over,
});

function renderTabs(route: string) {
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

describe("a finding page", () => {
  it("going back to the findings keeps the filter that was typed", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [finding()], next_cursor: null })),
      http.get("/api/v1/casefiles/:id/source", () => new HttpResponse("no", { status: 404 })),
    );
    renderTabs("/gavelspaces/shop/findings");

    await user.type(await screen.findByLabelText("Filter by file path"), "handler");
    await user.click(await screen.findByRole("link", { name: /Error is not checked/ }));
    await user.click(await screen.findByRole("link", { name: /Back to findings/ }));

    expect(await screen.findByLabelText("Filter by file path")).toHaveValue("handler");
  });

  it("shows no line when the finding has none", async () => {
    server.use(
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [finding({ line: 0 })], next_cursor: null })),
      http.get("/api/v1/casefiles/:id/source", () => new HttpResponse("no", { status: 404 })),
    );
    renderTabs("/gavelspaces/shop/findings/fp-1?project=payments-api");

    await screen.findByRole("heading", { name: "Error is not checked" });
    expect(screen.queryByText(/line 0/)).not.toBeInTheDocument();
    expect(screen.getByText("internal/handler.go")).toBeInTheDocument();
  });

  it("offers Try again when the source cannot be loaded", async () => {
    server.use(
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [finding()], next_cursor: null })),
      http.get("/api/v1/casefiles/:id/source", () => new HttpResponse("boom", { status: 500 })),
    );
    renderTabs("/gavelspaces/shop/findings/fp-1?project=payments-api");

    expect(await screen.findByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("the list shows no ':0' for a finding without a line", async () => {
    server.use(
      http.get("/api/v1/findings", () => HttpResponse.json({ items: [finding({ line: 0 })], next_cursor: null })),
    );
    renderTabs("/gavelspaces/shop/findings");

    await screen.findAllByText("internal/handler.go");
    expect(screen.queryByText(/handler\.go:0/)).not.toBeInTheDocument();
    expect(screen.queryByText("L0")).not.toBeInTheDocument();
  });
});

describe("the shortcuts panel", () => {
  it("announces only keys that do something", () => {
    render(<KeyboardShortcutsOverlay open onClose={() => {}} />);

    expect(screen.queryByText("j / k")).not.toBeInTheDocument();
    expect(screen.queryByText("Enter")).not.toBeInTheDocument();
    expect(screen.getByText("⌘K")).toBeInTheDocument();
    expect(screen.getByText("?")).toBeInTheDocument();
    expect(screen.getByText("Escape")).toBeInTheDocument();
  });
});
