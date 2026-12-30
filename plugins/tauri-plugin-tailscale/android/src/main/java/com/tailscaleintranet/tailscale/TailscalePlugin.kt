package com.tailscaleintranet.tailscale

import android.app.Activity
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin
import java.util.concurrent.Executors

@InvokeArg
class OpenBrowserArgs {
    var url: String = ""
    var proxyPort: Int = 0
    var title: String? = null
}

@InvokeArg
class CheckUpdateArgs {
    var proxyPrefix: String? = null
}

@InvokeArg
class InstallUpdateArgs {
    var apkUrl: String = ""
    var sha256: String? = null
    var proxyPrefix: String? = null
}

/**
 * Android native layer for `tauri-plugin-tailscale`.
 *
 * - Runs the in-app WebView browser dialog routed through the embedded Go `tsnet`
 *   local proxy (never launches external Chrome or the official Tailscale app).
 * - Handles ReadCraft-style serverless GitHub Releases update check & APK download/install.
 */
@TauriPlugin
class TailscalePlugin(private val activity: Activity) : Plugin(activity) {
    private var browserDialog: InAppBrowserDialog? = null
    private val updater by lazy { AppUpdater(activity.applicationContext) }
    private val executor = Executors.newSingleThreadExecutor()

    @Command
    fun openBrowser(invoke: Invoke) {
        val args = invoke.parseArgs(OpenBrowserArgs::class.java)
        if (args.url.isBlank()) {
            invoke.reject("url must not be empty")
            return
        }

        activity.runOnUiThread {
            try {
                browserDialog?.dismiss()
                val dialog = InAppBrowserDialog(
                    activity = activity,
                    initialUrl = args.url,
                    proxyPort = args.proxyPort,
                    customTitle = args.title,
                )
                browserDialog = dialog
                dialog.open()
                invoke.resolve()
            } catch (e: Exception) {
                invoke.reject("failed to open in-app browser: ${e.message}")
            }
        }
    }

    @Command
    fun closeBrowser(invoke: Invoke) {
        activity.runOnUiThread {
            try {
                browserDialog?.dismiss()
                browserDialog = null
                invoke.resolve()
            } catch (e: Exception) {
                invoke.reject("failed to close in-app browser: ${e.message}")
            }
        }
    }

    @Command
    fun checkUpdate(invoke: Invoke) {
        val args = runCatching { invoke.parseArgs(CheckUpdateArgs::class.java) }.getOrNull()
        val proxyPrefix = args?.proxyPrefix.orEmpty()
        executor.execute {
            try {
                val info = updater.checkForUpdate(proxyPrefix)
                invoke.resolve(info)
            } catch (e: Exception) {
                invoke.reject(e.message ?: "检查更新失败")
            }
        }
    }

    @Command
    fun installUpdate(invoke: Invoke) {
        val args = invoke.parseArgs(InstallUpdateArgs::class.java)
        if (args.apkUrl.isBlank()) {
            invoke.reject("apkUrl must not be empty")
            return
        }
        executor.execute {
            try {
                val res = updater.downloadAndInstallApk(
                    apkUrl = args.apkUrl,
                    expectedSha256 = args.sha256,
                    proxyPrefix = args.proxyPrefix.orEmpty(),
                    onProgress = { pct ->
                        val payload = JSObject().apply { put("percent", pct) }
                        trigger("updateProgress", payload)
                    },
                )
                invoke.resolve(res)
            } catch (e: Exception) {
                invoke.reject(e.message ?: "下载更新失败")
            }
        }
    }
}
