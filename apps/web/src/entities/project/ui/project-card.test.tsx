import { screen } from "@testing-library/react";
import { renderApp } from "@/test/render";
import { ProjectCard } from "./project-card";
import type { ProjectSummary } from "../model";

describe("ProjectCard", () => {
  const project: ProjectSummary = {
    id: "proj-aaa-111",
    key: "//services/payment/...",
    name: "Payment",
    defaultBranch: "main",
    latestVerdict: "pass",
    judgedByGate: true,
    totalFindings: 12,
    createdAt: "2025-01-01T00:00:00Z",
  };

  it("renders project name and findings count", () => {
    renderApp(<ProjectCard project={project} />);
    expect(screen.getByText("Payment")).toBeInTheDocument();
    expect(screen.getByText("12 findings")).toBeInTheDocument();
  });

  it("renders verdict badge", () => {
    renderApp(<ProjectCard project={project} />);
    expect(screen.getByText("Passed")).toBeInTheDocument();
  });

  it("says the findings were not measured when there is no figure", () => {
    renderApp(<ProjectCard project={{ ...project, totalFindings: null }} />);
    expect(screen.getByText("Findings not measured")).toBeInTheDocument();
    expect(screen.queryByText("— findings")).not.toBeInTheDocument();
  });

  it("says it was not analysed yet when there is no verdict", () => {
    renderApp(<ProjectCard project={{ ...project, latestVerdict: "", totalFindings: 0 }} />);
    expect(screen.getByText("Not analysed yet")).toBeInTheDocument();
    expect(screen.queryByText("0 findings")).not.toBeInTheDocument();
  });
});
