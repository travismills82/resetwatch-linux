package io.github.travismills82.resetwatch

import android.Manifest
import android.app.TimePickerDialog
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Settings
import android.text.format.DateFormat
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.util.Locale

private fun Context.notificationSettings() {
    runCatching {
        startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName))
    }.onFailure { android.widget.Toast.makeText(this, "Open ResetWatch in Android app settings.", android.widget.Toast.LENGTH_SHORT).show() }
}

@Composable
private fun NotificationControls(state: WatchState, monitor: Monitor) {
    val prefs = state.preferences
    val context = LocalContext.current
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        monitor.resume()
        if (!granted) monitor.notifyUser("Alerts are off. You can allow them in Android settings.")
    }
    Text(
        when {
            !state.alertsAllowed -> "Android notifications are off."
            prefs.paused -> "Automatic alerts paused"
            prefs.inQuietHours(java.time.LocalTime.now()) -> "Quiet hours are active"
            else -> "Android notifications enabled"
        },
        fontWeight = FontWeight.SemiBold, color = if (!state.alertsAllowed || prefs.paused) ink.warning else ink.mint
    )
    Spacer(Modifier.height(6.dp))
    Text("The first sync imports history quietly. Alerts come directly from this phone.", color = ink.muted, fontSize = 14.sp, lineHeight = 20.sp)
    Spacer(Modifier.height(10.dp))
    if (state.alertsAllowed) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            OutlinedButton(onClick = { monitor.save(prefs.copy(paused = !prefs.paused)) }, modifier = Modifier.weight(1f)) {
                Text(if (prefs.paused) "Resume" else "Pause")
            }
            Button(onClick = monitor::testAlert, modifier = Modifier.weight(1f)) { Text("Send test") }
        }
    } else {
        Button(onClick = {
            if (Build.VERSION.SDK_INT >= 33 &&
                context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED
            ) permission.launch(Manifest.permission.POST_NOTIFICATIONS)
            else context.notificationSettings()
        }) { Text("Enable notifications") }
    }
    TextButton(onClick = { context.notificationSettings() }, contentPadding = PaddingValues(horizontal = 0.dp)) {
        Text("Android settings and sounds")
    }
}

@Composable
fun NotificationsDialog(state: WatchState, monitor: Monitor, close: () -> Unit, settings: () -> Unit) {
    AlertDialog(
        onDismissRequest = close, containerColor = ink.panel, title = { Text("Notifications") },
        text = { Column(Modifier.verticalScroll(rememberScrollState())) { NotificationControls(state, monitor) } },
        confirmButton = { TextButton(onClick = close) { Text("Done") } },
        dismissButton = { TextButton(onClick = settings) { Text("All settings") } }
    )
}

@Composable
private fun Group(title: String, content: @Composable ColumnScope.() -> Unit) {
    Text(title, color = ink.text, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(top = 14.dp, bottom = 10.dp))
    Surface(
        color = ink.panel, border = BorderStroke(1.dp, ink.line), shape = RoundedCornerShape(18.dp),
        modifier = Modifier.fillMaxWidth()
    ) { Column(Modifier.padding(horizontal = 16.dp, vertical = 12.dp), content = content) }
}

@Composable
private fun Toggle(label: String, value: Boolean, update: (Boolean) -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 51.dp).toggleable(value, role = Role.Switch, onValueChange = update),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(label, Modifier.weight(1f).padding(end = 12.dp), color = ink.text, fontSize = 15.sp)
        Switch(checked = value, onCheckedChange = null)
    }
}

@Composable
private fun Help(text: String) {
    Text(text, color = ink.muted, fontSize = 13.sp, lineHeight = 19.sp, modifier = Modifier.padding(vertical = 4.dp))
}

@Composable
private fun Choices(options: List<String>, current: Int, choose: (Int) -> Unit) {
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        options.forEachIndexed { index, value ->
            FilterChip(selected = index == current, onClick = { choose(index) }, label = { Text(value) })
        }
    }
}

@Composable
private fun ClockPicker(label: String, time: String, change: (String) -> Unit) {
    val context = LocalContext.current
    OutlinedButton(onClick = {
        TimePickerDialog(
            context, { _, hour, minute -> change(String.format(Locale.ROOT, "%02d:%02d", hour, minute)) },
            time.take(2).toInt(), time.takeLast(2).toInt(), DateFormat.is24HourFormat(context)
        ).show()
    }) { Text("$label $time") }
}

