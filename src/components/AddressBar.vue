<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";

import type { LaunchNotice } from "../composables/useLauncher";

const props = defineProps<{
  value: string;
  busy: boolean;
  /** 连接过程中的进度文案；为 null 表示空闲。 */
  progress: string | null;
  notice: LaunchNotice | null;
}>();

const emit = defineEmits<{
  "update:value": [value: string];
  submit: [input: string];
  openTailscale: [];
  dismiss: [];
}>();

/** 进度条旁边显示的已等待秒数。 */
const elapsed = ref(0);
let timer: number | undefined;

watch(
  () => props.progress,
  (progress) => {
    window.clearInterval(timer);
    elapsed.value = 0;
    if (progress) timer = window.setInterval(() => (elapsed.value += 1), 1000);
  },
);

onBeforeUnmount(() => window.clearInterval(timer));

function submit() {
  const text = props.value.trim();
  if (!text || props.busy) return;
  emit("submit", text);
}
</script>

<template>
  <form class="launcher" @submit.prevent="submit">
    <div class="launcher__row">
      <input
        class="launcher__input"
        :value="value"
        type="text"
        inputmode="url"
        autocapitalize="off"
        autocomplete="off"
        autocorrect="off"
        spellcheck="false"
        placeholder="输入内网地址，如 nas.ts.net:5001"
        aria-label="地址"
        :disabled="busy"
        @input="emit('update:value', ($event.target as HTMLInputElement).value)"
      />
      <button
        class="btn btn--primary launcher__go"
        type="submit"
        :disabled="busy || !value.trim()"
      >
        {{ busy ? "请稍候" : "访问" }}
      </button>
    </div>
    <p class="launcher__hint">
      不带 http(s):// 时按 http 打开；内网地址（100.x、*.ts.net、192.168.x
      等）会先自动连接 Tailscale。
    </p>

    <p v-if="progress" class="launcher__progress" role="status">
      <span class="launcher__dot" />
      {{ progress }} {{ elapsed }}s
    </p>

    <p
      v-if="notice"
      class="banner"
      :class="notice.tone === 'error' ? 'banner--error' : 'banner--info'"
    >
      <span>{{ notice.message }}</span>
      <button
        v-if="notice.openTailscale"
        class="btn btn--small"
        type="button"
        @click="emit('openTailscale')"
      >
        打开 Tailscale
      </button>
      <button class="launcher__dismiss" type="button" aria-label="关闭提示" @click="emit('dismiss')">
        ✕
      </button>
    </p>
  </form>
</template>

<style scoped>
.launcher {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.launcher__row {
  display: flex;
  gap: 8px;
}
.launcher__input {
  appearance: none;
  flex: 1;
  min-width: 0;
  margin: 0;
  padding: 12px 14px;
  border: 1px solid var(--border);
  border-radius: 14px;
  background: var(--surface-2);
  color: var(--text);
  font: inherit;
  /* 16px 避免 iOS 聚焦时自动放大页面 */
  font-size: 16px;
  line-height: 1.3;
}
.launcher__input::placeholder {
  color: var(--text-faint);
}
.launcher__input:focus {
  outline: 2px solid var(--primary);
  outline-offset: 1px;
  border-color: var(--primary);
}
.launcher__input:disabled {
  opacity: 0.6;
}
.launcher__go {
  flex-shrink: 0;
  padding-inline: 18px;
}
.launcher__hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-faint);
}
.launcher__progress {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 13px;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
}
.launcher__dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--warn);
  animation: pulse 1.2s ease-in-out infinite;
}
@keyframes pulse {
  50% {
    opacity: 0.35;
  }
}
.launcher__dismiss {
  appearance: none;
  flex-shrink: 0;
  margin: 0;
  padding: 4px 6px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: inherit;
  font-size: 14px;
  cursor: pointer;
  -webkit-tap-highlight-color: transparent;
}
</style>
