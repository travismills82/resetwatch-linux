package io.github.travismills82.resetwatch

import org.json.JSONArray
import org.json.JSONObject
import java.net.URI
import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.TimeZone

const val FOREGROUND_MINUTES = 5
val pollChoices = listOf(15, 30, 60, 120, 360)
val retentionChoices = listOf(30, 90, 180, 365, 0)
val providerNames = listOf("Codex", "Claude", "OpenAI", "Anthropic")
val reminderChoices = listOf(1, 6, 12, 24, 48, 72)

data class Preferences(
    val theme: String = "system",
    val background: Boolean = true,
    val interval: Int = 15,
    val retention: Int = 365,
    val paused: Boolean = false,
    val quiet: Boolean = false,
    val start: String = "22:00",
    val end: String = "07:00",
    val providers: Set<String> = providerNames.toSet(),
    val regular: Boolean = true,
    val banked: Boolean = true,
    val changes: Boolean = true,
    val news: Boolean = true,
    val failures: Boolean = false,
    val reminders: Set<Int> = setOf(1, 24),
) {
    fun inQuietHours(time: LocalTime): Boolean {
        if (!quiet || start == end) return false
        val clock = time.format(DateTimeFormatter.ofPattern("HH:mm", Locale.ROOT))
        return if (start < end) clock >= start && clock < end else clock >= start || clock < end
    }

    fun allows(e: Announcement): Boolean {
        if (e.kind == "Source failure") return failures
        if (e.provider !in providers) return false
        return when (e.kind) {
            "Usage reset" -> regular
            "Banked reset", "Banked expiry reminder" -> banked
            "Company news", "Model release" -> news
            "Reset forecast" -> false
            else -> changes
        }
    }

    fun toJson(): JSONObject = JSONObject().apply {
        put("Theme", theme)
        put("Background", background)
        put("Minutes", interval)
        put("RetentionDays", retention)
        put("Paused", paused)
        put("Quiet", quiet)
        put("Start", start)
        put("End", end)
        put("Providers", JSONObject(providerNames.associateWith { it in providers }))
        put("Regular", regular)
        put("Banked", banked)
        put("Other", changes)
        put("News", news)
        put("SourceFailures", failures)
        put("ReminderHours", JSONArray(reminders.sorted()))
    }

    fun request(path: String, operation: String, permitted: Boolean, zone: TimeZone = TimeZone.getDefault()): ByteArray {
        val settings = toJson().apply {
            put("Paused", paused || !permitted)
            put("QuietStart", if (quiet) start else "")
            put("QuietEnd", if (quiet) end else "")
        }
        return JSONObject()
            .put("Directory", path)
            .put("Operation", operation)
            .put("Zone", zone.id)
            .put("OffsetSeconds", zone.getOffset(System.currentTimeMillis()) / 1000)
            .put("Settings", settings)
            .toString().toByteArray()
    }

    companion object {
        fun fromJson(data: String): Preferences {
            val obj = JSONObject(data)
            val providers = obj.optJSONObject("Providers") ?: JSONObject()
            val reminders = obj.optJSONArray("ReminderHours") ?: JSONArray(listOf(1, 24))
            fun clock(key: String, fallback: String): String =
                obj.optString(key).takeIf { it.matches(Regex("([01][0-9]|2[0-3]):[0-5][0-9]")) } ?: fallback
            return Preferences(
                theme = obj.optString("Theme").takeIf { it in listOf("light", "dark") } ?: "system",
                background = obj.optBoolean("Background", true),
                interval = obj.optInt("Minutes").takeIf { it in pollChoices } ?: 15,
                retention = obj.optInt("RetentionDays", 365).takeIf { it in retentionChoices } ?: 365,
                paused = obj.optBoolean("Paused"),
                quiet = obj.optBoolean("Quiet"),
                start = clock("Start", "22:00"),
                end = clock("End", "07:00"),
                providers = providerNames.filter { providers.optBoolean(it, true) }.toSet(),
                regular = obj.optBoolean("Regular", true),
                banked = obj.optBoolean("Banked", true),
                changes = obj.optBoolean("Other", true),
                news = obj.optBoolean("News", true),
                failures = obj.optBoolean("SourceFailures"),
                reminders = (0 until reminders.length()).map { reminders.optInt(it) }
                    .filter { it in reminderChoices }.toSet()
            )
        }
    }
}

// Open links only in an external handler. Validate the URL again at the device boundary.
fun safeUrl(value: String): String? {
    if (value.length !in 9..4096 || value.any { it.isWhitespace() || it.isISOControl() || it == '\\' }) return null
    val url = runCatching { URI(value) }.getOrNull() ?: return null
    return value.takeIf {
        url.scheme == "https" && !url.host.isNullOrEmpty() && url.userInfo == null &&
            (url.port == -1 || url.port in 1..65535)
    }
}

private fun JSONObject.millis(key: String): Long {
    val value = optString(key)
    if (value.isEmpty() || value.startsWith("0001-")) return 0
    return runCatching { Instant.parse(value).toEpochMilli() }.getOrDefault(0)
}

