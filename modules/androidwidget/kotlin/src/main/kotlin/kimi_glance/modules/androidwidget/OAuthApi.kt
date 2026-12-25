package kimi_glance.modules.androidwidget

import android.content.Context
import android.net.Uri
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.security.SecureRandom

object ApiHttp {
    data class Result(
        val status: Int,
        val body: String,
        val headers: Map<String, List<String>>
    )

    fun request(
        urlString: String,
        method: String = "GET",
        form: Map<String, String>? = null,
        jsonBody: String? = null,
        bearer: String = "",
        cookie: String = "",
        headers: Map<String, String> = emptyMap()
    ): Result {
        val url = URL(urlString)
        val local = url.host == "127.0.0.1" || url.host == "localhost"
        val connection = (if (local) url.openConnection(Proxy.NO_PROXY) else url.openConnection()) as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.connectTimeout = 10000
            connection.readTimeout = 20000
            connection.setRequestProperty("Accept", "application/json")
            if (bearer.isNotEmpty()) connection.setRequestProperty("Authorization", "Bearer $bearer")
            if (cookie.isNotEmpty()) connection.setRequestProperty("Cookie", cookie)
            for ((key, value) in headers) connection.setRequestProperty(key, value)
            val body: ByteArray? = when {
                form != null -> {
                    connection.setRequestProperty("Content-Type", "application/x-www-form-urlencoded")
                    encodeForm(form).toByteArray(Charsets.UTF_8)
                }
                jsonBody != null -> {
                    connection.setRequestProperty("Content-Type", "application/json")
                    jsonBody.toByteArray(Charsets.UTF_8)
                }
                else -> null
            }
            if (body != null) {
                connection.doOutput = true
                connection.outputStream.use { it.write(body) }
            }
            val status = connection.responseCode
            val stream = if (status in 200..299) connection.inputStream else connection.errorStream
            val text = stream?.use { input ->
                val output = ByteArrayOutputStream()
                val buffer = ByteArray(4096)
                var total = 0
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    total += count
                    if (total > 4 * 1024 * 1024) throw IllegalStateException("接口响应过大")
                    output.write(buffer, 0, count)
                }
                output.toString(Charsets.UTF_8.name())
            } ?: ""
            val headerMap = mutableMapOf<String, MutableList<String>>()
            for ((key, values) in connection.headerFields) {
                if (key != null) headerMap.getOrPut(key.lowercase()) { mutableListOf() }.addAll(values)
            }
            return Result(status, text, headerMap)
        } finally {
            connection.disconnect()
        }
    }

    fun encodeForm(fields: Map<String, String>): String =
        fields.entries.joinToString("&") { (k, v) -> "${enc(k)}=${enc(v)}" }

    fun enc(value: String): String = URLEncoder.encode(value, "UTF-8")
}

private object DeviceIdentity {
    fun headers(context: Context): Map<String, String> {
        val prefs = context.getSharedPreferences("kg_device_identity", Context.MODE_PRIVATE)
        var id = prefs.getString("id", null)
        if (id == null) {
            val bytes = ByteArray(16).also { SecureRandom().nextBytes(it) }
            id = bytes.joinToString("") { "%02x".format(it) }
            prefs.edit().putString("id", id).apply()
        }
        return mapOf(
            "X-Msh-Platform" to "kimi_code_cli",
            "X-Msh-Version" to "kimi-code/0.40.1",
            "X-Msh-Device-Id" to id,
            "Accept" to "application/json"
        )
    }
}

private object CredentialLock

object TokenManager {
    private const val clientId = "17e5f671-d194-4dfb-9706-5516cb48c098"

    fun bearer(context: Context, forceRefresh: Boolean = false): String = synchronized(CredentialLock) {
        val store = ConfigStore(context)
        val cfg = store.json()
        val nowSec = System.currentTimeMillis() / 1000
        val access = cfg.optString("accessToken")
        val expiry = cfg.optLong("accessExpiresAt", 0L)
        if (!forceRefresh && access.isNotEmpty() && (expiry == 0L || expiry - nowSec > 60)) return access
        val refresh = cfg.optString("refreshToken")
        require(refresh.isNotEmpty()) { "请先使用 OAuth 登录 Kimi Code" }
        val region = cfg.optString("region", "mainland-cn")
        val profile = OAuthProfile.of(region)
        val response = ApiHttp.request(
            "${profile.oauthHost}/api/oauth/token",
            method = "POST",
            form = mapOf("client_id" to clientId, "grant_type" to "refresh_token", "refresh_token" to refresh),
            headers = DeviceIdentity.headers(context)
        )
        if (response.status != 200) {
            throw IllegalStateException(errorMessage(response.body, "登录凭证已过期，请重新 OAuth 登录"))
        }
        saveTokens(cfg, response.body, nowSec)
        store.save(cfg.toString())
        cfg.optString("accessToken")
    }

