/**
 * 对 Tauri 命令与插件的类型化封装。UI 层只依赖这里的函数，不直接拼命令名。
 */
import { invoke } from "@tauri-apps/api/core";
import { openUrl } from "@tauri-apps/plugin-opener";
import { load as loadStore, type Store } from "@tauri-apps/plugin-store";

import type { RecentAddress } from "../types";

export interface ProbeResult {
  reachable: boolean;
  latencyMs: number | null;
  resolver: string;
  error?: string | null;
}

export interface ResolveResult {
  ips: string[];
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

/** Rust 侧错误序列化后的形状。 */
export interface PluginError {
  message: string;
  code?: string;
}

export const TAILSCALE_PLAY_STORE_URL =
  "https://play.google.com/store/apps/details?id=com.tailscale.ipn";
export const TAILSCALE_APP_STORE_URL =
  "https://apps.apple.com/app/tailscale/id1475387142";
export const TAILSCALE_DOWNLOAD_URL = "https://tailscale.com/download";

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

/** 使用系统 DNS 解析主机名，返回 IP 列表与可选错误信息。 */
export function resolveHost(host: string, timeoutMs: number): Promise<ResolveResult> {
  return invoke("plugin:tailscale|resolve_host", { host, timeoutMs });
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

/** 用系统默认应用打开地址：浏览器、远程桌面、SSH 客户端等。 */
export function openExternal(url: string): Promise<void> {
  return openUrl(url);
}

/* ---- 最近访问持久化（tauri-plugin-store） ---- */

const STORE_FILE = "launcher.json";
const RECENT_KEY = "recent";
/** 浏览器预览时的回退存储，与 settings 的 localStorage 键并列。 */
const BROWSER_RECENT_KEY = "tailscale-intranet.recent.v1";

let storeHandle: Promise<Store> | null = null;

/** 惰性加载应用数据目录下的 `launcher.json` 存储。 */
function store(): Promise<Store> {
  storeHandle ??= loadStore(STORE_FILE);
  return storeHandle;
}

/** 去掉 Vue 响应式代理，得到可安全序列化给 Rust 的普通对象。 */
function plainList(list: readonly RecentAddress[]): unknown[] {
  return JSON.parse(JSON.stringify(list)) as unknown[];
}

/**
 * 读取持久化的最近访问；从未保存过时返回 null。
 * 不在 Tauri 容器内（浏览器预览）时回退到 localStorage；读取失败同样返回 null。
 */
export async function loadRecentAddresses(): Promise<unknown | null> {
  try {
    if (!isTauri()) {
      const text = localStorage.getItem(BROWSER_RECENT_KEY);
      return text ? (JSON.parse(text) as unknown) : null;
    }
    const s = await store();
    return (await s.get<unknown>(RECENT_KEY)) ?? null;
  } catch {
    storeHandle = null;
    return null;
  }
}

/** 持久化最近访问，返回是否成功。 */
export async function saveRecentAddresses(list: readonly RecentAddress[]): Promise<boolean> {
  try {
    const payload = plainList(list);
    if (!isTauri()) {
      localStorage.setItem(BROWSER_RECENT_KEY, JSON.stringify(payload));
      return true;
    }
    const s = await store();
    await s.set(RECENT_KEY, payload);
    await s.save();
    return true;
  } catch {
    storeHandle = null;
    return false;
  }
}
