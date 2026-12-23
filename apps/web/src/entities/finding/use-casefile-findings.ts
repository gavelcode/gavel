import { useQuery } from "@tanstack/react-query";
import { listAllFindings } from "./api";

export function useCaseFileFindings(casefileId: string | undefined) {
  return useQuery({
    queryKey: ["casefile-findings", casefileId],
    queryFn: () => listAllFindings(casefileId!),
    enabled: !!casefileId,
  });
}
