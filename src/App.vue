<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AddressBar from "./components/AddressBar.vue";
import RecentList from "./components/RecentList.vue";
import StatusBar from "./components/StatusBar.vue";
import UpdateBanner from "./components/UpdateBanner.vue";
import { useLauncher } from "./composables/useLauncher";
import { useTailscale } from "./composables/useTailscale";
import { useUpdater } from "./composables/useUpdater";
import { clearRecent, recent, recentPersisted, recentReady, removeRecent } from "./config/recent";
import { settings } from "./config/settings";
import { isTauri } from "./lib/tauri";

const tailscale = useTailscale();
const { status, error, checking, connecting, loggingIn } = tailscale;
const { busy, progress, notice, openAddress } = useLauncher(tailscale);
const updater = useUpdater();

const address = ref("");
const showProxy = ref(false);
const userDisconnected = ref(false);

const platform = computed(() => status.value?.platform ?? "desktop");

const subtitle = computed(() => {
  const s = status.value;
  if (!s) return checking.value ? "正在初始化内置 Tailscale…" : "内置 Tailscale + 内置浏览器";
  if (s.connected) {
    const ip = s.ips[0] ? ` · ${s.ips[0]}` : "";
    return `内置 Tailscale 已连接${ip}`;
  }
  if (s.needsLogin) return "首次使用请先在 App 内登录 Tailscale";
  return "内置 Tailscale 未连接";
});

/** 访问地址；成功打开后清空输入框。 */
async function go(input: string): Promise<void> {
  userDisconnected.value = false;
  if (await openAddress(input)) address.value = "";
}

async function startInAppLogin(): Promise<void> {
  userDisconnected.value = false;
  notice.value = null;
  await tailscale.loginInApp();
}

async function connectManual(): Promise<void> {
  userDisconnected.value = false;
  await tailscale.connect();
}

async function connectWithKey(authKey: string): Promise<void> {
  userDisconnected.value = false;
  notice.value = null;
  await tailscale.connect(authKey);
}

async function disconnectManual(): Promise<void> {
  userDisconnected.value = true;
  await tailscale.disconnect();
}

async function logoutManual(): Promise<void> {
  userDisconnected.value = true;
  await tailscale.logout();
}

/**
 * 启动与回到前台：刷新内置隧道状态；若未连接、已登录过、无启动错误、未手动断开且用户未关闭「自动连接」，
 * 则在后台静默拉起内置 Tailscale（不跳转任何外部 App）。
 */
async function sync(): Promise<void> {
  if (!isTauri()) return;
  await tailscale.refresh();
  const s = status.value;
  if (
    s &&
    !s.connected &&
    !s.needsLogin &&
    !s.error &&
    !connecting.value &&
    !loggingIn.value &&
    !userDisconnected.value &&
    settings.autoConnect
  ) {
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
  updater.autoCheckIfDue();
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
      <label class="switch" title="打开 App 时自动连接内置 Tailscale">
        <input v-model="settings.autoConnect" type="checkbox" />
        <span class="switch__track"><span class="switch__thumb" /></span>
        <span>自动连接</span>
      </label>
    </header>

    <p v-if="!isTauri()" class="banner banner--info">
      当前在浏览器中预览。内置 Tailscale 隧道与内置浏览器需要在 App 内运行。
    </p>

    <UpdateBanner
      :platform="platform"
      :current-version="updater.currentVersion.value"
      :info="updater.updateInfo.value"
      :checking="updater.checking.value"
      :downloading="updater.downloading.value"
      :download-percent="updater.downloadPercent.value"
      :status-message="updater.statusMessage.value"
      :error="updater.error.value"
      :dismissed="updater.dismissed.value"
      :show-proxy="showProxy"
      @install-android="updater.installAndroidUpdate()"
      @open-alt-store="updater.openIosAltStore()"
      @open-side-store="updater.openIosSideStore()"
      @open-troll-store="updater.openIosTrollStore()"
      @copy-source="updater.copyAltStoreSource()"
      @open-url="updater.openDownloadUrl"
      @dismiss="updater.dismissed.value = true"
    />

    <AddressBar
      v-model:value="address"
      :busy="busy"
      :progress="progress"
      :notice="notice"
      @submit="go"
      @login="startInAppLogin"
      @dismiss="notice = null"
    />

    <StatusBar
      :status="status"
      :error="error"
      :checking="checking"
      :connecting="connecting"
      :logging-in="loggingIn"
      @refresh="tailscale.refresh()"
      @connect="connectManual"
      @connect-with-key="connectWithKey"
      @login="startInAppLogin"
      @disconnect="disconnectManual"
      @logout="logoutManual"
    />

    <RecentList
      :items="recent"
      :busy="busy"
      @open="go"
      @remove="removeRecent"
      @clear="clearRecent"
    />

    <footer class="app__footer">
      <span class="app__ver">v{{ updater.currentVersion.value }}</span>
      <div class="app__footer-actions">
        <button
          class="link-btn"
          type="button"
          :disabled="updater.checking.value"
          @click="updater.check({ silent: false })"
        >
          {{ updater.checking.value ? "检查中…" : "检查更新" }}
        </button>
        <button class="link-btn" type="button" @click="showProxy = !showProxy">
          {{ showProxy ? "收起代理" : "更新代理" }}
        </button>
      </div>
    </footer>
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
.app__footer {
  margin-top: auto;
  padding-top: 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--text-faint);
}
.app__footer-actions {
  display: flex;
  gap: 12px;
}
.link-btn {
  appearance: none;
  border: 0;
  background: none;
  padding: 2px 4px;
  font-size: 12px;
  color: var(--text-muted);
  cursor: pointer;
}
.link-btn:disabled {
  opacity: 0.5;
  cursor: default;
}
</style>
