package com.denistang.mygomusic

import android.content.ComponentName
import android.graphics.Color
import android.media.AudioManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.KeyEvent
import androidx.media3.common.C
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.google.common.util.concurrent.ListenableFuture
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.Executors

/** Carries the interface's calls to the kernel and the player, and the player's state back. */
class MainActivity : FlutterActivity() {
    private val main = Handler(Looper.getMainLooper())
    private val work = Executors.newFixedThreadPool(6)
    private var connecting: ListenableFuture<MediaController>? = null
    private var events: EventChannel.EventSink? = null
    private var watched: Player? = null
    private val waiting = ArrayList<(PlaybackService?) -> Unit>()

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        clearBars()
        quicken()
    }

    /** Hands a headset's or a keyboard's media keys to the system, which Flutter would keep while the app is in front. */
    override fun dispatchKeyEvent(event: KeyEvent): Boolean = when (event.keyCode) {
        KeyEvent.KEYCODE_HEADSETHOOK, KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE, KeyEvent.KEYCODE_MEDIA_PLAY, KeyEvent.KEYCODE_MEDIA_PAUSE,
        KeyEvent.KEYCODE_MEDIA_STOP, KeyEvent.KEYCODE_MEDIA_NEXT, KeyEvent.KEYCODE_MEDIA_PREVIOUS,
        KeyEvent.KEYCODE_MEDIA_REWIND, KeyEvent.KEYCODE_MEDIA_FAST_FORWARD -> {
            getSystemService(AudioManager::class.java).dispatchMediaKeyEvent(event)
            true
        }
        else -> super.dispatchKeyEvent(event)
    }

    /** Takes off the shade Flutter puts behind the status bar as it starts, which stays on some phones. */
    @Suppress("DEPRECATION")
    private fun clearBars() {
        window.statusBarColor = Color.TRANSPARENT
    }

    /**
     * Asks for the screen's highest rate up to 120 Hz, as iPads scroll at.
     * Huawei's HarmonyOS 4 holds music apps to 60 whatever they ask, but for a
     * few it names (agp_config.xml).
     */
    @Suppress("DEPRECATION")
    private fun quicken() {
        val screen = windowManager.defaultDisplay
        val now = screen.mode
        val best = screen.supportedModes
            .filter { it.physicalWidth == now.physicalWidth && it.physicalHeight == now.physicalHeight && it.refreshRate < 121 }
            .maxByOrNull { it.refreshRate } ?: return
        window.attributes = window.attributes.also { it.preferredDisplayModeId = best.modeId }
    }

    override fun configureFlutterEngine(engine: FlutterEngine) {
        super.configureFlutterEngine(engine)
        val messenger = engine.dartExecutor.binaryMessenger
        MethodChannel(messenger, "mygo/kernel").setMethodCallHandler { call, result ->
            work.execute {
                try {
                    Kernel.setup(applicationContext)
                    val out = if (call.method == "signedIn") Kernel.signedIn.toString()
                    else Kernel.call(call.method, call.arguments as? String ?: "{}")
                    if (call.method == "logout" || call.method == "qrCheck" && out.contains("\"code\":803")) PlaybackService.forgetLossless()
                    main.post { result.success(out) }
                } catch (e: Throwable) {
                    main.post { result.error("kernel", e.message, null) }
                }
            }
        }
        MethodChannel(messenger, "mygo/settings").setMethodCallHandler { call, result ->
            Settings.open(this)
            when (call.method) {
                "all" -> result.success(Settings.all().toString())
                "set" -> try {
                    val (name, value) = call.arguments as List<*>
                    Settings.set(name as String, value!!)
                    if (name == "cacheMB") work.execute { PlaybackService.keepTo(value as Int) }
                    result.success(null)
                } catch (e: Exception) {
                    result.error("settings", e.message, null)
                }
                "kept" -> result.success(PlaybackService.songsKept())
                "forget" -> work.execute {
                    PlaybackService.forgetSongs()
                    main.post { result.success(null) }
                }
                "version" -> result.success(packageManager.getPackageInfo(packageName, 0).versionName)
                else -> result.notImplemented()
            }
        }
        MethodChannel(messenger, "mygo/player").setMethodCallHandler { call, result ->
            withService { s ->
                if (s == null) result.error("player", "no service", null) else try {
                    player(s, call)
                    result.success(null)
                } catch (e: Exception) {
                    result.error("player", e.message, null)
                }
            }
        }
        EventChannel(messenger, "mygo/player/events").setStreamHandler(object : EventChannel.StreamHandler {
            override fun onListen(arguments: Any?, sink: EventChannel.EventSink) {
                events = sink
                withService { if (it != null) send(it, true, true) }
            }

            override fun onCancel(arguments: Any?) {
                events = null
            }
        })
    }

    private fun withService(fn: (PlaybackService?) -> Unit) {
        PlaybackService.instance?.let {
            if (connecting != null) {
                watch(it)
                return fn(it)
            }
        }
        waiting.add(fn)
        // The service may have ended since: a connection that is done is then no use.
        connecting?.let {
            if (!it.isDone) return
            MediaController.releaseFuture(it)
        }
        val token = SessionToken(this, ComponentName(this, PlaybackService::class.java))
        connecting = MediaController.Builder(this, token).buildAsync().also { f ->
            f.addListener({
                if (connecting !== f) return@addListener
                val s = PlaybackService.instance?.takeIf { runCatching { f.get() }.isSuccess }
                if (s == null) connecting = null else watch(s)
                val all = ArrayList(waiting)
                waiting.clear()
                all.forEach { it(s) }
            }, { main.post(it) })
        }
    }

    private fun player(s: PlaybackService, call: MethodCall) {
        val p = s.player
        when (call.method) {
            "play" -> {
                val a = JSONObject(call.arguments as String)
                val tracks = a.getJSONArray("tracks")
                s.start((0 until tracks.length()).map(tracks::getJSONObject), a.getInt("index"), a.optBoolean("shuffle"), a.optBoolean("radio"))
            }
            "add" -> {
                val a = JSONObject(call.arguments as String)
                val tracks = a.getJSONArray("tracks")
                s.add((0 until tracks.length()).map(tracks::getJSONObject), a.getBoolean("next"))
            }
            "remove" -> s.remove(call.arguments as Int)
            "sleep" -> { Commands.sleep(s, (call.arguments as Int).toDouble()); send(s, false) }
            "toggle" -> if (p.isPlaying || p.playWhenReady && p.playbackState == Player.STATE_BUFFERING) p.pause() else {
                s.asked(true)
                if (p.playbackState == Player.STATE_ENDED) p.seekToDefaultPosition()
                p.prepare()
                p.play()
            }
            "next" -> { s.asked(false); p.seekToNextMediaItem(); p.prepare(); p.play() }
            "previous" -> { s.asked(false); p.seekToPrevious(); p.prepare(); p.play() }
            "jump" -> s.jump(call.arguments as Int)
            "seek" -> p.seekTo((call.arguments as Number).toLong())
            "shuffle" -> s.shuffle(call.arguments as Boolean)
            "repeat" -> p.repeatMode = call.arguments as Int
            "level" -> { s.use(call.arguments as String); send(s, false) }
            else -> throw IllegalArgumentException(call.method)
        }
    }

    private val listener = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            PlaybackService.instance?.let { send(it, events.contains(Player.EVENT_TIMELINE_CHANGED)) }
        }
    }

    private fun watch(s: PlaybackService) {
        if (watched === s.player) return
        watched?.removeListener(listener)
        watched = s.player.also { it.addListener(listener) }
    }

    private var sent: List<Any?> = emptyList()

    private fun send(s: PlaybackService, queue: Boolean, all: Boolean = false) {
        val sink = events ?: return
        val p = s.player
        val o = JSONObject()
            .put("index", if (p.mediaItemCount == 0) -1 else p.currentMediaItemIndex)
            .put("playing", p.playWhenReady && p.playbackState != Player.STATE_ENDED && p.playbackState != Player.STATE_IDLE)
            .put("sounding", p.isPlaying)
            .put("position", p.currentPosition)
            .put("duration", if (p.duration == C.TIME_UNSET) 0 else p.duration)
            .put("shuffle", p.shuffleModeEnabled).put("repeat", p.repeatMode)
            .put("level", PlaybackService.level).put("radio", s.radio)
            .put("sleep", if (Commands.sleepsAt == 0L) 0 else (Commands.sleepsAt - SystemClock.elapsedRealtime()).coerceAtLeast(1))
            .put("error", s.lastError ?: "")
        // Durations arriving change the timeline too: the songs go only as they change.
        if (queue || sent.size != p.mediaItemCount) {
            val now = (0 until p.mediaItemCount).map { p.getMediaItemAt(it).localConfiguration?.tag }
            if (all || now.size != sent.size || now.indices.any { now[it] !== sent[it] }) {
                sent = now
                o.put("queue", JSONArray(now.filterIsInstance<JSONObject>()))
            }
        }
        sink.success(o.toString())
    }

    override fun onDestroy() {
        watched?.removeListener(listener)
        watched = null
        events = null
        connecting?.let { MediaController.releaseFuture(it) }
        connecting = null
        work.shutdown()
        super.onDestroy()
    }
}
