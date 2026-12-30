<script setup lang="ts">
import { computed, ref } from "vue";

import type { TailscaleStatus } from "../lib/tauri";

const props = defineProps<{
  status: TailscaleStatus | null;
  error: string | null;
  checking: boolean;
  connecting: boolean;
  loggingIn: boolean;
}>();

const emit = defineEmits<{
  connect: [];
  connectWithKey: [authKey: string];
  login: [];
  disconnect: [];
  logout: [];
  refresh: [];
}>();

const showAuthKey = ref(false);
const authKeyInput = ref("");

const connected = computed(() => props.status?.connected === true);
const needsLogin = computed(
  () => props.status?.needsLogin === true || props.status?.backendState === "NeedsLogin",
);
const busy = computed(() => props.connecting || props.loggingIn);

const tone = computed(() => {
  if (!props.status) return "pending";
  if (connected.value) return "ok";
  return "warn";
});

const headline = computed(() => {
  if (!props.status) return props.error ? "内置 Tailscale 未就绪" : "正在检测内置 Tailscale…";
  if (connected.value) return "Tailscale 已连接（内置）";
  if (props.loggingIn) return "正在应用内登录…";
  if (needsLogin.value) return "需要登录 Tailscale";
  return "内置 Tailscale 未连接";
});

const subline = computed(() => {
  const s = props.status;
  if (!s) return "无需安装官方 Tailscale App";
  if (connected.value) {
    const parts = [
      s.nodeName || platformLabel(s.platform),
      s.ips[0] ?? null,
      s.proxyPort ? `本地代理 :${s.proxyPort}` : null,
    ].filter(Boolean);
    return parts.join(" · ");
  }
  if (needsLogin.value) return "首次使用请在本 App 内登录，全程不跳转外部应用";
  return "点击连接即可在 App 内建立加密隧道";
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

function submitAuthKey() {
  const key = authKeyInput.value.trim();
  if (!key || busy.value) return;
  emit("connectWithKey", key);
  authKeyInput.value = "";
  showAuthKey.value = false;
}
</script>

<template>
  <section class="status" :class="`status--${tone}`">
    <div class="status__row">
      <span class="status__dot" :class="{ pulse: checking || busy }" />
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
      <template v-if="connected">
        <button
          class="btn btn--ghost"
          type="button"
          :disabled="busy"
          @click="emit('disconnect')"
        >
          断开
        </button>
        <button
          class="btn btn--ghost"
          type="button"
          :disabled="busy"
          @click="emit('logout')"
        >
          退出账号
        </button>
      </template>

      <template v-else-if="needsLogin">
        <button
          class="btn btn--primary"
          type="button"
          :disabled="busy"
          @click="emit('login')"
        >
          {{ loggingIn ? "等待登录完成…" : "应用内登录" }}
        </button>
        <button
          class="btn"
          type="button"
          :disabled="busy"
          @click="showAuthKey = !showAuthKey"
        >
          {{ showAuthKey ? "收起 Auth Key" : "使用 Auth Key" }}
        </button>
      </template>

      <template v-else>
        <button
          class="btn btn--primary"
          type="button"
          :disabled="busy"
          @click="emit('connect')"
        >
          {{ connecting ? "正在连接…" : "立即连接" }}
        </button>
        <button
          class="btn"
          type="button"
          :disabled="busy"
          @click="showAuthKey = !showAuthKey"
        >
          {{ showAuthKey ? "收起 Auth Key" : "Auth Key 登录" }}
        </button>
      </template>
    </div>

    <form v-if="showAuthKey && !connected" class="authkey" @submit.prevent="submitAuthKey">
      <input
        v-model="authKeyInput"
        class="authkey__input"
        type="password"
        autocapitalize="off"
        autocomplete="off"
        autocorrect="off"
        spellcheck="false"
        placeholder="粘贴 tskey-auth-..."
        :disabled="busy"
      />
      <button
        class="btn btn--primary btn--small"
        type="submit"
        :disabled="busy || !authKeyInput.trim()"
      >
        连接
      </button>
    </form>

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
.authkey {
  display: flex;
  gap: 8px;
  align-items: center;
}
.authkey__input {
  appearance: none;
  flex: 1;
  min-width: 0;
  margin: 0;
  padding: 9px 12px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--surface-3);
  color: var(--text);
  font: inherit;
  font-size: 14px;
}
.authkey__input:focus {
  outline: 2px solid var(--primary);
  outline-offset: 1px;
  border-color: var(--primary);
}
.status__error {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--danger);
  word-break: break-all;
}
</style>
