package com.denistang.mygomusic

import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import androidx.media3.common.Player
import org.json.JSONObject
import java.util.concurrent.Executors

/** A request that cannot be met, in words an agent can pass on. */
class CommandException(message: String) : Exception(message)

/** The songs an agent's words came to. */
class Found(val tracks: List<JSONObject>, val index: Int, val from: String)

/**
 * What other apps may ask of the player: one set of commands, whatever way they come in.
 * Nothing here changes the listener's account or tells of it.
 */
object Commands {
    private val main = Handler(Looper.getMainLooper())
    private val work = Executors.newCachedThreadPool()
    private val asked = ArrayDeque<Long>()
    private var sleeping: Runnable? = null

    private val wanted = setOf("q", "title", "artist", "playlist", "source")
    private val takes = mapOf(
        "play" to wanted + "shuffle", "add" to wanted + "where", "seek" to setOf("sec"), "shuffle" to setOf("on"),
        "repeat" to setOf("mode"), "quality" to setOf("level"), "sleep" to setOf("min"),
    )

    /** Whether other apps may ask at all is the listener's choice. */
    fun allowed() {
        if (!Settings.on("agents")) throw CommandException("没有允许其他应用点歌，可以在云音乐的设置里打开")
    }

    /** Reads `mygomusic://name?key=value`. What is not understood is refused, not guessed at. */
    fun read(u: Uri?): Pair<String, Map<String, String>> {
        allowed()
        if (u == null || !u.isHierarchical || u.scheme != "mygomusic") throw CommandException("链接不完整，应该像 mygomusic://play?title=…")
        val name = u.host.orEmpty()
        val args = u.queryParameterNames.associateWith { key ->
            if (key !in takes[name].orEmpty()) throw CommandException("$name 没有「${key.take(20)}」这个参数")
            val v = u.getQueryParameters(key).singleOrNull() ?: throw CommandException("$key 写了不止一次")
            v.trim().ifEmpty { throw CommandException("$key 是空的") }.also {
                if (it.length > 200) throw CommandException("$key 太长了")
                // What isn't UTF-8 reads as this mark, and a search for it finds some song all the same.
                if ('\uFFFD' in it || it.any(Char::isISOControl)) throw CommandException("$key 有乱码，要用 UTF-8 编码")
            }
        }
        return name to args
    }

    /** Runs [name] on the main thread, and answers there with `ok` or `error`. */
    fun run(s: PlaybackService, name: String, a: Map<String, String>, done: (JSONObject) -> Unit) {
        val at = SystemClock.elapsedRealtime()
        val answer = { o: JSONObject ->
            Log.i("MyGo", "command $name ${o.optString("error").ifEmpty { "done" }} ms=${SystemClock.elapsedRealtime() - at}")
            done(o)
        }
        try {
            when (name) {
                "play" -> { val shuffled = on(a["shuffle"] ?: "0"); if (a.keys.none { it in wanted } && s.player.mediaItemCount > 0) {
                    s.turn++
                    resume(s)
                    answer(now(s))
                } else look(s, a, answer, ++s.turn) { f ->
                    val first = if (shuffled) f.tracks.indices.filter { f.tracks[it].optBoolean("playable", true) }.randomOrNull() else null
                    s.start(f.tracks, first ?: f.index, shuffled)
                    if (!a["title"].isNullOrBlank()) follow(s, f.tracks[0])
                    now(s)
                } }
                "add" -> look(s, a, answer, null) { f ->
                    // Of a search, the song asked for; of a playlist, all of it.
                    val songs = if (f.from.isEmpty()) listOf(f.tracks[f.index]) else f.tracks.filter { it.optBoolean("playable", true) }
                    s.add(songs, a["where"] != "last")
                    JSONObject().put("ok", true).put("added", songs.size).put("title", songs[0].optString("name")).put("artist", songs[0].optString("artist"))
                }
                "pause" -> { s.turn++; s.player.pause(); answer(now(s)) }
                "resume" -> { need(s); s.turn++; resume(s); answer(now(s)) }
                "next" -> { need(s); s.asked(false); s.player.seekToNextMediaItem(); resume(s); answer(now(s)) }
                "previous" -> { need(s); s.asked(false); s.player.seekToPreviousMediaItem(); resume(s); answer(now(s)) }
                "seek" -> {
                    need(s)
                    val sec = a["sec"]?.toDoubleOrNull()?.takeIf { it >= 0 && it < 1e6 } ?: throw CommandException("sec 要是秒数")
                    s.player.seekTo((sec * 1000).toLong())
                    answer(now(s))
                }
                "shuffle" -> { s.shuffle(on(a["on"] ?: "1")); answer(now(s)) }
                "repeat" -> {
                    s.player.repeatMode = when (a["mode"]) {
                        "off" -> Player.REPEAT_MODE_OFF
                        "one" -> Player.REPEAT_MODE_ONE
                        "all" -> Player.REPEAT_MODE_ALL
                        else -> throw CommandException("mode 可用 off、one、all")
                    }
                    answer(now(s))
                }
                "quality" -> {
                    val l = a["level"]
                    if (l !in listOf("standard", "higher", "exhigh", "lossless", "hires", "jymaster"))
                        throw CommandException("level 可用 standard、higher、exhigh、lossless、hires、jymaster")
                    s.use(l!!)
                    answer(now(s))
                }
                "sleep" -> {
                    val min = a["min"]?.toDoubleOrNull()?.takeIf { it >= 0 && it <= 24 * 60 } ?: throw CommandException("min 要是 0 到 1440 的分钟数，0 是取消")
                    sleep(s, min)
                    answer(now(s))
                }
                else -> throw CommandException("没有「$name」这个指令")
            }
        } catch (e: CommandException) {
            answer(JSONObject().put("error", e.message))
        }
    }

