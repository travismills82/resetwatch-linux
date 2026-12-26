package io.github.travismills82.resetwatch

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.List
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    private val monitor get() = (application as WatchApplication).monitor
    private var selected by mutableStateOf<String?>(null)
    private var now by mutableLongStateOf(System.currentTimeMillis())

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        selected = if (savedInstanceState == null) intent.getStringExtra(Alerts.EVENT_ID) else savedInstanceState.getString("event")
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                while (isActive) {
                    now = System.currentTimeMillis()
                    val untilNextCheck = monitor.state.value.data.lastAttempt + FOREGROUND_MINUTES * 60_000L - now
                    val untilMinute = 60_000L - now % 60_000L
                    delay(if (untilNextCheck in 1 until untilMinute) untilNextCheck else untilMinute)
                    monitor.checkIfDue()
                }
            }
        }
        setContent {
            val state by monitor.state.collectAsStateWithLifecycle()
            WatchTheme(state.preferences.theme) {
                val dark = ink.dark
                LaunchedEffect(dark) {
                    val style = if (dark) SystemBarStyle.dark(0) else SystemBarStyle.light(0, 0x55000000)
                    enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
                }
                ResetWatch(state, monitor, now, selected) { selected = it }
            }
        }
    }

    override fun onResume() {
        super.onResume()
        now = System.currentTimeMillis()
        monitor.resume()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putString("event", selected)
        super.onSaveInstanceState(outState)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        selected = intent.getStringExtra(Alerts.EVENT_ID)
    }
}

private enum class Page(val label: String, val icon: ImageVector) {
    Home("Home", Icons.Outlined.Home),
    History("History", Icons.AutoMirrored.Outlined.List),
    Calendar("Upcoming", Icons.Outlined.DateRange),
    Settings("Settings", Icons.Outlined.Settings)
}

@Composable
private fun ResetWatch(
    state: WatchState,
    monitor: Monitor,
    now: Long,
    selected: String?,
    select: (String?) -> Unit,
) {
    var page by rememberSaveable { mutableStateOf(Page.Home) }
    var sourceDialog by rememberSaveable { mutableStateOf(false) }
    var alertDialog by rememberSaveable { mutableStateOf(false) }
    var provider by rememberSaveable { mutableStateOf("") }
    var kind by rememberSaveable { mutableStateOf("") }
    var query by rememberSaveable { mutableStateOf("") }
    val holder = rememberSaveableStateHolder()
    val snackbar = remember { SnackbarHostState() }
    val open: (Announcement) -> Unit = { select(it.id) }
    val openHistory: (String) -> Unit = {
        query = ""
        provider = it
        kind = ""
        page = Page.History
    }
    BackHandler(enabled = page != Page.Home) { page = Page.Home }
    LaunchedEffect(state.notice) {
        if (state.notice.isNotBlank()) {
            snackbar.showSnackbar(state.notice, duration = SnackbarDuration.Short)
            monitor.notifyUser("")
        }
    }
    Scaffold(
        containerColor = ink.canvas,
        snackbarHost = { SnackbarHost(snackbar) },
        topBar = {
            Column(Modifier.background(ink.canvas).statusBarsPadding().displayCutoutPadding()) {
                Row(
                    Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(start = 20.dp, end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (page == Page.Home) {
                        Image(painterResource(R.drawable.ic_brand), null, Modifier.size(36.dp))
                        Spacer(Modifier.width(10.dp))
                    }
                    Text(
                        if (page == Page.Home) "ResetWatch" else page.label, modifier = Modifier.weight(1f),
                        color = ink.text, fontWeight = FontWeight.Bold, fontSize = 24.sp, letterSpacing = (-.7).sp
                    )
                    if (page != Page.Settings) {
                        IconButton(onClick = { alertDialog = true }) {
                            BadgedBox(badge = {
                                if (!state.alertsAllowed || state.preferences.paused) Badge(containerColor = ink.warning)
                            }) {
                                Icon(Icons.Outlined.Notifications, "Notification controls", tint = ink.text)
                            }
                        }
                        IconButton(onClick = monitor::refresh, enabled = !state.busy) {
                            if (state.busy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                            else Icon(Icons.Outlined.Refresh, "Refresh now", tint = ink.text)
                        }
                    }
                }
                if (state.error.isNotEmpty()) {
                    Text(state.error, Modifier.padding(horizontal = 20.dp, vertical = 6.dp), color = ink.danger)
                }
            }
        },
        bottomBar = {
            Column {
                HorizontalDivider(color = ink.line)
                NavigationBar(containerColor = ink.panel, tonalElevation = 0.dp) {
                    Page.entries.forEach { item ->
                        NavigationBarItem(
                            selected = item == page,
                            onClick = { page = item },
                            icon = { Icon(item.icon, contentDescription = null) },
                            label = { Text(item.label, fontSize = 12.sp, fontWeight = FontWeight.Medium) },
                            colors = NavigationBarItemDefaults.colors(
                                selectedIconColor = ink.mint, selectedTextColor = ink.mint,
                                indicatorColor = ink.mint.copy(alpha = .12f),
                                unselectedTextColor = ink.muted, unselectedIconColor = ink.muted
                            )
                        )
                    }
                }
            }
        }
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding).consumeWindowInsets(padding).imePadding(), contentAlignment = Alignment.TopCenter) {
            Box(Modifier.widthIn(max = 740.dp).fillMaxSize()) {
                holder.SaveableStateProvider(page.name) {
                    when (page) {
                        Page.Home -> Dashboard(state, now, open, openHistory, { page = Page.Calendar }, { sourceDialog = true })
                        Page.History -> History(
                            state.data.events, now, open, query, { query = it }, provider, { provider = it },
                            kind, { kind = it }, monitor::notifyUser
                        )
                        Page.Calendar -> Upcoming(state.data, now, open)
                        Page.Settings -> PreferencesScreen(state, monitor)
                    }
                }
            }
        }
    }
    if (sourceDialog) SourcesDialog(state, now) { sourceDialog = false }
    if (alertDialog) NotificationsDialog(state, monitor, { alertDialog = false }) {
        alertDialog = false
        page = Page.Settings
    }
    if (selected != null && state.ready) {
        val item = remember(selected, state.data.events) { state.data.events.firstOrNull { it.id == selected } }
        if (item != null) DetailDialog(item, now) { select(null) }
        else LaunchedEffect(selected) {
            select(null)
            monitor.notifyUser("This announcement is no longer in history.")
        }
    }
}
