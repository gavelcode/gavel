import type { components } from "@/shared/api/v1.gen";
import type { GavelspaceSummary, GavelspaceDetail, ProjectRef, FindingsDay } from "./model";

export type ProjectRefDTO = components["schemas"]["GavelspaceProject"];
export type GavelspaceSummaryDTO = components["schemas"]["Gavelspace"];
export type GavelspaceDetailDTO = components["schemas"]["GavelspaceDetail"];
export type FindingsHistoryDTO = components["schemas"]["FindingsHistory"];

function toProjectRef(dto: ProjectRefDTO): ProjectRef {
  return {
    id: dto.id,
    key: dto.key,
    name: dto.name,
    defaultBranch: dto.default_branch,
    analysedBranch: dto.analysed_branch ?? null,
    latestVerdict: dto.latest_verdict,
    judgedByGate: dto.judged_by_gate,
  };
}

export function toGavelspaceSummary(dto: GavelspaceSummaryDTO): GavelspaceSummary {
  return {
    name: dto.name,
    projectCount: dto.project_count,
    createdAt: dto.created_at,
  };
}

export function toGavelspaceDetail(dto: GavelspaceDetailDTO): GavelspaceDetail {
  return {
    name: dto.name,
    projects: dto.projects?.map(toProjectRef) ?? [],
    createdAt: dto.created_at,
  };
}

export function toFindingsDays(dto: FindingsHistoryDTO): FindingsDay[] {
  return dto.items.map((item) => ({ day: item.day, count: item.total_findings, formerBranches: item.former_branches ?? [] }));
}
