package com.denistang.mygomusic

import android.content.ComponentName
import android.os.Handler
import android.os.Looper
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
                withService { if (it != null) send(it, true) }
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
                s.asked(true)
                p.setMediaItems((0 until tracks.length()).map { PlaybackService.item(tracks.getJSONObject(it)) }, a.getInt("index"), C.TIME_UNSET)
                s.shuffleFrom(a.getInt("index"))
                if (a.optBoolean("shuffle")) {
                    p.shuffleModeEnabled = true
                    if (p.repeatMode == Player.REPEAT_MODE_ONE) p.repeatMode = Player.REPEAT_MODE_OFF
                }
                p.prepare()
                p.play()
            }
            "toggle" -> if (p.isPlaying || p.playWhenReady && p.playbackState == Player.STATE_BUFFERING) p.pause() else {
                s.asked(true)
                if (p.playbackState == Player.STATE_ENDED) p.seekToDefaultPosition()
                p.prepare()
                p.play()
            }
            "next" -> { s.asked(false); p.seekToNextMediaItem(); p.prepare(); p.play() }
            "previous" -> { s.asked(false); p.seekToPrevious(); p.prepare(); p.play() }
            "jump" -> { s.asked(true); p.seekToDefaultPosition(call.arguments as Int); p.prepare(); p.play() }
            "seek" -> p.seekTo((call.arguments as Number).toLong())
            "shuffle" -> {
                s.shuffleFrom(p.currentMediaItemIndex)
                p.shuffleModeEnabled = call.arguments as Boolean
            }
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

    private var sentCount = -1

    private fun send(s: PlaybackService, queue: Boolean) {
        val sink = events ?: return
        val p = s.player
        val o = JSONObject()
            .put("index", if (p.mediaItemCount == 0) -1 else p.currentMediaItemIndex)
            .put("playing", p.playWhenReady && p.playbackState != Player.STATE_ENDED && p.playbackState != Player.STATE_IDLE)
            .put("sounding", p.isPlaying)
            .put("position", p.currentPosition)
            .put("duration", if (p.duration == C.TIME_UNSET) 0 else p.duration)
            .put("shuffle", p.shuffleModeEnabled).put("repeat", p.repeatMode)
            .put("level", PlaybackService.level)
            .put("error", s.lastError ?: "")
        // Durations arriving change the timeline too: the songs go only as they change.
        if (queue || sentCount != p.mediaItemCount) {
            sentCount = p.mediaItemCount
            val list = JSONArray()
            for (i in 0 until p.mediaItemCount) (p.getMediaItemAt(i).localConfiguration?.tag as? JSONObject)?.let { list.put(it) }
            o.put("queue", list)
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
