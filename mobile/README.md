# 云音乐移动端

基线是桌面版 `v0.1.15`。界面用 Flutter，安卓播放用 Media3，网易云接口、歌词和过滤直接用仓库根目录 `internal/` 里的 Go 代码。

| 目录 | 内容 |
|---|---|
| `kernel/` | Go 内核的手机入口。`host/` 代替桌面框架 MyGo，只提供数据目录和加密存储，`internal/` 不用改 |
| `app/lib/` | 界面、动效 |
| `app/android/.../kotlin/` | 播放服务、登录密钥、与界面的通道 |

构建（需要 Go 1.27.3、Flutter 3.50.4、Android SDK 与 NDK 27.2）：

```bash
ANDROID_HOME=… FLUTTER=…/flutter ./build.sh release
```

测试：`cd kernel && go test ./core`，`cd app && flutter test`。

真机测出声时间：`adb logcat -s MyGoPerf`，`sound … ms=` 是从点击到扬声器开始出声的毫秒数。

签名：`app/android/key.properties`（不进仓库）写 `storeFile`、`storePassword`、`keyAlias`、`keyPassword`，release 包就用这把密钥。没有这个文件时用调试密钥签名，那样的包不能用来发布。
