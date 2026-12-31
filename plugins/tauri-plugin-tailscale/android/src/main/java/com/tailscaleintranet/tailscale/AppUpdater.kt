package com.tailscaleintranet.tailscale

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import app.tauri.plugin.JSObject
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/**
 * Serverless GitHub Releases auto-updater modeled after ReadCraft's AppUpdater.kt:
 * 1) Primary: static `version.json` from `releases/latest/download/` (CDN, no API rate limit).
 * 2) Fallback: GitHub Releases Latest API.
 * 3) Downloads APK into `cacheDir/updates`, verifies optional SHA-256, checks install
 *    permission (`REQUEST_INSTALL_PACKAGES`), and opens the system installer via FileProvider.
 */
class AppUpdater(private val context: Context) {

    companion object {
        const val REPO_OWNER = "chenarmy"
        const val REPO_NAME = "TailscaleIntranet"
        const val VERSION_MANIFEST_URL =
            "https://github.com/$REPO_OWNER/$REPO_NAME/releases/latest/download/version.json"
        const val ALTSTORE_SOURCE_URL =
            "https://github.com/$REPO_OWNER/$REPO_NAME/releases/latest/download/altstore-source.json"
        const val GITHUB_LATEST_API_URL =
            "https://api.github.com/repos/$REPO_OWNER/$REPO_NAME/releases/latest"
        const val RELEASES_PAGE_URL =
            "https://github.com/$REPO_OWNER/$REPO_NAME/releases"

        fun normalizeVersion(raw: String): String {
            return raw.trim().removePrefix("v").removePrefix("V").substringBefore("-").trim()
        }

        fun compareVersions(v1: String, v2: String): Int {
            val p1 = normalizeVersion(v1).split('.').map { it.trim().toIntOrNull() ?: 0 }
            val p2 = normalizeVersion(v2).split('.').map { it.trim().toIntOrNull() ?: 0 }
            val len = maxOf(p1.size, p2.size)
            for (i in 0 until len) {
                val a = p1.getOrElse(i) { 0 }
                val b = p2.getOrElse(i) { 0 }
                if (a != b) return a.compareTo(b)
            }
            return 0
        }

        fun isNewerVersion(remote: String, local: String): Boolean =
            compareVersions(remote, local) > 0

        fun applyProxyPrefix(url: String, proxyPrefix: String): String {
            val clean = proxyPrefix.trim()
            if (clean.isEmpty() || !url.startsWith("https://github.com/")) return url
            val normalized = if (clean.endsWith("/")) clean else "$clean/"
            return normalized + url
        }
    }

    fun currentVersionName(): String {
        return runCatching {
            val info = context.packageManager.getPackageInfo(context.packageName, 0)
            info.versionName.orEmpty().ifBlank { "0.1.0" }
        }.getOrDefault("0.1.0")
    }

    fun checkForUpdate(proxyPrefix: String = ""): JSObject {
        val localVer = normalizeVersion(currentVersionName())

        val manifestUrl = applyProxyPrefix(VERSION_MANIFEST_URL, proxyPrefix)
        val manifestRaw = runCatching { fetchText(manifestUrl, localVer) }.getOrNull()
        if (!manifestRaw.isNullOrBlank()) {
            val parsed = parseManifestJson(manifestRaw, localVer)
            if (parsed != null) return parsed
        }

        val apiRaw = fetchText(GITHUB_LATEST_API_URL, localVer)
        return parseGithubApiJson(apiRaw, localVer)
            ?: error("未能解析最新版本信息，请稍后重试")
    }

