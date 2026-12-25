package kimi_glance.modules.androidwidget

import android.content.Context
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.security.SecureRandom

object ApiHttp {
    data class Result(val status: Int, val body: String, val headers: Map<String, List<String>> = emptyMap())

    fun request(
        urlString: String,
        method: String = "GET",
        form: Map<String, String>? = null,
        json: String? = null,
        bearer: String = "",
        headers: Map<String, String> = emptyMap(),
        followRedirects: Boolean = true
    ): Result {
        val url = URL(urlString)
        val local = url.host == "127.0.0.1" || url.host == "localhost"
        val connection = (if (local) url.openConnection(Proxy.NO_PROXY) else url.openConnection()) as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.connectTimeout = 8000
            connection.readTimeout = 15000
            connection.instanceFollowRedirects = followRedirects
            connection.setRequestProperty("Accept", "application/json")
            if (bearer.isNotEmpty()) connection.setRequestProperty("Authorization", "Bearer $bearer")
            for ((key, value) in headers) connection.setRequestProperty(key, value)
            if (json != null) {
                connection.setRequestProperty("Content-Type", "application/json; charset=utf-8")
                connection.doOutput = true
                connection.outputStream.use { it.write(json.toByteArray(Charsets.UTF_8)) }
            } else if (form != null) {
                connection.setRequestProperty("Content-Type", "application/x-www-form-urlencoded")
                connection.doOutput = true
                connection.outputStream.use { it.write(encodeForm(form).toByteArray(Charsets.UTF_8)) }
            }
            val status = connection.responseCode
            val respHeaders = HashMap<String, List<String>>()
            for ((key, value) in connection.headerFields) {
                if (key != null && value != null) respHeaders[key.lowercase()] = value
            }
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
            return Result(status, text, respHeaders)
        } finally {
            connection.disconnect()
        }
    }

    private fun encodeForm(fields: Map<String, String>): String =
        fields.entries.joinToString("&") { (k, v) -> "${enc(k)}=${enc(v)}" }

    private fun enc(value: String): String = URLEncoder.encode(value, "UTF-8")
}

object DeviceHeaders {
    fun of(context: Context): Map<String, String> {
        val store = ConfigStore(context)
        val cfg = store.json()
        val legacyId = context.getSharedPreferences("kg_device_identity", Context.MODE_PRIVATE)
            .getString("id", null)
        val id = listOf(cfg.optString("deviceId"), legacyId).firstOrNull { !it.isNullOrBlank() } ?: run {
            val bytes = ByteArray(16).also { SecureRandom().nextBytes(it) }
            bytes.joinToString("") { "%02x".format(it) }
        }
        if (cfg.optString("deviceId") != id) {
            cfg.put("deviceId", id)
            store.save(cfg.toString())
        }
        return mapOf("X-Msh-Platform" to "kimi_code_cli", "X-Msh-Version" to "kimi-code/0.40.1", "X-Msh-Device-Id" to id)
    }
}
