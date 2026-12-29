export interface RunScope {
  pattern: string;
  excludes: string[];
}

export interface CaseFile {
  id: string;
  projectId: string;
  projectKey: string;
  commitSha: string;
  branch: string;
  startedAt: string;
  verdictOutcome: string;
  totalFindings: number | null;
  newFindings: number;
  existingFindings: number;
  resolvedFindings: number;
  coveragePercent: number | null;
  absolute: boolean;
  incomplete: boolean;
  judgedByGate: boolean;
  createdAt: string;
  scope: RunScope | null;
}

export interface EvidenceSummary {
  id: string;
  subtype: string;
  source: string;
  collectedAt: string;
}

export type RulingState = "passed" | "failed" | "not_evaluated" | "incomplete";

export interface RulingView {
  subtype: string;
  passed: boolean;
  detail: string;
  state: RulingState;
}

export interface CaseFileDetail extends CaseFile {
  evidences: EvidenceSummary[];
  rulings: RulingView[];
}
