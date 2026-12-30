/**
 * 格式化 Tailscale 节点密钥（`Self.KeyExpiry`）剩余有效期，纯函数。
 */
import type { TailscaleStatus } from "./tauri";

export interface KeyExpiryDisplay {
  label: string;
  detail: string | null;
  tone: "ok" | "warn" | "danger";
}

const MINUTE = 60_000;
const HOUR = 3_600_000;
const DAY = 86_400_000;

function formatDate(ts: number): string {
  const d = new Date(ts);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function formatKeyExpiry(
  status: Pick<TailscaleStatus, "keyExpiry" | "keyExpiryDisabled" | "keyExpired" | "connected">,
  nowMs = Date.now(),
): KeyExpiryDisplay | null {
  const raw = status.keyExpiry?.trim() || "";
  const expiryMs = raw ? Date.parse(raw) : NaN;
  const hasDate = Number.isFinite(expiryMs);
  const dateText = hasDate ? `${formatDate(expiryMs)} 到期` : null;

  if (status.keyExpired) {
    return {
      label: "节点密钥已过期，请重新登录或更换 Auth Key",
      detail: dateText,
      tone: "danger",
    };
  }

  if (hasDate) {
    const diff = expiryMs - nowMs;
    if (diff <= 0) {
      return {
        label: "节点密钥已过期，请重新登录或更换 Auth Key",
        detail: dateText,
        tone: "danger",
      };
    }
    if (diff < HOUR) {
      const mins = Math.max(1, Math.ceil(diff / MINUTE));
      return {
        label: `密钥即将过期（剩余 ${mins} 分钟）`,
        detail: dateText,
        tone: "danger",
      };
    }
    if (diff < DAY) {
      const hours = Math.floor(diff / HOUR);
      const mins = Math.floor((diff % HOUR) / MINUTE);
      return {
        label: `密钥剩余 ${hours} 小时 ${mins} 分钟`,
        detail: dateText,
        tone: "warn",
      };
    }
    const days = Math.floor(diff / DAY);
    return {
      label: `密钥剩余 ${days} 天`,
      detail: dateText,
      tone: days <= 7 ? "warn" : "ok",
    };
  }

  if (status.keyExpiryDisabled && status.connected) {
    return {
      label: "密钥永不过期",
      detail: "已在 Tailscale 控制台关闭过期",
      tone: "ok",
    };
  }

  return null;
}
