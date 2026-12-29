import { projectPath } from "@/entities/project/path";
import { request } from "@/shared/api/client";
import type { components } from "@/shared/api/v1.gen";
import { v1Path } from "@/shared/api/types";

type SearchResultDto = components["schemas"]["SearchResult"];

export interface SearchResult {
  type: SearchResultDto["type"];
  id: string;
  title: string;
  subtitle: string;
  projectKey: string;
  caseFileId?: string;
}

export async function search(
  q: string,
  signal?: AbortSignal,
  limit = 10,
): Promise<SearchResult[]> {
  const params = new URLSearchParams({ q, limit: String(limit) });
  const res = await request<{ results: SearchResultDto[] }>(
    `${v1Path("/search")}?${params}`,
    { signal },
  );
  return res.results.map((dto) => ({
    type: dto.type,
    id: dto.id,
    title: dto.title,
    subtitle: dto.subtitle,
    projectKey: dto.project_key,
    caseFileId: dto.case_file_id,
  }));
}

export function searchResultPath(result: SearchResult): string {
  if (result.type === "project" || !result.caseFileId) {
    return projectPath(result.projectKey);
  }
  return `/casefiles/${encodeURIComponent(result.caseFileId)}`;
}
