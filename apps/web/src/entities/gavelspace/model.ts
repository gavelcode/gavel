export interface ProjectRef {
  id: string;
  key: string;
  name: string;
  defaultBranch: string;
  analysedBranch: string | null;
  latestVerdict: string;
  judgedByGate: boolean;
}

export interface GavelspaceSummary {
  name: string;
  projectCount: number;
  createdAt: string;
}

export interface GavelspaceDetail {
  name: string;
  projects: ProjectRef[];
  createdAt: string;
}

export interface FindingsDay {
  day: string;
  count: number | null;
  formerBranches: string[];
}