    fun saveTokens(cfg: JSONObject, body: String, nowSec: Long = System.currentTimeMillis() / 1000) {
        val data = JSONObject(body)
        val access = data.optString("access_token")
        val refresh = data.optString("refresh_token")
        require(access.isNotEmpty()) { "Token 响应缺少 access_token" }
        val expiresIn = data.optLong("expires_in", 900L).let { if (it > 0) it else 900L }
        cfg.put("accessToken", access)
        if (refresh.isNotEmpty()) cfg.put("refreshToken", refresh)
        cfg.put("expiresIn", expiresIn)
        cfg.put("accessExpiresAt", nowSec + expiresIn)
    }

    fun clientId(): String = clientId

    fun errorMessage(body: String, fallback: String): String = try {
        val obj = JSONObject(body)
        obj.optString("error_description").ifBlank {
            obj.optString("message").ifBlank {
                when (val e = obj.opt("error")) {
                    is JSONObject -> e.optString("message")
                    else -> e?.toString().orEmpty()
                }
            }
        }.ifBlank { fallback }
    } catch (_: Exception) { fallback }

    fun profileHeaders(context: Context): Map<String, String> = DeviceIdentity.headers(context)
}

object OAuthDeviceLogin {
    private var active: Flow? = null
    private data class Flow(
        val region: String,
        val deviceCode: String,
        val userCode: String,
        val verificationUri: String,
        val verificationUriComplete: String,
        var interval: Int,
        val expiresAt: Long,
        var lastPollAt: Long = 0L
    )

    fun start(context: Context, region: String): JSONObject {
        val actualRegion = if (region == "global") "global" else "mainland-cn"
        val profile = OAuthProfile.of(actualRegion)
        val response = ApiHttp.request(
            "${profile.oauthHost}/api/oauth/device_authorization",
            method = "POST",
            form = mapOf("client_id" to TokenManager.clientId()),
            headers = TokenManager.profileHeaders(context)
        )
        if (response.status != 200) {
            throw IllegalStateException(TokenManager.errorMessage(response.body, "OAuth 设备授权请求失败 (HTTP ${response.status})"))
        }
        val data = JSONObject(response.body)
        val deviceCode = data.optString("device_code")
        val userCode = data.optString("user_code")
        val complete = data.optString("verification_uri_complete").ifBlank { data.optString("verification_uri") }
        val baseUri = data.optString("verification_uri").ifBlank { complete }
        require(deviceCode.isNotEmpty() && userCode.isNotEmpty() && Uri.parse(complete).scheme == "https") {
            "OAuth 设备授权响应字段不完整"
        }
        val interval = data.optInt("interval", 5).coerceIn(2, 30)
        val expiresIn = data.optLong("expires_in", 900L).coerceAtLeast(60L)
        val flow = Flow(actualRegion, deviceCode, userCode, baseUri, complete, interval, System.currentTimeMillis() + expiresIn * 1000)
        active = flow
        return pendingJson(flow).put("interval", interval)
    }

