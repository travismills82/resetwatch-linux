package io.github.travismills82.resetwatch

import android.app.NotificationManager
import android.app.Notification
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import java.nio.file.Files

@RunWith(AndroidJUnit4::class)
class NativeMonitorTest {
    private val app get() = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext

    @Test fun nativeReadPreservesUnicodeAndRejectsFutureHistory() {
        val directory = Files.createTempDirectory(app.cacheDir.toPath(), "test-history").toFile()
        try {
            val state = File(directory, "state.json")
            val entry = JSONObject()
                .put("ID", "test:1").put("Feed", "Claude").put("Provider", "Claude")
                .put("Kind", "Usage reset").put("Text", "Test only · 週 🗓️")
                .put("Date", "2026-01-03T12:05:06Z").put("URL", "https://claude-resets.com/")
            val fixture = JSONObject().put("Schema", 1).put("Events", JSONObject().put("test:1", entry))
            state.writeText(fixture.toString())
            android.system.Os.chmod(state.path, 384) // 0600
            fun read(): Reply {
                val input = Preferences().request(directory.path, "read", false)
                return Reply.parse(requireNotNull(NativeMonitor.run(1001, input)))
            }
            val first = read()
            assertTrue(first.error, first.error.isEmpty())
            assertEquals("Test only · 週 🗓️", first.data.events.single().text)
            assertTrue(first.alerts.isEmpty())
            assertEquals(5, first.data.sources.size)
            assertFalse(first.checked)
            val newer = fixture.put("Schema", 999).toString()
            state.writeText(newer)
            assertTrue(read().error.contains("newer"))
            assertEquals(newer, state.readText())
        } finally {
            directory.deleteRecursively()
        }
    }

    @Test fun nativeStorageIsPrivateAndBounded() {
        val path = File(app.cacheDir, "test-empty-${System.nanoTime()}")
        try {
            val input = Preferences(news = false).request(path.path, "read", false)
            val data = Reply.parse(requireNotNull(NativeMonitor.run(1002, input)))
            assertTrue(data.error, data.error.isEmpty())
            assertEquals(3, data.data.sources.size)
            assertEquals(0, android.system.Os.stat(path.path).st_mode and 63)
            assertNull(NativeMonitor.run(1003, ByteArray(65537)))
            assertTrue(Reply.parse(requireNotNull(NativeMonitor.run(1004, byteArrayOf(1)))).error.isNotBlank())
            NativeMonitor.cancel(1002)
        } finally {
            path.deleteRecursively()
        }
    }

    @Test fun packageResourcesAndNotificationChannel() {
        assertTrue(app.assets.open("LICENSE.txt").bufferedReader().use { it.readText() }.contains("ResetWatch contributors"))
        assertTrue(app.assets.open("GO-LICENSE.txt").bufferedReader().use { it.readText() }.contains("Go Authors"))
        val manager = app.getSystemService(NotificationManager::class.java)
        val alerts = Alerts(app)
        assertEquals(Alerts.CHANNEL, manager.getNotificationChannel(Alerts.CHANNEL).id)
        // A denied permission must never prevent the JNI monitor from running.
        if (!manager.areNotificationsEnabled()) assertFalse(alerts.allowed())
    }

    @Test fun repeatLargeSnapshotsAcrossJni() {
        val directory = Files.createTempDirectory(app.cacheDir.toPath(), "test-large").toFile()
        try {
            val events = JSONObject()
            for (i in 1..1200) {
                val id = "fixture:$i"
                events.put(id, JSONObject()
                    .put("ID", id).put("Feed", "Claude").put("Provider", "Claude")
                    .put("Kind", "Usage reset").put("Text", "Fixture #$i · 週 🗓️ ".repeat(8))
                    .put("Date", "2026-01-03T12:05:06Z"))
            }
            val state = File(directory, "state.json")
            state.writeText(JSONObject().put("Schema", 1).put("Events", events).toString())
            android.system.Os.chmod(state.path, 384)
            val input = Preferences().request(directory.path, "read", false)
            repeat(5) {
                val reply = Reply.parse(requireNotNull(NativeMonitor.run(2000L + it, input)))
                assertTrue(reply.error, reply.error.isEmpty())
                assertEquals(1200, reply.data.events.size)
                assertEquals(1200, reply.data.events.map { row -> row.id }.toSet().size)
                assertTrue(reply.data.events.all { row -> "週 🗓️" in row.text })
                assertTrue(reply.alerts.isEmpty())
            }
        } finally {
            directory.deleteRecursively()
        }
    }

    @Test fun announcementPostsWithAValidatedSourceAction() {
        val manager = app.getSystemService(NotificationManager::class.java)
        val alerts = Alerts(app)
        assertTrue("Grant alerts in the isolated emulator before testing delivery", alerts.allowed())
        val event = Announcement(
            "test-notification", "Claude", "Usage reset", "Local test only",
            0, url = "https://claude-resets.com/"
        )
        try {
            assertTrue(alerts.deliver(listOf(event)))
            val deadline = android.os.SystemClock.elapsedRealtime() + 5000
            var notification: Notification?
            do {
                notification = manager.activeNotifications.find { it.tag == event.id }?.notification
                if (notification != null) break
                android.os.SystemClock.sleep(50)
            } while (android.os.SystemClock.elapsedRealtime() < deadline)
            val posted = requireNotNull(notification)
            assertEquals("Claude · Usage reset", posted.extras.getString(Notification.EXTRA_TITLE))
            assertEquals(event.text, posted.extras.getString(Notification.EXTRA_TEXT))
            assertEquals(Alerts.CHANNEL, posted.channelId)
            assertNotNull(posted.contentIntent)
            assertEquals("Open source", posted.actions.single().title.toString())
        } finally {
            manager.cancel(event.id, 1)
        }
    }
}
