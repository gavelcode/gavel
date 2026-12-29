export interface GateCondition {
  label: string;
  operator: string;
  value: string;
  threshold: string;
  state: string;
}

export interface GateResult {
  passed: boolean;
  judgedByGate: boolean;
  conditions: GateCondition[];
}

export interface Pleading {
  id: string;
  projectId: string;
  projectKey: string;
  number: number;
  title: string;
  petitioner: string;
  sourceBranch: string;
  targetBranch: string;
  commitSha: string;
  caseFileId: string | null;
  gateResult: GateResult | null;
  filedAt: string;
  amendedAt: string;
}