    fun downloadAndInstallApk(
        apkUrl: String,
        expectedSha256: String?,
        proxyPrefix: String,
        onProgress: (Int) -> Unit,
    ): JSObject {
        val updatesDir = File(context.cacheDir, "updates").apply { mkdirs() }
        val tmpFile = File(updatesDir, "TailscaleIntranet-update.apk.tmp")
        val targetFile = File(updatesDir, "TailscaleIntranet-update.apk")
        val wantSha = expectedSha256?.trim()?.lowercase().orEmpty()

        // Reuse an already-downloaded verified APK (e.g. when returning from install permission settings).
        val reuseCached = wantSha.isNotEmpty() &&
            targetFile.isFile &&
            runCatching { sha256File(targetFile) }.getOrNull() == wantSha

        if (!reuseCached) {
            val finalUrl = applyProxyPrefix(apkUrl, proxyPrefix)
            if (tmpFile.exists()) tmpFile.delete()

            val conn = openConnectionFollowRedirects(
                url = finalUrl,
                connectTimeoutMs = 20_000,
                readTimeoutMs = 120_000,
            )

            try {
                val code = conn.responseCode
                if (code !in 200..299) {
                    error("下载更新包失败 (HTTP $code)")
                }
                val total = conn.contentLengthLong
                val digest = MessageDigest.getInstance("SHA-256")
                var downloaded = 0L
                var lastPct = -1

                conn.inputStream.use { input ->
                    FileOutputStream(tmpFile).use { output ->
                        val buf = ByteArray(16 * 1024)
                        while (true) {
                            val n = input.read(buf)
                            if (n <= 0) break
                            output.write(buf, 0, n)
                            digest.update(buf, 0, n)
                            downloaded += n
                            if (total > 0) {
                                val pct = ((downloaded * 100) / total).toInt().coerceIn(0, 99)
                                if (pct != lastPct) {
                                    lastPct = pct
                                    onProgress(pct)
                                }
                            }
                        }
                        output.flush()
                    }
                }

                if (wantSha.isNotEmpty()) {
                    val gotSha = digest.digest().joinToString("") { "%02x".format(it) }
                    if (gotSha != wantSha) {
                        tmpFile.delete()
                        error("安装包校验失败（SHA-256 不匹配），请重试")
                    }
                }
            } finally {
                conn.disconnect()
            }

            if (targetFile.exists()) targetFile.delete()
            if (!tmpFile.renameTo(targetFile)) {
                tmpFile.copyTo(targetFile, overwrite = true)
                tmpFile.delete()
            }
        }
        onProgress(100)

        val result = JSObject()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O &&
            !context.packageManager.canRequestPackageInstalls()
        ) {
            val permIntent = Intent(
                Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${context.packageName}"),
            ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(permIntent)
            result.put("started", false)
            result.put("needsPermission", true)
            result.put("message", "请先开启「允许安装未知来源应用」，返回后再次点击立即更新")
            return result
        }

        val uri = FileProvider.getUriForFile(
            context,
            "${context.packageName}.fileprovider",
            targetFile,
        )
        val installIntent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(installIntent)
        result.put("started", true)
        result.put("needsPermission", false)
        result.put("message", "已调起系统安装器")
        return result
    }

    private fun sha256File(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buf = ByteArray(16 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n <= 0) break
                digest.update(buf, 0, n)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }

    private fun openConnectionFollowRedirects(
        url: String,
        connectTimeoutMs: Int,
        readTimeoutMs: Int,
        accept: String? = null,
    ): HttpURLConnection {
        var currentUrl = url
        val userAgent = "TailscaleIntranet-Android/${currentVersionName()}"
        repeat(5) {
            val conn = (URL(currentUrl).openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                // Handle redirects manually so cross-scheme (http -> https) redirects work.
                instanceFollowRedirects = false
                connectTimeout = connectTimeoutMs
                readTimeout = readTimeoutMs
                setRequestProperty("User-Agent", userAgent)
                if (accept != null) setRequestProperty("Accept", accept)
            }
            val code = conn.responseCode
            if (code == HttpURLConnection.HTTP_MOVED_PERM ||
                code == HttpURLConnection.HTTP_MOVED_TEMP ||
                code == HttpURLConnection.HTTP_SEE_OTHER ||
                code == 307 ||
                code == 308
            ) {
                val location = conn.getHeaderField("Location")?.trim().orEmpty()
                conn.disconnect()
                if (location.isEmpty()) error("重定向响应缺少 Location")
                currentUrl = URL(URL(currentUrl), location).toString()
            } else {
                return conn
            }
        }
        error("重定向次数过多")
    }

