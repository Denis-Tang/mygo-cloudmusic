package com.denistang.mygomusic

import android.content.Context
import android.content.SharedPreferences
import org.json.JSONObject

/** What the listener chose in the settings. The quality is kept with the queue. */
object Settings {
    private val defaults = mapOf(
        "theme" to "system", "translation" to true, "byDate" to true, "byAI" to true, "agents" to true, "cacheMB" to 1024,
    )
    private lateinit var prefs: SharedPreferences

    fun open(context: Context) {
        if (!::prefs.isInitialized) prefs = context.applicationContext.getSharedPreferences("settings", Context.MODE_PRIVATE)
    }

    /** A value of another kind than its setting's is a damaged one. */
    private fun get(name: String): Any {
        val fallback = defaults.getValue(name)
        return prefs.all[name]?.takeIf { it::class == fallback::class } ?: fallback
    }

    fun on(name: String) = get(name) as Boolean
    fun number(name: String) = get(name) as Int
    fun all() = JSONObject(defaults.mapValues { get(it.key) })

    fun set(name: String, value: Any) {
        require(defaults[name]?.let { it::class == value::class } == true) { name }
        prefs.edit().apply {
            when (value) {
                is Boolean -> putBoolean(name, value)
                is Int -> putInt(name, value)
                else -> putString(name, value as String)
            }
        }.apply()
    }
}
