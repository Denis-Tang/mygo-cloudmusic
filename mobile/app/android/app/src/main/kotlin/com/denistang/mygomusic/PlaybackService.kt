package com.denistang.mygomusic

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.util.Log
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.database.StandaloneDatabaseProvider
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.HttpDataSource
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.datasource.cache.Cache
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.CacheEvictor
import androidx.media3.datasource.cache.CacheSpan
import androidx.media3.datasource.cache.ContentMetadata
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.analytics.AnalyticsListener
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.source.ShuffleOrder.DefaultShuffleOrder
import androidx.media3.exoplayer.upstream.DefaultLoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import androidx.media3.extractor.DefaultExtractorsFactory
import androidx.media3.session.DefaultMediaNotificationProvider
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.TreeSet
import java.util.concurrent.Executors

/** Lets go of the songs heard longest ago, as Media3's own does, to a size that can change. */
@OptIn(UnstableApi::class)
class Keeper(@Volatile var max: Long) : CacheEvictor {
    private val spans = TreeSet<CacheSpan> { a, b -> a.lastTouchTimestamp.compareTo(b.lastTouchTimestamp).takeIf { it != 0 } ?: a.compareTo(b) }
    private var size = 0L

    override fun requiresCacheSpanTouches() = true
    override fun onCacheInitialized() {}
    override fun onStartFile(cache: Cache, key: String, position: Long, length: Long) {
        if (length != C.LENGTH_UNSET.toLong()) fit(cache, length)
    }

    override fun onSpanAdded(cache: Cache, span: CacheSpan) {
        spans.add(span)
        size += span.length
        fit(cache, 0)
    }

    override fun onSpanRemoved(cache: Cache, span: CacheSpan) {
        spans.remove(span)
        size -= span.length
    }

    override fun onSpanTouched(cache: Cache, old: CacheSpan, new: CacheSpan) {
        onSpanRemoved(cache, old)
        onSpanAdded(cache, new)
    }

    fun fit(cache: Cache, more: Long) {
        while (size + more > max && spans.isNotEmpty()) cache.removeSpan(spans.first())
    }
}

