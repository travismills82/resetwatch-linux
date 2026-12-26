package io.github.travismills82.resetwatch

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import java.io.StringWriter
import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId
import java.util.TimeZone

class ModelTest {
    private val now = Instant.parse("2026-09-01T13:00:00Z").toEpochMilli()
    private val item = Announcement("codex:1", "Codex", "Upcoming reset", "Check the announcement", now - 60_000, scheduled = now + 7200_000)

    @Test fun newsFiltersAndQuietHoursRoundTrip() {
        val p = Preferences(
            background = false, interval = 60, providers = setOf("Claude"),
            theme = "dark", quiet = true, news = false, reminders = emptySet(), start = "21:30", end = "04:50"
        )
        assertEquals(p, Preferences.fromJson(p.toJson().toString()))
        assertFalse(p.allows(item))
        assertTrue(p.allows(item.copy(provider = "Claude")))
        assertFalse(p.allows(item.copy(provider = "Claude", kind = "Reset forecast")))
        assertTrue(p.inQuietHours(LocalTime.of(21, 30)))
        assertTrue(p.inQuietHours(LocalTime.of(4, 49)))
        assertFalse(p.inQuietHours(LocalTime.of(4, 50)))
        assertFalse(p.copy(end = p.start).inQuietHours(LocalTime.NOON))
        assertFalse(p.copy(quiet = false).inQuietHours(LocalTime.MIDNIGHT))
        assertEquals(15, Preferences.fromJson("""{"Minutes":1}""").interval)
        val req = JSONObject(p.request("/data/monitor", "auto", false, TimeZone.getTimeZone("Asia/Tokyo")).decodeToString())
        assertEquals("Asia/Tokyo", req.getString("Zone"))
        assertEquals(32400, req.getInt("OffsetSeconds"))
        val opts = req.getJSONObject("Settings")
        assertTrue(opts.getBoolean("Paused"))
        assertEquals("21:30", opts.getString("QuietStart"))
        assertFalse(opts.has("Topic"))
        assertFalse(opts.has("Server"))
        assertFalse(opts.has("TokenFile"))
    }

    @Test fun onlyAnnouncedTimesCountDown() {
        assertEquals(0, item.verifiedDeadline)
        assertTrue(timing(item, now).contains("estimate"))
        assertFalse(timing(item, now).contains("left"))
        assertTrue(timing(item.copy(timingVerified = true), now).contains("2h 0m left"))
        assertEquals(0, item.copy(timingVerified = true, unverified = true).verifiedDeadline)
        val banked = item.copy(kind = "Banked reset", expiry = now + 3600_000, scheduled = 0)
        assertEquals(banked.expiry, banked.verifiedDeadline)
        assertEquals(0, banked.copy(unverified = true).verifiedDeadline)
        assertEquals(0, banked.copy(kind = "Reset forecast").verifiedDeadline)
        assertTrue(timing(banked.copy(unverified = true), now).startsWith("Reported"))
        assertEquals("08:00", localStamp(now, "HH:mm", ZoneId.of("America/Chicago")))
    }

    @Test fun onlyCurrentScheduleAndEligibleExpirationsAppear() {
        val expired = item.copy(id = "old", scheduled = now - 1)
        val banked = item.copy(id = "banked", kind = "Banked reset", scheduled = 0, expiry = now + 15000)
        val data = MonitorData(
            events = listOf(item, expired, item.copy(id = "stale"), banked, banked.copy(id = "unclear", unverified = true)),
            schedule = item.id
        )
        assertEquals(listOf(banked, item), data.upcoming(now))
        assertTrue(data.upcoming(now + 7200_000).isEmpty())
        assertTrue(data.copy(schedule = expired.id).upcoming(now + 15000).isEmpty())
    }

    @Test fun parseKeepsFullUnicodeAndDiscardsUnsafeUrls() {
        val obj = JSONObject().put("ID", "reset:42").put("Provider", "Claude").put("Kind", "Announcement")
            .put("Text", "Scheduled 🗓️").put("Date", "2026-09-01T13:00:00Z").put("Expiry", "0001-01-01T00:00:00Z")
            .put("URL", "intent://not-a-source")
        val reply = Reply.parse(JSONObject().put("Events", JSONArray().put(obj)).toString().toByteArray())
        val e = reply.data.events.single()
        assertEquals("Scheduled 🗓️", e.text)
        assertEquals(0, e.expiry)
        assertEquals(now, e.date)
        assertNull(e.url)
        assertTrue(e.matches("scheduled", "Claude", "Announcement"))
        assertFalse(e.matches("scheduled", "Codex", ""))
        for (url in listOf("http://x.com", "https://foo@x.com", "javascript:alert(1)", "https://x.com\\@host", "https://x.com:99999", "ftp://local", "https://a\nb")) {
            assertNull(safeUrl(url))
        }
        assertEquals("https://openai.com/news/", safeUrl("https://openai.com/news/"))
    }

    @Test fun exportIsUtcAndEscapesFormulas() {
        val raw = item.copy(text = "=SUM(1,\"2\")\nheadline")
        val csv = StringWriter()
        exportHistory(csv, listOf(raw), true)
        assertTrue(csv.toString().contains("\"'=SUM(1,\"\"2\"\")\nheadline\""))
        val json = StringWriter()
        exportHistory(json, listOf(raw), false)
        val row = JSONArray(json.toString()).getJSONObject(0)
        assertEquals(raw.text, row.getString("text"))
        assertEquals("2026-09-01T15:00:00Z", row.getString("scheduledAt"))
        assertFalse(row.getBoolean("timingVerified"))
    }
}