    /** When the music pauses by itself, by [SystemClock.elapsedRealtime], or 0. */
    var sleepsAt = 0L
        private set

    fun sleep(s: PlaybackService, min: Double) {
        sleeping?.let(main::removeCallbacks)
        sleeping = null
        sleepsAt = 0
        if (min == 0.0) return
        val left = (min * 60_000).toLong()
        val end = SystemClock.elapsedRealtime() + left
        sleepsAt = end
        sleeping = Runnable {
            sleepsAt = 0
            // Of a player since closed, or a time long gone by in a sleeping device, nothing is left to do.
            if (PlaybackService.instance === s && SystemClock.elapsedRealtime() < end + 60_000) s.player.pause()
        }.also { main.postDelayed(it, left) }
    }

    private fun JSONObject.filtered() = put("byDate", Settings.on("byDate")).put("byAI", Settings.on("byAI"))

    private fun songs(list: org.json.JSONArray) = (0 until list.length()).map(list::getJSONObject)

    /** The personal radio's next songs. Blocks on the network. */
    fun radio(): List<JSONObject> {
        val r = JSONObject(Kernel.call("fm", JSONObject().filtered().toString()))
        r.optString("error").takeIf { it.isNotEmpty() }?.let { throw CommandException(it) }
        return songs(r.getJSONArray("ok"))
    }

    /** Queues more by the artist of [first], which plays alone meanwhile. */
    private fun follow(s: PlaybackService, first: JSONObject) {
        val turn = s.turn
        val artist = first.optString("artist").split(" / ", "/", ", ").first()
        work.execute {
            val more = runCatching { find(mapOf("artist" to artist)).tracks }.getOrNull() ?: return@execute
            val same = { t: JSONObject -> t.optString("name").substringBefore('(').substringBefore('（').trim().lowercase() }
            main.post {
                if (PlaybackService.instance === s && turn == s.turn && s.player.mediaItemCount == 1) s.add(more.filter { same(it) != same(first) }, false)
            }
        }
    }

    /** Finds songs off the main thread, then does [then] with them, unless it has a turn and a later command took it. */
    private fun look(s: PlaybackService, a: Map<String, String>, answer: (JSONObject) -> Unit, turn: Int?, then: (Found) -> JSONObject) {
        val until = SystemClock.elapsedRealtime() + 11_000
        work.execute {
            val r = runCatching { find(a) }
            main.post {
                answer(
                    when {
                        turn != null && turn != s.turn -> JSONObject().put("error", "后来又有了新的指令，这一条没有执行")
                        PlaybackService.instance !== s || SystemClock.elapsedRealtime() > until -> JSONObject().put("error", "找歌花了太久，请再试一次")
                        r.isFailure -> JSONObject().put("error", r.exceptionOrNull()?.message ?: "没有找到")
                        else -> then(r.getOrThrow())
                    }
                )
            }
        }
    }

    /** Blocks on the network. */
    fun find(a: Map<String, String>): Found {
        val o = JSONObject()
        for ((k, v) in mapOf("q" to "query", "title" to "title", "artist" to "artist", "playlist" to "playlist", "source" to "source"))
            a[k]?.trim()?.takeIf { it.isNotEmpty() }?.let { o.put(v, it.take(200)) }
        limit()
        if (o.length() == 0) o.put("source", "daily")
        val r = JSONObject(Kernel.call("find", o.filtered().toString()))
        r.optString("error").takeIf { it.isNotEmpty() }?.let { e ->
            throw CommandException(if (Regex("dial tcp|no such host|imeout|connection|EOF|unreachable").containsMatchIn(e)) "网络不太顺畅，请稍后再试" else e)
        }
        val ok = r.getJSONObject("ok")
        val list = ok.getJSONArray("tracks")
        return Found(songs(list), ok.getInt("index"), ok.optString("from"))
    }

    /** An agent gone wrong must not search NetEase without end in the listener's name. */
    @Synchronized
    private fun limit() {
        val now = SystemClock.elapsedRealtime()
        while (asked.isNotEmpty() && now - asked.first() > 60_000) asked.removeFirst()
        if (asked.size >= 30) throw CommandException("一分钟内点歌太多次了，稍等再试")
        asked.addLast(now)
    }

    private fun need(s: PlaybackService) {
        if (s.player.mediaItemCount == 0) throw CommandException("现在没有在放的歌")
    }

    private fun resume(s: PlaybackService) {
        if (s.player.playbackState == Player.STATE_ENDED) s.player.seekToDefaultPosition()
        s.player.prepare()
        s.player.play()
    }

    private fun on(v: String) = when (v) {
        "1", "true", "on" -> true
        "0", "false", "off" -> false
        else -> throw CommandException("开关只能是 1 或 0")
    }

    private fun now(s: PlaybackService): JSONObject {
        val m = s.player.currentMediaItem?.mediaMetadata
        return JSONObject().put("ok", true).put("playing", s.player.playWhenReady && s.player.mediaItemCount > 0)
            .put("title", m?.title ?: "").put("artist", m?.artist ?: "")
    }
}
