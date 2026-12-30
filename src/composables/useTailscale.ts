import { ref } from "vue";

import { settings } from "../config/settings";
import {
  connectVpn,
  describeError,
  disconnectVpn,
  getTailscaleStatus,
  type TailscaleStatus,
} from "../lib/tauri";

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/**
 * Tailscale 连接状态：刷新、静默连接（并轮询直到隧道真正建立）、断开。
 */
export function useTailscale() {
  const status = ref<TailscaleStatus | null>(null);
  const error = ref<string | null>(null);
  const checking = ref(false);
  const connecting = ref(false);
  /** 正在进行的刷新；并发调用 refresh() 共享同一次请求。 */
  let inFlightRefresh: Promise<void> | null = null;
  /** 正在进行的连接；并发调用 connect() 共享同一次尝试。 */
  let inFlightConnect: Promise<boolean> | null = null;

  function refresh(): Promise<void> {
    if (inFlightRefresh) return inFlightRefresh;
    inFlightRefresh = (async () => {
      checking.value = true;
      try {
        status.value = await getTailscaleStatus(settings.probeTimeoutMs);
        error.value = null;
      } catch (e) {
        error.value = describeError(e);
      } finally {
        checking.value = false;
        inFlightRefresh = null;
      }
    })();
    return inFlightRefresh;
  }

  /**
   * 静默连接：发出连接指令后先快速探测一次，随后每秒探测一次，直到隧道可用或超时。
   * 返回是否已连接。iOS 不支持控制 VPN，会直接返回 false 并记录错误。
   */
  function connect(): Promise<boolean> {
    if (inFlightConnect) return inFlightConnect;
    inFlightConnect = (async () => {
      if (status.value?.connected) return true;
      connecting.value = true;
      try {
        await connectVpn();
        error.value = null;
        const deadline = Date.now() + settings.connectWaitMs;
        let first = true;
        while (Date.now() < deadline) {
          await sleep(first ? 250 : 1000);
          first = false;
          await refresh();
          if (status.value?.connected) return true;
        }
        return false;
      } catch (e) {
        error.value = describeError(e);
        return false;
      } finally {
        connecting.value = false;
        inFlightConnect = null;
      }
    })();
    return inFlightConnect;
  }

  async function disconnect(): Promise<void> {
    try {
      await disconnectVpn();
      await refresh();
    } catch (e) {
      error.value = describeError(e);
    }
  }

  return { status, error, checking, connecting, refresh, connect, disconnect };
}
