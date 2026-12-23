package com.denistang.mygomusic

import android.app.Activity
import android.app.SearchManager
import android.content.ComponentName
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.MediaStore
import android.view.WindowManager
import android.widget.Toast
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.google.common.util.concurrent.ListenableFuture
import org.json.JSONObject

/**
 * The way in for other apps: `mygomusic://play?q=…`, and Android's own request to play from a search.
 * It shows nothing, and stays until the song sounds, as an app that is not seen may not begin to play.
 */
class LinkActivity : Activity() {
    private val main = Handler(Looper.getMainLooper())
    private var connecting: ListenableFuture<MediaController>? = null
    private var heard: (() -> Unit)? = null
    private var running = 0

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        Settings.open(this)
        // Touches go to what is below: the listener stays in the app they were in.
        window.addFlags(WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE)
        if (Build.VERSION.SDK_INT >= 27) setShowWhenLocked(true)
        else @Suppress("DEPRECATION") window.addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED)
        if (state != null) return finish()
        connecting = MediaController.Builder(this, SessionToken(this, ComponentName(this, PlaybackService::class.java))).buildAsync()
        take(intent)
    }

    /** Commands that follow closely come to the one that is open. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        take(intent)
    }

    private fun take(i: Intent) {
        val (name, args) = try {
            read(i)
        } catch (e: CommandException) {
            say(JSONObject().put("error", e.message))
            return if (running == 0) finish() else Unit
        }
        running++
        main.removeCallbacksAndMessages(null)
        main.postDelayed({ finish() }, 12_000)
        connecting!!.addListener({
            val s = PlaybackService.instance
            if (s == null) {
                say(JSONObject().put("error", "播放器没有响应，请再试一次"))
                finish()
            } else Commands.run(s, name, args) {
                say(it)
                if (--running == 0) leave(s)
            }
        }, { runOnUiThread(it) })
    }

    private fun read(i: Intent): Pair<String, Map<String, String>> {
        if (i.action == MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH) {
            Commands.allowed()
            val args = HashMap<String, String>()
            for ((extra, key) in mapOf(MediaStore.EXTRA_MEDIA_TITLE to "title", MediaStore.EXTRA_MEDIA_ARTIST to "artist", "android.intent.extra.playlist" to "playlist"))
                i.getStringExtra(extra)?.takeIf { it.isNotBlank() }?.let { args[key] = it }
            // Without parts named, the words themselves; with neither, whatever there is.
            if (args.isEmpty()) i.getStringExtra(SearchManager.QUERY)?.takeIf { it.isNotBlank() }?.let { args["q"] = it }
            return "play" to args
        }
        return Commands.read(i.data)
    }

    private fun say(o: JSONObject) {
        setResult(if (o.has("error")) RESULT_CANCELED else RESULT_OK, Intent().putExtra("result", o.toString()))
        val text = o.optString("error").ifEmpty { if (o.optBoolean("playing")) "${o.optString("title")} · ${o.optString("artist")}" else "" }
        if (text.isNotEmpty()) Toast.makeText(applicationContext, text, Toast.LENGTH_SHORT).show()
    }

    private fun leave(s: PlaybackService) {
        if (isFinishing || !s.player.playWhenReady || s.player.isPlaying || s.player.playbackState == Player.STATE_IDLE) return finish()
        val listener = object : Player.Listener {
            override fun onEvents(player: Player, events: Player.Events) {
                if (running == 0 && (player.isPlaying || !player.playWhenReady || player.playerError != null)) finish()
            }
        }
        heard?.invoke()
        s.player.addListener(listener)
        heard = { s.player.removeListener(listener) }
    }

    override fun onDestroy() {
        heard?.invoke()
        main.removeCallbacksAndMessages(null)
        connecting?.let { MediaController.releaseFuture(it) }
        super.onDestroy()
    }
}
