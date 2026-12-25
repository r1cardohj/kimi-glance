package kimi_glance.modules.androidwidget

import android.animation.ObjectAnimator
import android.annotation.SuppressLint
import android.app.Activity
import android.app.Dialog
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.WindowInsets
import android.view.animation.LinearInterpolator
import android.webkit.CookieManager
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import java.util.concurrent.Executors

private class ProgressLine(context: Context, color: Int) : View(context) {
    var progress: Float = 0f
        set(value) {
            field = value.coerceIn(0f, 100f)
            invalidate()
        }

    private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.color = color }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val end = width * (progress / 100f)
        if (end > 0f) {
            canvas.drawRoundRect(0f, 0f, end, height.toFloat(), height / 2f, height / 2f, paint)
        }
    }
}

class RemoteWebActivity : Activity() {
    private var webView: WebView? = null
    private var currentUrl: String = ""
    private val executor = Executors.newSingleThreadExecutor()

    @Volatile private var destroyed = false
    @Volatile private var sessionRefreshInFlight = false
    @Volatile private var pageLoading = false
    private var initialLoaded = false
    private var autoRecoveryCount = 0
    private var refreshAnimator: ObjectAnimator? = null

    private lateinit var topBarContainer: LinearLayout
    private lateinit var bar: LinearLayout
    private lateinit var deviceTitle: TextView
    private lateinit var switchBtn: TextView
    private lateinit var refreshBtn: ImageView
    private lateinit var progressLine: ProgressLine
    private lateinit var loadingOverlay: LinearLayout
    private lateinit var loadingText: TextView
    private lateinit var errorPanel: LinearLayout
    private lateinit var errorTitle: TextView
    private lateinit var errorDetail: TextView

    private var pageBg: Int = 0
    private var barBg: Int = 0
    private var cardBg: Int = 0
    private var textPrimary: Int = 0
    private var textSecondary: Int = 0
    private var accent: Int = 0
    private var isDark = true

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val intentUrl = intent.getStringExtra("url").orEmpty()
        currentUrl = intentUrl.ifBlank { RemoteSession.currentUrl(this) }
        if (currentUrl.isBlank()) {
            finish()
            return
        }

        val themePref = ConfigStore(this).json().optString("theme", "system")
        isDark = when (themePref) {
            "dark" -> true
            "light" -> false
            else -> (resources.configuration.uiMode and android.content.res.Configuration.UI_MODE_NIGHT_MASK) ==
                android.content.res.Configuration.UI_MODE_NIGHT_YES
        }
        pageBg = if (isDark) Color.rgb(14, 19, 31) else Color.rgb(246, 248, 252)
        barBg = if (isDark) Color.rgb(20, 27, 43) else Color.rgb(255, 255, 255)
        cardBg = if (isDark) Color.rgb(28, 36, 54) else Color.rgb(255, 255, 255)
        textPrimary = if (isDark) Color.rgb(242, 245, 250) else Color.rgb(24, 28, 36)
        textSecondary = if (isDark) Color.argb(170, 255, 255, 255) else Color.argb(150, 28, 28, 30)
        accent = if (isDark) Color.rgb(107, 176, 255) else Color.rgb(22, 119, 255)

        window.setBackgroundDrawable(ColorDrawable(pageBg))
        window.statusBarColor = barBg
        window.navigationBarColor = pageBg
        @Suppress("DEPRECATION")
        window.decorView.systemUiVisibility = if (isDark) 0 else View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR

        CookieManager.getInstance().setAcceptCookie(true)
        buildLayout()

