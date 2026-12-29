import { reactive, watch } from "vue";

export interface AppSettings {
  /** 检测 Tailscale 隧道（quad100 DNS）的超时，毫秒。 */
  probeTimeoutMs: number;
  /** 探测各系统端口 / HTTP 的超时，毫秒。 */
  portTimeoutMs: number;
  /** 前台时的自动刷新间隔，毫秒；0 表示关闭。 */
  refreshIntervalMs: number;
  /** 启动或回到前台时，若 Tailscale 未连接则静默连接（仅 Android / 桌面端生效）。 */
  autoConnect: boolean;
  /** 静默连接后等待隧道建立的最长时间，毫秒。 */
  connectWaitMs: number;
}

const STORAGE_KEY = "tailscale-intranet.settings.v1";

const DEFAULTS: AppSettings = {
  probeTimeoutMs: 1500,
  portTimeoutMs: 1500,
  refreshIntervalMs: 15000,
  autoConnect: true,
  connectWaitMs: 10000,
};

function load(): AppSettings {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return { ...DEFAULTS };
    return { ...DEFAULTS, ...(JSON.parse(raw) as Partial<AppSettings>) };
  } catch {
    return { ...DEFAULTS };
  }
}

export const settings = reactive<AppSettings>(load());

watch(
  settings,
  (value) => {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(value));
    } catch {
      /* 存储不可用时忽略，设置仅在本次运行内生效 */
    }
  },
  { deep: true },
);
