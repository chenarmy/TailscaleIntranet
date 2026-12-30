package com.tailscaleintranet.tailscale

import android.annotation.SuppressLint
import android.app.Activity
import android.app.Dialog
import android.graphics.Color
import android.net.Uri
import android.net.http.SslError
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
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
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

        webView = WebView(activity).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                0,
                1f,
            )
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.databaseEnabled = true
            settings.loadWithOverviewMode = true
            settings.useWideViewPort = true
            settings.builtInZoomControls = true
            settings.displayZoomControls = false
            settings.setSupportMultipleWindows(true)
            settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE

            CookieManager.getInstance().setAcceptCookie(true)
            CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)

            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(
                    view: WebView,
                    request: WebResourceRequest,
                ): Boolean {
                    val scheme = request.url.scheme?.lowercase() ?: return false
                    // Keep all http/https navigation inside our in-app browser.
                    return scheme != "http" && scheme != "https"
                }

                override fun onPageFinished(view: WebView, url: String?) {
                    updateNavButtons()
                    val t = view.title?.trim().orEmpty()
                    if (t.isNotEmpty()) {
                        titleView.text = t
                    } else if (!url.isNullOrEmpty()) {
                        titleView.text = Uri.parse(url).host ?: url
                    }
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
                    // Load target="_blank" inside the same WebView instead of escaping externally.
                    val hit = view.hitTestResult
                    val href = hit.extra
                    if (!href.isNullOrEmpty()) {
                        view.loadUrl(href)
                    }
                    return false
                }
            }
        }

        root.addView(toolbar)
        root.addView(progressBar)
        root.addView(webView)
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
            webView.stopLoading()
            webView.destroy()
        }

        show()
        applyProxyAndLoad()
    }

    private fun applyProxyAndLoad() {
        val mainExecutor = Executor { r -> activity.runOnUiThread(r) }
        val load = Runnable { webView.loadUrl(initialUrl) }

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
        val reloadBtn = navButton("↻") { webView.reload() }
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
