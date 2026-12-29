/** 内网系统的类型，决定卡片上的标签与默认探测端口。 */
export type SystemKind = "web" | "rdp" | "ssh" | "smb" | "vnc" | "other";

/**
 * 一个可通过 Tailscale 访问的内网系统。
 * 列表维护在 `src/config/systems.json`。
 */
export interface IntranetSystem {
  /** 唯一标识，用作 key 与健康状态的索引。 */
  id: string;
  /** 显示名称。 */
  name: string;
  /** 分组名称，例如「服务器」「电脑」。 */
  group: string;
  kind: SystemKind;
  /** Tailscale 分配的 100.x 地址，用于探测。 */
  ip: string;
  /** MagicDNS 名称（可选），展示与复制用。 */
  host?: string;
  /** 点击卡片时打开的地址，例如 `https://nas:5001`、`rdp://100.x.x.x`。留空则只展示详情。 */
  open?: string;
  /** TCP 探测端口；任一端口有响应即视为在线。 */
  ports: number[];
  /** 可选的 HTTP 健康检查地址；状态码小于 500 视为健康。 */
  httpCheck?: string;
  note?: string;
}

export type HealthState = "checking" | "online" | "offline" | "unknown";

export interface SystemHealth {
  state: HealthState;
  /** 有响应的端口。 */
  openPorts: number[];
  latencyMs: number | null;
  httpStatus: number | null;
  checkedAt: number | null;
}

export const KIND_LABELS: Record<SystemKind, string> = {
  web: "Web",
  rdp: "远程桌面",
  ssh: "SSH",
  smb: "共享文件夹",
  vnc: "VNC",
  other: "设备",
};
