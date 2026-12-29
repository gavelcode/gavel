import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ProjectStrip } from "./project-strip";
import type { ProjectRef } from "@/entities/gavelspace/model";

describe("ProjectStrip", () => {
  it("renders nothing when projects array is empty", () => {
    const { container } = render(
      <MemoryRouter>
        <ProjectStrip projects={[]} />
      </MemoryRouter>,
    );

    expect(container.innerHTML).toBe("");
  });

  it("renders project cards when projects are provided", () => {
    const projects: ProjectRef[] = [
      { id: "1", key: "core", name: "Core", latestVerdict: "pass", judgedByGate: true },
    ];

    render(
      <MemoryRouter>
        <ProjectStrip projects={projects} />
      </MemoryRouter>,
    );

    expect(screen.getByText("Core")).toBeInTheDocument();
    expect(screen.getByText("core")).toBeInTheDocument();
  });

  it("each card is a real link to its project", () => {
    const projects: ProjectRef[] = [
      { id: "1", key: "core", name: "Core", latestVerdict: "pass", judgedByGate: true },
    ];

    render(
      <MemoryRouter>
        <ProjectStrip projects={projects} />
      </MemoryRouter>,
    );

    const link = screen.getByRole("link", { name: /Core/ });
    expect(link).toHaveAttribute("href", "/projects/core");
    expect(link.tagName).toBe("A");
  });
});
