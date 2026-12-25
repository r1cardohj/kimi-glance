package kimi_glance.modules.androidwidget

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader

object WidgetVisuals {
    fun glassBackground(dark: Boolean): Bitmap {
        val bitmap = Bitmap.createBitmap(800, 360, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val rect = RectF(1f, 1f, 799f, 359f)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        paint.shader = if (dark) LinearGradient(
            0f, 0f, 800f, 360f,
            Color.rgb(34, 39, 56), Color.rgb(18, 22, 34), Shader.TileMode.CLAMP
        ) else LinearGradient(
            0f, 0f, 800f, 360f,
            Color.rgb(248, 251, 255), Color.rgb(225, 235, 248), Shader.TileMode.CLAMP
        )
        canvas.drawRoundRect(rect, 32f, 32f, paint)

        paint.shader = RadialGradient(
            85f, 35f, 360f,
            if (dark) Color.argb(105, 23, 131, 255) else Color.argb(75, 76, 166, 255),
            Color.TRANSPARENT, Shader.TileMode.CLAMP
        )
        canvas.drawCircle(85f, 35f, 360f, paint)
        paint.shader = RadialGradient(
            710f, 350f, 340f,
            if (dark) Color.argb(65, 154, 118, 255) else Color.argb(50, 176, 138, 255),
            Color.TRANSPARENT, Shader.TileMode.CLAMP
        )
        canvas.drawCircle(710f, 350f, 340f, paint)

        paint.shader = null
        paint.style = Paint.Style.STROKE
        paint.strokeWidth = 2f
        paint.color = if (dark) Color.argb(68, 255, 255, 255) else Color.argb(210, 255, 255, 255)
        canvas.drawRoundRect(RectF(2f, 2f, 798f, 358f), 32f, 32f, paint)
        return bitmap
    }

    fun progressBar(ratio: Double, dark: Boolean, month: Boolean): Bitmap {
        val bitmap = Bitmap.createBitmap(500, 14, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        paint.color = if (dark) Color.argb(48, 255, 255, 255) else Color.argb(42, 15, 35, 60)
        canvas.drawRoundRect(RectF(0f, 0f, 500f, 14f), 7f, 7f, paint)
        val width = (500f * ratio.coerceIn(0.0, 1.0)).toFloat()
        if (width > 0f) {
            val colorStart = when {
                ratio >= 0.95 -> if (dark) Color.rgb(248, 81, 73) else Color.rgb(192, 57, 43)
                ratio >= 0.80 -> if (dark) Color.rgb(210, 153, 34) else Color.rgb(150, 89, 10)
                else -> Color.rgb(23, 131, 255)
            }
            val colorEnd = when {
                ratio >= 0.95 -> Color.rgb(235, 88, 76)
                ratio >= 0.80 -> Color.rgb(225, 172, 62)
                else -> if (month) Color.rgb(74, 163, 255) else Color.rgb(37, 142, 255)
            }
            paint.shader = LinearGradient(0f, 0f, width, 0f, colorStart, colorEnd, Shader.TileMode.CLAMP)
            canvas.drawRoundRect(RectF(0f, 0f, maxOf(width, 14f), 14f), 7f, 7f, paint)
        }
        return bitmap
    }
}