@Composable
fun PreferencesScreen(state: WatchState, monitor: Monitor) {
    val p = state.preferences
    val context = LocalContext.current
    var licenses by rememberSaveable { mutableStateOf(false) }
    LazyColumn(contentPadding = PaddingValues(start = 18.dp, end = 18.dp, bottom = 28.dp)) {
        item { Group("Notifications") { NotificationControls(state, monitor) } }
        item {
            Group("Monitoring") {
                Toggle("Background checks", p.background) { monitor.save(p.copy(background = it)) }
                if (p.background) {
                    if (!state.scheduled) Help("Background scheduling unavailable. Reopen the app to retry.")
                    else if (state.data.lastBackground > 0) Help("Last background sync · ${localStamp(state.data.lastBackground)}")
                    else Help("Waiting for the first background sync.")
                    Choices(pollChoices.map { if (it < 60) "$it min" else "${it / 60} hr" }, pollChoices.indexOf(p.interval)) {
                        monitor.save(p.copy(interval = pollChoices[it]))
                    }
                }
                Help("Checks every five minutes while open. Android can delay background checks to save power.")
                HorizontalDivider(Modifier.padding(vertical = 9.dp))
                Toggle("Include company and model news", p.news) { monitor.save(p.copy(news = it)) }
                Help("Disabling news stops both RSS feeds. Your existing history stays on this device.")
            }
        }
        item {
            Group("Alert providers") {
                providerNames.forEach { name ->
                    Toggle(name, name in p.providers) {
                        monitor.save(p.copy(providers = if (it) p.providers + name else p.providers - name))
                    }
                }
                Help("Muted providers still appear in history.")
            }
        }
        item {
            Group("Alert types") {
                Toggle("Usage resets", p.regular) { monitor.save(p.copy(regular = it)) }
                Toggle("Banked resets", p.banked) { monitor.save(p.copy(banked = it)) }
                Toggle("Limit changes and announcements", p.changes) { monitor.save(p.copy(changes = it)) }
                Toggle("Feed failures", p.failures) { monitor.save(p.copy(failures = it)) }
                if (p.banked) {
                    HorizontalDivider(Modifier.padding(vertical = 8.dp))
                    Help("Remind me before a banked reset expires. Reminders are checked at sync time.")
                    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (hours in reminderChoices) {
                            val selected = hours in p.reminders
                            FilterChip(
                                selected = selected, label = { Text("${hours}h") },
                                onClick = { monitor.save(p.copy(reminders = if (selected) p.reminders - hours else p.reminders + hours)) }
                            )
                        }
                    }
                }
            }
        }
        item {
            Group("Quiet hours") {
                Toggle("Silence automatic alerts", p.quiet) { monitor.save(p.copy(quiet = it)) }
                if (p.quiet) {
                    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        ClockPicker("From", p.start) { monitor.save(p.copy(start = it)) }
                        ClockPicker("To", p.end) { monitor.save(p.copy(end = it)) }
                    }
                    Help(if (p.start == p.end) "Choose different times to enable quiet hours." else "Uses this device’s current time zone.")
                }
            }
        }
        item {
            Group("Appearance") {
                val themes = listOf("system", "light", "dark")
                Choices(listOf("System", "Light", "Dark"), themes.indexOf(p.theme)) {
                    monitor.save(p.copy(theme = themes[it]))
                }
            }
        }
        item {
            Group("Keep history") {
                Choices(retentionChoices.map { if (it == 0) "All" else "${it}d" }, retentionChoices.indexOf(p.retention)) {
                    monitor.save(p.copy(retention = retentionChoices[it]))
                }
                Help("Old entries are removed on the next check. Active schedules and unexpired banked resets stay available.")
            }
        }
        item {
            Group("About ResetWatch") {
                Text(BuildConfig.VERSION_NAME, fontWeight = FontWeight.SemiBold)
                Help("An independent monitor of public announcements. No account credentials, personal usage data or desktop connection required.")
                Help("Reset data comes from Codex Resets and Claude Resets. News comes from OpenAI and the Alan Turing Institute’s mirror of Anthropic news.")
                TextButton(onClick = { context.browse("https://codex-resets.com/") }) { Text("Codex Resets") }
                TextButton(onClick = { context.browse("https://claude-resets.com/?lang=en") }) { Text("Claude Resets") }
                TextButton(onClick = { context.browse("https://github.com/travismills82/resetwatch-linux") }) { Text("Project on GitHub") }
                TextButton(onClick = { licenses = true }) { Text("Credits and licenses") }
            }
        }
    }
    if (licenses) {
        val notices by produceState("Loading licenses…") {
            value = withContext(Dispatchers.IO) {
                listOf("LICENSE.txt", "GO-LICENSE.txt").joinToString("\n\n") { name ->
                    context.assets.open(name).bufferedReader().use { it.readText() }
                }
            }
        }
        AlertDialog(
            onDismissRequest = { licenses = false }, title = { Text("Credits and licenses") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    Text("Based on Simon Hirst’s ResetWatch. Built with Go, Kotlin and Android Jetpack Compose.\n")
                    Text(notices, fontSize = 13.sp)
                }
            },
            confirmButton = { TextButton(onClick = { licenses = false }) { Text("Close") } }
        )
    }
}
