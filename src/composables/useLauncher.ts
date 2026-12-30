import { ref, type Ref } from "vue";

import { pushRecent as defaultPushRecent } from "../config/recent";
import { settings } from "../config/settings";
import { hasIntranetIp, needsDnsIntranetCheck, parseAddress } from "../lib/address";
import {
  describeError,
  isTauri as defaultIsTauri,
  openBrowser as defaultOpenBrowser,
  openExternal as defaultOpenExternal,
  resolveHost as defaultResolveHost,
  type TailscaleStatus,
} from "../lib/tauri";

/** 访问过程中给用户看的提示。 */
export interface LaunchNotice {
  tone: "error" | "info";
  message: string;
  /** 为 true 时附带「应用内登录」按钮，直接在本 App 内置 WebView 完成 Tailscale 登录。 */
  needsLogin?: boolean;
}

export interface LauncherDeps {
  isTauri?: () => boolean;
  resolveHost?: typeof defaultResolveHost;
  openBrowser?: typeof defaultOpenBrowser;
  openExternal?: typeof defaultOpenExternal;
  pushRecent?: typeof defaultPushRecent;
}

/**
 * 「输入地址 → 内置 Tailscale 自动连接 → 内置浏览器打开」的核心流程。
 *
 * - 所有 http/https 链接全部在本 App 内置 WebView 打开，绝不跳转外部浏览器；
 * - 内网地址（以及 DNS 解析到内网 IP / 公网解析失败的域名）会先确保内置 Tailscale 已连接；
 * - 仅 rdp/ssh/smb/vnc 等非网页协议交由系统对应客户端打开。
 */
export function useLauncher(
  tailscale: {
    status: Ref<TailscaleStatus | null>;
    error: Ref<string | null>;
    refresh: () => Promise<void>;
    connect: (authKey?: string) => Promise<boolean>;
  },
  deps: LauncherDeps = {},
) {
  const isTauriFn = deps.isTauri ?? defaultIsTauri;
  const resolveHostFn = deps.resolveHost ?? defaultResolveHost;
  const openBrowserFn = deps.openBrowser ?? defaultOpenBrowser;
  const openExternalFn = deps.openExternal ?? defaultOpenExternal;
  const pushRecentFn = deps.pushRecent ?? defaultPushRecent;

  const busy = ref(false);
  const progress = ref<string | null>(null);
  const notice = ref<LaunchNotice | null>(null);

  async function openAddress(input: string): Promise<boolean> {
    const parsed = parseAddress(input);
    if ("error" in parsed) {
      notice.value = { tone: "error", message: parsed.error };
      return false;
    }
    notice.value = null;
    busy.value = true;
    try {
      let needsTunnel = parsed.intranet;
      if (!needsTunnel && isTauriFn() && needsDnsIntranetCheck(parsed.host)) {
        progress.value = "正在解析地址…";
        try {
          const resolved = await resolveHostFn(parsed.host, settings.probeTimeoutMs);
          needsTunnel = resolved.ips.length === 0 || hasIntranetIp(resolved.ips);
        } catch {
          needsTunnel = false;
        } finally {
          progress.value = null;
        }
      }

      if (needsTunnel) {
        const gate = await ensureTunnel();
        if (gate !== true) {
          notice.value = gate;
          return false;
        }
      }

      const isWeb = parsed.scheme === "http" || parsed.scheme === "https";
      if (isWeb) {
        const useProxy = needsTunnel || Boolean(tailscale.status.value?.proxyPort);
        await openBrowserFn(parsed.url, useProxy, parsed.host);
      } else {
        await openExternalFn(parsed.url);
      }
      pushRecentFn(parsed.url);
      return true;
    } catch (e) {
      notice.value = { tone: "error", message: `无法打开 ${parsed.url}：${describeError(e)}` };
      return false;
    } finally {
      busy.value = false;
      progress.value = null;
    }
  }

  /** 返回 true 表示内置隧道已就绪；否则返回要展示给用户的提示。 */
  async function ensureTunnel(): Promise<true | LaunchNotice> {
    await tailscale.refresh();
    let s = tailscale.status.value;
    if (!s) {
      // 尚未启动过内置节点时，尝试直接启动连接
      progress.value = "正在连接内置 Tailscale…";
      if (await tailscale.connect()) return true;
      s = tailscale.status.value;
      if (s?.needsLogin) {
        return {
          tone: "info",
          message: "首次使用需在本 App 内登录一次 Tailscale，之后即可自动静默连接。",
          needsLogin: true,
        };
      }
      return {
        tone: "error",
        message: tailscale.error.value
          ? `连接内置 Tailscale 失败：${tailscale.error.value}`
          : "无法启动内置 Tailscale，请稍后重试",
      };
    }

    if (s.connected) return true;
    if (s.needsLogin) {
      return {
        tone: "info",
        message: "请先在本 App 内登录 Tailscale 账号（无需安装或跳转官方 App）。",
        needsLogin: true,
      };
    }

    progress.value = "正在连接内置 Tailscale…";
    if (await tailscale.connect()) return true;

    s = tailscale.status.value;
    if (s?.needsLogin) {
      return {
        tone: "info",
        message: "首次使用需在本 App 内登录一次 Tailscale，之后即可自动静默连接。",
        needsLogin: true,
      };
    }

    const detail = tailscale.error.value;
    return {
      tone: "error",
      message: detail
        ? `连接内置 Tailscale 失败：${detail}`
        : "连接内置 Tailscale 超时，请检查网络或重新登录后重试",
      needsLogin: true,
    };
  }

  return { busy, progress, notice, openAddress };
}