    fun poll(context: Context): JSONObject {
        val flow = active ?: return JSONObject().put("status", "expired").put("message", "登录流程已结束，请重新发起")
        val now = System.currentTimeMillis()
        if (now >= flow.expiresAt) {
            active = null
            return JSONObject().put("status", "expired")
        }
        if (now - flow.lastPollAt < flow.interval * 1000L - 200) return pendingJson(flow)
        flow.lastPollAt = now
        val profile = OAuthProfile.of(flow.region)
        val response = ApiHttp.request(
            "${profile.oauthHost}/api/oauth/token",
            method = "POST",
            form = mapOf(
                "client_id" to TokenManager.clientId(),
                "device_code" to flow.deviceCode,
                "grant_type" to "urn:ietf:params:oauth:grant-type:device_code"
            ),
            headers = TokenManager.profileHeaders(context)
        )
        val data = try { JSONObject(response.body) } catch (_: Exception) { JSONObject() }
        if (response.status == 200 && data.optString("access_token").isNotEmpty()) {
            synchronized(CredentialLock) {
                val cfg = ConfigStore(context).json()
                TokenManager.saveTokens(cfg, response.body)
                cfg.put("region", flow.region)
                ConfigStore(context).save(cfg.toString())
            }
            active = null
            return try {
                val info = RCSession.establish(context)
                JSONObject()
                    .put("status", "authenticated")
                    .put("userCode", flow.userCode)
                    .put("accountName", info.optString("accountName"))
                    .put("remoteDeviceAlias", info.optString("alias"))
                    .put("remoteUrl", info.optString("remoteUrl"))
            } catch (e: Exception) {
                JSONObject().put("status", "error")
                    .put("message", e.message ?: "网页会话初始化失败")
            }
        }
        val code = data.optString("error")
        when (code) {
            "authorization_pending" -> return pendingJson(flow)
            "slow_down" -> {
                flow.interval = (flow.interval + 5).coerceAtMost(60)
                return pendingJson(flow).put("interval", flow.interval)
            }
            "access_denied" -> {
                active = null
                return JSONObject().put("status", "denied")
            }
            "expired_token" -> {
                active = null
                return JSONObject().put("status", "expired")
            }
        }
        return JSONObject().put("status", "error")
            .put("message", TokenManager.errorMessage(response.body, "OAuth 授权失败 (HTTP ${response.status})"))
    }

    private fun pendingJson(flow: Flow) = JSONObject()
        .put("status", "pending")
        .put("userCode", flow.userCode)
        .put("verificationUrl", flow.verificationUriComplete)
        .put("verificationUri", flow.verificationUri)
        .put("interval", flow.interval)
        .put("expiresIn", maxOf(0L, (flow.expiresAt - System.currentTimeMillis()) / 1000))
        .put("region", flow.region)

    fun cancel() {
        active = null
    }
}

object RCSession {
    private fun cookieUrl(url: String) = "$url/"

    fun exchange(context: Context) {
        TokenManager.bearer(context, false)
        val cfg = ConfigStore(context).json()
        val profile = OAuthProfile.of(cfg.optString("region", "mainland-cn"))
        val payload = JSONObject()
            .put("access_token", cfg.optString("accessToken"))
            .put("refresh_token", cfg.optString("refreshToken"))
            .put("expires_in", cfg.optLong("expiresIn", 900L))
            .toString()
        val response = ApiHttp.request("${profile.relayOrigin}/auth/exchange", method = "POST", jsonBody = payload)
        val raw = response.headers.filterKeys { it.equals("set-cookie", true) }.flatMap { it.value }
        if (response.status != 204 || raw.isEmpty()) {
            throw IllegalStateException("官方网页会话交换失败 (HTTP ${response.status})")
        }
        CookieStore(context).save(raw)
    }

    fun establish(context: Context): JSONObject {
        exchange(context)
        val cfg = ConfigStore(context).json()
        val profile = OAuthProfile.of(cfg.optString("region", "mainland-cn"))
        try {
            val me = ApiHttp.request("${profile.relayOrigin}/auth/me", cookie = CookieStore(context).headerValue())
            if (me.status == 200) {
                val nickname = JSONObject(me.body).optString("nickname")
                if (nickname.isNotEmpty()) {
                    cfg.put("accountName", nickname)
                    ConfigStore(context).save(cfg.toString())
                }
            }
        } catch (_: Exception) {
        }
        return discoverAndSelect(context)
    }

    fun getDevices(context: Context, retry: Boolean = true): JSONObject {
        var cookies = CookieStore(context).headerValue()
        if (cookies.isEmpty()) {
            exchange(context)
            cookies = CookieStore(context).headerValue()
        }
        val region = ConfigStore(context).json().optString("region", "mainland-cn")
        val origin = OAuthProfile.of(region).relayOrigin
        val response = ApiHttp.request("$origin/v1/remote/devices", cookie = cookies)
        if (response.status in listOf(401, 403) && retry) {
            exchange(context)
            return getDevices(context, false)
        }
        if (response.status != 200) throw IllegalStateException("获取远程设备列表失败 (HTTP ${response.status})")
        return JSONObject(response.body)
    }

