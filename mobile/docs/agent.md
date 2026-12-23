# 让 Agent 点歌

同一台手机或平板上的 Agent、自动化工具，用一个链接就能让云音乐放歌。应用没有运行时也可以，链接会把它叫起来。

```
mygomusic://play?title=海阔天空&artist=Beyond
```

链接里的中文和符号要做 URL 编码。安卓应用用 `ACTION_VIEW` 打开链接；命令行（比如 Termux）可以用：

```sh
am start -a android.intent.action.VIEW -d 'mygomusic://play?title=%E6%B5%B7%E9%98%94%E5%A4%A9%E7%A9%BA&artist=Beyond'
```

## 指令

| 链接 | 作用 |
|---|---|
| `play?title=…&artist=…` | 放指定的歌。歌名和歌手都要对得上，对不上就提示没找到，不会放别的歌代替。可以只给其中一个 |
| `play?q=…` | 按一句话搜索，放第一首能播放的 |
| `play?playlist=…` | 放“我的歌单”里的一个，名字可以只写一部分 |
| `play?source=daily` | 放每日推荐 |
| `play?source=liked` | 放我喜欢的音乐 |
| `play` | 接着放；没有在放的歌时放每日推荐 |
| `add?…` | 参数同上，放到下一首；加 `where=last` 放到队列最后 |
| `pause`、`resume`、`next`、`previous` | 暂停、继续、下一首、上一首 |
| `seek?sec=90` | 跳到第 90 秒 |
| `shuffle?on=1`、`shuffle?on=0` | 打开、关闭随机播放；`play` 也可以加 `shuffle=1` |
| `repeat?mode=off`、`one`、`all` | 不循环、单曲循环、列表循环 |
| `quality?level=lossless` | 音质，下一首起生效：`standard`、`higher`、`exhigh`、`lossless`、`hires`、`jymaster` |
| `sleep?min=30` | 30 分钟后暂停，`min=0` 取消 |

知道歌名和歌手时用 `title` 和 `artist`，比 `q` 准。

## 结果

屏幕上会短暂显示放了哪首歌，或为什么没有放。用 `startActivityForResult` 打开链接的应用还会收到结果：`result` 这一项是 JSON，成功时有 `ok`、`title`、`artist`、`playing`，失败时有 `error`。

没找到歌或参数写错时，正在放的歌不受影响。一分钟最多搜索 30 次，指定歌名的播放算 2 次，因为还要找同一歌手的歌接着放。

## Agent 在后台时

安卓不许后台的应用打开链接。这时把同样的链接当广播发给 `com.denistang.mygomusic`，前提是云音乐还在运行：

```sh
am broadcast -a com.denistang.mygomusic.COMMAND -d 'mygomusic://next' -p com.denistang.mygomusic
```

用 `sendOrderedBroadcast` 发送可以收到同样的 JSON 结果。云音乐没有在运行时，安卓不会送达广播，结果是空的；这时要等 Agent 回到前台，再打开链接。

系统助手用安卓标准的 `android.media.action.MEDIA_PLAY_FROM_SEARCH` 也可以点歌。

在云音乐的“设置 → 允许其他应用点歌”里可以整个关掉，关掉后所有指令都回答 `error`。

链接不能点红心、改歌单、退出登录，也读不到账号信息。网页打不开这种链接，只有设备上的应用可以。
