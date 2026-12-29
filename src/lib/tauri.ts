/**
 * 对 Tauri 命令与插件的类型化封装。UI 层只依赖这里的函数，不直接拼命令名。
 */
import { invoke } from "@tauri-apps/api/core";
import { fetch as tauriFetch } from "@tauri-apps/plugin-http";
import { openUrl } from "@tauri-apps/plugin-opener";

export interface ProbeResult {
  reachable: boolean;
  latencyMs: number | null;
  resolver: string;
  error?: string | null;
}

export interface Peer {
  name: string;
  dnsName: string;
  ips: string[];
  os: string;
  online: boolean;
}

export interface TailscaleStatus {
  /** 隧道是否在线；无法判断时为 null。 */
  connected: boolean | null;
  /** 桌面端由 CLI 提供：Running / Stopped / Starting / NeedsLogin… */
  backendState: string | null;
  installed: boolean;
  /** 当前平台是否允许 App 静默连接 / 断开（Android 与桌面端为 true，iOS 为 false）。 */
  canControl: boolean;
  platform: "android" | "ios" | "windows" | "linux" | "macos" | string;
  nodeName?: string | null;
  ips: string[];
  peers: Peer[];
  probe: ProbeResult;
}

export interface PortProbe {
  host: string;
  port: number;
  open: boolean;
  latencyMs: number | null;
}

/** Rust 侧错误序列化后的形状。 */
export interface PluginError {
  message: string;
  code?: string;
}

export const TAILSCALE_PLAY_STORE_URL =
  "https://play.google.com/store/apps/details?id=com.tailscale.ipn";
export const TAILSCALE_APP_STORE_URL =
  "https://apps.apple.com/app/tailscale/id1475387142";

/** 当前是否运行在 Tauri 容器内（直接用浏览器打开 Vite 页面时为 false）。 */
export function isTauri(): boolean {
  return "__TAURI_INTERNALS__" in window;
}

/** 把任意异常转成可读文案；Rust 错误优先取 message，并标注错误码。 */
export function describeError(e: unknown): string {
  if (typeof e === "string") return e;
  if (e && typeof e === "object") {
    const err = e as Partial<PluginError> & { message?: string };
    if (err.message) return err.code ? `${err.message}（${err.code}）` : err.message;
  }
  return String(e);
}

export function getTailscaleStatus(timeoutMs: number): Promise<TailscaleStatus> {
  return invoke("plugin:tailscale|status", { timeoutMs });
}

/** Android：向 Tailscale 发送 CONNECT_VPN 广播；桌面端：执行 `tailscale up`。iOS 会拒绝。 */
export function connectVpn(): Promise<void> {
  return invoke("plugin:tailscale|connect_vpn");
}

export function disconnectVpn(): Promise<void> {
  return invoke("plugin:tailscale|disconnect_vpn");
}

export function openTailscaleApp(): Promise<void> {
  return invoke("plugin:tailscale|open_app");
}

export function probePorts(
  host: string,
  ports: number[],
  timeoutMs: number,
): Promise<PortProbe[]> {
  return invoke("probe_ports", { host, ports, timeoutMs });
}

/** 用系统默认应用打开地址：浏览器、远程桌面、SSH 客户端等。 */
export function openExternal(url: string): Promise<void> {
  return openUrl(url);
}

/** HTTP 健康检查，返回状态码；网络层面的失败返回 null。 */
export async function httpHealth(
  url: string,
  connectTimeoutMs: number,
): Promise<number | null> {
  try {
    const res = await tauriFetch(url, {
      method: "GET",
      connectTimeout: connectTimeoutMs,
      // 健康检查不关心响应体
      body: undefined,
    });
    return res.status;
  } catch {
    return null;
  }
}
