package io.github.travismills82.resetwatch

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

@Composable
fun Dashboard(
    state: WatchState, now: Long, open: (Announcement) -> Unit,
    history: (String) -> Unit, calendar: () -> Unit, sources: () -> Unit,
) {
    val data = state.data
    val banked = remember(data, now) { data.upcoming(now).filter { it.banked } }
    val next = banked.firstOrNull()
    val healthy = data.sources.isNotEmpty() && data.online == data.sources.size
    val last = data.lastSuccess
    val loading = !state.ready || (state.busy && last == 0L)
    val status = when {
        state.error.isNotBlank() -> "Check failed"
        state.busy -> "Checking feeds"
        !state.ready -> "Loading history"
        data.lastAttempt == 0L -> "Waiting for sync"
        data.online == 0 -> "Sources offline"
        !healthy -> "Some feeds offline"
        state.preferences.background && !state.scheduled -> "Background unavailable"
        !state.scheduled -> "Checking while open"
        else -> "Monitoring active"
    }
    val tone = when {
        state.busy || !state.ready -> ink.blue
        healthy && state.error.isEmpty() && (state.scheduled || !state.preferences.background) -> ink.mint
        else -> ink.warning
    }
    LazyColumn(contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp)) {
        item {
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(10.dp)).clickable(role = Role.Button, onClick = sources)
                    .padding(top = 2.dp, bottom = 14.dp, start = 2.dp, end = 2.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(Modifier.size(8.dp).background(tone, CircleShape))
                Spacer(Modifier.width(7.dp))
                Text(status, color = tone, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                Spacer(Modifier.width(6.dp))
                if (last != 0L) {
                    Text("Synced ${age(last, now).lowercase()}", color = ink.muted, fontSize = 12.sp)
                }
            }
        }
        item {
            CardPair {
                val name = if (it == 0) "Codex" else "Claude"
                val schedule = data.active?.takeIf { event -> event.provider == name }
                val latest = data.events.firstOrNull { e -> e.provider == name && e.kind == "Usage reset" }
                val feed = if (name == "Codex") "Schedule" else "Claude"
                val source = data.sources.find { s -> s.name == feed }
                val value = when {
                    schedule?.forecast == true -> "Tracker forecast"
                    schedule != null && schedule.scheduled > 0 -> localStamp(schedule.scheduled, "MMM d, h:mm a")
                    schedule != null -> "Time pending"
                    loading -> "Checking…"
                    source == null || source.last == 0L -> "Unavailable"
                    else -> "No reset time"
                }
                val detail = when {
                    schedule?.forecast == true -> if (schedule.expiry in 1..now) "Forecast elapsed" else "Unverified timing"
                    schedule?.estimate == true -> if (schedule.scheduled > now) "Tracker estimate" else "Estimate elapsed"
                    schedule != null && schedule.verifiedDeadline > 0 -> remaining(schedule.verifiedDeadline, now)
                    schedule != null -> "Time unverified"
                    loading -> "Next public reset"
                    source?.online != true -> "Check sources"
                    latest != null -> (if (latest.unverified) "Reported " else "Last reset ") + localStamp(latest.date, "MMM d")
                    else -> "Next public reset"
                }
                Metric(
                    name, name, value, detail, when {
                        schedule?.verifiedDeadline?.let { t -> t > now } == true -> ink.mint
                        schedule != null -> ink.warning
                        else -> ink.text
                    },
                    onClick = { if (schedule != null) open(schedule) else history(name) }
                )
            }
        }
        item { Spacer(Modifier.height(10.dp)) }
        item {
            CardPair {
                if (it == 0) {
                    Metric(
                        "Banked", "Banked", if (last == 0L) "—" else banked.size.toString(),
                        when {
                            last == 0L -> "Awaiting data"
                            next == null -> "No active expiries"
                            else -> "${next.provider} · ${remaining(next.expiry, now)}"
                        },
                        if (next == null) ink.text else ink.mint, large = true, onClick = calendar
                    )
                } else {
                    Metric(
                        "Sources", "Sources",
                        if (data.lastAttempt == 0L) "—" else "${data.online} / ${data.sources.size}",
                        when {
                            data.lastAttempt == 0L -> "Awaiting data"
                            healthy -> "All feeds online"
                            data.online == 0 -> "Check connection"
                            else -> "View feed status"
                        },
                        when {
                            data.lastAttempt == 0L -> ink.text
                            healthy -> ink.mint
                            else -> ink.warning
                        },
                        large = true, onClick = sources
                    )
                }
            }
        }
        item {
            Row(Modifier.fillMaxWidth().padding(top = 13.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "Recent announcements", Modifier.weight(1f), fontSize = 18.sp, letterSpacing = (-.4).sp,
                    fontWeight = FontWeight.SemiBold, color = ink.text
                )
                TextButton(onClick = { history("") }, contentPadding = PaddingValues(horizontal = 4.dp)) {
                    Text("See all", color = ink.mint, fontSize = 13.sp)
                    Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(17.dp))
                }
            }
        }
        if (data.events.isEmpty()) {
            item {
                EmptyList(
                    if (loading) "Checking public announcements…" else "No announcements yet",
                    if (loading) "Your first sync imports history quietly." else "Check your connection, then tap Refresh."
                )
            }
        }
        items(data.events.take(5), key = { it.id }) { e -> Story(e, now, open) }
        item {
            Text(
                "Public announcements only. Your account’s eligibility may vary.",
                Modifier.padding(vertical = 16.dp), color = ink.muted, fontSize = 12.sp, lineHeight = 18.sp
            )
        }
    }
}

