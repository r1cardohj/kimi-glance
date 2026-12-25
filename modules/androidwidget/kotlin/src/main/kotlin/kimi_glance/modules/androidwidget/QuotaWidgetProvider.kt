package kimi_glance.modules.androidwidget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.widget.RemoteViews
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.time.Instant
import java.util.Date
import java.util.Locale
import kotlin.math.roundToInt

class QuotaWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        renderAll(context)
        RefreshScheduler.refreshNow(context)
    }

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == ACTION_REFRESH) {
            RefreshScheduler.refreshNow(context)
            renderAll(context)
            return
        }
        super.onReceive(context, intent)
    }

    companion object {
        const val ACTION_REFRESH = "kimi_glance.modules.androidwidget.REFRESH"

        fun renderAll(context: Context) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, QuotaWidgetProvider::class.java))
            if (ids.isEmpty()) return
            val views = buildViews(context)
            ids.forEach { manager.updateAppWidget(it, views) }
        }

        private fun buildViews(context: Context): RemoteViews {
            val config = ConfigStore(context).json()
            val store = StateStore(context)
            val dark = when (config.optString("theme")) {
                "dark" -> true
                "light" -> false
                else -> (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
            }
            val views = RemoteViews(context.packageName, R.layout.kg_widget)
            views.setImageViewResource(R.id.kg_bg, if (dark) R.drawable.kg_glass_bg_dark else R.drawable.kg_glass_bg_light)

            val primary = if (dark) 0xFFF5F7FA.toInt() else 0xFF1C1C1E.toInt()
            val secondary = if (dark) 0xB3FFFFFF.toInt() else 0xA61C1C1E.toInt()
            val muted = if (dark) 0x80FFFFFF.toInt() else 0x731C1C1E
            val accent = if (dark) 0xFF6BB0FF.toInt() else 0xFF1677FF.toInt()
            views.setTextColor(R.id.kg_five_label, secondary)
            views.setTextColor(R.id.kg_month_label, secondary)
            views.setTextColor(R.id.kg_five_reset, muted)
            views.setTextColor(R.id.kg_month_reset, muted)
            views.setTextColor(R.id.kg_top_title, muted)
            views.setTextColor(R.id.kg_clock, muted)
            views.setTextColor(R.id.kg_remote, accent)
            views.setTextColor(R.id.kg_plan, if (dark) 0xFF8CC2FF.toInt() else accent)
            views.setInt(R.id.kg_session_panel, "setBackgroundResource",
                if (dark) R.drawable.kg_glass_panel_dark else R.drawable.kg_glass_panel_light)

            val launch = context.packageManager.getLaunchIntentForPackage(context.packageName)
                ?: Intent().setClassName(context.packageName, "dev.mygo.MyGoActivity")
            launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            views.setOnClickPendingIntent(R.id.kg_root, activityPending(context, 1, launch))
            views.setOnClickPendingIntent(R.id.kg_refresh, PendingIntent.getBroadcast(
                context, 2,
                Intent(context, QuotaWidgetProvider::class.java).setAction(ACTION_REFRESH),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            ))

            val root = JSONObject(store.read())
            val five = root.optJSONObject("limit5h") ?: JSONObject()
            val month = root.optJSONObject("monthTotal") ?: JSONObject()
            val fivePresent = five.optBoolean("present", false)
            val monthPresent = month.optBoolean("present", false)
            val fiveRatio = if (fivePresent) five.optDouble("usedRatio", 0.0).coerceIn(0.0, 1.0) else 0.0
            val monthRatio = if (monthPresent) month.optDouble("usedRatio", 0.0).coerceIn(0.0, 1.0) else 0.0
            views.setTextViewText(R.id.kg_plan, root.optString("planName", "Kimi").ifBlank { "Kimi" })
            views.setTextViewText(R.id.kg_five_pct, if (fivePresent) percent(fiveRatio, false) else "--")
            views.setTextViewText(R.id.kg_month_pct, if (monthPresent) percent(monthRatio, false) else "--")
            views.setImageViewBitmap(R.id.kg_five_bar, WidgetVisuals.progressBar(fiveRatio, dark, false))
            views.setImageViewBitmap(R.id.kg_month_bar, WidgetVisuals.progressBar(monthRatio, dark, true))
            views.setTextViewText(R.id.kg_five_reset, resetLabel(five.optString("resetTime"), "滚动窗口"))
            views.setTextViewText(R.id.kg_month_reset, resetLabel(month.optString("resetTime"), "共享额度"))
            views.setInt(R.id.kg_five_pct, "setTextColor", severityColor(fiveRatio, primary, dark))
            views.setInt(R.id.kg_month_pct, "setTextColor", severityColor(monthRatio, primary, dark))

            val error = root.optString("error", "")
            val sessions = root.optJSONObject("sessions")
            val running = sessions?.optInt("running", 0) ?: 0
            val approval = sessions?.optInt("approval", 0) ?: 0
            val question = sessions?.optInt("question", 0) ?: 0
            val topTitle = sessions?.optString("topTitle", "").orEmpty()
            val summaryColor: Int
            val summary: String
            val dotColor: Int
            when {
                approval > 0 -> {
                    summary = "等待审批 $approval"
                    summaryColor = if (dark) 0xFFE8B84B.toInt() else 0xFFA66A00.toInt()
                    dotColor = summaryColor
                }
                question > 0 -> {
                    summary = "等待回答 $question"
                    summaryColor = if (dark) 0xFFE8B84B.toInt() else 0xFFA66A00.toInt()
                    dotColor = summaryColor
                }
                running > 0 -> {
                    summary = "$running 个会话运行中"
                    summaryColor = accent
                    dotColor = accent
                }
                config.optBoolean("showSessions", true) && sessions != null -> {
                    summary = "暂无运行会话"
                    summaryColor = secondary
                    dotColor = if (dark) 0xFF6EE7A0.toInt() else 0xFF2EB85C.toInt()
                }
                else -> {
                    summary = "云端额度已连接"
                    summaryColor = secondary
                    dotColor = when {
                        error.isNotEmpty() -> if (dark) 0xFFE8B84B.toInt() else 0xFFD69E2E.toInt()
                        store.lastSuccess() > 0 -> if (dark) 0xFF6EE7A0.toInt() else 0xFF2EB85C.toInt()
                        else -> muted
                    }
                }
            }
            views.setInt(R.id.kg_summary, "setTextColor", summaryColor)
            views.setTextViewText(R.id.kg_summary, summary)
            views.setImageViewBitmap(R.id.kg_dot, WidgetVisuals.statusDot(dotColor))
            views.setTextViewText(R.id.kg_top_title, topTitle.take(36))

            val remoteUrl = root.optString("remoteUrl").ifBlank { config.optString("remoteUrl") }
            views.setTextViewText(R.id.kg_clock, when {
                error.isNotEmpty() -> "刷新失败 · 缓存 ${clock(store.lastSuccess())}"
                store.lastSuccess() > 0 -> clock(store.lastSuccess())
                else -> "等待刷新"
            })
            val remoteIntent = if (remoteUrl.isNotBlank()) {
                Intent(context, RemoteWebActivity::class.java)
                    .putExtra("url", remoteUrl)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            } else launch
            views.setOnClickPendingIntent(R.id.kg_remote, activityPending(context, 3, remoteIntent))
            return views
        }

        private fun activityPending(context: Context, requestCode: Int, intent: Intent): PendingIntent =
            PendingIntent.getActivity(
                context, requestCode, intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )

        private fun percent(ratio: Double, decimals: Boolean): String =
            if (decimals) String.format(Locale.CHINA, "%.1f%%", ratio * 100)
            else "${(ratio * 100).roundToInt()}%"

        private fun severityColor(ratio: Double, normal: Int, dark: Boolean): Int = when {
            ratio >= 0.95 -> if (dark) 0xFFF85149.toInt() else 0xFFC0392B.toInt()
            ratio >= 0.8 -> if (dark) 0xFFD29922.toInt() else 0xFF96590A.toInt()
            else -> normal
        }

        private fun resetLabel(raw: String, fallback: String): String {
            if (raw.isBlank()) return fallback
            return try {
                val seconds = (Instant.parse(raw).toEpochMilli() - System.currentTimeMillis()) / 1000
                if (seconds <= 0) return "即将重置"
                val days = seconds / 86400
                if (days >= 1) return "${days}天后重置"
                val hours = seconds / 3600
                val minutes = (seconds % 3600) / 60
                when {
                    hours > 0 -> "${hours}小时${minutes}分后重置"
                    minutes > 0 -> "${minutes}分钟后重置"
                    else -> "即将重置"
                }
            } catch (_: Exception) {
                fallback
            }
        }

        private fun clock(millis: Long): String =
            if (millis <= 0) "--:--" else SimpleDateFormat("HH:mm", Locale.CHINA).format(Date(millis))
    }
}