data class Announcement(
    val id: String,
    val provider: String,
    val kind: String,
    val text: String,
    val date: Long,
    val url: String? = null,
    val scope: String = "",
    val expiry: Long = 0,
    val scheduled: Long = 0,
    val timingVerified: Boolean = false,
    val unverified: Boolean = false,
) {
    val forecast get() = kind == "Reset forecast"
    val banked get() = kind == "Banked reset"
    val estimate get() = scheduled > 0 && (!timingVerified || unverified)
    val verifiedDeadline get() = when {
        unverified || forecast -> 0L
        banked -> expiry
        kind == "Upcoming reset" && timingVerified -> scheduled
        else -> 0L
    }
    val label get() = when {
        forecast -> "Unverified forecast"
        unverified -> "$kind · Unverified"
        estimate -> "$kind · Estimate"
        else -> kind
    }
    fun matches(query: String, providerFilter: String, kindFilter: String) =
        (providerFilter.isEmpty() || providerFilter == provider) &&
            (kindFilter.isEmpty() || kindFilter == kind) &&
            (query.isBlank() || listOf(text, provider, kind, scope).any { it.contains(query.trim(), ignoreCase = true) })

    fun export(): JSONObject = JSONObject().apply {
        put("id", id)
        put("provider", provider)
        put("kind", kind)
        put("text", text)
        put("scope", scope)
        put("source", url)
        if (date > 0) put("announcedAt", Instant.ofEpochMilli(date).toString())
        if (scheduled > 0) put("scheduledAt", Instant.ofEpochMilli(scheduled).toString())
        if (expiry > 0) put("expiresAt", Instant.ofEpochMilli(expiry).toString())
        put("timingVerified", timingVerified)
        put("unverified", unverified)
    }

    companion object {
        fun parse(o: JSONObject) = Announcement(
            id = o.getString("ID"), provider = o.getString("Provider"), kind = o.getString("Kind"),
            text = o.optString("Text"), date = o.millis("Date"), url = safeUrl(o.optString("URL")),
            scope = o.optString("Scope"), expiry = o.millis("Expiry"), scheduled = o.millis("ScheduledAt"),
            timingVerified = o.optBoolean("TimingVerified"), unverified = o.optBoolean("Unverified")
        )
    }
}

data class Source(val name: String, val status: String, val last: Long, val retry: Long) {
    val online get() = status == "Online"
}

data class MonitorData(
    val events: List<Announcement> = emptyList(),
    val sources: List<Source> = emptyList(),
    val lastSuccess: Long = 0,
    val lastAttempt: Long = 0,
    val schedule: String = "",
    val lastBackground: Long = 0,
) {
    val online = sources.count { it.online }
    val active = events.firstOrNull { it.id == schedule }
    fun upcoming(now: Long): List<Announcement> =
        events.filter {
            (it.banked && !it.unverified && it.expiry > now) ||
                (it == active && if (it.forecast) it.expiry > now else it.scheduled == 0L || it.scheduled > now)
        }.sortedBy { if (it.banked || it.forecast) it.expiry else it.scheduled }
}

data class Reply(
    val data: MonitorData,
    val alerts: List<Announcement>,
    val checked: Boolean,
    val notice: String,
    val error: String,
) {
    companion object {
        fun parse(result: ByteArray): Reply {
            val obj = JSONObject(result.decodeToString())
            fun <T> rows(key: String, read: (JSONObject) -> T): List<T> {
                val array = obj.optJSONArray(key) ?: return emptyList()
                return List(array.length()) { read(array.getJSONObject(it)) }
            }
            return Reply(
                MonitorData(
                    events = rows("Events", Announcement::parse),
                    sources = rows("Sources") {
                        Source(it.getString("Name"), it.getString("Status"), it.optLong("Last"), it.optLong("Retry"))
                    },
                    lastSuccess = obj.optLong("LastSuccess"), lastAttempt = obj.optLong("LastAttempt"),
                    schedule = obj.optString("ActiveSchedule"), lastBackground = obj.optLong("LastBackground")
                ),
                rows("Alerts", Announcement::parse), obj.optBoolean("Checked"),
                obj.optString("Notice"), obj.optString("Error")
            )
        }
    }
}

fun localStamp(ms: Long, pattern: String = "MMM d, h:mm a", zone: ZoneId = ZoneId.systemDefault()): String =
    if (ms <= 0) "Never" else DateTimeFormatter.ofPattern(pattern, Locale.getDefault()).withZone(zone).format(Instant.ofEpochMilli(ms))

fun age(ms: Long, now: Long): String {
    if (ms <= 0) return "Unknown"
    if (ms > now + 60_000) return localStamp(ms, "MMM d")
    val minutes = (now - ms) / 60_000
    return when {
        minutes < 1 -> "Just now"
        minutes < 60 -> "${minutes}m ago"
        minutes < 1440 -> "${minutes / 60}h ago"
        minutes < 10080 -> "${minutes / 1440}d ago"
        else -> localStamp(ms, if (minutes < 525_600) "MMM d" else "MMM d, yyyy")
    }
}

fun remaining(deadline: Long, now: Long): String {
    val minutes = ((deadline - now).coerceAtLeast(0) + 59999) / 60000
    return when {
        minutes <= 0 -> "Elapsed"
        minutes < 60 -> "${minutes}m left"
        minutes < 1440 -> "${minutes / 60}h ${minutes % 60}m left"
        else -> "${minutes / 1440}d ${minutes % 1440 / 60}h left"
    }
}