    private fun fetchText(url: String, @Suppress("UNUSED_PARAMETER") localVer: String): String {
        val conn = openConnectionFollowRedirects(
            url = url,
            connectTimeoutMs = 20_000,
            readTimeoutMs = 25_000,
            accept = "application/json",
        )
        return try {
            val code = conn.responseCode
            if (code !in 200..299) error("检查更新失败 (HTTP $code)")
            conn.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText().trim() }
        } finally {
            conn.disconnect()
        }
    }

    private fun parseManifestJson(raw: String, localVer: String): JSObject? {
        return runCatching {
            val obj = JSONObject(raw)
            val remoteRaw = obj.optString("version").ifBlank { obj.optString("tag") }.trim()
            if (remoteRaw.isBlank()) return@runCatching null
            val normVer = normalizeVersion(remoteRaw)
            val tag = obj.optString("tag").trim().ifBlank { "v$normVer" }
            val notes = obj.optString("releaseNotes").trim().ifBlank { "包含功能优化与问题修复。" }
            val releasePage = obj.optString("releasePageUrl").trim()
                .ifBlank { "$RELEASES_PAGE_URL/tag/$tag" }
            val androidObj = obj.optJSONObject("android")
            val iosObj = obj.optJSONObject("ios")

            val apkUrl = androidObj?.optString("apkUrl")?.trim().orEmpty().ifBlank { releasePage }
            val apkSha = androidObj?.optString("sha256")?.trim().orEmpty()
            val apkSize = androidObj?.optLong("size", 0L) ?: 0L
            val ipaUrl = iosObj?.optString("ipaUrl")?.trim().orEmpty().ifBlank { releasePage }
            val altUrl = iosObj?.optString("altStoreSourceUrl")?.trim().orEmpty()
                .ifBlank { ALTSTORE_SOURCE_URL }

            JSObject().apply {
                put("currentVersion", localVer)
                put("version", normVer)
                put("tag", tag)
                put("releaseNotes", notes)
                put("androidApkUrl", apkUrl)
                if (apkSha.isNotEmpty()) put("androidApkSha256", apkSha)
                if (apkSize > 0L) put("androidApkSize", apkSize)
                put("iosIpaUrl", ipaUrl)
                put("altStoreSourceUrl", altUrl)
                put("releasePageUrl", releasePage)
                put("hasUpdate", isNewerVersion(normVer, localVer))
            }
        }.getOrNull()
    }

    private fun parseGithubApiJson(raw: String, localVer: String): JSObject? {
        return runCatching {
            val obj = JSONObject(raw)
            val tag = obj.optString("tag_name").trim()
            if (tag.isBlank()) return@runCatching null
            val normVer = normalizeVersion(tag)
            val notes = obj.optString("body").trim().ifBlank { "包含功能优化与问题修复。" }
            val htmlUrl = obj.optString("html_url").trim().ifBlank { RELEASES_PAGE_URL }
            val assets: JSONArray? = obj.optJSONArray("assets")

            var apkUrl = htmlUrl
            var apkSize = 0L
            var ipaUrl = htmlUrl
            if (assets != null) {
                for (i in 0 until assets.length()) {
                    val a = assets.optJSONObject(i) ?: continue
                    val name = a.optString("name").lowercase()
                    val dl = a.optString("browser_download_url").trim()
                    if (dl.isEmpty()) continue
                    if (name.endsWith(".apk")) {
                        apkUrl = dl
                        apkSize = a.optLong("size", 0L)
                    } else if (name.endsWith(".ipa")) {
                        ipaUrl = dl
                    }
                }
            }

            JSObject().apply {
                put("currentVersion", localVer)
                put("version", normVer)
                put("tag", tag)
                put("releaseNotes", notes)
                put("androidApkUrl", apkUrl)
                if (apkSize > 0L) put("androidApkSize", apkSize)
                put("iosIpaUrl", ipaUrl)
                put("altStoreSourceUrl", ALTSTORE_SOURCE_URL)
                put("releasePageUrl", htmlUrl)
                put("hasUpdate", isNewerVersion(normVer, localVer))
            }
        }.getOrNull()
    }
}
