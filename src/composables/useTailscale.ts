import { ref } from "vue";

import { settings } from "../config/settings";
import {
  closeBrowser,
  connectVpn,
  describeError,
  disconnectVpn,
  getTailscaleStatus,
  logoutVpn,
  openBrowser,
  type TailscaleStatus,
} from "../lib/tauri";

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

export interface TailscaleDeps {
  getTailscaleStatus?: typeof getTailscaleStatus;
  connectVpn?: typeof connectVpn;
  disconnectVpn?: typeof disconnectVpn;
  logoutVpn?: typeof logoutVpn;
  openBrowser?: typeof openBrowser;
  closeBrowser?: typeof closeBrowser;
}

/**
 * 内置 Tailscale（tsnet）连接状态管理：
 * - 刷新、静默连接（支持 Auth Key）、应用内网页 OAuth 登录（自动关闭登录页）、断开与退出账号。
 * - 全程在 App 内完成，绝不跳转外部 Tailscale App 或外部浏览器。
 */
export function useTailscale(deps: TailscaleDeps = {}) {
  const getStatusFn = deps.getTailscaleStatus ?? getTailscaleStatus;
  const connectVpnFn = deps.connectVpn ?? connectVpn;
  const disconnectVpnFn = deps.disconnectVpn ?? disconnectVpn;
  const logoutVpnFn = deps.logoutVpn ?? logoutVpn;
  const openBrowserFn = deps.openBrowser ?? openBrowser;
  const closeBrowserFn = deps.closeBrowser ?? closeBrowser;

  const status = ref<TailscaleStatus | null>(null);
  const error = ref<string | null>(null);
  const checking = ref(false);
  const connecting = ref(false);
  const loggingIn = ref(false);

  /** 正在进行的刷新；并发调用 refresh() 共享同一次请求。 */
  let inFlightRefresh: Promise<void> | null = null;
  /** 正在进行的连接；并发调用 connect() 共享同一次尝试。 */
  let inFlightConnect: Promise<boolean> | null = null;

  function applyStatus(s: TailscaleStatus): void {
    status.value = s;
    error.value = s.error ?? null;
  }

  function refresh(): Promise<void> {
    if (inFlightRefresh) return inFlightRefresh;
    inFlightRefresh = (async () => {
      checking.value = true;
      try {
        applyStatus(await getStatusFn(settings.probeTimeoutMs));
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
   * 静默连接内置 Tailscale：
   * - 可选传入 `authKey`（`tskey-auth-...`）免网页登录；
   * - 若尚未登录（`needsLogin`），立刻返回 false 并保留 `status.authUrl`，交由 UI 引导应用内登录。
   */
  function connect(authKey?: string): Promise<boolean> {
    if (!authKey && inFlightConnect) return inFlightConnect;
    const isShared = !authKey;
    const task = (async () => {
      if (!authKey && status.value?.connected) return true;
      connecting.value = true;
      try {
        const initial = await connectVpnFn(authKey);
        applyStatus(initial);
        if (initial.connected) return true;
        if (initial.needsLogin && !authKey) return false;
        if (initial.backendState === "Stopped" || Boolean(initial.error)) {
          return false;
        }

        const deadline = Date.now() + settings.connectWaitMs;
        let first = true;
        while (Date.now() < deadline) {
          await sleep(first ? 300 : 800);
          first = false;
          await refresh();
          if (status.value?.connected) return true;
          if (status.value?.needsLogin && !authKey) return false;
          if (status.value?.backendState === "Stopped" || Boolean(status.value?.error)) {
            return false;
          }
        }
        return false;
      } catch (e) {
        error.value = describeError(e);
        return false;
      } finally {
        connecting.value = false;
        if (isShared) inFlightConnect = null;
      }
    })();
    if (isShared) inFlightConnect = task;
    return task;
  }

  /**
   * 应用内网页登录：启动内置 Tailscale 获取 `authUrl`，在 App 内置 WebView 打开登录页，
   * 轮询直到连接成功并自动关闭登录页。
   */
  async function loginInApp(): Promise<boolean> {
    if (loggingIn.value) return false;
    loggingIn.value = true;
    error.value = null;
    try {
      let s = await connectVpnFn();
      applyStatus(s);
      if (s.connected) return true;

      // 等待 tsnet 生成交互式登录 URL（通常 < 2 秒）
      const urlDeadline = Date.now() + 10_000;
      while (!s.authUrl && !s.connected && Date.now() < urlDeadline) {
        await sleep(300);
        await refresh();
        if (status.value) s = status.value;
      }
      if (s.connected) return true;
      if (!s.authUrl) {
        error.value = s.error || "未能获取 Tailscale 登录链接，请检查网络后重试";
        return false;
      }

      // 在 App 内置 WebView 中直接打开登录页（直连，不经代理）
      await openBrowserFn(s.authUrl, false, "登录 Tailscale");

      // 轮询等待用户完成网页授权，成功后自动关闭登录页
      const loginDeadline = Date.now() + 180_000;
      while (Date.now() < loginDeadline) {
        await sleep(1200);
        await refresh();
        if (status.value?.connected) {
          await closeBrowserFn().catch(() => {});
          return true;
        }
        if (status.value?.backendState === "Stopped") {
          return false;
        }
      }
      return false;
    } catch (e) {
      error.value = describeError(e);
      return false;
    } finally {
      loggingIn.value = false;
    }
  }

  async function disconnect(): Promise<void> {
    try {
      applyStatus(await disconnectVpnFn());
    } catch (e) {
      error.value = describeError(e);
    }
  }

  async function logout(): Promise<void> {
    try {
      applyStatus(await logoutVpnFn());
    } catch (e) {
      error.value = describeError(e);
    }
  }

  return {
    status,
    error,
    checking,
    connecting,
    loggingIn,
    refresh,
    connect,
    loginInApp,
    disconnect,
    logout,
  };
}
