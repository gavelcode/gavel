export interface ProjectSummary {
  id: string;
  key: string;
  name: string;
  defaultBranch: string;
  analysedBranch: string | null;
  latestVerdict: string;
  judgedByGate: boolean;
  totalFindings: number | null;
  createdAt: string;
}

export interface QualityGateRuleView {
  subtype: string;
  strategyType: string;
}

export interface ProjectDetail extends ProjectSummary {
  targetPattern: string;
  languages: string[];
  qualityGateRules: QualityGateRuleView[];
  severityCounts: Record<string, number>;
}
