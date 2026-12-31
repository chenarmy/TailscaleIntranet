import { ref } from "vue";

import { settings } from "../config/settings";
import {
  checkAppUpdate,
  describeError,
  getAppVersion,
  installAppUpdate,
  isTauri,
  onUpdateProgress,
  openExternal,
  type UpdateInfo,
} from "../lib/tauri";
import {
  altStoreAddSourceUrl,
  applyUpdateProxyPrefix,
  sideStoreAddSourceUrl,
  trollStoreInstallUrl,
} from "../lib/updater";

const AUTO_CHECK_INTERVAL_MS = 6 * 60 * 60 * 1000;

export interface UpdaterDeps {
  isTauri?: () => boolean;
  getAppVersion?: typeof getAppVersion;
  checkAppUpdate?: typeof checkAppUpdate;
  installAppUpdate?: typeof installAppUpdate;
  onUpdateProgress?: typeof onUpdateProgress;
  openExternal?: typeof openExternal;
}

/**
 * 参照 ReadCraft 的无服务器自动更新逻辑：
 * - 启动延迟 1.5s 静默检查（每 6 小时最多一次）；
 * - 优先读取 GitHub Releases 静态 `version.json`，失败回退 Latest API；
 * - Android 应用内下载 + SHA-256 校验 + FileProvider 调起安装器；
 * - iOS 支持 AltStore / SideStore 一键添源、TrollStore 安装与 IPA 自签下载。
 */
export function useUpdater(deps: UpdaterDeps = {}) {
  const isTauriFn = deps.isTauri ?? isTauri;
  const getVersionFn = deps.getAppVersion ?? getAppVersion;
  const checkUpdateFn = deps.checkAppUpdate ?? checkAppUpdate;
  const installUpdateFn = deps.installAppUpdate ?? installAppUpdate;
  const onProgressFn = deps.onUpdateProgress ?? onUpdateProgress;
  const openExternalFn = deps.openExternal ?? openExternal;

  const currentVersion = ref("0.2.2");
  const updateInfo = ref<UpdateInfo | null>(null);
  const checking = ref(false);
  const downloading = ref(false);
  const downloadPercent = ref(0);
  const statusMessage = ref<string | null>(null);
  const error = ref<string | null>(null);
  const dismissed = ref(false);

  async function initVersion(): Promise<void> {
    currentVersion.value = await getVersionFn();
  }

  async function check(options: { silent?: boolean } = {}): Promise<UpdateInfo | null> {
    if (checking.value) return updateInfo.value;
    checking.value = true;
    error.value = null;
    if (!options.silent) statusMessage.value = null;
    try {
      const info = await checkUpdateFn(settings.updateProxyPrefix || undefined);
      updateInfo.value = info;
      currentVersion.value = info.currentVersion || currentVersion.value;
      settings.lastUpdateCheckAt = Date.now();
      if (info.hasUpdate) {
        dismissed.value = false;
      } else if (!options.silent) {
        statusMessage.value = `当前已是最新版本 v${currentVersion.value}`;
      }
      return info;
    } catch (e) {
      if (!options.silent) {
        error.value = `检查更新失败：${describeError(e)}`;
      }
      return null;
    } finally {
      checking.value = false;
    }
  }

  function autoCheckIfDue(): void {
    void initVersion();
    if (!isTauriFn()) return;
    if (Date.now() - settings.lastUpdateCheckAt < AUTO_CHECK_INTERVAL_MS) return;
    window.setTimeout(() => {
      void check({ silent: true });
    }, 1500);
  }

  async function installAndroidUpdate(): Promise<void> {
    const info = updateInfo.value;
    if (!info || downloading.value) return;
    downloading.value = true;
    downloadPercent.value = 0;
    error.value = null;
    statusMessage.value = "正在下载安装包…";

    let listener: { unregister: () => Promise<void> } | null = null;
    try {
      // Progress listener failure must never block downloading or installing the APK.
      listener = await onProgressFn((p) => {
        downloadPercent.value = Math.max(0, Math.min(100, p.percent));
      }).catch(() => null);
      const res = await installUpdateFn(
        info.androidApkUrl,
        info.androidApkSha256 ?? undefined,
        settings.updateProxyPrefix || undefined,
      );
      statusMessage.value = res.message || (res.started ? "已调起系统安装器" : null);
    } catch (e) {
      error.value = `下载或安装失败：${describeError(e)}`;
      statusMessage.value = null;
    } finally {
      if (listener) await listener.unregister().catch(() => {});
      downloading.value = false;
    }
  }

  async function openIosAltStore(): Promise<void> {
    const info = updateInfo.value;
    if (!info) return;
    const src = applyUpdateProxyPrefix(info.altStoreSourceUrl, settings.updateProxyPrefix);
    await openExternalFn(altStoreAddSourceUrl(src));
  }

  async function openIosSideStore(): Promise<void> {
    const info = updateInfo.value;
    if (!info) return;
    const src = applyUpdateProxyPrefix(info.altStoreSourceUrl, settings.updateProxyPrefix);
    await openExternalFn(sideStoreAddSourceUrl(src));
  }

  async function openIosTrollStore(): Promise<void> {
    const info = updateInfo.value;
    if (!info) return;
    const ipa = applyUpdateProxyPrefix(info.iosIpaUrl, settings.updateProxyPrefix);
    await openExternalFn(trollStoreInstallUrl(ipa));
  }

  async function openDownloadUrl(url: string): Promise<void> {
    const finalUrl = applyUpdateProxyPrefix(url, settings.updateProxyPrefix);
    await openExternalFn(finalUrl);
  }

  async function copyAltStoreSource(): Promise<boolean> {
    const info = updateInfo.value;
    if (!info) return false;
    try {
      await navigator.clipboard.writeText(info.altStoreSourceUrl);
      statusMessage.value = "已复制 AltStore / SideStore 源链接";
      return true;
    } catch {
      error.value = "复制失败，请手动长按复制源链接";
      return false;
    }
  }

  return {
    currentVersion,
    updateInfo,
    checking,
    downloading,
    downloadPercent,
    statusMessage,
    error,
    dismissed,
    initVersion,
    check,
    autoCheckIfDue,
    installAndroidUpdate,
    openIosAltStore,
    openIosSideStore,
    openIosTrollStore,
    openDownloadUrl,
    copyAltStoreSource,
  };
}
