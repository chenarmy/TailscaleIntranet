<script setup lang="ts">
import { computed } from "vue";

import {
  TAILSCALE_APP_STORE_URL,
  TAILSCALE_DOWNLOAD_URL,
  TAILSCALE_PLAY_STORE_URL,
  openExternal,
  type TailscaleStatus,
} from "../lib/tauri";

const props = defineProps<{
  status: TailscaleStatus | null;
  error: string | null;
  checking: boolean;
  connecting: boolean;
}>();

const emit = defineEmits<{
  connect: [];
  disconnect: [];
  refresh: [];
  openApp: [];
}>();

const installed = computed(() => props.status?.installed === true);
const connected = computed(() => props.status?.connected === true);
const canControl = computed(() => props.status?.canControl === true);
const needsLogin = computed(() => props.status?.backendState === "NeedsLogin");

const tone = computed(() => {
  if (!props.status) return "pending";
  if (!installed.value) return "danger";
  if (connected.value) return "ok";
  return "warn";
});

const headline = computed(() => {
  if (!props.status) return props.error ? "无法获取 Tailscale 状态" : "正在检测 Tailscale…";
  if (!installed.value) return "未安装 Tailscale";
  if (connected.value) return "Tailscale 已连接";
  if (needsLogin.value) return "Tailscale 需要登录";
  return "Tailscale 未连接";
});

const subline = computed(() => {
  const s = props.status;
  if (!s) return "探测 100.100.100.100";
  if (connected.value) {
    const parts = [
      s.probe.latencyMs !== null ? `${s.probe.latencyMs} ms` : null,
      s.nodeName || platformLabel(s.platform),
      s.ips[0] ?? null,
    ].filter(Boolean);
    return parts.join(" · ");
  }
  if (!installed.value) return "需要 Tailscale 客户端才能访问内网";
  if (canControl.value) return "可静默连接，无需离开应用";
  return "iOS 需在 Tailscale 中开启「按需连接」";
});

function platformLabel(p: string): string {
  const map: Record<string, string> = {
    android: "Android",
    ios: "iOS",
    windows: "Windows",
    linux: "Linux",
    macos: "macOS",
  };
  return map[p] ?? p;
}

async function openStore() {
  const platform = props.status?.platform;
  const url =
    platform === "ios"
      ? TAILSCALE_APP_STORE_URL
      : platform === "android"
        ? TAILSCALE_PLAY_STORE_URL
        : TAILSCALE_DOWNLOAD_URL;
  await openExternal(url);
}
</script>

<template>
  <section class="status" :class="`status--${tone}`">
    <div class="status__row">
      <span class="status__dot" :class="{ pulse: checking || connecting }" />
      <div class="status__text">
        <strong>{{ headline }}</strong>
        <span class="status__sub">{{ subline }}</span>
      </div>
      <button
        class="icon-btn"
        type="button"
        :disabled="checking"
        aria-label="刷新"
        title="刷新"
        @click="emit('refresh')"
      >
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
          <path
            d="M20 11a8 8 0 1 0-2.34 6.34M20 5v6h-6"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </button>
    </div>

    <div v-if="status" class="status__actions">
      <template v-if="!installed">
        <button class="btn btn--primary" type="button" @click="openStore">获取 Tailscale</button>
      </template>

      <template v-else-if="connected">
        <button class="btn" type="button" @click="emit('openApp')">打开 Tailscale</button>
        <button
          v-if="canControl"
          class="btn btn--ghost"
          type="button"
          :disabled="connecting"
          @click="emit('disconnect')"
        >
          断开
        </button>
      </template>

      <template v-else-if="canControl">
        <button
          class="btn btn--primary"
          type="button"
          :disabled="connecting"
          @click="emit('connect')"
        >
          {{ connecting ? "正在连接…" : needsLogin ? "登录并连接" : "静默连接" }}
        </button>
        <button class="btn" type="button" @click="emit('openApp')">打开 Tailscale</button>
      </template>

      <template v-else>
        <p class="status__hint">
          iOS 不允许第三方 App 控制 VPN。请在 Tailscale 中开启「按需连接」（Connect on
          Demand），之后访问内网地址时会自动连接。
        </p>
        <button class="btn" type="button" @click="emit('openApp')">打开 Tailscale</button>
      </template>
    </div>

    <p v-if="error" class="status__error">{{ error }}</p>
  </section>
</template>

<style scoped>
.status {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px;
  border-radius: 18px;
  background: var(--surface-2);
  border: 1px solid var(--border);
}
.status--ok {
  border-color: color-mix(in srgb, var(--ok) 45%, var(--border));
}
.status--warn {
  border-color: color-mix(in srgb, var(--warn) 45%, var(--border));
}
.status--danger {
  border-color: color-mix(in srgb, var(--danger) 45%, var(--border));
}
.status__row {
  display: flex;
  align-items: center;
  gap: 12px;
}
.status__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.status__text strong {
  font-size: 16px;
}
.status__sub {
  font-size: 12.5px;
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status__dot {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--pending);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--pending) 20%, transparent);
}
.status--ok .status__dot {
  background: var(--ok);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--ok) 20%, transparent);
}
.status--warn .status__dot {
  background: var(--warn);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--warn) 20%, transparent);
}
.status--danger .status__dot {
  background: var(--danger);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--danger) 20%, transparent);
}
.pulse {
  animation: pulse 1.2s ease-in-out infinite;
}
@keyframes pulse {
  50% {
    opacity: 0.35;
  }
}
.status__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.status__hint {
  flex-basis: 100%;
  margin: 0 0 2px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text-muted);
}
.status__error {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--danger);
  word-break: break-all;
}
</style>