        if (CookieStore(this).rawCookies().isEmpty()) {
            refreshSessionAndLoad(null, forceOverlay = true, message = "正在同步登录状态…")
        } else {
            startLoad(currentUrl)
        }
    }

    private fun buildLayout() {
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(pageBg)
        }

        topBarContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(barBg)
        }
        bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            minimumHeight = dp(48)
            setPadding(dp(6), dp(4), dp(6), dp(4))
        }

        val closeBtn = ImageView(this).apply {
            setImageResource(R.drawable.kg_ic_close)
            setColorFilter(textPrimary)
            scaleType = ImageView.ScaleType.CENTER
            setPadding(dp(9), dp(9), dp(9), dp(9))
            contentDescription = "关闭页面"
            background = rippleBg()
            setOnClickListener { finish() }
        }
        bar.addView(closeBtn, LinearLayout.LayoutParams(dp(42), dp(42)))

        val titleCol = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_VERTICAL
        }
        deviceTitle = TextView(this).apply {
            textSize = 14.5f
            setTextColor(textPrimary)
            setTypeface(typeface, android.graphics.Typeface.BOLD)
            maxLines = 1
            ellipsize = android.text.TextUtils.TruncateAt.END
        }
        val subtitle = TextView(this).apply {
            text = "Kimi Code 官方远程控制"
            textSize = 10.5f
            setTextColor(textSecondary)
            setPadding(0, dp(1), 0, 0)
        }
        titleCol.addView(deviceTitle)
        titleCol.addView(subtitle)
        bar.addView(titleCol, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
            marginStart = dp(4)
        })

        switchBtn = TextView(this).apply {
            text = "切换"
            textSize = 11.5f
            setTextColor(accent)
            setBackgroundResource(R.drawable.kg_remote_pill)
            setPadding(dp(9), dp(5), dp(9), dp(5))
            gravity = Gravity.CENTER
            setOnClickListener { showDevicePicker() }
        }
        bar.addView(switchBtn, LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT
        ).apply { marginEnd = dp(4) })

        refreshBtn = ImageView(this).apply {
            setImageResource(R.drawable.kg_ic_refresh)
            setColorFilter(accent)
            scaleType = ImageView.ScaleType.CENTER
            setPadding(dp(9), dp(9), dp(9), dp(9))
            contentDescription = "刷新页面"
            background = rippleBg()
            setOnClickListener {
                autoRecoveryCount = 0
                refreshSessionAndLoad(null, forceOverlay = false, message = "正在刷新…")
            }
        }
        bar.addView(refreshBtn, LinearLayout.LayoutParams(dp(42), dp(42)))

        progressLine = ProgressLine(this, accent).apply { visibility = View.GONE }
        topBarContainer.addView(bar, LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT
        ))
        topBarContainer.addView(progressLine, LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, dp(2)
        ))

        @Suppress("DEPRECATION")
        root.setOnApplyWindowInsetsListener { _, insets: WindowInsets ->
            topBarContainer.setPadding(0, insets.systemWindowInsetTop, 0, 0)
            root.setPadding(0, 0, 0, insets.systemWindowInsetBottom)
            insets
        }
        root.addView(topBarContainer)

        val content = FrameLayout(this)
        val web = WebView(this)
        web.settings.javaScriptEnabled = true
        web.settings.domStorageEnabled = true
        web.settings.mediaPlaybackRequiresUserGesture = false
        web.settings.builtInZoomControls = true
        web.settings.displayZoomControls = false
        web.setBackgroundColor(pageBg)
        CookieManager.getInstance().setAcceptThirdPartyCookies(web, true)

        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val uri = request.url
                val scheme = uri.scheme.orEmpty().lowercase()
                if (scheme != "http" && scheme != "https") return true
                if (request.isForMainFrame && isLoginUrl(uri.path.orEmpty())) {
                    maybeRecoverSession()
                    return true
                }
                return false
            }

            override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                super.onPageStarted(view, url, favicon)
                pageLoading = true
                errorPanel.visibility = View.GONE
                progressLine.visibility = View.VISIBLE
                progressLine.progress = maxOf(progressLine.progress, 8f)
                if (!initialLoaded) showLoadingOverlay("正在连接电脑…")
                startLoadingSpinner()
            }

            override fun onPageFinished(view: WebView?, url: String?) {
                super.onPageFinished(view, url)
                if (url != null && isLoginUrl(UriPath.of(url))) {
                    maybeRecoverSession()
                    return
                }
                initialLoaded = true
                autoRecoveryCount = 0
                pageLoading = false
                hideLoadingOverlay()
                errorPanel.visibility = View.GONE
                stopLoadingIndicatorSoon()
            }

            override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                super.onReceivedError(view, request, error)
                if (!request.isForMainFrame) return
                pageLoading = false
                hideLoadingOverlay()
                stopLoadingIndicator()
                val desc = error.description?.toString().orEmpty().ifBlank { "请检查网络连接后重试" }
                showError("网络连接异常", desc)
            }

            override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, errorResponse: WebResourceResponse) {
                super.onReceivedHttpError(view, request, errorResponse)
                if (!request.isForMainFrame) return
                val status = errorResponse.statusCode
                if (status == 401 || status == 403) {
                    maybeRecoverSession()
                } else if (status >= 400) {
                    pageLoading = false
                    hideLoadingOverlay()
                    stopLoadingIndicator()
                    showError("页面请求失败", "服务器返回 HTTP $status，可尝试刷新会话或稍后重试。")
                }
            }
        }
        web.webChromeClient = object : WebChromeClient() {
            override fun onProgressChanged(view: WebView?, newProgress: Int) {
                super.onProgressChanged(view, newProgress)
                if (pageLoading || newProgress < 100) {
                    progressLine.visibility = View.VISIBLE
                    progressLine.progress = newProgress.toFloat()
                } else {
                    progressLine.progress = 100f
                }
            }
        }

        loadingOverlay = makeLoadingOverlay()
        errorPanel = makeErrorPanel()

        content.addView(web, FrameLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT
        ))
        content.addView(loadingOverlay, FrameLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT
        ))
        content.addView(errorPanel, FrameLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT
        ))
        root.addView(content, LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f
        ))

        webView = web
        setContentView(root)
        root.post { root.requestApplyInsets() }
        updateDeviceTitle()
    }

    private object UriPath {
        fun of(rawUrl: String): String = try {
            android.net.Uri.parse(rawUrl).path.orEmpty()
        } catch (_: Exception) {
            ""
        }
    }

    private fun isLoginUrl(path: String): Boolean {
        val clean = path.trimEnd('/')
        return clean == "/login" || clean.startsWith("/login/")
    }

    private fun updateDeviceTitle() {
        val alias = RemoteSession.selectedAlias(this)
        deviceTitle.text = alias
        val count = RemoteSession.devices(this).size
        switchBtn.visibility = if (count > 1) View.VISIBLE else View.GONE
    }

    private fun startLoad(targetUrl: String) {
        currentUrl = targetUrl
        updateDeviceTitle()
        applyWebCookiesToManager(this, targetUrl)
        errorPanel.visibility = View.GONE
        progressLine.visibility = View.VISIBLE
        progressLine.progress = 12f
        if (!initialLoaded) showLoadingOverlay("正在连接电脑…")
        startLoadingSpinner()
        webView?.loadUrl(targetUrl)
    }

    private fun refreshSessionAndLoad(targetDeviceId: String?, forceOverlay: Boolean, message: String) {
        if (sessionRefreshInFlight || destroyed) return
        sessionRefreshInFlight = true
        if (forceOverlay) showLoadingOverlay(message)
        else if (!initialLoaded) showLoadingOverlay(message)
        progressLine.visibility = View.VISIBLE
        progressLine.progress = 16f
        startLoadingSpinner()

        executor.execute {
            try {
                val loadedUrl = RemoteSession.refresh(this, targetDeviceId)
                sessionRefreshInFlight = false
                runOnUiThread {
                    if (destroyed) return@runOnUiThread
                    startLoad(loadedUrl)
                }
            } catch (e: Exception) {
                sessionRefreshInFlight = false
                runOnUiThread {
                    if (destroyed) return@runOnUiThread
                    hideLoadingOverlay()
                    stopLoadingIndicator()
                    showError("会话同步失败", e.message ?: e.javaClass.simpleName)
                }
            }
        }
    }

    private fun maybeRecoverSession() {
        if (sessionRefreshInFlight || destroyed) return
        if (autoRecoveryCount >= 2) {
            hideLoadingOverlay()
            stopLoadingIndicator()
            showError("登录状态已失效", "自动刷新网页会话后仍未通过校验，可点击下方按钮重试，或返回重新打开。")
            return
        }
        autoRecoveryCount++
        refreshSessionAndLoad(null, forceOverlay = true, message = "正在重新同步登录状态…")
    }

    private fun makeLoadingOverlay(): LinearLayout {
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(pageBg)
            isClickable = true
            val logo = ImageView(this@RemoteWebActivity).apply {
                setImageResource(R.drawable.kg_logo)
            }
            addView(logo, LinearLayout.LayoutParams(dp(48), dp(48)))
            loadingText = TextView(this@RemoteWebActivity).apply {
                text = "正在连接电脑…"
                textSize = 14f
                setTextColor(textPrimary)
            }
            addView(loadingText, LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(16) })
            val spinner = ProgressBar(this@RemoteWebActivity).apply { isIndeterminate = true }
            addView(spinner, LinearLayout.LayoutParams(dp(28), dp(28)).apply { topMargin = dp(16) })
        }
    }

    private fun makeErrorPanel(): LinearLayout {
        return LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setPadding(dp(32), dp(24), dp(32), dp(24))
            setBackgroundColor(pageBg)
            isClickable = true
            visibility = View.GONE

            errorTitle = TextView(this@RemoteWebActivity).apply {
                text = "连接失败"
                textSize = 17f
                setTypeface(typeface, android.graphics.Typeface.BOLD)
                setTextColor(textPrimary)
                gravity = Gravity.CENTER
            }
            errorDetail = TextView(this@RemoteWebActivity).apply {
                textSize = 13f
                setTextColor(textSecondary)
                gravity = Gravity.CENTER
                setLineSpacing(0f, 1.35f)
            }
            val retryBtn = TextView(this@RemoteWebActivity).apply {
                text = "刷新会话并重试"
                textSize = 14f
                setTypeface(typeface, android.graphics.Typeface.BOLD)
                setTextColor(Color.WHITE)
                gravity = Gravity.CENTER
                background = GradientDrawable().apply {
                    setColor(if (isDark) Color.rgb(23, 131, 255) else Color.rgb(22, 119, 255))
                    cornerRadius = dp(12).toFloat()
                }
                setPadding(dp(24), dp(11), dp(24), dp(11))
                setOnClickListener {
                    autoRecoveryCount = 0
                    refreshSessionAndLoad(null, forceOverlay = true, message = "正在重新连接…")
                }
            }
            val backBtn = TextView(this@RemoteWebActivity).apply {
                text = "返回"
                textSize = 13f
                setTextColor(textSecondary)
                gravity = Gravity.CENTER
                setPadding(dp(20), dp(10), dp(20), dp(10))
                setOnClickListener { finish() }
            }
            addView(errorTitle)
            addView(errorDetail, LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(12) })
            addView(retryBtn, LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(24) })
            addView(backBtn, LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(8) })
        }
    }

    private fun showLoadingOverlay(text: String) {
        runOnUiThread {
            if (destroyed) return@runOnUiThread
            loadingText.text = text
            loadingOverlay.visibility = View.VISIBLE
        }
    }

    private fun hideLoadingOverlay() {
        loadingOverlay.visibility = View.GONE
    }

    private fun showError(title: String, detail: String) {
        pageLoading = false
        errorTitle.text = title
        errorDetail.text = detail
        errorPanel.visibility = View.VISIBLE
    }

    private fun startLoadingSpinner() {
        if (refreshAnimator != null) return
        refreshAnimator = ObjectAnimator.ofFloat(refreshBtn, View.ROTATION, 0f, 360f).apply {
            duration = 900
            repeatCount = ObjectAnimator.INFINITE
            interpolator = LinearInterpolator()
            start()
        }
    }

    private fun stopLoadingIndicator() {
        refreshAnimator?.cancel()
        refreshAnimator = null
        refreshBtn.rotation = 0f
        progressLine.visibility = View.GONE
    }

    private fun stopLoadingIndicatorSoon() {
        stopLoadingIndicator()
    }

    private fun showDevicePicker() {
        val dialog = Dialog(this)
        val container = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(20), dp(20), dp(20))
            background = GradientDrawable().apply {
                setColor(cardBg)
                cornerRadii = floatArrayOf(
                    dp(22).toFloat(), dp(22).toFloat(),
                    dp(22).toFloat(), dp(22).toFloat(),
                    0f, 0f, 0f, 0f
                )
            }
        }
        dialog.setContentView(container)
        dialog.window?.apply {
            setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
            setGravity(Gravity.BOTTOM)
            setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
        }

        fun renderRows(list: List<org.json.JSONObject>) {
            container.removeAllViews()
            val title = TextView(this).apply {
                text = "选择远程电脑"
                textSize = 16f
                setTypeface(typeface, android.graphics.Typeface.BOLD)
                setTextColor(textPrimary)
            }
            container.addView(title)
            val sub = TextView(this).apply {
                text = "切换后小组件「远程」入口也会同步到这台电脑"
                textSize = 11.5f
                setTextColor(textSecondary)
            }
            container.addView(sub, LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT
            ).apply { topMargin = dp(4); bottomMargin = dp(14) })

            val selectedId = ConfigStore(this).json().optString("remoteDeviceId")
            if (list.isEmpty()) {
                val empty = TextView(this).apply {
                    text = "暂未发现在线电脑，下拉列表会在稍后自动更新"
                    textSize = 13f
                    setTextColor(textSecondary)
                    setPadding(0, dp(18), 0, dp(18))
                    gravity = Gravity.CENTER
                }
                container.addView(empty)
            }
            for (d in list) {
                val id = d.optString("deviceId")
                val alias = d.optString("alias").ifBlank { id.take(8) }
                val isSelected = id == selectedId
                val row = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    setPadding(dp(14), dp(12), dp(14), dp(12))
                    background = GradientDrawable().apply {
                        cornerRadius = dp(12).toFloat()
                        if (isSelected) setColor(if (isDark) Color.argb(50, 23, 131, 255) else Color.argb(28, 22, 119, 255))
                        else setColor(if (isDark) Color.argb(18, 255, 255, 255) else Color.argb(10, 0, 0, 0))
                    }
                    isClickable = true
                    setOnClickListener {
                        dialog.dismiss()
                        if (id != selectedId) {
                            refreshSessionAndLoad(id, forceOverlay = true, message = "正在切换到 $alias …")
                        }
                    }
                }
                val textCol = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
                val nameTv = TextView(this).apply {
                    text = alias
                    textSize = 14f
                    setTypeface(typeface, android.graphics.Typeface.BOLD)
                    setTextColor(textPrimary)
                    maxLines = 1
                    ellipsize = android.text.TextUtils.TruncateAt.END
                }
                val platTv = TextView(this).apply {
                    text = "${RemoteSession.platformLabel(d.optString("platform"))} · 在线"
                    textSize = 11.5f
                    setTextColor(textSecondary)
                }
                textCol.addView(nameTv)
                textCol.addView(platTv)
                row.addView(textCol, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
                if (isSelected) {
                    val check = TextView(this).apply {
                        text = "✓"
                        textSize = 16f
                        setTypeface(typeface, android.graphics.Typeface.BOLD)
                        setTextColor(accent)
                    }
                    row.addView(check)
                }
                container.addView(row, LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT
                ).apply { topMargin = dp(8) })
            }
        }

        renderRows(RemoteSession.devices(this))
        dialog.show()
        dialog.window?.setLayout(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)

        executor.execute {
            val updated = try { RemoteSession.refreshDevices(this) } catch (_: Exception) { null }
            if (updated != null) {
                runOnUiThread { if (!destroyed && dialog.isShowing) renderRows(updated) }
            }
        }
    }

    private fun rippleBg(): android.graphics.drawable.Drawable {
        val out = TypedValue()
        theme.resolveAttribute(android.R.attr.selectableItemBackgroundBorderless, out, true)
        return resources.getDrawable(out.resourceId, theme)
    }

    private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        val web = webView
        if (web != null && web.canGoBack() && errorPanel.visibility != View.VISIBLE) {
            web.goBack()
        } else {
            super.onBackPressed()
        }
    }

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        topBarContainer.requestApplyInsets()
    }

    override fun onDestroy() {
        destroyed = true
        sessionRefreshInFlight = false
        refreshAnimator?.cancel()
        refreshAnimator = null
        executor.shutdownNow()
        webView?.let { web ->
            web.stopLoading()
            (web.parent as? ViewGroup)?.removeView(web)
            web.destroy()
        }
        webView = null
        super.onDestroy()
    }
}
