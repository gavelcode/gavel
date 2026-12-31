import { Link } from "react-router-dom";
import type { CaseFile, RulingView } from "@/entities/casefile/model";
import { Card } from "@/shared/ui/card";
import { LoadErrorInline } from "@/shared/ui/load-error";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { BeforeAfterDiff } from "./before-after-diff";

interface ExpandedProjectCardProps {
  projectName: string;
  latest: CaseFile;
  previous: CaseFile | null;
  failedRulings?: RulingView[];
  reasons?: { failed: boolean; error?: unknown; onRetry: () => void };
}

export function ExpandedProjectCard({ projectName, latest, previous, failedRulings = [], reasons }: ExpandedProjectCardProps) {
  const shortSha = latest.commitSha ? latest.commitSha.slice(0, 7) : "—";
  return (
    <Card data-testid="failing-project-card" className="border-danger/40 p-4">
      <div className="mb-3 flex items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <VerdictBadge outcome={latest.verdictOutcome} judgedByGate={latest.judgedByGate} incomplete={latest.incomplete} />
          <h4 className="text-sm font-semibold">{projectName}</h4>
        </div>
        <Link
          to={`/casefiles/${latest.id}`}
          className="text-xs text-primary underline-offset-4 hover:underline"
        >
          View case file
        </Link>
      </div>
      <div className="mb-2 grid grid-cols-1 gap-1 text-xs text-muted-foreground md:grid-cols-3">
        <div>
          commit <code className="text-foreground">{shortSha}</code>
        </div>
        <div>
          branch <span className="text-foreground">{latest.branch}</span>
        </div>
        <div>
          {latest.absolute || latest.totalFindings === null ? (
            <span>new findings —</span>
          ) : latest.newFindings === 0 && failedRulings.length > 0 ? null : (
            <span className={latest.newFindings > 0 ? "font-medium text-danger" : undefined}>
              {latest.newFindings} new findings
            </span>
          )}
        </div>
      </div>
      {reasons?.failed && (
        <div className="mb-2">
          <LoadErrorInline what="reasons it failed" error={reasons.error} onRetry={reasons.onRetry} />
        </div>
      )}
      {failedRulings.length > 0 && (
        <ul className="mb-2 space-y-0.5 text-xs">
          {failedRulings.map((ruling) => (
            <li key={ruling.subtype}>
              <span className="font-medium text-danger">{ruling.subtype}</span>{" "}
              <span className="text-muted-foreground">{ruling.detail}</span>
            </li>
          ))}
        </ul>
      )}
      <BeforeAfterDiff before={previous && !latest.absolute ? previous.totalFindings : null} after={latest.totalFindings} />
    </Card>
  );
}
