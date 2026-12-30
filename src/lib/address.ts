/**
 * 地址解析与内网判定，纯函数，不依赖 Tauri。
 */
import { OPEN_SCHEMES, type OpenScheme } from "../types";

export interface ParsedAddress {
  /** 规范化后的完整 URL。 */
  url: string;
  scheme: OpenScheme;
  /** 小写主机名；IPv6 字面量已去掉方括号。 */
  host: string;
  /** 命中 Tailscale / 私网规则：打开前先确保隧道在线。 */
  intranet: boolean;
}

export type ParseResult = ParsedAddress | { error: string };

/** Tailscale 的 100.64.0.0/10（CGNAT）与常见私网段。 */
const V4_RANGES: ReadonlyArray<readonly [readonly number[], number]> = [
  [[100, 64, 0, 0], 10],
  [[10, 0, 0, 0], 8],
  [[172, 16, 0, 0], 12],
  [[192, 168, 0, 0], 16],
];

/** 常见的内网域名后缀（MagicDNS 的 `.ts.net` 单独判断）。 */
const INTERNAL_SUFFIXES = [".local", ".lan", ".internal"];

const SCHEME_PREFIX = /^[a-z][a-z0-9+.-]*:\/\//i;
/** `rdp:host` 这种少了 `//` 的写法也接受。 */
const SCHEME_SHORTCUT = /^([a-z][a-z0-9+.-]*):/i;
const IPV4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

/**
 * 把用户输入规范化为可打开的 URL。
 *
 * - 没有 scheme 时按 `http://` 处理，所以 `nas.ts.net:5001` → `http://nas.ts.net:5001/`；
 * - `rdp:100.x.x.x` 这类少了 `//` 的写法会补全；
 * - scheme 不在允许列表、或根本不像地址时返回 error。
 */
export function parseAddress(input: string): ParseResult {
  const text = input.trim();
  if (!text) return { error: "请输入地址" };
  // Chromium 的 URL 解析器会把空格编码成 %20 而不是报错，这里先把明显不像地址的输入挡掉。
  if (/\s/.test(text)) return { error: "地址里不能有空格，例如 nas.ts.net:5001" };

  let candidate = text;
  if (!SCHEME_PREFIX.test(text)) {
    const shortcut = SCHEME_SHORTCUT.exec(text);
    const scheme = shortcut?.[1].toLowerCase();
    const known =
      scheme !== undefined && (OPEN_SCHEMES as readonly string[]).includes(scheme);
    candidate =
      shortcut && known ? `${scheme}://${text.slice(shortcut[0].length)}` : `http://${text}`;
  }

  let url: URL;
  try {
    url = new URL(candidate);
  } catch {
    return { error: "地址格式不正确，例如 nas.ts.net:5001" };
  }

  const scheme = url.protocol.replace(/:$/, "").toLowerCase() as OpenScheme;
  if (!(OPEN_SCHEMES as readonly string[]).includes(scheme)) {
    return { error: `不支持 ${scheme}://，可用：${OPEN_SCHEMES.join(" / ")}` };
  }
  const host = url.hostname.replace(/^\[|\]$/g, "").toLowerCase();
  if (!host || host.includes("%")) return { error: "地址格式不正确，例如 nas.ts.net:5001" };

  return { url: url.href, scheme, host, intranet: isTailscaleAddress(host) };
}

/**
 * 判断主机是否要通过 Tailscale 才能访问：
 * MagicDNS 名（`*.ts.net` 与无点的短名）、Tailscale 的 100.64.0.0/10、常见私网段、
 * IPv6 ULA / 链路本地，以及 `.local` / `.lan` / `.internal` 内网域名。
 */
export function isTailscaleAddress(host: string): boolean {
  const h = host.toLowerCase().replace(/\.$/, "");
  if (h === "localhost" || h.endsWith(".localhost")) return false;
  if (h.endsWith(".ts.net") || INTERNAL_SUFFIXES.some((s) => h.endsWith(s))) return true;

  const v4 = IPV4.exec(h);
  if (v4) {
    const octets = v4.slice(1).map(Number);
    if (octets.some((n) => n > 255)) return false;
    return V4_RANGES.some(([base, bits]) => inCidr(octets, base, bits));
  }

  if (h.includes(":")) {
    // Tailscale 的 IPv6 ULA 在 fd7a:115c:a1e0::/48 内；fe80::/10 是链路本地
    return /^f[cd]/.test(h) || /^fe[89ab]/.test(h);
  }

  // 没有点的短主机名多半是 MagicDNS 短名（如 `nas`）
  return !h.includes(".");
}

function inCidr(octets: number[], base: readonly number[], bits: number): boolean {
  const mask = (0xffffffff << (32 - bits)) >>> 0;
  const toInt = (o: readonly number[]) =>
    (((o[0] << 24) | (o[1] << 16) | (o[2] << 8) | o[3]) >>> 0) as number;
  return ((toInt(octets) & mask) >>> 0) === ((toInt(base) & mask) >>> 0);
}

/** 判断主机是否是 IPv4 或 IPv6 字面量。 */
export function isIpLiteral(host: string): boolean {
  const h = host.toLowerCase().replace(/^\[|\]$/g, "");
  return IPV4.test(h) || h.includes(":");
}

/**
 * 判断主机是否需要额外通过 DNS 解析确认它是不是内网地址：
 * 非 localhost、非 IP 字面量、且未命中词法规则的多级域名（如 `xy178.top`）。
 */
export function needsDnsIntranetCheck(host: string): boolean {
  const h = host.toLowerCase().replace(/\.$/, "");
  if (!h || h === "localhost" || h.endsWith(".localhost") || isIpLiteral(h) || isTailscaleAddress(h)) {
    return false;
  }
  return true;
}

/** 解析出的 IP 列表中是否包含 Tailscale 或私网地址。 */
export function hasIntranetIp(ips: readonly string[]): boolean {
  return ips.some((ip) => isTailscaleAddress(ip));
}

/** 列表里展示用：`http://` 省略（`https://` 保留以示区分），去掉末尾斜杠。 */
export function displayUrl(url: string): string {
  return url.replace(/^http:\/\//i, "").replace(/\/$/, "");
}
