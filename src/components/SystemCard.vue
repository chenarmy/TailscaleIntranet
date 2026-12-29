<script setup lang="ts">
import { computed } from "vue";

import { KIND_LABELS, type HealthState, type IntranetSystem, type SystemHealth } from "../types";

const props = defineProps<{
  system: IntranetSystem;
  health: SystemHealth;
  tunnelUp: boolean;
}>();

const emit = defineEmits<{
  open: [system: IntranetSystem];
  details: [system: IntranetSystem];
}>();

const STATE_TEXT: Record<HealthState, string> = {
  checking: "检测中…",
  online: "在线",
  offline: "离线",
  unknown: "未检测",
};

const summary = computed(() => {
  const h = props.health;
  if (h.state === "online") {
    const parts = [STATE_TEXT.online];
    if (h.latencyMs !== null) parts.push(`${h.latencyMs} ms`);
    if (h.httpStatus !== null) parts.push(`HTTP ${h.httpStatus}`);
    return parts.join(" · ");
  }
  if (h.state === "offline") return props.tunnelUp ? "离线 · 端口无响应" : STATE_TEXT.unknown;
  return STATE_TEXT[h.state];
});

const portsLabel = computed(() =>
  props.health.openPorts.length ? props.health.openPorts.join(" · ") : "",
);
</script>

<template>
  <button
    class="card"
    :class="`card--${health.state}`"
    type="button"
    @click="system.open ? emit('open', system) : emit('details', system)"
  >
    <span class="card__dot" />
    <div class="card__body">
      <div class="card__title">
        <span class="card__name">{{ system.name }}</span>
        <span class="chip">{{ KIND_LABELS[system.kind] }}</span>
      </div>
      <div class="card__addr">{{ system.host || system.ip }}</div>
      <div class="card__summary">{{ summary }}</div>
      <div v-if="portsLabel" class="card__ports">开放端口 {{ portsLabel }}</div>
    </div>
    <svg class="card__chevron" viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      <path
        d="m9 6 6 6-6 6"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
  </button>
</template>

<style scoped>
.card {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 13px 14px;
  border-radius: 16px;
  background: var(--surface-2);
  border: 1px solid var(--border);
  color: inherit;
  text-align: left;
  cursor: pointer;
  transition: transform 0.06s ease, background 0.15s ease;
  -webkit-tap-highlight-color: transparent;
}
.card:active {
  transform: scale(0.985);
  background: var(--surface-3);
}
.card__dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--pending);
}
.card--online .card__dot {
  background: var(--ok);
}
.card--offline .card__dot {
  background: var(--danger);
}
.card--checking .card__dot {
  animation: blink 1s ease-in-out infinite;
}
@keyframes blink {
  50% {
    opacity: 0.3;
  }
}
.card__body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  flex: 1;
}
.card__title {
  display: flex;
  align-items: center;
  gap: 8px;
}
.card__name {
  font-weight: 600;
  font-size: 15px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chip {
  flex-shrink: 0;
  font-size: 10.5px;
  line-height: 1;
  padding: 4px 7px;
  border-radius: 999px;
  background: var(--surface-3);
  color: var(--text-muted);
}
.card__addr,
.card__summary,
.card__ports {
  font-size: 12px;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.card--online .card__summary {
  color: var(--ok);
}
.card--offline .card__summary {
  color: var(--danger);
}
.card__chevron {
  flex-shrink: 0;
  color: var(--text-faint);
}
</style>
