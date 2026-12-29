/** 最近访问的一条地址。 */
export interface RecentAddress {
  /** 规范化后的完整 URL，同时作为去重键。 */
  url: string;
  /** 最近一次打开的时间戳（毫秒）。 */
  visitedAt: number;
}

/** 允许打开的 scheme，与 `src-tauri/capabilities/default.json` 的 opener scope 对应。 */
export const OPEN_SCHEMES = ["http", "https", "rdp", "ssh", "smb", "vnc"] as const;
export type OpenScheme = (typeof OPEN_SCHEMES)[number];
export type NativeScheme = Exclude<OpenScheme, "http" | "https">;

/** 非 Web scheme 在界面上的中文名称；这些地址会交给系统里对应的客户端 App。 */
export const SCHEME_LABELS: Record<NativeScheme, string> = {
  rdp: "远程桌面",
  ssh: "SSH",
  smb: "共享文件夹",
  vnc: "VNC",
};
