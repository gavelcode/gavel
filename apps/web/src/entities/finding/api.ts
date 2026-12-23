import { listAll, listResource, MAX_PAGE_SIZE, type ListOptions } from "@/shared/api/pagination";
import { type PaginatedResponse } from "@/shared/api/types";
import type { Finding, FindingFilters } from "./model";
import { type FindingDTO, toFinding } from "./mappers";

export async function listAllFindings(casefileId: string): Promise<Finding[]> {
  return listAll((cursor) =>
    listResource<FindingDTO, Finding>(
      { subpath: "/findings", extraQuery: { casefile_id: casefileId } },
      toFinding,
      { limit: MAX_PAGE_SIZE, cursor },
    ),
  );
}

export async function listGlobalFindings(
  filters: FindingFilters = {},
  options: ListOptions = {},
): Promise<PaginatedResponse<Finding>> {
  return listResource<FindingDTO, Finding>(
    {
      subpath: "/findings",
      extraQuery: {
        project_id: filters.projectId,
        tool: filters.tool,
        severity: filters.severity,
        status: filters.status,
        file_path: filters.filePath,
        fingerprint: filters.fingerprint,
        gavelspace: filters.gavelspace,
      },
    },
    toFinding,
    options,
  );
}
