package kimi_glance.modules.androidwidget

import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Intent
import android.net.Uri
import dev.mygo.Native
import org.json.JSONArray

fun makeBridge(): Bridge = AndroidWidgetBridge()

private class AndroidWidgetBridge : Bridge {
    private val context = Native.context

    override fun getConfig(): String = ConfigStore(context).read()

    override fun saveConfig(config: String) {
        val previousRegion = ConfigStore(context).json().optString("region")
        val next = org.json.JSONObject(config)
        if (previousRegion != next.optString("region", previousRegion)) {
            CookieStore(context).clear()
            StateStore(context).clear()
        }
        ConfigStore(context).save(config)
        RefreshScheduler.schedule(context)
        RefreshScheduler.refreshNow(context)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun getState(): String = StateStore(context).read()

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
        RCSession.exchange(context)
        val resolved = url.ifBlank {
            try {
                RCSession.discoverAndSelect(context)
                ConfigStore(context).json().optString("remoteUrl")
            } catch (_: Exception) {
                ConfigStore(context).json().optString("remoteUrl")
            }
        }.ifBlank {
            val region = ConfigStore(context).json().optString("region", "mainland-cn")
            OAuthProfile.of(region).relayOrigin + "/"
        }
        RCSession.applyWebCookies(context, resolved)
        val intent = Intent(context, RemoteWebActivity::class.java)
            .putExtra("url", resolved)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
    }

    override fun startLogin(region: String): String = OAuthDeviceLogin.start(context, region).toString()

    override fun pollLogin(): String {
        val result = OAuthDeviceLogin.poll(context)
        if (result.optString("status") == "authenticated") {
            RefreshScheduler.schedule(context)
            RefreshScheduler.refreshNow(context)
        }
        return result.toString()
    }

    override fun cancelLogin() {
        OAuthDeviceLogin.cancel()
    }

    override fun logout() {
        RefreshScheduler.cancelPeriodic(context)
        RCSession.logout(context)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun getDevices(): String =
        (ConfigStore(context).json().optJSONArray("remoteDevices") ?: JSONArray()).toString()

    override fun selectDevice(deviceId: String) {
        RCSession.selectDevice(context, deviceId)
        QuotaWidgetProvider.renderAll(context)
    }

    override fun openExternal(url: String) {
        val uri = Uri.parse(url)
        require(uri.scheme == "https" || uri.scheme == "http") { "只支持打开 http/https 链接" }
        val intent = Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(intent)
    }
}
