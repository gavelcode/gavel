import { request } from "@/shared/api/client";
import { listResource, type ListOptions } from "@/shared/api/pagination";
import { v1Path, type PaginatedResponse } from "@/shared/api/types";
import type { CaseFile } from "./model";
import { type CaseFileDTO, toCaseFile } from "./mappers";

export interface CaseFileFilters extends ListOptions {
  projectId?: string;
  gavelspace?: string;
  branch?: string;
  onlyState?: boolean;
}

export async function listCaseFiles(
  filters: CaseFileFilters = {},
): Promise<PaginatedResponse<CaseFile>> {
  const { projectId, gavelspace, branch, onlyState, ...page } = filters;
  return listResource<CaseFileDTO, CaseFile>(
    {
      subpath: "/casefiles",
      extraQuery: { project_id: projectId, gavelspace, branch, only_state: onlyState ? "true" : undefined },
    },
    toCaseFile,
    page,
  );
}

export async function getCaseFile(id: string): Promise<CaseFile> {
  const dto = await request<CaseFileDTO>(v1Path(`/casefiles/${id}`));
  return toCaseFile(dto);
}
