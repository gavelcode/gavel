import type { components } from "@/shared/api/v1.gen";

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
  strategy: components["schemas"]["QualityGateStrategy"];
  minResolved?: number;
  minDelta?: number;
}

export interface ProjectDetail extends ProjectSummary {
  targetPattern: string;
  languages: string[];
  qualityGateRules: QualityGateRuleView[];
  severityCounts: Record<string, number>;
}
