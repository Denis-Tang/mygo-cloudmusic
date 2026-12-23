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
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.LeastRecentlyUsedCacheEvictor
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.analytics.AnalyticsListener
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.upstream.DefaultLoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import androidx.media3.extractor.DefaultExtractorsFactory
import androidx.media3.session.DefaultMediaNotificationProvider
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.concurrent.Executors

/** Plays the queue, on screen or off it, with the system's media controls. */
@OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService() {
    companion object {
        var instance: PlaybackService? = null
            private set
        var level = "exhigh"
        private var cache: SimpleCache? = null

        fun item(t: JSONObject): MediaItem {
            val id = t.getLong("id")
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
        val songs = cache ?: SimpleCache(
            File(cacheDir, "songs"), LeastRecentlyUsedCacheEvictor(1L shl 30), StandaloneDatabaseProvider(applicationContext)
        ).also { cache = it }
        val resolving = ResolvingDataSource.Factory(
            DefaultHttpDataSource.Factory().setConnectTimeoutMs(8000).setReadTimeoutMs(15000)
        ) { spec ->
            val id = spec.uri.lastPathSegment!!.toLong()
            spec.withUri(Uri.parse(Streams.resolve(id, spec.uri.getQueryParameter("level") ?: "exhigh")))
        }
        val source = CacheDataSource.Factory().setCache(songs).setUpstreamDataSourceFactory(resolving)
            .setCacheKeyFactory { it.uri.toString() }
            .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)
        val policy = object : DefaultLoadErrorHandlingPolicy() {
            override fun getRetryDelayMsFor(info: LoadErrorHandlingPolicy.LoadErrorInfo): Long =
                if (unavailable(info.exception) != null) C.TIME_UNSET else super.getRetryDelayMsFor(info)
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
        session = MediaSession.Builder(this, player).setSessionActivity(open).build()
        restore()
        instance = this
        main.postDelayed(saver, 15_000)
    }

    /** Streams at [to] from the next song on: the one that plays keeps the file it began. */
    fun use(to: String) {
        if (to == level) return
        level = to
        val at = player.currentMediaItemIndex
        val items = (0 until player.mediaItemCount).map { item(player.getMediaItemAt(it).localConfiguration!!.tag as JSONObject) }
        if (at + 1 < items.size) player.replaceMediaItems(at + 1, items.size, items.subList(at + 1, items.size))
        if (at > 0) player.replaceMediaItems(0, at, items.subList(0, at))
        save()
    }

    fun asked(pick: Boolean) {
        askedAt = System.currentTimeMillis()
        picked = pick
        skipped = 0
        lastError = null
    }

    private fun unavailable(e: Throwable?): UnavailableException? =
        generateSequence(e) { it.cause }.take(8).filterIsInstance<UnavailableException>().firstOrNull()

    private val listener = object : Player.Listener {
        override fun onMediaItemTransition(item: MediaItem?, reason: Int) {
            Log.i("MyGoPerf", "track song=${item?.mediaId} index=${player.currentMediaItemIndex} reason=$reason")
            if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO) picked = false
            save()
        }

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
            .put("shuffle", player.shuffleModeEnabled).put("repeat", player.repeatMode).put("level", level)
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
            val tracks = o.getJSONArray("tracks")
            val items = (0 until tracks.length()).map { item(tracks.getJSONObject(it)) }
            if (items.isEmpty()) return
            player.setMediaItems(items, o.getInt("index").coerceIn(items.indices), o.getLong("position").coerceAtLeast(0))
            player.shuffleModeEnabled = o.optBoolean("shuffle")
            player.repeatMode = o.optInt("repeat").coerceIn(0, 2)
        } catch (e: Exception) {
            Log.w("MyGo", "queue not restored: $e")
            player.clearMediaItems()
        }
    }

    override fun onGetSession(info: MediaSession.ControllerInfo) = session

    override fun onTaskRemoved(rootIntent: Intent?) {
        if (!player.isPlaying) stopSelf()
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