@Composable
private fun CardPair(content: @Composable (Int) -> Unit) {
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        if (maxWidth.value < 310 * LocalDensity.current.fontScale) {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                content(0)
                content(1)
            }
        } else {
            Row(Modifier.height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                repeat(2) { index -> Box(Modifier.weight(1f).fillMaxHeight(), propagateMinConstraints = true) { content(index) } }
            }
        }
    }
}

@Composable
private fun Metric(
    badge: String, name: String, value: String, detail: String, accent: Color,
    large: Boolean = false, onClick: () -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(18.dp), color = ink.panel,
        border = BorderStroke(1.dp, ink.line), onClick = onClick
    ) {
        Column(Modifier.padding(horizontal = 14.dp, vertical = 13.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Badge(badge, 29)
                Spacer(Modifier.width(8.dp))
                Text(name, color = ink.text, fontWeight = FontWeight.SemiBold, fontSize = 15.sp, modifier = Modifier.weight(1f))
                Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = ink.muted, modifier = Modifier.size(16.dp))
            }
            Spacer(Modifier.height(12.dp))
            Text(
                value, color = accent, fontWeight = FontWeight.Bold,
                fontSize = if (large) 24.sp else 19.sp, lineHeight = if (large) 28.sp else 24.sp, letterSpacing = (-.45).sp
            )
            Text(detail, modifier = Modifier.padding(top = 3.dp), color = ink.muted, fontSize = 12.sp, lineHeight = 17.sp)
        }
    }
}

@Composable
fun Story(event: Announcement, now: Long, open: (Announcement) -> Unit) {
    val notice = event.unverified || event.estimate || event.forecast
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = { open(event) })
            .padding(vertical = 13.dp),
        verticalAlignment = Alignment.Top
    ) {
        Box(Modifier.padding(top = 2.dp)) { Badge(event.provider, 37) }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    event.provider, color = ink.text, fontSize = 15.sp, fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f)
                )
                Text(age(event.date, now), color = ink.muted, fontSize = 12.sp)
            }
            Text(
                event.label, color = if (notice) ink.warning else providerColor(event.provider),
                fontSize = 12.sp, lineHeight = 17.sp, fontWeight = FontWeight.Medium
            )
            if (event.text.isNotBlank()) Text(
                event.text, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 4.dp),
                lineHeight = 19.sp, fontSize = 14.sp, color = ink.muted
            )
        }
    }
    HorizontalDivider(color = ink.line)
}

@Composable
fun EmptyList(title: String, body: String) {
    Column(
        Modifier.fillMaxWidth().padding(vertical = 40.dp, horizontal = 12.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp), horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Badge("ResetWatch", 46)
        Text(title, color = ink.text, fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
        Text(body, color = ink.muted, fontSize = 14.sp, lineHeight = 21.sp)
    }
}
