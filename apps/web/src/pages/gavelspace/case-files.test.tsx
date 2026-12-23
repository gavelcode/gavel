import { screen, waitFor } from "@testing-library/react";
import { Routes, Route } from "react-router-dom";
import userEvent from "@testing-library/user-event";
import { renderApp } from "@/test/render";
import { server } from "@/test/msw-server";
import { pagedHandler, wireCaseFiles } from "@/test/paged-handler";
import { GavelspaceDetailPage } from "../gavelspace-detail";
import { CaseFilesTab } from "./case-files";

function renderCaseFilesTab(route: string) {
  return renderApp(
    <Routes>
      <Route path="/gavelspaces/:name" element={<GavelspaceDetailPage />}>
        <Route path="case-files" element={<CaseFilesTab />} />
      </Route>
    </Routes>,
    { route },
  );
}

describe("CaseFilesTab (Phase 13)", () => {
  it("shows case files scoped to the current gavelspace", async () => {
    renderCaseFilesTab("/gavelspaces/alpha/case-files");
    expect(await screen.findByText(/abc1234/)).toBeInTheDocument();
    expect(screen.getByText(/def5678/)).toBeInTheDocument();
  });

  it("does not leak case files from other gavelspaces", async () => {
    renderCaseFilesTab("/gavelspaces/alpha/case-files");
    await screen.findByText(/abc1234/);
    expect(screen.queryByText(/beta-sha/)).not.toBeInTheDocument();
  });
});

describe("CaseFilesTab — pagination", () => {
  it("shows 50, then 100, then 120 and drops the button", async () => {
    const user = userEvent.setup();
    server.use(pagedHandler("/api/v1/casefiles", wireCaseFiles(120)));
    renderCaseFilesTab("/gavelspaces/alpha/case-files");

    await screen.findByText(/sha00000/);
    expect(screen.getAllByRole("row")).toHaveLength(51);
    expect(screen.getByText(/showing the first 50/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(101));
    expect(screen.getByText(/showing the first 100/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /load more/i }));
    await waitFor(() => expect(screen.getAllByRole("row")).toHaveLength(121));
    expect(screen.queryByRole("button", { name: /load more/i })).not.toBeInTheDocument();
  });

  it("keeps the first page and the button when the next page fails", async () => {
    const user = userEvent.setup();
    server.use(
      pagedHandler("/api/v1/casefiles", wireCaseFiles(120), { failFromOffset: 50 }),
    );
    renderCaseFilesTab("/gavelspaces/alpha/case-files");

    await screen.findByText(/sha00000/);
    await user.click(screen.getByRole("button", { name: /load more/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/could not load more/i);
    expect(screen.getAllByRole("row")).toHaveLength(51);
    expect(screen.getByRole("button", { name: /load more/i })).toBeEnabled();
  });
});
