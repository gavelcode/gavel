import { request } from "./client";
import { v1Path, type PaginatedResponse } from "./types";

interface ListWire<TDTO> {
  items: TDTO[];
  next_cursor: string | null;
}

export interface ListOptions {
  limit?: number;
  cursor?: string;
}

export interface ListPath {
  subpath: string;
  extraQuery?: Record<string, string | number | undefined>;
}

export async function listResource<TDTO, T>(
  path: ListPath,
  transform: (dto: TDTO) => T,
  options: ListOptions = {},
): Promise<PaginatedResponse<T>> {
  const params = new URLSearchParams();
  if (options.limit != null) params.set("limit", String(options.limit));
  if (options.cursor) params.set("cursor", options.cursor);
  for (const [key, value] of Object.entries(path.extraQuery ?? {})) {
    if (value === undefined || value === null || value === "") continue;
    params.set(key, String(value));
  }
  const qs = params.toString();
  const url = qs ? `${v1Path(path.subpath)}?${qs}` : v1Path(path.subpath);
  const wire = await request<ListWire<TDTO>>(url);
  const items = wire.items.map(transform);
  return { items, nextCursor: wire.next_cursor };
}

export const MAX_PAGE_SIZE = 200;

export interface ListAllOptions<T> {
  until?: (item: T) => boolean;
}

export async function listAll<T>(
  fetchPage: (cursor?: string) => Promise<PaginatedResponse<T>>,
  options: ListAllOptions<T> = {},
): Promise<T[]> {
  const items: T[] = [];
  const requested = new Set<string>();
  let cursor: string | undefined;
  for (;;) {
    const page = await fetchPage(cursor);
    items.push(...page.items);
    if (options.until && page.items.some(options.until)) return items;
    const next = page.nextCursor;
    if (!next || requested.has(next)) return items;
    requested.add(next);
    cursor = next;
  }
}