    fun discoverAndSelect(context: Context): JSONObject {
        val store = ConfigStore(context)
        val cfg = store.json()
        val region = cfg.optString("region", "mainland-cn")
        val origin = OAuthProfile.of(region).relayOrigin
        val rawDevices = getDevices(context).optJSONArray("devices") ?: JSONArray()
        val online = JSONArray()
        var selectedId = cfg.optString("remoteDeviceId")
        var selectedAlias = cfg.optString("remoteDeviceAlias")
        var selectedFound = false
        for (i in 0 until rawDevices.length()) {
            val d = rawDevices.optJSONObject(i) ?: continue
            if (d.optString("status") != "online") continue
            val id = d.optString("device_id")
            if (id.isEmpty()) continue
            val alias = d.optString("alias").ifBlank { id.take(8) }
            online.put(JSONObject().put("deviceId", id).put("alias", alias)
                .put("platform", d.optString("platform")).put("status", "online"))
            if (id == selectedId) {
                selectedFound = true
                selectedAlias = alias
            }
        }
        if (!selectedFound && online.length() > 0) {
            val first = online.getJSONObject(0)
            selectedId = first.getString("deviceId")
            selectedAlias = first.getString("alias")
            selectedFound = true
        }
        if (!selectedFound) {
            selectedId = ""
            selectedAlias = ""
        }
        val remoteUrl = if (selectedFound) {
            "$origin/devices/${ApiHttp.enc(selectedId)}/?rc=1&from=kimi_code_cli"
        } else "$origin/?rc=1"
        cfg.put("remoteDevices", online)
        cfg.put("remoteDeviceId", selectedId)
        cfg.put("remoteDeviceAlias", selectedAlias)
        cfg.put("remoteUrl", remoteUrl)
        store.save(cfg.toString())
        StateStore(context).updateRemoteUrl(remoteUrl)
        return JSONObject().put("alias", selectedAlias).put("remoteUrl", remoteUrl)
            .put("accountName", cfg.optString("accountName"))
            .put("onlineCount", online.length())
    }

    fun selectDevice(context: Context, deviceId: String) {
        val store = ConfigStore(context)
        val cfg = store.json()
        val devices = cfg.optJSONArray("remoteDevices") ?: JSONArray()
        for (i in 0 until devices.length()) {
            val d = devices.getJSONObject(i)
            if (d.optString("deviceId") == deviceId) {
                val origin = OAuthProfile.of(cfg.optString("region", "mainland-cn")).relayOrigin
                val url = "$origin/devices/${ApiHttp.enc(deviceId)}/?rc=1&from=kimi_code_cli"
                cfg.put("remoteDeviceId", deviceId)
                cfg.put("remoteDeviceAlias", d.optString("alias"))
                cfg.put("remoteUrl", url)
                store.save(cfg.toString())
                StateStore(context).updateRemoteUrl(url)
                return
            }
        }
        throw IllegalArgumentException("所选设备不在当前在线列表中")
    }

    fun applyWebCookies(context: android.content.Context, url: String) {
        val manager = android.webkit.CookieManager.getInstance()
        manager.setAcceptCookie(true)
        val uri = Uri.parse(url)
        val origin = "${uri.scheme}://${uri.host}" + (if (uri.port > 0) ":${uri.port}" else "")
        val base = cookieUrl(origin.removeSuffix("/"))
        for (raw in CookieStore(context).rawCookies()) {
            manager.setCookie(base, raw)
        }
        manager.flush()
    }

    fun clearWebCookies() {
        val manager = android.webkit.CookieManager.getInstance()
        manager.setCookie("https://code-rc.kimi.com", "removed=1; Max-Age=0; Path=/")
        manager.removeAllCookies(null)
        manager.flush()
    }

    fun logout(context: Context) {
        val cfg = ConfigStore(context).json()
        val origin = OAuthProfile.of(cfg.optString("region", "mainland-cn")).relayOrigin
        val cookie = CookieStore(context).headerValue()
        if (cookie.isNotEmpty()) {
            try { ApiHttp.request("$origin/auth/logout", method = "POST", cookie = cookie) } catch (_: Exception) {}
        }
        CookieStore(context).clear()
        cfg.put("accessToken", "")
        cfg.put("refreshToken", "")
        cfg.put("accessExpiresAt", 0L)
        cfg.put("accountName", "")
        cfg.put("remoteDevices", JSONArray())
        cfg.put("remoteDeviceId", "")
        cfg.put("remoteDeviceAlias", "")
        cfg.put("remoteUrl", "")
        ConfigStore(context).save(cfg.toString())
        StateStore(context).clear()
        clearWebCookies()
    }
}
