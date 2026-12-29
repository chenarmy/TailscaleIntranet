<script setup lang="ts">
import { computed, ref } from "vue";

import { KIND_LABELS, type IntranetSystem, type SystemHealth } from "../types";

const props = defineProps<{
  system: IntranetSystem | null;
  health: SystemHealth | null;
}>();

const emit = defineEmits<{
  close: [];
  open: [system: IntranetSystem];
}>();

const copiedKey = ref<string | null>(null);

const openPorts = computed(() => new Set(props.health?.openPorts ?? []));

async function copy(key: string, value: string) {
  try {
    await navigator.clipboard.writeText(value);
    copiedKey.value = key;
    setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = null;
    }, 1500);
  } catch {
    /* 剪贴板不可用时静默忽略 */
  }
}

function field(key: string, label: string, value: string | undefined) {
  return value ? { key, label, value } : null;
}

const fields = () =>
  [
    field("ip", "Tailscale IP", props.system?.ip),
    field("host", "MagicDNS", props.system?.host),
    field("open", "访问地址", props.system?.open),
  ].filter(Boolean) as { key: string; label: string; value: string }[];
</script>

<template>
  <Teleport to="body">
    <Transition name="sheet">
      <div v-if="system" class="sheet-root" @click.self="emit('close')">
        <div class="sheet" role="dialog" aria-modal="true" :aria-label="system.name">
          <div class="sheet__grabber" />
          <header class="sheet__head">
            <div>
              <h2>{{ system.name }}</h2>
              <span class="chip">{{ KIND_LABELS[system.kind] }}<template v-if="system.note"> · {{ system.note }}</template></span>
            </div>
            <button class="icon-btn" type="button" aria-label="关闭" @click="emit('close')">✕</button>
          </header>

          <dl class="sheet__fields">
            <div v-for="f in fields()" :key="f.key" class="sheet__field">
              <dt>{{ f.label }}</dt>
              <dd>
                <code>{{ f.value }}</code>
                <button class="btn btn--small" type="button" @click="copy(f.key, f.value)">
                  {{ copiedKey === f.key ? "已复制" : "复制" }}
                </button>
              </dd>
            </div>
          </dl>

          <section v-if="system.ports.length" class="sheet__ports">
            <h3>端口探测</h3>
            <div class="sheet__port-list">
              <span
                v-for="port in system.ports"
                :key="port"
                class="port"
                :class="{ 'port--open': openPorts.has(port) }"
              >
                {{ port }}
              </span>
            </div>
            <p class="sheet__hint">绿色表示有响应。把响应的端口填进 <code>open</code> 即可一键打开。</p>
          </section>

          <div class="sheet__actions">
            <button
              v-if="system.open"
              class="btn btn--primary"
              type="button"
              @click="emit('open', system)"
            >
              打开
            </button>
            <button class="btn" type="button" @click="emit('close')">关闭</button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.sheet-root {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  background: rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(2px);
}
.sheet {
  width: 100%;
  max-width: 560px;
  max-height: 85vh;
  overflow: auto;
  padding: 10px 18px calc(18px + env(safe-area-inset-bottom));
  border-radius: 22px 22px 0 0;
  background: var(--surface-1);
  color: var(--text);
  box-shadow: 0 -10px 40px rgba(0, 0, 0, 0.3);
}
.sheet__grabber {
  width: 38px;
  height: 4px;
  margin: 4px auto 12px;
  border-radius: 2px;
  background: var(--border);
}
.sheet__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.sheet__head h2 {
  margin: 0 0 6px;
  font-size: 18px;
}
.chip {
  font-size: 11px;
  padding: 4px 8px;
  border-radius: 999px;
  background: var(--surface-3);
  color: var(--text-muted);
}
.sheet__fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0 0 16px;
}
.sheet__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sheet__field dt {
  font-size: 12px;
  color: var(--text-muted);
}
.sheet__field dd {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
}
.sheet__field code {
  flex: 1;
  min-width: 0;
  font-size: 14px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sheet__ports h3 {
  margin: 0 0 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-muted);
}
.sheet__port-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.port {
  font-variant-numeric: tabular-nums;
  font-size: 13px;
  padding: 6px 10px;
  border-radius: 10px;
  background: var(--surface-3);
  color: var(--text-muted);
  border: 1px solid transparent;
}
.port--open {
  color: var(--ok);
  border-color: color-mix(in srgb, var(--ok) 50%, transparent);
  background: color-mix(in srgb, var(--ok) 12%, var(--surface-3));
}
.sheet__hint {
  margin: 10px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
}
.sheet__hint code {
  font-size: 12px;
}
.sheet__actions {
  display: flex;
  gap: 10px;
  margin-top: 18px;
}
.sheet__actions .btn--primary {
  flex: 1;
}
.sheet-enter-active,
.sheet-leave-active {
  transition: opacity 0.18s ease;
}
.sheet-enter-active .sheet,
.sheet-leave-active .sheet {
  transition: transform 0.22s ease;
}
.sheet-enter-from,
.sheet-leave-to {
  opacity: 0;
}
.sheet-enter-from .sheet,
.sheet-leave-to .sheet {
  transform: translateY(100%);
}
</style>
