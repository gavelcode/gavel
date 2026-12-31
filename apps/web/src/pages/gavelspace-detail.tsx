import { useState } from "react";
import { useParams, NavLink, Outlet, useNavigate } from "react-router-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import * as gsApi from "@/entities/gavelspace/api";
import { TopBar } from "@/shared/ui/top-bar";
import { Badge } from "@/shared/ui/badge";
import { LoadGate } from "@/shared/ui/load-gate";
import { Button } from "@/shared/ui/button";
import { ConfirmRemoval } from "@/entities/gavelspace/ui/confirm-removal";
import { mayDo } from "@/entities/user/model";
import { useAuth } from "@/entities/user/use-auth";
import { cn } from "@/shared/lib/utils";

const tabs = [
  { to: "", label: "Overview", end: true },
  { to: "projects", label: "Projects" },
  { to: "findings", label: "Findings" },
  { to: "pr-checks", label: "PR Checks" },
  { to: "case-files", label: "Case Files" },
] as const;

export function GavelspaceDetailPage() {
  const { name } = useParams<{ name: string }>();
  const { user } = useAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [deleting, setDeleting] = useState(false);
  const { data, isLoading, error, refetch } = useQuery({
    queryKey: ["gavelspace", name],
    queryFn: () => gsApi.getGavelspace(name!),
    enabled: !!name,
  });

  if (!data) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Gavelspaces", name ?? ""]} />
        <div className="flex-1 p-6">
          <LoadGate
            what="gavelspace"
            loading={isLoading}
            error={error ?? undefined}
            onRetry={() => void refetch()}
            notFound={<p className="text-sm text-muted-foreground">Gavelspace not found.</p>}
          >
            {null}
          </LoadGate>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["Gavelspaces", data.name]} />
      <div className="flex-1 overflow-auto">
        <div className="px-6 pt-6">
          <div className="mb-4 flex flex-wrap items-center gap-3">
            <h2 className="text-lg font-semibold break-all">{data.name}</h2>
            <Badge tone="neutral">
              {data.projects.length} {data.projects.length === 1 ? "project" : "projects"}
            </Badge>
            <span className="text-xs text-muted-foreground">
              Created {new Date(data.createdAt).toLocaleDateString()}
            </span>
            {mayDo(user, "administer_projects") && !deleting && (
              <Button size="sm" variant="outline" className="ml-auto" onClick={() => setDeleting(true)}>
                Delete gavelspace
              </Button>
            )}
          </div>
          {deleting && (
            <div className="mb-4">
              <ConfirmRemoval
                question={`Delete the gavelspace ${data.name}?`}
                consequence="The projects and their runs are kept."
                confirmLabel="Delete gavelspace"
                onConfirm={async () => {
                  await gsApi.deleteGavelspace(data.name);
                  await queryClient.invalidateQueries({ queryKey: ["gavelspaces"] });
                  queryClient.removeQueries({ queryKey: ["gavelspace", data.name] });
                  void navigate("/gavelspaces");
                }}
                onCancel={() => setDeleting(false)}
              />
            </div>
          )}

          <nav aria-label="Gavelspace sections" className="flex gap-1 overflow-x-auto whitespace-nowrap border-b border-border">
            {tabs.map((tab) => (
              <NavLink
                key={tab.label}
                to={tab.to}
                end={"end" in tab ? tab.end : false}
                className={({ isActive }) =>
                  cn(
                    "px-3 py-2 text-sm border-b-2 -mb-px transition-colors duration-fast",
                    isActive
                      ? "border-primary text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )
                }
              >
                {tab.label}
              </NavLink>
            ))}
          </nav>
        </div>

        <div className="p-6">
          <Outlet context={{ gavelspace: data }} />
        </div>
      </div>
    </div>
  );
}
