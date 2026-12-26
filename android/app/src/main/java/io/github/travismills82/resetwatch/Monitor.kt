package io.github.travismills82.resetwatch

import android.app.Application
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.os.Handler
import android.os.Looper
import androidx.core.content.edit
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.io.File
import java.time.LocalTime
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicLong

internal object NativeMonitor {
    init { System.loadLibrary("resetwatch") }
    external fun run(id: Long, request: ByteArray): ByteArray?
    external fun cancel(id: Long)
}

data class WatchState(
    val data: MonitorData = MonitorData(),
    val preferences: Preferences = Preferences(),
    val busy: Boolean = false,
    val ready: Boolean = false,
    val alertsAllowed: Boolean = false,
    val scheduled: Boolean = false,
    val error: String = "",
    val notice: String = "",
)

class WatchApplication : Application() {
    val monitor by lazy { Monitor(this) }
}

// The dashboard and JobService live in one process. Use one short-lived worker
// queue for both. Go rechecks the persistent poll deadline after every dequeue.
class Monitor(private val context: Context) {
    private val worker = Executors.newSingleThreadExecutor()
    private val sequence = AtomicLong()
    private val file = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
    private val alerts by lazy { Alerts(context) }
    private val stored = runCatching { Preferences.fromJson(file.getString("options", null) ?: "{}") }
    private val mutable = MutableStateFlow(
        WatchState(
            preferences = stored.getOrElse { Preferences(paused = true) },
            notice = if (stored.isFailure) "Settings could not be read. Alerts are paused." else "",
        )
    )
    val state = mutable.asStateFlow()

    fun resume() {
        worker.execute {
            mutable.update { it.copy(alertsAllowed = alerts.allowed()) }
            schedule()
        }
        if (!mutable.value.ready) submit("read")
        submit("auto")
    }

    fun save(prefs: Preferences) {
        val previous = mutable.value.preferences
        if (prefs == previous) return
        file.edit { putString("options", prefs.toJson().toString()) }
        mutable.update { it.copy(preferences = prefs) }
        if (prefs.interval != previous.interval || prefs.background != previous.background) worker.execute { schedule() }
        if (prefs.news != previous.news) submit("read")
    }

    fun notifyUser(message: String) = mutable.update { it.copy(notice = message) }
    fun testAlert() = notifyUser(if (alerts.test()) "Test notification posted" else "Enable notifications in Android settings first.")

    private fun schedule() {
        val prefs = mutable.value.preferences
        val scheduled = runCatching {
            val scheduler = context.getSystemService(JobScheduler::class.java)
            val existing = scheduler.getPendingJob(JOB_ID)
            val interval = prefs.interval * 60_000L
            when {
                !prefs.background -> {
                    if (existing != null) scheduler.cancel(JOB_ID)
                    false
                }
                existing != null && existing.intervalMillis == interval -> true
                else -> {
                    val job = JobInfo.Builder(JOB_ID, ComponentName(context, CheckJob::class.java))
                        .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                        .setPersisted(true)
                        .setPeriodic(interval)
                        .build()
                    scheduler.schedule(job) == JobScheduler.RESULT_SUCCESS
                }
            }
        }.getOrDefault(false)
        mutable.update { it.copy(scheduled = scheduled) }
    }

    fun refresh() {
        if (!state.value.busy) submit("refresh")
    }

    fun checkIfDue() {
        val s = state.value
        if (s.ready && !s.busy && System.currentTimeMillis() - s.data.lastAttempt !in 0 until FOREGROUND_MINUTES * 60_000L) {
            submit("auto")
        }
    }

    class Check(private val id: Long) {
        @Volatile var stopped = false
            private set
        @Volatile var running = false

        fun stop() {
            stopped = true
            if (running) NativeMonitor.cancel(id)
        }
    }

    fun submit(operation: String, complete: (() -> Unit)? = null): Check {
        val id = sequence.incrementAndGet()
        val check = Check(id)
        worker.execute {
            try {
                if (check.stopped || (operation == "job" && !state.value.preferences.background)) return@execute
                val current = state.value
                val prefs = current.preferences
                if (operation == "auto" && current.ready &&
                    System.currentTimeMillis() - current.data.lastAttempt in 0 until FOREGROUND_MINUTES * 60_000L) return@execute

                val permitted = alerts.allowed()
                mutable.update { it.copy(busy = operation != "read", alertsAllowed = permitted) }
                val req = prefs.request(File(context.noBackupFilesDir, "monitor").absolutePath, operation, permitted)
                check.running = true
                if (check.stopped) return@execute
                val result = NativeMonitor.run(id, req) ?: error("Monitor unavailable")
                check.running = false
                if (check.stopped) return@execute
                val reply = Reply.parse(result)
                if (reply.error.isNotEmpty()) {
                    mutable.update { it.copy(error = reply.error) }
                    return@execute
                }

                val latest = state.value.preferences
                val messages = reply.alerts.filter(latest::allows)
                val deliveryFailed = messages.isNotEmpty() && !latest.paused &&
                    !latest.inQuietHours(LocalTime.now()) && !alerts.deliver(messages)
                mutable.update {
                    it.copy(
                        data = reply.data,
                        ready = true,
                        error = "",
                        notice = when {
                            deliveryFailed -> "Android blocked alert delivery. Check notification settings."
                            reply.notice.isNotEmpty() -> reply.notice
                            operation == "refresh" && reply.checked -> "Checked ${reply.data.online} of ${reply.data.sources.size} sources successfully"
                            else -> it.notice
                        }
                    )
                }
            } catch (_: Exception) {
                mutable.update { it.copy(error = "Check failed. Saved history is still available.") }
            } catch (_: LinkageError) {
                mutable.update { it.copy(error = "The monitoring library could not load for this device.") }
            } finally {
                check.running = false
                mutable.update { it.copy(busy = false) }
                complete?.invoke()
            }
        }
        return check
    }

    companion object { const val JOB_ID = 5162 }
}

class CheckJob : JobService() {
    private var active: Monitor.Check? = null
    private val main = Handler(Looper.getMainLooper())

    override fun onStartJob(params: JobParameters): Boolean {
        val monitor = (application as WatchApplication).monitor
        lateinit var check: Monitor.Check
        check = monitor.submit("job") {
            main.post {
                if (active === check) {
                    active = null
                    jobFinished(params, false)
                }
            }
        }
        active = check
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        active?.stop()
        active = null
        return true
    }
}
