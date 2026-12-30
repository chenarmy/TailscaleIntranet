<script setup lang="ts">
import { computed } from "vue";

import { settings } from "../config/settings";
import type { UpdateInfo } from "../lib/tauri";
import { formatBytes } from "../lib/updater";

const props = defineProps<{
  platform: string;
  currentVersion: string;
  info: UpdateInfo | null;
  checking: boolean;
  downloading: boolean;
  downloadPercent: number;
  statusMessage: string | null;
  error: string | null;
  dismissed: boolean;
  showProxy: boolean;
}>();

const emit = defineEmits<{
  installAndroid: [];
  openAltStore: [];
  openSideStore: [];
  openTrollStore: [];
  copySource: [];
  openUrl: [url: string];
  dismiss: [];
}>();

const hasUpdate = computed(() => props.info?.hasUpdate === true && !props.dismissed);
const isAndroid = computed(() => props.platform === "android");
const isIos = computed(() => props.platform === "ios");
const sizeText = computed(() => formatBytes(props.info?.androidApkSize));
const visible = computed(
  () => hasUpdate.value || Boolean(props.statusMessage) || Boolean(props.error) || props.showProxy,
);
</script>

<template>
  <section v-if="visible" class="upd">
    <div v-if="hasUpdate && info" class="upd__card">
      <div class="upd__head">
        <div>
          <strong>发现新版本 v{{ info.version }}</strong>
          <span class="upd__meta">
            当前 v{{ currentVersion }}<template v-if="isAndroid && sizeText"> · {{ sizeText }}</template>
          </span>
        </div>
        <button class="upd__close" type="button" aria-label="忽略" @click="emit('dismiss')">
          ✕
        </button>
      </div>

      <p class="upd__notes">{{ info.releaseNotes }}</p>

      <div v-if="downloading" class="upd__progress">
        <div class="upd__bar">
          <div class="upd__fill" :style="{ width: `${downloadPercent}%` }" />
        </div>
        <span>{{ downloadPercent }}%</span>
      </div>

      <div v-if="isAndroid" class="upd__actions">
        <button
          class="btn btn--primary btn--small"
          type="button"
          :disabled="downloading"
          @click="emit('installAndroid')"
        >
          {{ downloading ? `下载中 ${downloadPercent}%` : "立即下载并更新" }}
        </button>
        <button
          class="btn btn--small"
          type="button"
          :disabled="downloading"
          @click="emit('openUrl', info.androidApkUrl)"
        >
          浏览器下载
        </button>
      </div>

      <div v-else-if="isIos" class="upd__actions">
        <button class="btn btn--primary btn--small" type="button" @click="emit('openAltStore')">
          AltStore 添源
        </button>
        <button class="btn btn--small" type="button" @click="emit('openSideStore')">
          SideStore
        </button>
        <button class="btn btn--small" type="button" @click="emit('openTrollStore')">
          TrollStore
        </button>
        <button class="btn btn--small" type="button" @click="emit('copySource')">
          复制源链接
        </button>
        <button class="btn btn--small" type="button" @click="emit('openUrl', info.iosIpaUrl)">
          下载 IPA
        </button>
      </div>

      <div v-else class="upd__actions">
        <button
          class="btn btn--primary btn--small"
          type="button"
          @click="emit('openUrl', info.releasePageUrl)"
        >
          前往 Release 下载
        </button>
      </div>
    </div>

    <div v-if="showProxy" class="upd__proxy">
      <label class="upd__proxy-label" for="update-proxy-input">
        GitHub 加速代理（可选，如 https://ghfast.top/）
      </label>
      <input
        id="update-proxy-input"
        v-model="settings.updateProxyPrefix"
        class="upd__proxy-input"
        type="text"
        autocapitalize="off"
        autocomplete="off"
        spellcheck="false"
        placeholder="留空则直连 GitHub"
      />
    </div>

    <p v-if="statusMessage" class="banner banner--info upd__msg">{{ statusMessage }}</p>
    <p v-if="error" class="banner banner--error upd__msg">{{ error }}</p>
  </section>
</template>

<style scoped>
.upd {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.upd__card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: 16px;
  background: color-mix(in srgb, var(--primary) 8%, var(--surface-2));
  border: 1px solid color-mix(in srgb, var(--primary) 35%, var(--border));
}
.upd__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}
.upd__head strong {
  display: block;
  font-size: 15px;
}
.upd__meta {
  font-size: 12px;
  color: var(--text-muted);
}
.upd__close {
  appearance: none;
  border: 0;
  background: none;
  color: var(--text-faint);
  font-size: 14px;
  cursor: pointer;
  padding: 2px 6px;
}
.upd__notes {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text-muted);
  white-space: pre-wrap;
  max-height: 120px;
  overflow-y: auto;
}
.upd__progress {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.upd__bar {
  flex: 1;
  height: 6px;
  border-radius: 999px;
  background: var(--surface-3);
  overflow: hidden;
}
.upd__fill {
  height: 100%;
  background: var(--primary);
  transition: width 0.15s ease;
}
.upd__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.upd__proxy {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--border);
}
.upd__proxy-label {
  font-size: 12px;
  color: var(--text-muted);
}
.upd__proxy-input {
  appearance: none;
  width: 100%;
  padding: 8px 10px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: var(--surface-3);
  color: var(--text);
  font: inherit;
  font-size: 13px;
}
.upd__msg {
  font-size: 12.5px;
}
</style>
