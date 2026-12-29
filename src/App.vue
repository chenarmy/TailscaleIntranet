<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import StatusBar from "./components/StatusBar.vue";
import SystemCard from "./components/SystemCard.vue";
import SystemSheet from "./components/SystemSheet.vue";
import { useSystems } from "./composables/useSystems";
import { useTailscale } from "./composables/useTailscale";
import { settings } from "./config/settings";
import { describeError, isTauri, openExternal, openTailscaleApp } from "./lib/tauri";
import type { IntranetSystem } from "./types";

const tailscale = useTailscale();
const { status, error, checking, connecting } = tailscale;
const { health, checking: checkingSystems, lastCheckedAt, checkAll, onlineCount, groups } =
  useSystems(status);

const selected = ref<IntranetSystem | null>(null);
const notice = ref<string | null>(null);

const tunnelUp = computed(() => status.value?.connected === true);
const autoConnectAvailable = computed(() => status.value?.canControl === true);

const timeFormatter = new Intl.DateTimeFormat("zh-CN", {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hour12: false,
});

function formatTime(ts: number): string {
  return timeFormatter.format(new Date(ts));
}

/** 只刷新状态与端口，不触发连接。 */
async function refreshAll(): Promise<void> {
  await tailscale.refresh();
  await checkAll();
}

/**
 * 启动与回到前台时调用：先探测隧道；若未连接、且当前平台允许静默连接、且用户未关闭自动连接，
 * 则在后台连接并等待建立，最后再检测各系统。
 */
async function sync(): Promise<void> {
  await tailscale.refresh();
  const s = status.value;
  if (s && !s.connected && s.installed && s.canControl && settings.autoConnect) {
    await tailscale.connect();
  }
  await checkAll();
}

async function openSystem(system: IntranetSystem): Promise<void> {
  selected.value = null;
  if (!system.open) {
    selected.value = system;
    return;
  }
  try {
    await openExternal(system.open);
  } catch (e) {
    notice.value = `无法打开 ${system.open}：${describeError(e)}`;
  }
}

async function openTailscale(): Promise<void> {
  try {
    await openTailscaleApp();
  } catch (e) {
    notice.value = describeError(e);
  }
}

let timer: number | undefined;

function startTimer(): void {
  stopTimer();
  if (settings.refreshIntervalMs > 0) {
    timer = window.setInterval(() => {
      if (document.visibilityState === "visible") void refreshAll();
    }, settings.refreshIntervalMs);
  }
}

function stopTimer(): void {
  if (timer !== undefined) {
    window.clearInterval(timer);
    timer = undefined;
  }
}

function onVisibility(): void {
  if (document.visibilityState === "visible") void sync();
}

watch(() => settings.refreshIntervalMs, startTimer);

onMounted(() => {
  void sync();
  startTimer();
  document.addEventListener("visibilitychange", onVisibility);
});

onBeforeUnmount(() => {
  stopTimer();
  document.removeEventListener("visibilitychange", onVisibility);
});
</script>

<template>
  <div class="app">
    <header class="app__header">
      <div class="app__title">
        <h1>内网通</h1>
        <p class="app__sub">{{ tunnelUp ? `${onlineCount} 个系统在线` : "等待 Tailscale 连接" }}</p>
      </div>
      <label v-if="autoConnectAvailable" class="switch" title="未连接时在后台自动连接 Tailscale">
        <input v-model="settings.autoConnect" type="checkbox" />
        <span class="switch__track"><span class="switch__thumb" /></span>
        <span>自动连接</span>
      </label>
    </header>

    <p v-if="!isTauri()" class="banner">
      当前在浏览器中预览。Tailscale 状态与端口探测需要在 App 内运行。
    </p>
    <p v-if="notice" class="banner banner--error">
      <span>{{ notice }}</span>
      <button class="btn btn--small" type="button" @click="notice = null">关闭</button>
    </p>

    <main class="app__main">
      <StatusBar
        :status="status"
        :error="error"
        :checking="checking"
        :connecting="connecting"
        @refresh="refreshAll"
        @connect="tailscale.connect().then(checkAll)"
        @disconnect="tailscale.disconnect().then(checkAll)"
        @open-app="openTailscale"
      />

      <section v-for="group in groups" :key="group.name" class="group">
        <h2 class="group__title">
          {{ group.name }}
          <span class="group__count">{{ group.items.length }}</span>
        </h2>
        <div class="group__list">
          <SystemCard
            v-for="system in group.items"
            :key="system.id"
            :system="system"
            :health="health[system.id]"
            :tunnel-up="tunnelUp"
            @open="openSystem"
            @details="selected = $event"
          />
        </div>
      </section>
    </main>

    <footer class="app__footer">
      <span v-if="checkingSystems">正在检测系统…</span>
      <span v-else-if="lastCheckedAt">最后检测 {{ formatTime(lastCheckedAt) }}</span>
      <span v-else>连接 Tailscale 后自动检测</span>
      <span v-if="settings.refreshIntervalMs > 0">
        每 {{ Math.round(settings.refreshIntervalMs / 1000) }} 秒刷新
      </span>
    </footer>

    <SystemSheet
      :system="selected"
      :health="selected ? health[selected.id] : null"
      @close="selected = null"
      @open="openSystem"
    />
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  min-height: 100%;
  max-width: 720px;
  margin: 0 auto;
  padding: calc(14px + env(safe-area-inset-top)) 16px calc(12px + env(safe-area-inset-bottom));
}
.app__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.app__title h1 {
  margin: 0;
  font-size: 22px;
  letter-spacing: 0.5px;
}
.app__sub {
  margin: 2px 0 0;
  font-size: 13px;
  color: var(--text-muted);
}
.switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-muted);
  cursor: pointer;
  user-select: none;
}
.switch input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}
.switch__track {
  position: relative;
  width: 40px;
  height: 24px;
  border-radius: 999px;
  background: var(--surface-3);
  border: 1px solid var(--border);
  transition: background 0.15s ease;
}
.switch__thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.25);
  transition: transform 0.15s ease;
}
.switch input:checked + .switch__track {
  background: var(--primary);
  border-color: var(--primary);
}
.switch input:checked + .switch__track .switch__thumb {
  transform: translateX(16px);
}
.switch input:focus-visible + .switch__track {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}
.banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin: 0 0 12px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.4;
  background: color-mix(in srgb, var(--warn) 14%, var(--surface-2));
  border: 1px solid color-mix(in srgb, var(--warn) 40%, var(--border));
}
.banner--error {
  background: color-mix(in srgb, var(--danger) 12%, var(--surface-2));
  border-color: color-mix(in srgb, var(--danger) 40%, var(--border));
}
.app__main {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.group__title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 8px 4px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-muted);
}
.group__count {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--surface-3);
}
.group__list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.app__footer {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
  padding: 0 4px;
  font-size: 12px;
  color: var(--text-faint);
}
</style>
