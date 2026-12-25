package kimi_glance.modules.androidwidget

import android.content.Context
import android.webkit.CookieManager
import org.json.JSONArray
import org.json.JSONObject
import java.net.URLEncoder

object RemoteSession {
    private val onlineCacheLock = Any()

    fun currentUrl(context: Context): String {
        val cfg = ConfigStore(context).json()
        val origin = OAuthProfile.of(cfg.optString("region", "mainland-cn")).relayOrigin.trimEnd('/')
        val existing = cfg.optString("remoteUrl")
        if (existing.isNotBlank()) return existing
        val id = cfg.optString("remoteDeviceId")
        return if (id.isNotBlank()) deviceUrl(origin, id) else "$origin/?rc=1"
    }

    fun devices(context: Context): List<JSONObject> {
        val arr = ConfigStore(context).json().optJSONArray("remoteDevices") ?: JSONArray()
        return (0 until arr.length()).mapNotNull { arr.optJSONObject(it) }
            .filter { it.optString("status", "online") == "online" }
    }

    fun selectedAlias(context: Context): String {
        val cfg = ConfigStore(context).json()
        val selected = cfg.optString("remoteDeviceId")
        val matched = devices(context).firstOrNull { it.optString("deviceId") == selected }
        val alias = matched?.optString("alias").orEmpty().ifBlank { cfg.optString("remoteDeviceAlias") }
        return alias.ifBlank { "Kimi Code 远程控制" }
    }

    fun platformLabel(platform: String): String {
        val p = platform.lowercase()
        return when {
            p.startsWith("win") -> "Windows"
            p.startsWith("darwin") || "mac" in p -> "macOS"
            "linux" in p -> "Linux"
            p.isBlank() -> "电脑"
            else -> platform
        }
    }

    fun refresh(context: Context, targetDeviceId: String? = null): String = synchronized(onlineCacheLock) {
        val cfg = ConfigStore(context).json()
        require(cfg.optString("refreshToken").isNotEmpty()) { "请先使用 OAuth 登录 Kimi Code" }
        val profile = OAuthProfile.of(cfg.optString("region", "mainland-cn"))
        val origin = profile.relayOrigin.trimEnd('/')

        var access = QuotaFetcher.validAccessToken(context, false)
        var result = exchange(origin, access, cfg)
        if (result.status == 401 || result.status == 403) {
            access = QuotaFetcher.validAccessToken(context, true)
            result = exchange(origin, access, cfg)
        }
        require(result.status == 204 || result.status == 200) {
            "网页会话同步失败 (HTTP ${result.status})"
        }
        val setCookies = result.headers["set-cookie"].orEmpty()
        require(setCookies.isNotEmpty()) { "会话同步未返回 Cookie" }
        CookieStore(context).save(setCookies)
        CookieManager.getInstance().setAcceptCookie(true)
        CookieManager.getInstance().flush()

        val url: String
        if (!targetDeviceId.isNullOrBlank()) {
            val alias = findAlias(cfg.optJSONArray("remoteDevices"), targetDeviceId)
            url = deviceUrl(origin, targetDeviceId)
            cfg.put("remoteDeviceId", targetDeviceId)
            cfg.put("remoteDeviceAlias", alias)
            cfg.put("remoteUrl", url)
            ConfigStore(context).save(cfg.toString())
            StateStore(context).updateRemoteUrl(url)
            QuotaWidgetProvider.renderAll(context)
        } else {
            url = currentUrl(context)
        }
        applyWebCookiesToManager(context, url)
        return url
    }

    fun refreshDevices(context: Context): List<JSONObject> = synchronized(onlineCacheLock) {
        val cfg = ConfigStore(context).json()
        val profile = OAuthProfile.of(cfg.optString("region", "mainland-cn"))
        val cookieHeader = CookieStore(context).headerValue()
        if (cookieHeader.isBlank()) return@synchronized devices(context)
        val res = ApiHttp.request(
            "${profile.relayOrigin.trimEnd('/')}/v1/remote/devices",
            headers = mapOf("Cookie" to cookieHeader)
        )
        if (res.status != 200) return@synchronized devices(context)
        val arr = JSONObject(res.body).optJSONArray("devices") ?: return@synchronized devices(context)
        val onlineArr = JSONArray()
        for (i in 0 until arr.length()) {
            val d = arr.optJSONObject(i) ?: continue
            if (d.optString("status") != "online") continue
            val id = d.optString("device_id")
            if (id.isBlank()) continue
            onlineArr.put(JSONObject().apply {
                put("deviceId", id)
                put("alias", d.optString("alias").ifBlank { id.take(8) })
                put("platform", d.optString("platform"))
                put("status", "online")
            })
        }
        cfg.put("remoteDevices", onlineArr)
        ConfigStore(context).save(cfg.toString())
        return@synchronized devices(context)
    }

    private fun exchange(origin: String, accessToken: String, cfg: JSONObject): ApiHttp.Result {
        val expiresIn = cfg.optLong("expiresIn", 900L).let { if (it > 0) it else 900L }
        val payload = JSONObject()
            .put("access_token", accessToken)
            .put("refresh_token", cfg.optString("refreshToken"))
            .put("expires_in", expiresIn)
            .toString()
        return ApiHttp.request(
            "$origin/auth/exchange",
            method = "POST",
            json = payload,
            followRedirects = false
        )
    }

    private fun findAlias(arr: JSONArray?, deviceId: String): String {
        if (arr != null) {
            for (i in 0 until arr.length()) {
                val item = arr.optJSONObject(i) ?: continue
                if (item.optString("deviceId") == deviceId) {
                    val alias = item.optString("alias")
                    if (alias.isNotBlank()) return alias
                }
            }
        }
        return deviceId
    }

    private fun deviceUrl(origin: String, deviceId: String): String {
        val encoded = URLEncoder.encode(deviceId, "UTF-8")
        return "$origin/devices/$encoded/?rc=1&from=kimi_code_cli"
    }
}
