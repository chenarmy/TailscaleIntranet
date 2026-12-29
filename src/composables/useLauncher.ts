import { ref, type Ref } from "vue";

import { pushRecent } from "../config/recent";
import { parseAddress } from "../lib/address";
import { describeError, openExternal, type TailscaleStatus } from "../lib/tauri";

/** 访问过程中给用户看的提示。 */
export interface LaunchNotice {
  tone: "error" | "info";
  message: string;
  /** 为 true 时附带「打开 Tailscale」按钮（用于登录、检查网络）。 */
  openTailscale?: boolean;
}

/**
 * 「输入地址 → 自动连接 → 打开」的核心流程。
 *
 * 内网地址：先刷新隧道状态，未连接则静默连接并等待建立，再交给系统打开；
 * 公网地址直接打开。打开成功后记入最近访问。
 */
export function useLauncher(tailscale: {
  status: Ref<TailscaleStatus | null>;
  error: Ref<string | null>;
  refresh: () => Promise<void>;
  connect: () => Promise<boolean>;
}) {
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
      if (parsed.intranet) {
        const gate = await ensureTunnel();
        if (gate !== true) {
          notice.value = gate;
          return false;
        }
      }
      await openExternal(parsed.url);
      pushRecent(parsed.url);
      return true;
    } catch (e) {
      notice.value = { tone: "error", message: `无法打开 ${parsed.url}：${describeError(e)}` };
      return false;
    } finally {
      busy.value = false;
      progress.value = null;
    }
  }

  /** 返回 true 表示隧道可用（或当前平台无需 App 介入）；否则返回要展示的提示。 */
  async function ensureTunnel(): Promise<true | LaunchNotice> {
    await tailscale.refresh();
    const s = tailscale.status.value;
    if (!s) return { tone: "error", message: "无法获取 Tailscale 状态，请稍后重试" };
    if (!s.installed) {
      return { tone: "error", message: "未安装 Tailscale，无法访问内网地址" };
    }
    if (s.connected) return true;

    if (!s.canControl) {
      // iOS 不允许第三方 App 控制 VPN：交给 Tailscale 的「按需连接」，照常打开。
      notice.value = {
        tone: "info",
        message:
          "Tailscale 未连接。请确认已在 Tailscale 中开启「按需连接」，系统会在访问内网地址时自动连接。",
      };
      return true;
    }

    progress.value = "正在连接 Tailscale…";
    if (await tailscale.connect()) return true;
    const detail = tailscale.error.value;
    return {
      tone: "error",
      message: detail
        ? `连接 Tailscale 失败：${detail}`
        : "连接 Tailscale 超时，请打开 Tailscale 检查登录状态或网络后重试",
      openTailscale: true,
    };
  }

  return { busy, progress, notice, openAddress };
}