/** Plays the queue, on screen or off it, with the system's media controls. */
@OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService() {
    companion object {
        var instance: PlaybackService? = null
            private set
        var level = "exhigh"
        private var cache: SimpleCache? = null
        private val keeper by lazy { Keeper(Settings.number("cacheMB").toLong() shl 20) }

        fun songsKept() = cache?.cacheSpace ?: 0

        /** Keeps songs up to the size chosen. */
        fun keepTo(mb: Int) {
            keeper.max = mb.toLong() shl 20
            cache?.let { synchronized(it) { keeper.fit(it, 0) } }
        }

        fun forgetSongs() {
            cache?.let { c -> c.keys.toList().forEach(c::removeResource) }
        }

        /** Songs kept at a quality an account decides are another account's: they go as it changes. */
        fun forgetLossless() {
            Streams.forget()
            cache?.let { c -> c.keys.filter { it.contains(Regex("level=(lossless|hires|jymaster)")) }.forEach(c::removeResource) }
        }

        fun item(t: JSONObject): MediaItem {
            val id = t.getLong("id")
            t.put("id", id)
            val cover = t.optString("cover")
            return MediaItem.Builder()
                .setMediaId(id.toString())
                .setUri("ncm://song/$id?level=$level")
                .setMediaMetadata(
                    MediaMetadata.Builder()
                        .setTitle(t.optString("name"))
                        .setArtist(t.optString("artist"))
                        .setAlbumTitle(t.optString("album"))
                        .setArtworkUri(if (cover.isEmpty()) null else Uri.parse("$cover?param=600y600"))
                        .setDurationMs(t.optLong("duration"))
                        .build()
                )
                .setTag(t)
                .build()
        }
    }

    lateinit var player: ExoPlayer
        private set
    private lateinit var session: MediaSession
    private val main = Handler(Looper.getMainLooper())
    private val disk = Executors.newSingleThreadExecutor()
    private val state by lazy { File(filesDir, "queue.json") }

    /** Set while the song that plays is one the listener picked: it is not skipped if it cannot play. */
    private var picked = false
    private var skipped = 0
    var lastError: String? = null
        private set

    /** When the listener asked for the song, to measure how long it takes to sound. */
    private var askedAt = 0L

    override fun onCreate() {
        super.onCreate()
        Kernel.setup(applicationContext)
        Settings.open(this)
        val songs = cache ?: SimpleCache(
            File(cacheDir, "songs"), keeper, StandaloneDatabaseProvider(applicationContext)
        ).also { cache = it }
        val resolving = ResolvingDataSource.Factory(
            DefaultHttpDataSource.Factory().setConnectTimeoutMs(8000).setReadTimeoutMs(15000)
        ) { spec ->
            val key = spec.uri.toString()
            val got = Streams.resolve(songOf(spec.uri), levelOf(spec.uri))
            val kept = ContentMetadata.getContentLength(songs.getContentMetadata(key))
            if (kept > 0 && got.size > 0 && kept != got.size) {
                // Another file than the one half kept: they must not be joined.
                songs.removeResource(key)
                if (spec.position > 0) throw UnavailableException("歌曲文件有更新，请再点一次播放")
            }
            spec.withUri(Uri.parse(got.url))
        }
        val source = CacheDataSource.Factory().setCache(songs).setUpstreamDataSourceFactory(resolving)
            .setCacheKeyFactory { it.uri.toString() }
            .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)
        val policy = object : DefaultLoadErrorHandlingPolicy() {
            override fun getRetryDelayMsFor(info: LoadErrorHandlingPolicy.LoadErrorInfo): Long {
                if (unavailable(info.exception) != null) return C.TIME_UNSET
                val code = causes(info.exception).filterIsInstance<HttpDataSource.InvalidResponseCodeException>().firstOrNull()?.responseCode
                val uri = info.loadEventInfo.dataSpec.uri
                // An address that no longer serves: the next try gets a new one.
                if (code in 400..499 && uri.scheme == "ncm") Streams.drop(songOf(uri), levelOf(uri))
                return super.getRetryDelayMsFor(info)
            }
        }
        player = ExoPlayer.Builder(this)
            .setMediaSourceFactory(
                DefaultMediaSourceFactory(source, DefaultExtractorsFactory().setConstantBitrateSeekingEnabled(true))
                    .setLoadErrorHandlingPolicy(policy)
            )
            // Sounds after half a second of music, where the desktop gathers five.
            .setLoadControl(DefaultLoadControl.Builder().setBufferDurationsMs(30_000, 90_000, 500, 2_000).build())
            .setAudioAttributes(
                AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build(), true
            )
            .setHandleAudioBecomingNoisy(true)
            .setWakeMode(C.WAKE_MODE_NETWORK)
            .build()
        // The next song's start is ready before it is asked for.
        player.preloadConfiguration = ExoPlayer.PreloadConfiguration(10_000_000L)
        player.addListener(listener)
        player.addAnalyticsListener(object : AnalyticsListener {
            override fun onPlaybackStateChanged(eventTime: AnalyticsListener.EventTime, state: Int) {
                if (askedAt != 0L && state == Player.STATE_READY)
                    Log.i("MyGoPerf", "ready ms=${System.currentTimeMillis() - askedAt}")
            }

            override fun onAudioPositionAdvancing(eventTime: AnalyticsListener.EventTime, playoutStartSystemTimeMs: Long) {
                if (askedAt == 0L) return
                Log.i("MyGoPerf", "sound song=${player.currentMediaItem?.mediaId} ms=${playoutStartSystemTimeMs - askedAt}")
                askedAt = 0L
            }
        })
        // Media3's own channel is a quiet one, which some lock screens leave out.
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel("playing", "正在播放", NotificationManager.IMPORTANCE_DEFAULT).apply {
                setSound(null, null)
                enableVibration(false)
                setShowBadge(false)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            }
        )
        setMediaNotificationProvider(DefaultMediaNotificationProvider.Builder(this).setChannelId("playing").build())
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        session = MediaSession.Builder(this, player).setSessionActivity(open).setCallback(voice).build()
        restore()
        instance = this
        main.postDelayed(saver, 15_000)
    }

    /** Set while the queue is the personal radio, which goes on with more songs. */
    var radio = false
        private set
    private var tuning = false

    /** Plays [tracks] from [at]. */
    fun start(tracks: List<JSONObject>, at: Int, shuffled: Boolean, radio: Boolean = false) {
        asked(true)
        this.radio = radio
        if (radio) {
            player.shuffleModeEnabled = false
            player.repeatMode = Player.REPEAT_MODE_OFF
        }
        player.setMediaItems(tracks.map(::item), at, C.TIME_UNSET)
        shuffleFrom(at)
        if (shuffled) {
            player.shuffleModeEnabled = true
            if (player.repeatMode == Player.REPEAT_MODE_ONE) player.repeatMode = Player.REPEAT_MODE_OFF
        }
        player.prepare()
        player.play()
    }

    /** Asks for more of the radio before its last songs play. */
    private fun tune() {
        if (!radio || tuning) return
        val order = if (player.shuffleModeEnabled) shuffled() else IntArray(player.mediaItemCount) { it }
        if (order.size - order.indexOf(player.currentMediaItemIndex) > 2) return
        tuning = true
        Thread {
            val more = runCatching { Commands.radio() }.onFailure { Log.w("MyGo", "radio: ${it.message}") }.getOrNull()
            main.post {
                tuning = false
                if (instance !== this || !radio || more == null) return@post
                val have = (0 until player.mediaItemCount).map { player.getMediaItemAt(it).mediaId }.toSet()
                val new = more.filter { it.getLong("id").toString() !in have }
                if (new.isNotEmpty()) add(new, false)
                // The last song ended while these were on their way.
                if (new.isNotEmpty() && player.playbackState == Player.STATE_ENDED && player.playWhenReady) player.seekToNextMediaItem()
            }
        }.start()
    }

    fun remove(at: Int) {
        if (at !in 0 until player.mediaItemCount) return
        player.removeMediaItem(at)
        save()
    }

    /** Puts [tracks] after the song that plays, or at the queue's end. */
    fun add(tracks: List<JSONObject>, next: Boolean) {
        val n = player.mediaItemCount
        val at = if (next && n > 0) player.currentMediaItemIndex + 1 else n
        val order = shuffled()
        player.addMediaItems(at, tracks.map(::item))
        // Shuffled, they come next or last there too.
        val moved = order.map { if (it >= at) it + tracks.size else it }
        val cut = if (next && n > 0) moved.indexOf(player.currentMediaItemIndex) + 1 else moved.size
        val all = moved.take(cut) + (at until at + tracks.size) + moved.drop(cut)
        if (all.size == player.mediaItemCount) player.setShuffleOrder(DefaultShuffleOrder(all.toIntArray(), System.nanoTime()))
        save()
    }

    fun shuffle(on: Boolean) {
        shuffleFrom(player.currentMediaItemIndex)
        player.shuffleModeEnabled = on
    }

    /** Streams at [to] from the next song on: the one that plays keeps the file it began. */
    fun use(to: String) {
        if (to == level) return
        level = to
        freshen()
        save()
    }

    /**
     * Has the songs beside the one that plays stream at the quality chosen. Those further off follow
     * as they come near: changing a long queue at once would hold the interface up.
     */
    private fun freshen() {
        val t = player.currentTimeline
        val next = player.nextMediaItemIndex
        fresh(next)
        // The one after loads too once the next has.
        if (next in 0 until t.windowCount) fresh(t.getNextWindowIndex(next, Player.REPEAT_MODE_OFF, player.shuffleModeEnabled))
        fresh(player.previousMediaItemIndex)
    }

    private fun fresh(at: Int) {
        if (at !in 0 until player.mediaItemCount || at == player.currentMediaItemIndex) return
        val c = player.getMediaItemAt(at).localConfiguration ?: return
        if (levelOf(c.uri) == level) return
        val order = shuffled()
        player.replaceMediaItem(at, item(c.tag as JSONObject))
        if (order.size == player.mediaItemCount) player.setShuffleOrder(DefaultShuffleOrder(order, System.nanoTime()))
    }

    /** Plays the queue's song at [at]. */
    fun jump(at: Int) {
        asked(true)
        fresh(at)
        player.seekToDefaultPosition(at)
        player.prepare()
        player.play()
    }

    /** The order songs play in when shuffled. */
    private fun shuffled(): IntArray {
        val t = player.currentTimeline
        if (t.isEmpty) return IntArray(0)
        return generateSequence(t.getFirstWindowIndex(true)) { i ->
            t.getNextWindowIndex(i, Player.REPEAT_MODE_OFF, true).takeIf { it != C.INDEX_UNSET }
        }.toList().toIntArray()
    }

    /** Shuffles with the song at [first] leading, so that every other one is still to come. */
    fun shuffleFrom(first: Int) {
        val n = player.mediaItemCount
        if (first !in 0 until n) return
        val order = listOf(first) + (0 until n).filter { it != first }.shuffled()
        player.setShuffleOrder(DefaultShuffleOrder(order.toIntArray(), System.nanoTime()))
    }

    /** Goes up with each choice of what to play: a search that took long must not undo a later one. */
    var turn = 0

    fun asked(pick: Boolean) {
        turn++
        askedAt = System.currentTimeMillis()
        picked = pick
        skipped = 0
        lastError = null
    }

    private fun causes(e: Throwable?) = generateSequence(e) { it.cause }.take(8)
    private fun unavailable(e: Throwable?) = causes(e).filterIsInstance<UnavailableException>().firstOrNull()
    private fun songOf(uri: Uri) = uri.lastPathSegment!!.toLong()
    private fun levelOf(uri: Uri) = uri.getQueryParameter("level") ?: "exhigh"

    private val listener = object : Player.Listener {
        override fun onMediaItemTransition(item: MediaItem?, reason: Int) {
            Log.i("MyGoPerf", "track song=${item?.mediaId} index=${player.currentMediaItemIndex} reason=$reason")
            if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO) picked = false
            save()
        }

        override fun onEvents(player: Player, events: Player.Events) {
            if (events.containsAny(Player.EVENT_TIMELINE_CHANGED, Player.EVENT_MEDIA_ITEM_TRANSITION, Player.EVENT_SHUFFLE_MODE_ENABLED_CHANGED, Player.EVENT_REPEAT_MODE_CHANGED))
                main.post { if (instance === this@PlaybackService) { freshen(); tune() } }
        }

        // Paused, nothing else would keep these before the system ends the app.
        override fun onPositionDiscontinuity(from: Player.PositionInfo, to: Player.PositionInfo, reason: Int) {
            if (reason == Player.DISCONTINUITY_REASON_SEEK && !player.isPlaying) save()
        }

        override fun onShuffleModeEnabledChanged(on: Boolean) = save()
        override fun onRepeatModeChanged(mode: Int) = save()

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            if (isPlaying) {
                skipped = 0
                lastError = null
            } else save()
        }

        override fun onPlayerError(error: PlaybackException) {
            val gone = unavailable(error)
            Log.w("MyGoPerf", "error song=${player.currentMediaItem?.mediaId} ${error.errorCodeName} ${gone?.message ?: error.cause?.message}")
            // As on the desktop: a song that comes up by itself is skipped if it
            // cannot be played, and never for a network that fails.
            if (gone != null && !picked && player.hasNextMediaItem() && ++skipped < player.mediaItemCount) {
                player.seekToNextMediaItem()
                player.prepare()
                return
            }
            lastError = gone?.message ?: "网络不太顺畅，点播放再试一次"
        }
    }

    private val saver = object : Runnable {
        override fun run() {
            if (player.isPlaying) save()
            main.postDelayed(this, 15_000)
        }
    }

    private fun save() {
        val n = player.mediaItemCount
        val out = JSONObject().put("index", player.currentMediaItemIndex).put("position", player.currentPosition)
            .put("shuffle", player.shuffleModeEnabled).put("repeat", player.repeatMode).put("level", level).put("radio", radio)
            .put("order", JSONArray(shuffled().toList()))
        val list = ArrayList<JSONObject>(n)
        for (i in 0 until n) (player.getMediaItemAt(i).localConfiguration?.tag as? JSONObject)?.let { list.add(it) }
        disk.execute {
            val text = out.put("tracks", JSONArray(list)).toString()
            val tmp = File(state.path + ".tmp")
            try {
                tmp.writeText(text)
                tmp.renameTo(state)
            } catch (e: Exception) {
                Log.w("MyGo", "queue not saved: $e")
            }
        }
    }

    /** Brings the queue back, paused where it was. A damaged file starts empty. */
    private fun restore() {
        try {
            if (!state.exists()) return
            val o = JSONObject(state.readText())
            level = o.optString("level", level)
            // Before the songs: each change to the player from here on is saved.
            radio = o.optBoolean("radio")
            val tracks = o.getJSONArray("tracks")
            // A song that cannot be read is left out, and the rest come back.
            val good = (0 until tracks.length()).mapNotNull { i -> runCatching { i to item(tracks.getJSONObject(i)) }.getOrNull() }
            if (good.isEmpty()) return
            val index = o.optInt("index")
            val at = good.indexOfFirst { it.first >= index }.coerceAtLeast(0)
            player.setMediaItems(good.map { it.second }, at, if (good[at].first == index) o.optLong("position").coerceAtLeast(0) else 0)
            val order = o.optJSONArray("order")?.let { a -> IntArray(a.length()) { a.optInt(it, -1) } }
            if (order != null && order.sorted() == good.indices.toList()) player.setShuffleOrder(DefaultShuffleOrder(order, System.nanoTime()))
            else shuffleFrom(at)
            player.shuffleModeEnabled = o.optBoolean("shuffle")
            player.repeatMode = o.optInt("repeat").coerceIn(0, 2)
        } catch (e: Exception) {
            Log.w("MyGo", "queue not restored: $e")
            radio = false
            player.clearMediaItems()
        }
    }

    /** Assistants ask through the session, in words. */
    private val voice = object : MediaSession.Callback {
        // The system, and apps the listener lets read notifications. Others have the links, which tell nothing.
        override fun onConnect(s: MediaSession, by: MediaSession.ControllerInfo): MediaSession.ConnectionResult =
            if (by.isTrusted || by.packageName == packageName) super.onConnect(s, by) else MediaSession.ConnectionResult.reject()

        override fun onAddMediaItems(s: MediaSession, by: MediaSession.ControllerInfo, items: List<MediaItem>): ListenableFuture<List<MediaItem>> {
            val words = items.firstOrNull()?.requestMetadata?.searchQuery
                ?: return Futures.immediateFailedFuture(UnsupportedOperationException())
            val out = SettableFuture.create<List<MediaItem>>()
            Thread {
                try {
                    val f = Commands.find(if (words.isBlank()) emptyMap() else mapOf("q" to words))
                    main.post { radio = false }
                    // A session queues from the first song given.
                    out.set((f.tracks.drop(f.index) + f.tracks.take(f.index)).map(::item))
                } catch (e: Exception) {
                    out.setException(e)
                }
            }.start()
            return out
        }
    }

    override fun onGetSession(info: MediaSession.ControllerInfo) = session

    override fun onTaskRemoved(rootIntent: Intent?) {
        // Buffering between songs is playing too.
        if (!player.playWhenReady || player.playbackState == Player.STATE_IDLE || player.playbackState == Player.STATE_ENDED) stopSelf()
    }

    override fun onDestroy() {
        save()
        main.removeCallbacks(saver)
        instance = null
        session.release()
        player.release()
        disk.shutdown()
        super.onDestroy()
    }
}
