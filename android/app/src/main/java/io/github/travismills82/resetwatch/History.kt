package io.github.travismills82.resetwatch

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import androidx.core.net.toUri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import java.io.Writer

fun Context.browse(url: String) {
    val safe = safeUrl(url) ?: return
    try {
        startActivity(Intent(Intent.ACTION_VIEW, safe.toUri()).addCategory(Intent.CATEGORY_BROWSABLE))
    } catch (_: ActivityNotFoundException) {
        Toast.makeText(this, "No browser available", Toast.LENGTH_SHORT).show()
    } catch (_: SecurityException) {
        Toast.makeText(this, "Android blocked this link", Toast.LENGTH_SHORT).show()
    }
}

fun exportHistory(writer: Writer, records: List<Announcement>, csv: Boolean) {
    if (!csv) {
        val array = JSONArray()
        records.forEach { array.put(it.export()) }
        writer.write(array.toString(2))
        return
    }
    val fields = listOf("id", "provider", "kind", "announcedAt", "scheduledAt", "expiresAt", "timingVerified", "unverified", "text", "scope", "source")
    writer.write(fields.joinToString(",") + "\r\n")
    for (record in records) {
        val obj = record.export()
        writer.write(fields.joinToString(",") { field ->
            val value = obj.optString(field)
            // Treat external headlines as text in spreadsheet programs.
            val prefix = if (value.trimStart().firstOrNull() in listOf('=', '+', '-', '@')) "'" else ""
            "\"" + prefix + value.replace("\"", "\"\"") + "\""
        })
        writer.write("\r\n")
    }
}

@Composable
private fun ExportButton(events: List<Announcement>, feedback: (String) -> Unit) {
    var menu by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    fun save(uri: Uri?, csv: Boolean) {
        if (uri == null) return
        val records = events
        scope.launch {
            val success = withContext(Dispatchers.IO) {
                runCatching {
                    val stream = context.contentResolver.openOutputStream(uri, "wt") ?: error("No document stream")
                    stream.bufferedWriter().use { exportHistory(it, records, csv) }
                }.isSuccess
            }
            feedback(if (success) "Saved ${records.size} announcements" else "Could not save this document")
        }
    }
    val exportJson = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { save(it, false) }
    val exportCsv = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/csv")) { save(it, true) }
    Box {
        IconButton(onClick = { menu = true }, enabled = events.isNotEmpty()) {
            Icon(Icons.Outlined.MoreVert, "Export filtered history", tint = ink.text)
        }
        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
            for (type in listOf("JSON", "CSV")) {
                DropdownMenuItem(text = { Text("Export $type") }, onClick = {
                    menu = false
                    try {
                        if (type == "JSON") exportJson.launch("resetwatch-history.json")
                        else exportCsv.launch("resetwatch-history.csv")
                    } catch (_: ActivityNotFoundException) {
                        feedback("No document picker available")
                    }
                })
            }
        }
    }
}

@Composable
private fun FilterMenu(label: String, value: String, choices: List<String>, set: (String) -> Unit, modifier: Modifier) {
    var menu by remember { mutableStateOf(false) }
    Box(modifier) {
        OutlinedButton(
            onClick = { menu = true }, modifier = Modifier.fillMaxWidth().heightIn(min = 46.dp),
            shape = RoundedCornerShape(12.dp), contentPadding = PaddingValues(horizontal = 12.dp)
        ) {
            Text(value.ifEmpty { label }, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 13.sp)
            Icon(Icons.Outlined.ArrowDropDown, null)
        }
        DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
            for (choice in listOf("") + choices) {
                DropdownMenuItem(
                    text = { Text(choice.ifEmpty { label }) },
                    trailingIcon = { if (value == choice) Icon(Icons.Outlined.Check, null) },
                    onClick = { set(choice); menu = false }
                )
            }
        }
    }
}

@Composable
fun History(
    events: List<Announcement>, now: Long, open: (Announcement) -> Unit,
    query: String, setQuery: (String) -> Unit, provider: String, setProvider: (String) -> Unit,
    kind: String, setKind: (String) -> Unit, feedback: (String) -> Unit,
) {
    val rows = remember(events, query, provider, kind) { events.filter { it.matches(query, provider, kind) } }
    val kinds = remember(events) { events.map { it.kind }.distinct().sorted() }
    val providers = remember(events) { (providerNames + events.map { it.provider }).distinct() }
    val list = rememberLazyListState()
    LaunchedEffect(query, provider, kind) { list.scrollToItem(0) }
    LazyColumn(state = list, contentPadding = PaddingValues(horizontal = 18.dp, vertical = 8.dp)) {
        item {
            OutlinedTextField(
                value = query, onValueChange = setQuery, singleLine = true, modifier = Modifier.fillMaxWidth(),
                placeholder = { Text("Search announcements") }, shape = RoundedCornerShape(16.dp),
                leadingIcon = { Icon(Icons.Outlined.Search, null) },
                trailingIcon = {
                    if (query.isNotEmpty()) IconButton(onClick = { setQuery("") }) {
                        Icon(Icons.Outlined.Clear, "Clear search")
                    }
                }
            )
            Row(
                Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                FilterMenu("All providers", provider, providers, setProvider, Modifier.weight(1f))
                FilterMenu("All events", kind, kinds, setKind, Modifier.weight(1f))
                ExportButton(rows, feedback)
            }
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.heightIn(min = 40.dp)) {
                Text("${rows.size} results", color = ink.muted, fontSize = 13.sp, modifier = Modifier.weight(1f))
                if (provider.isNotEmpty() || kind.isNotEmpty() || query.isNotEmpty()) {
                    TextButton(onClick = { setQuery(""); setProvider(""); setKind("") }) { Text("Clear filters") }
                }
            }
        }
        if (rows.isEmpty()) item { EmptyList("No matching announcements", "Try another search or refresh the feeds.") }
        items(rows, key = { it.id }) { Story(it, now, open) }
    }
}

