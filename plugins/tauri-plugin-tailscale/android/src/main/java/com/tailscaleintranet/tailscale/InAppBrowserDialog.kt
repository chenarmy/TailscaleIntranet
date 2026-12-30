package com.tailscaleintranet.tailscale

import android.annotation.SuppressLint
import android.app.Activity
import android.app.Dialog
import android.graphics.Color
import android.net.Uri
import android.net.http.SslError
import android.os.Handler
import android.os.Looper
import android.os.Message
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.SslErrorHandler
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import androidx.webkit.ProxyConfig
import androidx.webkit.ProxyController
import androidx.webkit.WebViewFeature
import java.util.concurrent.Executor

/**
 * Full-screen in-app WebView dialog that routes traffic through the embedded
 * Go `tsnet` loopback proxy (`127.0.0.1:<proxyPort>`) while bypassing Tauri's
 * own local UI host (`tauri.localhost` / `*.localhost`).
 *
 * Clears HTTP cache (preserving cookies/DOM storage) before initial load and
 * shows a loading overlay until fresh content commits so users never see stale
 * cached pages right after Tailscale connects.
 */
class InAppBrowserDialog(
    private val activity: Activity,
    private val initialUrl: String,
    private val proxyPort: Int,
    private val customTitle: String?,
) : Dialog(activity, android.R.style.Theme_DeviceDefault_NoActionBar) {

    private lateinit var webView: WebView
    private lateinit var titleView: TextView
    private lateinit var progressBar: ProgressBar
    private lateinit var backBtn: Button
    private lateinit var forwardBtn: Button
    private lateinit var loadingOverlay: LinearLayout
    private lateinit var loadingLabel: TextView
    private val mainHandler = Handler(Looper.getMainLooper())
    private var didInitialCommit = false
    private var didRetryInitial = false
    private var dismissed = false

    @SuppressLint("SetJavaScriptEnabled")
    fun open() {
        val root = LinearLayout(activity).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            setBackgroundColor(Color.WHITE)
            fitsSystemWindows = true
        }

        val toolbar = buildToolbar()
        progressBar = ProgressBar(activity, null, android.R.attr.progressBarStyleHorizontal).apply {
            max = 100
            progress = 0
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                dp(3),
            )
        }

        val container = FrameLayout(activity).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                0,
                1f,
            )
        }

        webView = WebView(activity).apply {
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.loadWithOverviewMode = true
            settings.useWideViewPort = true
            settings.builtInZoomControls = true
            settings.displayZoomControls = false
            settings.setSupportMultipleWindows(true)
            settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
            settings.cacheMode = WebSettings.LOAD_NO_CACHE

            CookieManager.getInstance().setAcceptCookie(true)
            CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)

            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(
                    view: WebView,
                    request: WebResourceRequest,
                ): Boolean {
                    val scheme = request.url.scheme?.lowercase() ?: return false
                    return scheme != "http" && scheme != "https"
                }

                override fun onPageCommitVisible(view: WebView, url: String?) {
                    didInitialCommit = true
                    hideLoadingOverlay()
                }

                override fun onPageFinished(view: WebView, url: String?) {
                    didInitialCommit = true
                    hideLoadingOverlay()
                    // Restore normal caching after initial fresh load so subsequent in-page nav stays fast.
                    view.settings.cacheMode = WebSettings.LOAD_DEFAULT
                    updateNavButtons()
                    val t = view.title?.trim().orEmpty()
                    if (t.isNotEmpty()) {
                        titleView.text = t
                    } else if (!url.isNullOrEmpty()) {
                        titleView.text = Uri.parse(url).host ?: url
                    }
                }

                override fun onReceivedError(
                    view: WebView,
                    request: WebResourceRequest,
                    error: WebResourceError,
                ) {
                    if (!request.isForMainFrame) return
                    // Retry once when a freshly established Tailscale tunnel is still warming up.
                    if (!didInitialCommit && !didRetryInitial && !dismissed) {
                        didRetryInitial = true
                        loadingLabel.text = "隧道预热中，正在重试…"
                        mainHandler.postDelayed({
                            if (!dismissed) {
                                view.loadUrl(initialUrl, mapOf("Cache-Control" to "no-cache"))
                            }
                        }, 600L)
                        return
                    }
                    hideLoadingOverlay()
                }

                @SuppressLint("WebViewClientOnReceivedSslError")
                override fun onReceivedSslError(
                    view: WebView,
                    handler: SslErrorHandler,
                    error: SslError,
                ) {
                    val host = Uri.parse(error.url ?: "").host.orEmpty()
                    if (isPrivateIntranetHost(host)) {
                        handler.proceed()
                    } else {
                        handler.cancel()
                    }
                }
            }

            webChromeClient = object : WebChromeClient() {
                override fun onProgressChanged(view: WebView, newProgress: Int) {
                    if (newProgress >= 100) {
                        progressBar.visibility = View.GONE
                    } else {
                        progressBar.visibility = View.VISIBLE
                        progressBar.progress = newProgress
                    }
                }

                override fun onReceivedTitle(view: WebView, title: String?) {
                    val t = title?.trim().orEmpty()
                    if (t.isNotEmpty()) titleView.text = t
                }

                override fun onCreateWindow(
                    view: WebView,
                    isDialog: Boolean,
                    isUserGesture: Boolean,
                    resultMsg: Message?,
                ): Boolean {
                    val hit = view.hitTestResult
                    val href = hit.extra
                    if (!href.isNullOrEmpty()) {
                        view.loadUrl(href)
                    }
                    return false
                }
            }
        }

        loadingOverlay = buildLoadingOverlay()
        container.addView(webView)
        container.addView(loadingOverlay)

        root.addView(toolbar)
        root.addView(progressBar)
        root.addView(container)
        setContentView(root)

        setOnKeyListener { _, keyCode, event ->
            if (keyCode == KeyEvent.KEYCODE_BACK && event.action == KeyEvent.ACTION_UP) {
                if (webView.canGoBack()) {
                    webView.goBack()
                    true
                } else {
                    dismiss()
                    true
                }
            } else {
                false
            }
        }

        setOnDismissListener {
            dismissed = true
            mainHandler.removeCallbacksAndMessages(null)
            webView.stopLoading()
            webView.destroy()
        }

        show()
        applyProxyAndLoad()
    }

    private fun buildLoadingOverlay(): LinearLayout {
        loadingLabel = TextView(activity).apply {
            text = "正在加载内网页面…"
            setTextColor(Color.parseColor("#64748B"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = dp(12)
            }
        }
        val spinner = ProgressBar(activity).apply {
            isIndeterminate = true
        }
        return LinearLayout(activity).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(Color.WHITE)
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            addView(spinner)
            addView(loadingLabel)
        }
    }

    private fun hideLoadingOverlay() {
        if (::loadingOverlay.isInitialized && loadingOverlay.visibility != View.GONE) {
            loadingOverlay.visibility = View.GONE
        }
    }

    private fun applyProxyAndLoad() {
        didInitialCommit = false
        didRetryInitial = false
        webView.clearCache(true)

        val mainExecutor = Executor { r -> activity.runOnUiThread(r) }
        val load = Runnable {
            if (!dismissed) {
                webView.loadUrl(initialUrl, mapOf("Cache-Control" to "no-cache"))
            }
        }

        if (!WebViewFeature.isFeatureSupported(WebViewFeature.PROXY_OVERRIDE)) {
            load.run()
            return
        }

        if (proxyPort > 0) {
            val config = ProxyConfig.Builder()
                .addProxyRule("127.0.0.1:$proxyPort")
                .addBypassRule("localhost")
                .addBypassRule("127.0.0.1")
                .addBypassRule("[::1]")
                .addBypassRule("tauri.localhost")
                .addBypassRule("*.localhost")
                .build()
            ProxyController.getInstance().setProxyOverride(config, mainExecutor, load)
        } else {
            ProxyController.getInstance().clearProxyOverride(mainExecutor, load)
        }
    }

    private fun buildToolbar(): View {
        val bar = LinearLayout(activity).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#F3F5FA"))
            setPadding(dp(6), dp(4), dp(6), dp(4))
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                dp(48),
            )
        }

        backBtn = navButton("‹") { if (webView.canGoBack()) webView.goBack() }
        forwardBtn = navButton("›") { if (webView.canGoForward()) webView.goForward() }
        val reloadBtn = navButton("↻") {
            webView.clearCache(true)
            webView.settings.cacheMode = WebSettings.LOAD_NO_CACHE
            webView.reload()
        }
        val closeBtn = navButton("✕") { dismiss() }

        titleView = TextView(activity).apply {
            text = customTitle ?: Uri.parse(initialUrl).host ?: initialUrl
            setTextColor(Color.parseColor("#0F172A"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            gravity = Gravity.CENTER
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = dp(4)
                marginEnd = dp(4)
            }
        }

        bar.addView(backBtn)
        bar.addView(forwardBtn)
        bar.addView(titleView)
        bar.addView(reloadBtn)
        bar.addView(closeBtn)
        updateNavButtons()
        return bar
    }

    private fun navButton(label: String, onClick: () -> Unit): Button {
        return Button(activity).apply {
            text = label
            setTextColor(Color.parseColor("#0F172A"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 18f)
            setBackgroundColor(Color.TRANSPARENT)
            minWidth = 0
            minimumWidth = 0
            setPadding(dp(8), 0, dp(8), 0)
            layoutParams = LinearLayout.LayoutParams(dp(40), dp(40))
            setOnClickListener { onClick() }
        }
    }

    private fun updateNavButtons() {
        if (!::webView.isInitialized) return
        backBtn.isEnabled = webView.canGoBack()
        backBtn.alpha = if (webView.canGoBack()) 1f else 0.35f
        forwardBtn.isEnabled = webView.canGoForward()
        forwardBtn.alpha = if (webView.canGoForward()) 1f else 0.35f
    }

    private fun dp(value: Int): Int =
        TypedValue.applyDimension(
            TypedValue.COMPLEX_UNIT_DIP,
            value.toFloat(),
            activity.resources.displayMetrics,
        ).toInt()

    private fun isPrivateIntranetHost(host: String): Boolean {
        val h = host.lowercase()
        if (h.endsWith(".ts.net") || h.endsWith(".local") || h.endsWith(".lan") || h.endsWith(".internal")) {
            return true
        }
        val parts = h.split(".").mapNotNull { it.toIntOrNull() }
        if (parts.size == 4) {
            val a = parts[0]
            val b = parts[1]
            if (a == 100 && b in 64..127) return true
            if (a == 10) return true
            if (a == 172 && b in 16..31) return true
            if (a == 192 && b == 168) return true
        }
        return !h.contains(".")
    }
}
