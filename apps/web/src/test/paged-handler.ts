import { http, HttpResponse, type HttpHandler } from "msw";

const DEFAULT_LIMIT = 50;
const MAX_LIMIT = 200;

export interface PagedHandlerOptions {
  failFromOffset?: number;
  requests?: URL[];
}

export function pagedHandler<T>(
  path: string,
  items: T[] | ((url: URL) => T[]),
  options: PagedHandlerOptions = {},
): HttpHandler {
  return http.get(path, ({ request }) => {
    const url = new URL(request.url);
    options.requests?.push(url);
    const all = typeof items === "function" ? items(url) : items;
    const requested = Number(url.searchParams.get("limit") ?? DEFAULT_LIMIT);
    const limit = Math.min(Math.max(requested, 1), MAX_LIMIT);
    const cursor = url.searchParams.get("cursor");
    const offset = cursor ? Number(cursor.replace("o", "")) : 0;
    if (options.failFromOffset !== undefined && offset >= options.failFromOffset) {
      return HttpResponse.json({ error: "boom" }, { status: 500 });
    }
    const page = all.slice(offset, offset + limit);
    const next = offset + limit < all.length ? `o${offset + limit}` : null;
    return HttpResponse.json({ items: page, next_cursor: next });
  });
}

export function wireCaseFiles(count: number, projectId = "proj-aaa-111") {
  return Array.from({ length: count }, (_, i) => ({
    id: `cf-${String(i).padStart(4, "0")}-id`,
    project_id: projectId,
    commit_sha: `sha${String(i).padStart(5, "0")}`,
    branch: "main",
    started_at: "2025-03-01T09:59:00Z",
    verdict_outcome: "pass", judged_by_gate: true,
    total_findings: 1,
    new_findings: 0,
    existing_findings: 1,
    resolved_findings: 0,
    coverage_percent: 80,
    absolute: false,
    created_at: "2025-03-01T10:00:00Z",
  }));
}

export function wireFindings(count: number, tool = "pmd", offset = 0) {
  return Array.from({ length: count }, (_, i) => ({
    tool,
    rule_id: "Rule",
    severity: "warning",
    file_path: `src/file-${offset + i}.go`,
    line: 1,
    message: `message ${offset + i}`,
    fingerprint: `fp-${offset + i}`,
    status: "new",
    source: "lint",
    commit_sha: "abc1234",
    project_key: "proj",
  }));
}

export function wirePleadings(count: number) {
  return Array.from({ length: count }, (_, i) => ({
    id: `pr-${i}`,
    project_id: "proj-aaa-111",
    number: i + 1,
    title: `Pull request ${i + 1}`,
    petitioner: "Ana",
    source_branch: "feat/x",
    target_branch: "main",
    commit_sha: "e8c1d2f",
    project_key: "posting",
    case_file_id: null,
    created_at: "2025-03-01T10:00:00Z",
    updated_at: "2025-03-01T10:00:00Z",
  }));
}

export function wireGavelspaces(count: number) {
  return Array.from({ length: count }, (_, i) => ({
    name: `space-${String(i).padStart(3, "0")}`,
    project_count: 1,
    created_at: "2025-01-15T10:00:00Z",
  }));
}
