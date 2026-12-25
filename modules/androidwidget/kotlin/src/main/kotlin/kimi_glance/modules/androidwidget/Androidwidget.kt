package kimi_glance.modules.androidwidget

import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.webkit.CookieManager
import dev.mygo.Native
import org.json.JSONArray
import org.json.JSONObject

fun makeBridge(): Bridge = AndroidWidgetBridge()

private class AndroidWidgetBridge : Bridge {
    private val context = Native.context

    override fun getConfig(): String = ConfigStore(context).read()

    override fun saveConfig(config: String) {
        ConfigStore(context).save(config)
        RefreshScheduler.schedule(context)
        RefreshScheduler.refreshNow(context)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun saveAuthConfig(config: String) {
        ConfigStore(context).save(config)
    }

    override fun schedulePeriodic() {
        RefreshScheduler.schedule(context)
    }

    override fun getState(): String = StateStore(context).read()

    override fun publishState(state: String) {
        StateStore(context).saveSuccess(JSONObject(state))
        QuotaWidgetProvider.renderAll(context)
    }

    override fun publishError(message: String) {
        StateStore(context).saveError(message)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun refreshNow() {
        RefreshScheduler.refreshNow(context)
    }

    override fun requestPin() {
        val manager = AppWidgetManager.getInstance(context)
        val provider = ComponentName(context, QuotaWidgetProvider::class.java)
        if (!manager.isRequestPinAppWidgetSupported) {
            throw IllegalStateException("当前桌面不支持通过按钮添加小组件，请长按桌面空白处手动添加")
        }
        if (!manager.requestPinAppWidget(provider, null, null)) {
            throw IllegalStateException("桌面拒绝了添加请求，可长按桌面空白处手动添加 Kimi Glance")
        }
    }

    override fun openRemote(url: String) {
        val cfg = ConfigStore(context).json()
        val resolved = url.ifBlank { cfg.optString("remoteUrl") }.ifBlank {
            OAuthProfile.of(cfg.optString("region", "mainland-cn")).relayOrigin + "/"
        }
        applyWebCookiesToManager(context, resolved)
        val intent = Intent(context, RemoteWebActivity::class.java)
            .putExtra("url", resolved)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
    }

    override fun saveSession(cookies: String) {
        val array = JSONArray(cookies)
        CookieStore(context).save(List(array.length()) { array.getString(it) })
    }

    override fun loadSession(): String = JSONObject()
        .put("rawCookies", JSONArray(CookieStore(context).rawCookies()))
        .put("header", CookieStore(context).headerValue())
        .toString()

    override fun clearSession() {
        RefreshScheduler.cancelPeriodic(context)
        CookieStore(context).clear()
        StateStore(context).clear()
        CookieManager.getInstance().removeAllCookies(null)
        CookieManager.getInstance().flush()
        QuotaWidgetProvider.renderAll(context)
    }

    override fun updateRemoteURL(url: String) {
        StateStore(context).updateRemoteUrl(url)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun getDevices(): String =
        (ConfigStore(context).json().optJSONArray("remoteDevices") ?: JSONArray()).toString()

    override fun openExternal(url: String) {
        val uri = Uri.parse(url)
        require(uri.scheme == "https" || uri.scheme == "http") { "只支持打开 http/https 链接" }
        context.startActivity(Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}

internal fun applyWebCookiesToManager(context: Context, url: String) {
    val manager = CookieManager.getInstance()
    manager.setAcceptCookie(true)
    val uri = Uri.parse(url)
    val port = uri.port
    val origin = "${uri.scheme}://${uri.host}" + (if (port > 0) ":$port" else "") + "/"
    for (raw in CookieStore(context).rawCookies()) manager.setCookie(origin, raw)
    manager.flush()
}
