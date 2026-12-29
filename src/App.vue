<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AddressBar from "./components/AddressBar.vue";
import RecentList from "./components/RecentList.vue";
import StatusBar from "./components/StatusBar.vue";
import { useLauncher } from "./composables/useLauncher";
import { useTailscale } from "./composables/useTailscale";
import { clearRecent, recent, recentPersisted, recentReady, removeRecent } from "./config/recent";
import { settings } from "./config/settings";
import { describeError, isTauri, openTailscaleApp } from "./lib/tauri";

const tailscale = useTailscale();
const { status, error, checking, connecting } = tailscale;
const { busy, progress, notice, openAddress } = useLauncher(tailscale);

const address = ref("");

const autoConnectAvailable = computed(() => status.value?.canControl === true);

const subtitle = computed(() => {
  const s = status.value;
  if (!s) return checking.value ? "正在检测 Tailscale…" : "等待 Tailscale 连接";
  if (!s.installed) return "未安装 Tailscale";
  if (s.connected) {
    const latency = s.probe.latencyMs !== null ? ` · ${s.probe.latencyMs} ms` : "";
    return `Tailscale 已连接${latency}`;
  }
  return "Tailscale 未连接";
});

/** 访问地址；成功打开后清空输入框。 */
async function go(input: string): Promise<void> {
  if (await openAddress(input)) address.value = "";
}

async function openTailscale(): Promise<void> {
  try {
    await openTailscaleApp();
  } catch (e) {
    notice.value = { tone: "error", message: describeError(e) };
  }
}

/**
 * 启动与回到前台：刷新隧道状态；若未连接、平台允许静默连接且用户未关闭「自动连接」，
 * 则在后台先把隧道拉起来，这样输入地址时通常已经可以直接打开。
 */
async function sync(): Promise<void> {
  await tailscale.refresh();
  const s = status.value;
  if (s && !s.connected && s.installed && s.canControl && settings.autoConnect) {
    void tailscale.connect();
  }
}

// 持久化失败时提示，避免用户以为记录已经保存。
watch(recentPersisted, (ok) => {
  if (!ok) notice.value = { tone: "error", message: "最近访问保存失败，本次更改仅在本次运行内有效" };
});

function onVisibility(): void {
  if (document.visibilityState === "visible") void sync();
}

onMounted(() => {
  void recentReady.then(sync);
  document.addEventListener("visibilitychange", onVisibility);
});

onBeforeUnmount(() => {
  document.removeEventListener("visibilitychange", onVisibility);
});
</script>

<template>
  <div class="app">
    <header class="app__header">
      <div class="app__title">
        <h1>内网通</h1>
        <p class="app__sub">{{ subtitle }}</p>
      </div>
      <label
        v-if="autoConnectAvailable"
        class="switch"
        title="打开 App 时若 Tailscale 未连接则自动连接"
      >
        <input v-model="settings.autoConnect" type="checkbox" />
        <span class="switch__track"><span class="switch__thumb" /></span>
        <span>自动连接</span>
      </label>
    </header>

    <p v-if="!isTauri()" class="banner banner--info">
      当前在浏览器中预览。Tailscale 连接与打开地址需要在 App 内运行。
    </p>

    <AddressBar
      v-model:value="address"
      :busy="busy"
      :progress="progress"
      :notice="notice"
      @submit="go"
      @open-tailscale="openTailscale"
      @dismiss="notice = null"
    />

    <StatusBar
      :status="status"
      :error="error"
      :checking="checking"
      :connecting="connecting"
      @refresh="tailscale.refresh()"
      @connect="tailscale.connect()"
      @disconnect="tailscale.disconnect()"
      @open-app="openTailscale"
    />

    <RecentList
      :items="recent"
      :busy="busy"
      @open="go"
      @remove="removeRecent"
      @clear="clearRecent"
    />
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 100%;
  max-width: 720px;
  margin: 0 auto;
  padding: calc(14px + env(safe-area-inset-top)) 16px calc(16px + env(safe-area-inset-bottom));
}
.app__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.app__title {
  min-width: 0;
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
  flex-shrink: 0;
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
</style>
