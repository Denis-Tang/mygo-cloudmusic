package com.denistang.mygomusic

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import org.json.JSONObject

/**
 * The way in for an app that is itself off screen, which Android lets open no link: the same links, sent
 * as a broadcast. It works while the player runs, as Android lets no player begin from there.
 */
class CommandReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val asks = isOrderedBroadcast
        val pending = goAsync()
        val answer = { o: JSONObject ->
            if (asks) pending.setResult(if (o.has("error")) 0 else -1, o.toString(), null)
            pending.finish()
        }
        Settings.open(context)
        try {
            val (name, args) = Commands.read(intent.data)
            val s = PlaybackService.instance ?: throw CommandException("云音乐没有在运行，要先用链接打开它")
            Commands.run(s, name, args, answer)
        } catch (e: CommandException) {
            answer(JSONObject().put("error", e.message))
        }
    }
}
