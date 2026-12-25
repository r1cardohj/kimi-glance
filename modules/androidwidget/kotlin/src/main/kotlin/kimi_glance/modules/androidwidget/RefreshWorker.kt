package kimi_glance.modules.androidwidget

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import java.util.concurrent.TimeUnit

class QuotaRefreshWorker(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        val store = StateStore(applicationContext)
        return try {
            val state = QuotaFetcher.fetch(applicationContext)
            store.saveSuccess(state)
            try {
                RCSession.discoverAndSelect(applicationContext)
            } catch (_: Exception) {
            }
            QuotaWidgetProvider.renderAll(applicationContext)
            Result.success()
        } catch (e: Exception) {
            store.saveError(e.message ?: e.javaClass.simpleName)
            QuotaWidgetProvider.renderAll(applicationContext)
            if (runAttemptCount < 2) Result.retry() else Result.failure()
        }
    }
}

object RefreshScheduler {
    private const val periodicName = "kimi_glance_widget_periodic"
    private const val immediateName = "kimi_glance_widget_immediate"

    fun schedule(context: Context) {
        val minutes = ConfigStore(context).json().optInt("intervalMinutes", 15).coerceIn(15, 1440)
        val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
        val request = PeriodicWorkRequestBuilder<QuotaRefreshWorker>(minutes.toLong(), TimeUnit.MINUTES)
            .setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()
        WorkManager.getInstance(context).enqueueUniquePeriodicWork(
            periodicName, ExistingPeriodicWorkPolicy.UPDATE, request
        )
    }

    fun cancelPeriodic(context: Context) {
        WorkManager.getInstance(context).cancelUniqueWork(periodicName)
    }

    fun refreshNow(context: Context) {
        val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
        val request = OneTimeWorkRequestBuilder<QuotaRefreshWorker>()
            .setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()
        WorkManager.getInstance(context).enqueueUniqueWork(immediateName, ExistingWorkPolicy.REPLACE, request)
    }
}
