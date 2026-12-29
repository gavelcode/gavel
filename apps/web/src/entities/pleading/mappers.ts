import type { components } from "@/shared/api/v1.gen";
import type { Pleading, GateResult, GateCondition } from "./model";

export type GateConditionDTO = components["schemas"]["GateCondition"];
export type GateResultDTO = components["schemas"]["GateResult"];
export type PleadingDTO = components["schemas"]["Pleading"];

function toGateCondition(dto: GateConditionDTO): GateCondition {
  return {
    label: dto.label,
    operator: dto.operator,
    value: dto.value,
    threshold: dto.threshold,
    state: dto.state,
  };
}

function toGateResult(dto: GateResultDTO): GateResult {
  return {
    passed: dto.passed,
    judgedByGate: dto.judged_by_gate,
    conditions: dto.conditions?.map(toGateCondition) ?? [],
  };
}

export function toPleading(dto: PleadingDTO): Pleading {
  return {
    id: dto.id,
    projectId: dto.project_id,
    projectKey: dto.project_key,
    number: dto.number,
    title: dto.title,
    petitioner: dto.petitioner,
    sourceBranch: dto.source_branch,
    targetBranch: dto.target_branch,
    commitSha: dto.commit_sha,
    caseFileId: dto.case_file_id,
    gateResult: dto.gate_result ? toGateResult(dto.gate_result) : null,
    filedAt: dto.created_at,
    amendedAt: dto.updated_at,
  };
}
