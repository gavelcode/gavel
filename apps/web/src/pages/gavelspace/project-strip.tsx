import { projectPath } from "@/entities/project/path";
import { Link } from "react-router-dom";
import type { ProjectRef } from "@/entities/gavelspace/model";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { branchNoteOf } from "@/entities/project/branch-note";
import { Card } from "@/shared/ui/card";
import { cn } from "@/shared/lib/utils";

interface ProjectStripProps {
  projects: ProjectRef[];
}

export function ProjectStrip({ projects }: ProjectStripProps) {
  if (projects.length === 0) {
    return null;
  }

  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
      {projects.map((p) => {
        const isCalm = p.latestVerdict === "pass" || p.latestVerdict === "";
        return (
          <Link key={p.id} to={projectPath(p.key)} data-testid="project-strip-card" className={cn("block", isCalm && "calm")}>
            <Card
              className={cn(
                "p-3 transition-colors duration-fast hover:bg-muted/50",
                isCalm ? "border-muted" : "border-danger/40",
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{p.name}</span>
                <VerdictBadge outcome={p.latestVerdict} judgedByGate={p.judgedByGate} />
              </div>
              <div className="mt-1 font-mono text-2xs text-muted-foreground">{p.key}</div>
              {p.analysedBranch !== null && (
                <div data-testid="project-strip-branch" className="mt-1 text-2xs text-muted-foreground">
                  {branchNoteOf(p.defaultBranch, p.analysedBranch)}
                </div>
              )}
            </Card>
          </Link>
        );
      })}
    </div>
  );
}
