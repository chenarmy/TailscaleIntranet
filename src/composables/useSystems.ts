import { computed, reactive, ref, watch, type Ref } from "vue";

import { settings } from "../config/settings";
import { systems } from "../config/systems";
import type { IntranetSystem, SystemHealth } from "../types";
import { httpHealth, probePorts, type TailscaleStatus } from "../lib/tauri";

export { systems };

export function emptyHealth(): SystemHealth {
  return { state: "unknown", openPorts: [], latencyMs: null, httpStatus: null, checkedAt: null };
}

/**
 * 维护每个系统的健康状态。隧道未连接时不做探测（避免每个端口都等到超时），
 * 全部标记为「未检测」。
 */
export function useSystems(tailscale: Ref<TailscaleStatus | null>) {
  const health = reactive<Record<string, SystemHealth>>(
    Object.fromEntries(systems.map((s) => [s.id, emptyHealth()])),
  );
  const checking = ref(false);
  const lastCheckedAt = ref<number | null>(null);

  async function checkOne(system: IntranetSystem): Promise<void> {
    health[system.id] = { ...emptyHealth(), state: "checking" };

    const probes = system.ports.length
      ? probePorts(system.ip, system.ports, settings.portTimeoutMs).catch(() => [])
      : Promise.resolve([]);
    const http = system.httpCheck
      ? httpHealth(system.httpCheck, settings.portTimeoutMs)
      : Promise.resolve<number | null>(null);

    const [ports, httpStatus] = await Promise.all([probes, http]);
    const openPorts = ports.filter((p) => p.open).map((p) => p.port);
    const latencies = ports
      .filter((p) => p.open && p.latencyMs !== null)
      .map((p) => p.latencyMs as number);
    const httpOk = httpStatus !== null && httpStatus < 500;
    const probeable = system.ports.length > 0 || Boolean(system.httpCheck);

    health[system.id] = {
      state: openPorts.length > 0 || httpOk ? "online" : probeable ? "offline" : "unknown",
      openPorts,
      latencyMs: latencies.length ? Math.min(...latencies) : null,
      httpStatus,
      checkedAt: Date.now(),
    };
  }

  async function checkAll(): Promise<void> {
    if (checking.value) return;
    const connected = tailscale.value?.connected === true;
    if (!connected) {
      for (const s of systems) health[s.id] = emptyHealth();
      lastCheckedAt.value = null;
      return;
    }
    checking.value = true;
    try {
      await Promise.all(systems.map(checkOne));
      lastCheckedAt.value = Date.now();
    } finally {
      checking.value = false;
    }
  }

  // 隧道断开时立即清空状态，避免卡片继续显示过期的「在线」。
  watch(
    () => tailscale.value?.connected,
    (connected) => {
      if (!connected) void checkAll();
    },
  );

  const onlineCount = computed(
    () => systems.filter((s) => health[s.id]?.state === "online").length,
  );

  /** 按配置中的出现顺序分组。 */
  const groups = computed(() => {
    const map = new Map<string, IntranetSystem[]>();
    for (const s of systems) {
      const list = map.get(s.group) ?? [];
      list.push(s);
      map.set(s.group, list);
    }
    return [...map.entries()].map(([name, items]) => ({ name, items }));
  });

  return { health, checking, lastCheckedAt, checkAll, onlineCount, groups };
}
