/**
 * 最近访问的地址列表：按最近打开时间排序，去重，最多保留 `MAX_RECENT` 条。
 * 修改会自动持久化（tauri-plugin-store，浏览器预览时回退 localStorage）。
 */
import { ref, watch, type Ref } from "vue";

import { parseAddress } from "../lib/address";
import { loadRecentAddresses, saveRecentAddresses } from "../lib/tauri";
import type { RecentAddress } from "../types";

export const MAX_RECENT = 20;

export const recent: Ref<RecentAddress[]> = ref<RecentAddress[]>([]);

/** 最近一次持久化是否成功。 */
export const recentPersisted = ref(true);

let ready = false;

/** 只保留形状正确且仍能被解析的条目，防止旧版本或损坏的数据进入列表。 */
function sanitize(input: unknown): RecentAddress[] {
  if (!Array.isArray(input)) return [];
  const seen = new Set<string>();
  const out: RecentAddress[] = [];
  for (const item of input) {
    if (!item || typeof item !== "object") continue;
    const { url, visitedAt } = item as Record<string, unknown>;
    if (typeof url !== "string" || !url || seen.has(url)) continue;
    const parsed = parseAddress(url);
    if ("error" in parsed || parsed.url !== url) continue;
    seen.add(url);
    out.push({ url, visitedAt: typeof visitedAt === "number" ? visitedAt : 0 });
  }
  return out.slice(0, MAX_RECENT);
}

/** 列表加载完成后 resolve；加载失败也会 resolve（退回空列表）。 */
export const recentReady: Promise<void> = (async () => {
  const stored = await loadRecentAddresses();
  recent.value = sanitize(stored);
  ready = true;
})();

watch(
  recent,
  async () => {
    if (!ready) return;
    recentPersisted.value = await saveRecentAddresses(recent.value);
  },
  { deep: true },
);

/** 记录一次访问：置顶、去重、截断。 */
export function pushRecent(url: string): void {
  recent.value = [{ url, visitedAt: Date.now() }, ...recent.value.filter((r) => r.url !== url)].slice(
    0,
    MAX_RECENT,
  );
}

export function removeRecent(url: string): void {
  recent.value = recent.value.filter((r) => r.url !== url);
}

export function clearRecent(): void {
  recent.value = [];
}
