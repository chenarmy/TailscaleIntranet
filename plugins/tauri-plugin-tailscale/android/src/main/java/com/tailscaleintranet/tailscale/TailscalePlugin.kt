package com.tailscaleintranet.tailscale

import android.app.Activity
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.os.Build
import android.webkit.WebView
import app.tauri.annotation.Command
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin

/**
 * Bridges the app to the official Tailscale Android app (`com.tailscale.ipn`).
 *
 * Tailscale ships an exported broadcast receiver for automation clients such as
 * Tasker. We reuse it to connect and disconnect silently, without leaving the app:
 *
 * - `com.tailscale.ipn.CONNECT_VPN`
 * - `com.tailscale.ipn.DISCONNECT_VPN`
 *
 * The intents are addressed to the package explicitly, which Android 14+ requires
 * for manifest-registered receivers. Whether the VPN actually comes up is verified
 * separately by the Rust quad100 probe.
 */
@TauriPlugin
class TailscalePlugin(private val activity: Activity) : Plugin(activity) {

    companion object {
        const val TAILSCALE_PACKAGE = "com.tailscale.ipn"
        const val ACTION_CONNECT_VPN = "com.tailscale.ipn.CONNECT_VPN"
        const val ACTION_DISCONNECT_VPN = "com.tailscale.ipn.DISCONNECT_VPN"
    }

    private fun packageInfo(): PackageInfo? {
        val pm = activity.packageManager
        return try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                pm.getPackageInfo(TAILSCALE_PACKAGE, PackageManager.PackageInfoFlags.of(0))
            } else {
                @Suppress("DEPRECATION")
                pm.getPackageInfo(TAILSCALE_PACKAGE, 0)
            }
        } catch (e: PackageManager.NameNotFoundException) {
            null
        } catch (e: SecurityException) {
            null
        }
    }

    private fun isPackageInstalled(): Boolean = packageInfo() != null

    private fun sendVpnAction(action: String): Boolean {
        if (!isPackageInstalled()) {
            return false
        }
        val intent = Intent(action).apply { setPackage(TAILSCALE_PACKAGE) }
        activity.sendBroadcast(intent)
        return true
    }

    private fun rejectNotInstalled(invoke: Invoke) {
        invoke.reject("Tailscale is not installed on this device", "notInstalled")
    }

    @Command
    fun status(invoke: Invoke) {
        val info = packageInfo()
        val ret = JSObject()
        ret.put("installed", info != null)
        ret.put("canControl", true)
        ret.put("platform", "android")
        ret.put("version", info?.versionName ?: "")
        invoke.resolve(ret)
    }

    @Command
    fun isInstalled(invoke: Invoke) {
        val ret = JSObject()
        ret.put("installed", isPackageInstalled())
        invoke.resolve(ret)
    }

    @Command
    fun connectVpn(invoke: Invoke) {
        if (sendVpnAction(ACTION_CONNECT_VPN)) {
            val ret = JSObject()
            ret.put("sent", true)
            invoke.resolve(ret)
        } else {
            rejectNotInstalled(invoke)
        }
    }

    @Command
    fun disconnectVpn(invoke: Invoke) {
        if (sendVpnAction(ACTION_DISCONNECT_VPN)) {
            val ret = JSObject()
            ret.put("sent", true)
            invoke.resolve(ret)
        } else {
            rejectNotInstalled(invoke)
        }
    }

    @Command
    fun openApp(invoke: Invoke) {
        if (!isPackageInstalled()) {
            rejectNotInstalled(invoke)
            return
        }
        val launch = activity.packageManager.getLaunchIntentForPackage(TAILSCALE_PACKAGE)
        if (launch == null) {
            invoke.reject("Unable to launch the Tailscale app", "launchFailed")
            return
        }
        launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        activity.startActivity(launch)
        invoke.resolve()
    }
}
