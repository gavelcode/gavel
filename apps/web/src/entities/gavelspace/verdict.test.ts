import { describe, expect, it } from "vitest";
import { failingProjects, gavelspaceVerdict } from "./verdict";
import type { ProjectRef } from "./model";

const project = (latestVerdict: string, id = latestVerdict): ProjectRef => ({
  id,
  key: id,
  name: id,
  latestVerdict,
});

describe("gavelspaceVerdict", () => {
  it("is empty when no project has a verdict", () => {
    expect(gavelspaceVerdict([])).toBe("");
    expect(gavelspaceVerdict([project("")])).toBe("");
  });

  it("fails when any project fails", () => {
    expect(gavelspaceVerdict([project("pass", "a"), project("fail", "b")])).toBe("fail");
  });

  it("passes when every project with a verdict passes", () => {
    expect(gavelspaceVerdict([project("pass", "a"), project("", "b")])).toBe("pass");
  });
});

describe("failingProjects", () => {
  it("keeps only the projects whose latest verdict is fail", () => {
    const projects = [project("pass", "a"), project("fail", "b"), project("", "c")];
    expect(failingProjects(projects).map((p) => p.id)).toEqual(["b"]);
  });
});
