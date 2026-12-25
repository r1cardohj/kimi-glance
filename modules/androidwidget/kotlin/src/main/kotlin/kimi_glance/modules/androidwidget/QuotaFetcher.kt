package kimi_glance.modules.androidwidget

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.abs
import kotlin.math.max

object QuotaFetcher {
    fun fetch(context: Context): JSONObject {
        val cfg = ConfigStore(context).json()
        val profile = OAuthProfile.of(cfg.optString("region", "mainland-cn"))
        val payload = getWithToken(context, "${profile.apiBase}/usages")
        var five = parseQuotaEntry(payload.optJSONObject("usages")?.optJSONObject("limit_5h"))
        val fiveLimit = parseLimitsWindow(payload.optJSONArray("limits"), 5 * 3600)
        if (fiveLimit != null && (!five.present || fiveLimit.hasCounts)) five = fiveLimit
        var seven = parseQuotaEntry(payload.optJSONObject("usages")?.optJSONObject("limit_7d"))
        val sevenLimit = parseLimitsWindow(payload.optJSONArray("limits"), 7 * 86400)
        if (sevenLimit != null && !seven.present) seven = sevenLimit
        val month = parseQuotaEntry(payload.optJSONObject("usages")?.optJSONObject("limit_month_total"))
        val code = parseQuotaEntry(payload.optJSONObject("usages")?.optJSONObject("limit_month_code"))
        require(five.present || month.present || seven.present) { "接口响应中没有可用的额度窗口数据" }
        var planName = "Kimi Code"
        try {
            planName = getWithToken(context, "${profile.apiBase}/me").optString("user_level_name").ifBlank { planName }
        } catch (_: Exception) {
        }
        val kimiRatio = if (month.present) max(0.0, month.usedRatio - code.usedRatio) else 0.0
        return JSONObject()
            .put("hasData", true)
            .put("planName", planName)
            .put("limit5h", five.toJson())
            .put("limit7d", seven.toJson())
            .put("monthTotal", month.toJson())
            .put("monthCode", code.toJson())
            .put("monthKimiRatio", kimiRatio)
            .put("remoteUrl", cfg.optString("remoteUrl"))
    }

    private fun getWithToken(context: Context, url: String): JSONObject {
        var response = ApiHttp.request(url, bearer = TokenManager.bearer(context, false))
        if (response.status == 401) {
            response = ApiHttp.request(url, bearer = TokenManager.bearer(context, true))
        }
        if (response.status != 200) {
            throw IllegalStateException(TokenManager.errorMessage(response.body, "额度接口请求失败 (HTTP ${response.status})"))
        }
        return JSONObject(response.body)
    }

    private data class Window(
        val present: Boolean,
        val usedRatio: Double,
        val used: Long,
        val limit: Long,
        val remaining: Long,
        val hasCounts: Boolean,
        val resetTime: String
    ) {
        fun toJson() = JSONObject()
            .put("present", present)
            .put("usedRatio", usedRatio)
            .put("used", used)
            .put("limit", limit)
            .put("remaining", remaining)
            .put("hasCounts", hasCounts)
            .put("resetTime", resetTime)
    }

    private fun parseQuotaEntry(value: JSONObject?): Window {
        if (value == null || !value.has("used_ratio")) return Window(false, 0.0, 0, 0, 0, false, "")
        return Window(
            true,
            value.optDouble("used_ratio", 0.0).coerceIn(0.0, 1.0),
            value.optLong("used", 0), value.optLong("limit", 0), value.optLong("remaining", 0), false,
            value.optString("reset_time", value.optString("resetTime", ""))
        )
    }

    private fun parseLimitsWindow(array: JSONArray?, targetSeconds: Long): Window? {
        if (array == null) return null
        var best: Window? = null
        var bestDiff = Long.MAX_VALUE
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            val window = item.optJSONObject("window") ?: continue
            val seconds = windowSeconds(window)
            val diff = abs(seconds - targetSeconds)
            if (seconds <= 0 || diff > targetSeconds / 10 || diff >= bestDiff) continue
            val detail = item.optJSONObject("detail") ?: continue
            val limit = detail.optLong("limit", 0)
            var used = detail.optLong("used", 0)
            val remaining = detail.optLong("remaining", 0)
            val ratio: Double
            if (limit > 0) {
                if (!detail.has("used") && limit > remaining) used = limit - remaining
                ratio = used.toDouble() / limit
            } else if (detail.has("used_ratio")) {
                ratio = detail.optDouble("used_ratio")
            } else continue
            best = Window(true, ratio.coerceIn(0.0, 1.0), used, limit, remaining, limit > 0,
                detail.optString("resetTime", detail.optString("reset_time", "")))
            bestDiff = diff
        }
        return best
    }

    private fun windowSeconds(window: JSONObject): Long {
        val duration = window.optLong("duration", 0)
        return when (window.optString("timeUnit").uppercase()) {
            "TIME_UNIT_MINUTE", "MINUTE", "MINUTES" -> duration * 60
            "TIME_UNIT_HOUR", "HOUR", "HOURS" -> duration * 3600
            "TIME_UNIT_SECOND", "SECOND", "SECONDS" -> duration
            "TIME_UNIT_DAY", "DAY", "DAYS" -> duration * 86400
            else -> if (duration <= 1000) duration * 60 else duration
        }
    }
}
