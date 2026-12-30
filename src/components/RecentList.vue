<script setup lang="ts">
import { onBeforeUnmount, ref } from "vue";

import { displayUrl } from "../lib/address";
import { SCHEME_LABELS, type NativeScheme, type RecentAddress } from "../types";

const props = defineProps<{
  items: RecentAddress[];
  busy: boolean;
}>();

const emit = defineEmits<{
  open: [url: string];
  remove: [url: string];
  clear: [];
}>();

/** 清空需要点两次：第一次变成「确认清空」，3 秒后恢复。 */
const confirmingClear = ref(false);
let confirmTimer: number | undefined;

function onClear() {
  if (!confirmingClear.value) {
    confirmingClear.value = true;
    confirmTimer = window.setTimeout(() => (confirmingClear.value = false), 3000);
    return;
  }
  window.clearTimeout(confirmTimer);
  confirmingClear.value = false;
  emit("clear");
}

onBeforeUnmount(() => window.clearTimeout(confirmTimer));

const rtf = new Intl.RelativeTimeFormat("zh-CN", { numeric: "auto" });
const MINUTE = 60_000;
const HOUR = 3_600_000;
const DAY = 86_400_000;

function when(ts: number): string {
  if (!ts) return "";
  const diff = Date.now() - ts;
  if (diff < MINUTE) return "刚刚";
  if (diff < HOUR) return rtf.format(-Math.floor(diff / MINUTE), "minute");
  if (diff < DAY) return rtf.format(-Math.floor(diff / HOUR), "hour");
  if (diff < 7 * DAY) return rtf.format(-Math.floor(diff / DAY), "day");
  return new Intl.DateTimeFormat("zh-CN", { month: "numeric", day: "numeric" }).format(ts);
}

/** rdp / ssh / smb / vnc 这类交给客户端 App 的地址，显示中文类型而不是 scheme。 */
function nativeLabel(url: string): string | null {
  const scheme = /^([a-z]+):\/\//i.exec(url)?.[1]?.toLowerCase() as NativeScheme | undefined;
  return scheme && scheme in SCHEME_LABELS ? SCHEME_LABELS[scheme] : null;
}
</script>

<template>
  <section class="recent">
    <header v-if="props.items.length" class="recent__head">
      <h2 class="recent__title">
        最近访问
        <span class="recent__count">{{ props.items.length }}</span>
      </h2>
      <button
        class="recent__clear"
        :class="{ 'recent__clear--confirm': confirmingClear }"
        type="button"
        @click="onClear"
      >
        {{ confirmingClear ? "确认清空" : "清空" }}
      </button>
    </header>

    <ul v-if="props.items.length" class="recent__list">
      <li v-for="item in props.items" :key="item.url" class="recent__item">
        <button
          class="recent__main"
          type="button"
          :disabled="props.busy"
          :title="item.url"
          @click="emit('open', item.url)"
        >
          <span class="recent__url">{{ displayUrl(item.url) }}</span>
          <span class="recent__meta">
            <template v-if="nativeLabel(item.url)">{{ nativeLabel(item.url) }} · </template>{{ when(item.visitedAt) }}
          </span>
        </button>
        <button
          class="recent__remove"
          type="button"
          aria-label="移除"
          title="移除"
          @click="emit('remove', item.url)"
        >
          ✕
        </button>
      </li>
    </ul>

    <p v-else class="recent__empty">
      还没有访问记录。输入地址后点「访问」，内网地址会先自动连接 Tailscale。
    </p>
  </section>
</template>

<style scoped>
.recent {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.recent__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0 0 0 4px;
}
.recent__title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-muted);
}
.recent__count {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--surface-3);
}
.recent__clear {
  appearance: none;
  margin: 0;
  padding: 4px 8px;
  border: 0;
  border-radius: 8px;
  background: none;
  font-size: 12px;
  color: var(--text-faint);
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}
.recent__clear--confirm {
  color: var(--danger);
  font-weight: 600;
}
.recent__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.recent__item {
  display: flex;
  align-items: center;
  padding-right: 6px;
  border-radius: 16px;
  background: var(--surface-2);
  border: 1px solid var(--border);
}
.recent__main {
  appearance: none;
  display: flex;
  flex-direction: column;
  gap: 3px;
  flex: 1;
  min-width: 0;
  margin: 0;
  padding: 12px 8px 12px 14px;
  border: 0;
  background: none;
  color: inherit;
  text-align: left;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}
.recent__main:active {
  opacity: 0.75;
}
.recent__main:disabled {
  opacity: 0.6;
  cursor: default;
}
.recent__url {
  font-size: 15px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.recent__meta {
  font-size: 12px;
  color: var(--text-muted);
}
.recent__remove {
  appearance: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 36px;
  height: 36px;
  margin: 0;
  border: 0;
  border-radius: 50%;
  background: none;
  color: var(--text-faint);
  font-size: 13px;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}
.recent__remove:active {
  background: var(--surface-3);
  color: var(--danger);
}
.recent__empty {
  margin: 0;
  padding: 14px;
  border-radius: 16px;
  border: 1px dashed var(--border);
  font-size: 13px;
  line-height: 1.5;
  color: var(--text-faint);
}
</style>
