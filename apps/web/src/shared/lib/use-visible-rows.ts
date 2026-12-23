import { useState } from "react";

export const VISIBLE_ROWS_STEP = 200;

export function useVisibleRows<T>(items: T[], resetKey: string) {
  const [state, setState] = useState({ key: resetKey, count: VISIBLE_ROWS_STEP });
  const count = state.key === resetKey ? state.count : VISIBLE_ROWS_STEP;
  return {
    visible: items.slice(0, count),
    hasMore: items.length > count,
    showMore: () => setState({ key: resetKey, count: count + VISIBLE_ROWS_STEP }),
  };
}
