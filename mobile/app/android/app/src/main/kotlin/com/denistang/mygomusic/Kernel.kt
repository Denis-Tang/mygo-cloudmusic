package com.denistang.mygomusic

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.security.KeyStore
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** The Go kernel: NetEase's API, lyrics and the filters, shared with the desktop. */
object Kernel {
    private var ready = false

    var signedIn = false
        private set

    private external fun nativeSetup(dir: ByteArray, cache: ByteArray, key: ByteArray): Int
    private external fun nativeCall(method: ByteArray, args: ByteArray): ByteArray

    @Synchronized
    fun setup(context: Context) {
        if (ready) return
        System.loadLibrary("kernel")
        val dir = File(context.filesDir, "kernel").apply { mkdirs() }
        val cache = File(context.filesDir, "filter").apply { mkdirs() }
        val r = nativeSetup(dir.path.toByteArray(), cache.path.toByteArray(), secretKey(context))
        check(r >= 0) { "kernel setup failed" }
        signedIn = r == 1
        ready = true
    }

    /** Blocks on the network: never on the main thread. */
    fun call(method: String, args: String): String =
        String(nativeCall(method.toByteArray(), args.toByteArray()))

    /** The key that seals the login, itself sealed by a key that never leaves the keystore. */
    private fun secretKey(context: Context): ByteArray {
        val prefs = context.getSharedPreferences("kernel", Context.MODE_PRIVATE)
        val kept = prefs.getString("key", null)
        if (kept != null) {
            try {
                val b = Base64.decode(kept, Base64.NO_WRAP)
                val c = Cipher.getInstance("AES/GCM/NoPadding")
                c.init(Cipher.DECRYPT_MODE, wrappingKey(), GCMParameterSpec(128, b, 0, 12))
                return c.doFinal(b, 12, b.size - 12)
            } catch (e: Exception) {
                // The keystore's key is gone, as after a restore: sign in again.
                android.util.Log.w("MyGo", "login key unreadable, making a new one: ${e.javaClass.simpleName}")
                runCatching { KeyStore.getInstance("AndroidKeyStore").apply { load(null) }.deleteEntry("mygo-login") }
            }
        }
        val key = ByteArray(32).also { SecureRandom().nextBytes(it) }
        try {
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.ENCRYPT_MODE, wrappingKey())
            prefs.edit().putString("key", Base64.encodeToString(c.iv + c.doFinal(key), Base64.NO_WRAP)).commit()
        } catch (e: Exception) {
            // Music plays without a keystore: only the login lasts no longer than this run.
            android.util.Log.w("MyGo", "login key not kept: ${e.javaClass.simpleName}")
        }
        return key
    }

    private fun wrappingKey(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey("mygo-login", null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder("mygo-login", KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build()
            )
            generateKey()
        }
    }
}

/** The song cannot be played by this listener: trying again would not help. */
class UnavailableException(message: String) : IOException(message)

/** Where songs stream from. Addresses expire, so they are asked for as a song opens. */
object Streams {
    class Found(val url: String, val size: Long, val at: Long)

    private val found = HashMap<String, Found>()

    fun resolve(id: Long, level: String): Found {
        val key = "$id/$level"
        val now = android.os.SystemClock.elapsedRealtime()
        synchronized(found) { found[key]?.takeIf { now - it.at < 10 * 60_000 }?.let { return it } }
        val r = JSONObject(Kernel.call("stream", JSONObject().put("id", id).put("level", level).toString()))
        val error = r.optString("error")
        if (error.isNotEmpty()) throw if (r.optBoolean("unavailable")) UnavailableException(error) else IOException(error)
        val got = r.getJSONObject("ok").let { Found(it.getString("url"), it.optLong("size"), now) }
        val served = r.getJSONObject("ok").let { it.optString("level") + " " + it.optString("type") }
        android.util.Log.i("MyGoPerf", "address song=$id asked=$level got=$served size=${got.size} ms=${android.os.SystemClock.elapsedRealtime() - now}")
        synchronized(found) {
            if (found.size > 200) found.clear()
            found[key] = got
        }
        return got
    }

    /** Asks again for an address that was turned down. */
    fun drop(id: Long, level: String) = synchronized(found) { found.remove("$id/$level") }

    fun forget() = synchronized(found) { found.clear() }
}
