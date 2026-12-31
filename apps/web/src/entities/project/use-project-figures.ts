import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import type { GavelspaceDetail } from "@/entities/gavelspace/model";
import { listAll, MAX_PAGE_SIZE } from "@/shared/api/pagination";
import * as projectApi from "./api";

export function useProjectFigures(gavelspace: GavelspaceDetail) {
  const keys = useMemo(() => new Set(gavelspace.projects.map((project) => project.key)), [gavelspace.projects]);
  const query = useQuery({
    queryKey: ["gavelspace-projects", gavelspace.name],
    queryFn: () => listAll((cursor) => projectApi.listProjects({ limit: MAX_PAGE_SIZE, cursor })),
    enabled: keys.size > 0,
  });
  const projects = useMemo(() => (query.data ?? []).filter((project) => keys.has(project.key)), [query.data, keys]);
  return {
    projects,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    refetch: () => void query.refetch(),
  };
}
