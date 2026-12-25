package kimi_glance.modules.androidwidget

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import java.security.KeyStore
import java.time.Instant
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

private object SecretBox {
    private const val alias = "kimiglance.widget.config.v1"

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(alias, null) as? SecretKey)?.let { return it }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build()
        )
        return generator.generateKey()
    }

    fun encrypt(value: String): String {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val data = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        return Base64.encodeToString(cipher.iv, Base64.NO_WRAP) + ":" +
            Base64.encodeToString(data, Base64.NO_WRAP)
    }

    fun decrypt(value: String): String {
        val parts = value.split(':', limit = 2)
        require(parts.size == 2) { "配置密文格式无效" }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, Base64.decode(parts[0], Base64.NO_WRAP)))
        return String(cipher.doFinal(Base64.decode(parts[1], Base64.NO_WRAP)), Charsets.UTF_8)
    }
}

object OAuthProfile {
    fun of(region: String): Profile = if (region == "global") {
        Profile("global", "https://auth.kimi.ai", "https://api.kimi.ai/coding/v1", "https://code-rc.kimi.ai")
    } else {
        Profile("mainland-cn", "https://auth.kimi.com", "https://api.kimi.com/coding/v1", "https://code-rc.kimi.com")
    }

    data class Profile(val region: String, val oauthHost: String, val apiBase: String, val relayOrigin: String)
}

class ConfigStore(private val context: Context) {
    private val prefs = context.getSharedPreferences("kg_widget_config", Context.MODE_PRIVATE)

    fun read(): String {
        val encrypted = prefs.getString("config", null) ?: return defaults().toString()
        return try {
            normalize(JSONObject(SecretBox.decrypt(encrypted))).toString()
        } catch (_: Exception) {
            defaults().toString()
        }
    }

    fun save(raw: String) {
        val normalized = normalize(JSONObject(raw))
        prefs.edit().putString("config", SecretBox.encrypt(normalized.toString())).apply()
    }

    fun json(): JSONObject = JSONObject(read())

    private fun defaults() = JSONObject()
        .put("region", "mainland-cn")
        .put("theme", "system")
        .put("intervalMinutes", 15)
        .put("showSessions", true)
        .put("remoteUrl", "")
        .put("remoteDeviceId", "")
        .put("remoteDeviceAlias", "")
        .put("accountName", "")
        .put("accessToken", "")
        .put("refreshToken", "")
        .put("accessExpiresAt", 0L)
        .put("expiresIn", 900L)
        .put("deviceId", "")
        .put("remoteDevices", JSONArray())

    private fun normalize(value: JSONObject): JSONObject {
        val out = defaults()
        val names = mutableListOf<String>()
        val keys = out.keys()
        while (keys.hasNext()) names.add(keys.next())
        for (key in names) if (value.has(key)) out.put(key, value.opt(key))
        if (out.optString("region") !in listOf("mainland-cn", "global")) out.put("region", "mainland-cn")
        if (out.optString("theme") !in listOf("system", "dark", "light")) out.put("theme", "system")
        out.put("intervalMinutes", out.optInt("intervalMinutes", 15).coerceIn(15, 1440))
        if (out.opt("remoteDevices") !is JSONArray) out.put("remoteDevices", JSONArray())
        return out
    }
}

class CookieStore(private val context: Context) {
    private val prefs = context.getSharedPreferences("kg_widget_rc_cookie", Context.MODE_PRIVATE)

    fun save(rawCookies: List<String>) {
        val array = JSONArray()
        rawCookies.forEach { array.put(it) }
        prefs.edit().putString("cookies", SecretBox.encrypt(array.toString())).apply()
    }

    fun rawCookies(): List<String> {
        val encrypted = prefs.getString("cookies", null) ?: return emptyList()
        return try {
            val array = JSONArray(SecretBox.decrypt(encrypted))
            List(array.length()) { array.getString(it) }
        } catch (_: Exception) {
            emptyList()
        }
    }

    fun headerValue(): String = rawCookies().joinToString("; ") { it.substringBefore(';').trim() }

    fun clear() {
        prefs.edit().remove("cookies").apply()
    }
}

class StateStore(private val context: Context) {
    private val prefs = context.getSharedPreferences("kg_widget_state", Context.MODE_PRIVATE)

    fun saveSuccess(state: JSONObject) {
        state.put("fetchedAt", Instant.now().toString())
        prefs.edit()
            .putString("state", state.toString())
            .putLong("lastSuccess", System.currentTimeMillis())
            .putString("error", "")
            .apply()
    }

    fun saveError(error: String) {
        prefs.edit().putString("error", error.take(180)).apply()
    }

    fun updateRemoteUrl(url: String) {
        val root = try { JSONObject(prefs.getString("state", "{}")) } catch (_: Exception) { JSONObject() }
        root.put("remoteUrl", url)
        prefs.edit().putString("state", root.toString()).apply()
    }

    fun clear() {
        prefs.edit().clear().apply()
    }

    fun lastSuccess(): Long = prefs.getLong("lastSuccess", 0L)

    fun error(): String = prefs.getString("error", "") ?: ""

    fun read(): String {
        val raw = prefs.getString("state", null)
        val root = if (raw == null) {
            JSONObject().put("hasData", false)
                .put("limit5h", JSONObject().put("present", false))
                .put("monthTotal", JSONObject().put("present", false))
        } else JSONObject(raw)
        val error = error()
        root.put("error", error)
        root.put("stale", error.isNotEmpty() && raw != null)
        root.put("lastSuccess", lastSuccess())
        return root.toString()
    }
}
