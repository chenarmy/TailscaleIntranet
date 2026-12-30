import { reactive, watch } from "vue";

export interface AppSettings {
  /** 检测 Tailscale 隧道（quad100 DNS）的超时，毫秒。 */
  probeTimeoutMs: number;
  /** 打开 App 或回到前台时，若 Tailscale 未连接则静默连接（仅 Android / 桌面端生效）。 */
  autoConnect: boolean;
  /** 访问内网地址时，静默连接后等待隧道建立的最长时间，毫秒。 */
  connectWaitMs: number;
  /** 可选的 GitHub 加速代理前缀（例如 https://ghfast.top/），仅作用于 github.com 下载地址。 */
  updateProxyPrefix: string;
  /** 上次自动检查更新的时间戳（毫秒）。 */
  lastUpdateCheckAt: number;
}

const STORAGE_KEY = "tailscale-intranet.settings.v1";

const DEFAULTS: AppSettings = {
  probeTimeoutMs: 1500,
  autoConnect: true,
  connectWaitMs: 15000,
  updateProxyPrefix: "",
  lastUpdateCheckAt: 0,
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
