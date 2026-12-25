package kimi_glance.modules.androidwidget

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF

object WidgetVisuals {
    fun progressBar(ratio: Double, dark: Boolean, month: Boolean): Bitmap {
        val bitmap = Bitmap.createBitmap(500, 14, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        paint.color = if (dark) Color.argb(28, 255, 255, 255) else Color.argb(20, 0, 0, 0)
        canvas.drawRoundRect(RectF(0f, 3f, 500f, 11f), 4f, 4f, paint)
        val width = (500f * ratio.coerceIn(0.0, 1.0)).toFloat()
        if (width > 0f) {
            paint.color = when {
                ratio >= 0.95 -> if (dark) Color.rgb(255, 92, 84) else Color.rgb(224, 49, 49)
                ratio >= 0.80 -> if (dark) Color.rgb(240, 170, 32) else Color.rgb(230, 150, 16)
                else -> if (month) Color.rgb(32, 140, 255) else Color.rgb(22, 119, 255)
            }
            canvas.drawRoundRect(RectF(0f, 1f, maxOf(width, 16f), 13f), 6f, 6f, paint)
        }
        return bitmap
    }

    fun statusDot(color: Int): Bitmap {
        val bitmap = Bitmap.createBitmap(24, 24, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        paint.color = color
        canvas.drawCircle(12f, 12f, 11f, paint)
        return bitmap
    }
}
