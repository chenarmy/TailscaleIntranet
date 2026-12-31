/**
 * 对 Tauri 命令与插件的类型化封装。UI 层只依赖这里的函数，不直接拼命令名。
 */
import { getVersion } from "@tauri-apps/api/app";
import { addPluginListener, invoke, type PluginListener } from "@tauri-apps/api/core";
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
  /** 内置隧道是否已连接。 */
  connected: boolean | null;
  /** `tsnet` 状态：Running / Stopped / Starting / NeedsLogin… */
  backendState: string | null;
  /** 是否需要在本 App 内完成首次 Tailscale 登录。 */
  needsLogin: boolean;
  /** 应用内网页登录 URL（在内置 WebView 中打开，不跳转外部 App）。 */
  authUrl?: string | null;
  /** 内置本地回环代理端口（`127.0.0.1:<port>`）。 */
  proxyPort?: number | null;
  installed: boolean;
  /** 全平台（iOS / Android / 桌面）均支持在 App 内直接控制内置 Tailscale。 */
  canControl: boolean;
  platform: "android" | "ios" | "windows" | "linux" | "macos" | string;
  mode?: "embedded" | string;
  nodeName?: string | null;
  /** 节点密钥过期时间（RFC3339），直接读取自 Tailscale 控制面 `Self.KeyExpiry`。 */
  keyExpiry?: string | null;
  /** 是否已在 Tailscale 控制台关闭该节点的密钥过期。 */
  keyExpiryDisabled?: boolean;
  /** 节点密钥是否已过期（过期需重新登录或更换 Auth Key）。 */
  keyExpired?: boolean;
  ips: string[];
  peers: Peer[];
  probe: ProbeResult;
  error?: string | null;
}

/** 与 ReadCraft `version.json` 兼容的无服务器更新信息。 */
export interface UpdateInfo {
  currentVersion: string;
  version: string;
  tag: string;
  releaseNotes: string;
  androidApkUrl: string;
  androidApkSha256?: string | null;
  androidApkSize?: number | null;
  iosIpaUrl: string;
  altStoreSourceUrl: string;
  releasePageUrl: string;
  hasUpdate: boolean;
}

export interface InstallUpdateResult {
  started: boolean;
  needsPermission: boolean;
  message?: string | null;
}

export interface UpdateProgress {
  percent: number;
}

/** Rust 侧错误序列化后的形状。 */
export interface PluginError {
  message: string;
  code?: string;
}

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

/** 启动内置 Tailscale（tsnet）与本地代理；可选传入 Auth Key 免网页登录。 */
export function connectVpn(authKey?: string): Promise<TailscaleStatus> {
  return invoke("plugin:tailscale|connect_vpn", authKey ? { authKey } : {});
}

/** 停止内置 Tailscale（保留已保存的登录凭证，下次可静默重连）。 */
export function disconnectVpn(): Promise<TailscaleStatus> {
  return invoke("plugin:tailscale|disconnect_vpn");
}

/** 退出当前内置 Tailscale 账号并清除本地保存的凭证。 */
export function logoutVpn(): Promise<TailscaleStatus> {
  return invoke("plugin:tailscale|logout_vpn");
}

/** 在本 App 内置 WebView 中打开网页，绝不跳转第三方浏览器。 */
export function openBrowser(url: string, useProxy = true, title?: string): Promise<void> {
  return invoke("plugin:tailscale|open_browser", { url, useProxy, title });
}

/** 关闭当前打开的内置浏览器 WebView。 */
export function closeBrowser(): Promise<void> {
  return invoke("plugin:tailscale|close_browser");
}

/** 检查 GitHub Releases 静态 `version.json`（失败时回退 GitHub Releases API）。 */
export function checkAppUpdate(proxyPrefix?: string): Promise<UpdateInfo> {
  return invoke("plugin:tailscale|check_update", proxyPrefix ? { proxyPrefix } : {});
}

/** Android 下载并调起系统安装器（校验 SHA-256、引导未知来源安装权限）。 */
export function installAppUpdate(
  apkUrl: string,
  sha256?: string | null,
  proxyPrefix?: string,
): Promise<InstallUpdateResult> {
  return invoke("plugin:tailscale|install_update", {
    apkUrl,
    sha256: sha256 || undefined,
    proxyPrefix: proxyPrefix || undefined,
  });
}

/** 监听 Android APK 下载进度事件（0..100）。 */
export function onUpdateProgress(
  handler: (progress: UpdateProgress) => void,
): Promise<PluginListener> {
  return addPluginListener<UpdateProgress>("tailscale", "updateProgress", handler);
}

/** 读取当前 App 版本号（浏览器预览时回退 `0.2.3`）。 */
export async function getAppVersion(): Promise<string> {
  if (!isTauri()) return "0.2.3";
  try {
    return await getVersion();
  } catch {
    return "0.2.3";
  }
}

/** 仅用于 rdp:// / ssh:// / smb:// / vnc:// 等非网页协议交给对应客户端。 */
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
