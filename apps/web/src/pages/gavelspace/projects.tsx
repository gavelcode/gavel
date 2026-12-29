import { ScrollTable } from "@/shared/ui/scroll-table";
import { projectPath } from "@/entities/project/path";
import { Fragment, useState } from "react";
import { useOutletContext, Link } from "react-router-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { GavelspaceDetail } from "@/entities/gavelspace/model";
import * as projectApi from "@/entities/project/api";
import { listAll, MAX_PAGE_SIZE } from "@/shared/api/pagination";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { Card, CardContent } from "@/shared/ui/card";
import { Button } from "@/shared/ui/button";
import { branchNoteOf } from "@/entities/project/branch-note";
import { ConfirmRemoval } from "@/entities/gavelspace/ui/confirm-removal";
import { mayDo } from "@/entities/user/model";
import { useAuth } from "@/entities/user/use-auth";
import * as gsApi from "@/entities/gavelspace/api";
import { Spinner } from "@/shared/ui/spinner";
import { LoadError } from "@/shared/ui/load-error";
import { timeAgo } from "@/shared/lib/format";

export function ProjectsTab() {
  const { gavelspace } = useOutletContext<{ gavelspace: GavelspaceDetail }>();

  const { user } = useAuth();
  const queryClient = useQueryClient();
  const [removing, setRemoving] = useState<string | null>(null);
  const mayRemove = mayDo(user, "administer_projects");

  const projectKeys = new Set(gavelspace.projects.map((p) => p.key));

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["gavelspace-projects", gavelspace.name],
    queryFn: () =>
      listAll((cursor) => projectApi.listProjects({ limit: MAX_PAGE_SIZE, cursor })),
    enabled: projectKeys.size > 0,
  });

  const projects = (data ?? []).filter((p) => projectKeys.has(p.key));

  return (
    <div data-testid="gs-tab-projects">
      <Card>
        <CardContent className="p-0">
          {isLoading ? (
            <Spinner />
          ) : isError ? (
            <LoadError what="projects" onRetry={() => void refetch()} />
          ) : projects.length === 0 ? (
            <p className="p-6 text-sm text-muted-foreground">No projects yet.</p>
          ) : (
            <ScrollTable label="Projects">
              <thead>
                <tr className="border-b border-border">
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Project</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Verdict</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Findings</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Branch</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Created</th>
                  {mayRemove && <th className="px-4 py-3" />}
                </tr>
              </thead>
              <tbody>
                {projects.map((p) => (
                  <Fragment key={p.id}>
                  <tr className="border-b border-border last:border-0">
                    <td className="px-4 py-3">
                      <Link
                        to={projectPath(p.key)}
                        className="font-medium text-primary underline-offset-4 hover:underline"
                      >
                        {p.name}
                      </Link>
                    </td>
                    <td className="px-4 py-3">
                      <VerdictBadge outcome={p.latestVerdict} judgedByGate={p.judgedByGate} />
                    </td>
                    <td className="px-4 py-3">
                      {p.latestVerdict === "" ? "—" : (p.totalFindings ?? "—")}
                      {p.analysedBranch !== null && (
                        <div className="text-2xs text-muted-foreground">{branchNoteOf(p.defaultBranch, p.analysedBranch)}</div>
                      )}
                    </td>
                    <td className="px-4 py-3">{p.defaultBranch}</td>
                    <td className="px-4 py-3">
                      <span title={p.createdAt}>{timeAgo(p.createdAt)}</span>
                    </td>
                    {mayRemove && (
                      <td className="px-4 py-3 text-right">
                        <Button size="sm" variant="outline" onClick={() => setRemoving(p.id)}>
                          Remove from gavelspace
                        </Button>
                      </td>
                    )}
                  </tr>
                  {removing === p.id && (
                    <tr className="border-b border-border last:border-0">
                      <td colSpan={6} className="px-4 py-3">
                        <ConfirmRemoval
                          question={`Take ${p.name} out of ${gavelspace.name}?`}
                          consequence="Its runs are kept. If gavel.yaml still lists it, the next run adds it back."
                          confirmLabel="Remove from gavelspace"
                          onConfirm={async () => {
                            await gsApi.removeProject(gavelspace.name, p.id);
                            await queryClient.invalidateQueries({ queryKey: ["gavelspace", gavelspace.name] });
                            await queryClient.invalidateQueries({ queryKey: ["gavelspaces"] });
                            setRemoving(null);
                          }}
                          onCancel={() => setRemoving(null)}
                        />
                      </td>
                    </tr>
                  )}
                  </Fragment>
                ))}
              </tbody>
            </ScrollTable>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
