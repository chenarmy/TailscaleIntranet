/**
 * 与 ReadCraft 对齐的无服务器更新 URL 工具（纯函数）。
 */

export function applyUpdateProxyPrefix(url: string, proxyPrefix: string): string {
  const clean = proxyPrefix.trim();
  if (!clean || !url.startsWith("https://github.com/")) return url;
  const normalized = clean.endsWith("/") ? clean : `${clean}/`;
  return normalized + url;
}

export function altStoreAddSourceUrl(sourceUrl: string): string {
  return `altstore://source?url=${encodeURIComponent(sourceUrl)}`;
}

export function sideStoreAddSourceUrl(sourceUrl: string): string {
  return `sidestore://source?url=${encodeURIComponent(sourceUrl)}`;
}

export function trollStoreInstallUrl(ipaUrl: string): string {
  return `apple-magnifier://install?url=${encodeURIComponent(ipaUrl)}`;
}

export function formatBytes(bytes?: number | null): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
