import { describe, expect, it } from "vitest";
import { failingProjects, gavelspaceVerdict, passingWithoutGate, pendingNote } from "./verdict";
import type { ProjectRef } from "./model";

const project = (latestVerdict: string, id = latestVerdict, judgedByGate = true): ProjectRef => ({
  id,
  key: id,
  name: id,
  latestVerdict,
  judgedByGate,
});

describe("gavelspaceVerdict", () => {
  it("has no verdict when there are no projects", () => {
    expect(gavelspaceVerdict([])).toBe("");
  });

  it("has no verdict when no project has one", () => {
    expect(gavelspaceVerdict([project("")])).toBe("");
    expect(gavelspaceVerdict([project("", "a"), project("", "b")])).toBe("");
  });

  it("fails when any project fails, whatever the others have", () => {
    expect(gavelspaceVerdict([project("pass", "a"), project("fail", "b")])).toBe("fail");
    expect(gavelspaceVerdict([project("", "a"), project("fail", "b")])).toBe("fail");
  });

  it("has no verdict while a project without one stands next to passing projects", () => {
    expect(gavelspaceVerdict([project("pass", "a"), project("", "b")])).toBe("");
  });

  it("passes only when every project passes", () => {
    expect(gavelspaceVerdict([project("pass", "a")])).toBe("pass");
    expect(gavelspaceVerdict([project("pass", "a"), project("pass", "b")])).toBe("pass");
  });
});

describe("pendingNote", () => {
  const unjudged = (...ids: string[]) => ids.map((id) => project("", id));

  it("names the one project without a verdict", () => {
    expect(pendingNote([project("pass", "a"), project("", "prs")])).toBe(
      "1 project without a verdict: prs",
    );
  });

  it("names up to three projects", () => {
    expect(pendingNote([project("pass", "z"), ...unjudged("a", "b", "c")])).toBe(
      "3 projects without a verdict: a, b, c",
    );
  });

  it("counts the rest after three names", () => {
    expect(pendingNote([project("pass", "z"), ...unjudged("a", "b", "c", "d", "e")])).toBe(
      "5 projects without a verdict: a, b, c and 2 more",
    );
  });

  it("says nothing when no project has a verdict, since the pill already says it", () => {
    expect(pendingNote(unjudged("a", "b"))).toBe("");
    expect(pendingNote([])).toBe("");
  });

  it("says nothing when the gavelspace fails or passes", () => {
    expect(pendingNote([project("fail", "a"), project("", "b")])).toBe("");
    expect(pendingNote([project("pass", "a"), project("pass", "b")])).toBe("");
  });
});

describe("failingProjects", () => {
  it("keeps only the projects whose latest verdict is fail", () => {
    const projects = [project("pass", "a"), project("fail", "b"), project("", "c")];
    expect(failingProjects(projects).map((p) => p.id)).toEqual(["b"]);
  });
});

describe("passingWithoutGate", () => {
  it("counts the projects that pass because no gate demanded anything", () => {
    expect(passingWithoutGate([project("pass", "a"), project("pass", "b", false), project("fail", "c", false), project("", "d", false)])).toBe(1);
  });

  it("is zero when a gate judged every passing project", () => {
    expect(passingWithoutGate([project("pass", "a"), project("pass", "b")])).toBe(0);
  });
});
