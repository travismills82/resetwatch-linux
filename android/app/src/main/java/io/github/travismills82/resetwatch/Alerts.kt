package io.github.travismills82.resetwatch

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.net.toUri
import android.os.Build

class Alerts(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)

    init {
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, "ResetWatch announcements", NotificationManager.IMPORTANCE_DEFAULT).apply {
                description = "Public resets, expiry reminders and provider news"
            }
        )
    }

    fun allowed(): Boolean =
        (Build.VERSION.SDK_INT < 33 || context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) ==
            PackageManager.PERMISSION_GRANTED) &&
            manager.areNotificationsEnabled() &&
            manager.getNotificationChannel(CHANNEL)?.importance != NotificationManager.IMPORTANCE_NONE

    fun test() = post("test", "ResetWatch · Test notification", "Your Android alerts are working.", null)

    fun deliver(events: List<Announcement>): Boolean {
        val last = events.lastOrNull() ?: return true
        val title = if (events.size == 1) "${last.provider} · ${last.label}" else "ResetWatch · ${events.size} updates"
        val text = if (events.size == 1) last.text.ifBlank { "Open ResetWatch for details." }
            else events.takeLast(4).asReversed().joinToString("\n") { "${it.provider} · ${it.label}  ${it.text.take(120)}" }
        return post(last.id, title, text, last)
    }

    private fun post(tag: String, title: String, text: String, event: Announcement?): Boolean {
        if (!allowed()) return false
        return try {
            val intent = Intent(context, MainActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra(EVENT_ID, event?.id)
            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            val notification = Notification.Builder(context, CHANNEL)
                .setSmallIcon(R.drawable.ic_stat_reset)
                .setColor(0xFF289985.toInt())
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setCategory(Notification.CATEGORY_EVENT)
                .setContentIntent(PendingIntent.getActivity(context, tag.hashCode(), intent, flags))
                .setAutoCancel(true)
            event?.url?.let(::safeUrl)?.let { url ->
                val source = Intent(Intent.ACTION_VIEW, url.toUri()).addCategory(Intent.CATEGORY_BROWSABLE)
                notification.addAction(
                    Notification.Action.Builder(null, "Open source", PendingIntent.getActivity(context, 0, source, flags)).build()
                )
            }
            manager.notify(tag, 1, notification.build())
            true
        } catch (_: SecurityException) {
            false
        }
    }

    companion object {
        const val EVENT_ID = "announcement"
        const val CHANNEL = "announcements"
    }
}