@Composable
fun Upcoming(data: MonitorData, now: Long, open: (Announcement) -> Unit) {
    val events = remember(data, now) { data.upcoming(now) }
    LazyColumn(contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp)) {
        item {
            Text(
                "Public resets and banked expirations in your local time. Only verified deadlines count down.",
                color = ink.muted, fontSize = 14.sp, lineHeight = 21.sp, modifier = Modifier.padding(bottom = 14.dp)
            )
        }
        if (events.isEmpty()) item {
            EmptyList("No upcoming announcements", if (data.online == 0) "Refresh to check the latest schedules."
                else "New reset times and expirations will appear here.")
        }
        items(events, key = { it.id }) { item ->
            Text(
                timing(item, now), color = if (item.verifiedDeadline > 0) ink.mint else ink.warning, fontSize = 15.sp,
                fontWeight = FontWeight.Medium, modifier = Modifier.padding(top = 14.dp)
            )
            Story(item, now, open)
        }
    }
}

fun timing(e: Announcement, now: Long): String {
    fun at(t: Long) = localStamp(t, "MMM d, yyyy · h:mm a z")
    return when {
        e.forecast -> if (e.expiry > 0) "Unverified forecast until ${at(e.expiry)}" else "Unverified forecast"
        e.banked && e.expiry > 0 && e.unverified -> "Reported expiry · ${at(e.expiry)}"
        e.banked && e.expiry > 0 -> "Expires ${at(e.expiry)} · ${remaining(e.expiry, now)}"
        e.kind == "Upcoming reset" && e.scheduled == 0L -> "Reset time unverified"
        e.estimate -> "Tracker estimate · ${at(e.scheduled)}"
        e.verifiedDeadline > 0 -> "Reset ${at(e.verifiedDeadline)} · ${remaining(e.verifiedDeadline, now)}"
        else -> ""
    }
}

@Composable
fun DetailDialog(event: Announcement, now: Long, close: () -> Unit) {
    val context = LocalContext.current
    AlertDialog(
        onDismissRequest = close, containerColor = ink.panel,
        title = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Badge(event.provider)
                Spacer(Modifier.width(10.dp))
                Text(event.provider, color = ink.text, fontWeight = FontWeight.Bold, fontSize = 21.sp)
            }
        },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(event.label, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = providerColor(event.provider))
                Text(localStamp(event.date, "MMM d, yyyy · h:mm a z"), fontSize = 13.sp, color = ink.muted)
                val timing = timing(event, now)
                if (timing.isNotEmpty()) Text(
                    timing, fontWeight = FontWeight.Medium,
                    color = if (event.verifiedDeadline > 0) ink.mint else ink.warning
                )
                if (event.scope.isNotBlank()) Text(event.scope, color = ink.muted)
                SelectionContainer { Text(event.text, fontSize = 16.sp, color = ink.text, lineHeight = 24.sp) }
                event.url?.let { url ->
                    Text(url.toUri().host.orEmpty(), color = ink.muted, fontSize = 13.sp)
                }
                TextButton(onClick = {
                    val copy = listOfNotNull(event.text, event.url).joinToString("\n")
                    context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("ResetWatch", copy))
                    if (android.os.Build.VERSION.SDK_INT < 33) Toast.makeText(context, "Copied", Toast.LENGTH_SHORT).show()
                }) { Text("Copy announcement") }
            }
        },
        dismissButton = { TextButton(onClick = close) { Text("Close") } },
        confirmButton = { event.url?.let { url -> Button(onClick = { context.browse(url) }) { Text("Open source") } } }
    )
}

@Composable
fun SourcesDialog(state: WatchState, now: Long, close: () -> Unit) {
    val data = state.data
    AlertDialog(
        onDismissRequest = close, containerColor = ink.panel,
        title = { Text("Data sources", fontSize = 22.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("Last successful sync · ${localStamp(data.lastSuccess)}", color = ink.muted)
                val next = data.lastAttempt + FOREGROUND_MINUTES * 60_000L
                Text(
                    if (next > now) "Next while open · ${localStamp(next, "h:mm a")}" else "Next check due while open",
                    color = ink.muted
                )
                Text(
                    if (state.scheduled) "Background target · every ${state.preferences.interval} min, subject to Android scheduling"
                    else "Background checks inactive",
                    color = ink.muted
                )
                if (data.lastBackground != 0L) {
                    Text("Last background sync · ${localStamp(data.lastBackground)}", color = ink.muted)
                }
                for (src in data.sources) {
                    HorizontalDivider(Modifier.padding(vertical = 5.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(if (src.name == "Schedule") "Codex schedule" else src.name, Modifier.weight(1f), color = ink.text, fontWeight = FontWeight.SemiBold)
                        Text(src.status, color = if (src.online) ink.mint else ink.warning)
                    }
                    Text("Last success · ${localStamp(src.last)}", color = ink.muted, fontSize = 12.sp)
                    if (!src.online && src.retry > now) Text("Retry after ${localStamp(src.retry)}", color = ink.warning, fontSize = 12.sp)
                }
            }
        },
        confirmButton = { TextButton(onClick = close) { Text("Close") } }
    )
}
