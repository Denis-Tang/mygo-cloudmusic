# MyGo 云音乐

> 一款精简的第三方网易云音乐桌面客户端，让听歌更专注。

[**下载安装**](https://github.com/Denis-Tang/mygo-cloudmusic/releases/latest) · [**更新记录**](CHANGELOG.md) · [**问题反馈**](https://github.com/Denis-Tang/mygo-cloudmusic/issues)

如果觉得好用，欢迎点一个 Star 支持一下。

## Overview | 产品介绍

MyGo 云音乐是一款面向 Windows 和 Linux 的第三方网易云音乐客户端。如果你主要用网易云音乐听歌，想保留日推、搜索、歌单和歌词，同时减少不常用的功能入口，可以用它专注听歌。

它也能播放本机的音乐文件夹，当作本地播放器使用。它默认按发行日期筛选每日推荐和私人 FM，减少遇到新近发行的 AI 歌曲的机会；你也可以自己选择筛选范围。播放时使用网易云音乐提供的音源，支持从标准到超清母带等音质选择。

## Preview | 产品预览

### 随封面变色的播放页

![MyGo 云音乐播放页：左封面平滑过渡到右侧逐字歌词与翻译，底栏控件与文字随封面取色](docs/images/now-playing.png)

宽屏下，封面从左侧的清晰画面自然过渡到右侧的虚化背景；歌名、歌手、进度条与逐字歌词随封面取色并自动适配深浅底色，支持歌词翻译与间奏热评。

### 首页「为你推荐」

![MyGo 云音乐首页：黑胶唱片每日推荐卡片与推荐歌单网格](docs/images/home.png)

首页以黑胶唱片每日推荐卡片开篇，随当日首曲封面动态取色，下方集中展示推荐歌单。

### 柔和封面背景与渐进雾幕顶栏

![MyGo 云音乐歌单页：封面取色柔和背景、渐进雾幕滚动顶栏与播放/随机激活态](docs/images/playlist-mist.png)

歌单、每日推荐与专辑页自动按封面色调生成柔和背景，滚动时平滑过渡为「渐进雾幕」，告别生硬的白条切边；「正在播放」与「随机播放中」按钮提供清晰的实时状态反馈。

### 深色模式与液态玻璃浮岛

![MyGo 云音乐深色模式：液态玻璃浮岛滚动顶栏与悬浮页标题](docs/images/playlist-islands-dark.png)

在「界面 → 滚动顶栏样式」中可切换至「液态玻璃浮岛」：取消横贯顶部的整行顶栏，画面直达窗口顶部，滚动时仅在返回区与右上角控件周围凝结通透玻璃胶囊，并在深滚列表时自动浮现当前页标题。

### 私人 FM 封面联动极光背景

![MyGo 云音乐私人 FM：封面联动极光背景、动态字符纹理与心动模式](docs/images/personal-fm.png)

私人 FM 根据当前播放歌曲封面实时联动柔光极光背景与动态字符纹理，支持推荐、熟悉、探索三种模式以及半透明层次的心动模式。

## Performance | 轻量与低占用

不同于常见的 Electron / WebView 桌面套壳客户端，MyGo 云音乐使用 **Go + 原生 UI 渲染框架**直接编译为本地机器码，在启动速度、安装包体积与长期后台听歌的硬件占用上具有明显优势：

- **极致轻量的原生体量**：不捆绑 Chromium 浏览器内核或任何前端运行时；Windows 安装包仅约 **6.3 MB**，独立主程序约 **20 MB**，全程**单进程**运行，无多余后台上报守护进程。
- **静止零空转，长时挂机省电**：应用层与底层局部重绘深度配合，页面、封面与滚动动效停稳后自动停帧——播放页封面停稳时无用片元重绘降至 **0%**，私人 FM 暂停后降至 **0.069%**。
- **播放与歌词按需局部刷新**：播放页逐字歌词推进时仅触发约 **0.95%** 的片元绘制量，歌词间奏期低至 **0.003%**，换行仅约 **1.5%**；私人 FM 播放中启用纹理复用与遮挡剔除，片元调用量直接减半（约 **48%**），动态字符网格预热后实现 **0 次堆内存分配**、单帧 CPU 计算中位数仅 **2.75 ms**。

以上显卡与 CPU 指标均可复现，详细测试方法与完整对比表见[渲染性能验证](docs/gpu-profiling.md)。

## Features | 核心功能

### 1. 智能 AI 歌曲过滤与发行日期筛选

在每日推荐和私人 FM 中自动识别并拦截批量发行的 AI 单曲，并支持将不喜欢的歌手设为“不再推荐”（可在设置中随时恢复）。

同时默认过滤专辑发行日期在 **2026 年 2 月 27 日及以后**的歌曲。日期按北京时间计算；无法获取专辑发行日期时，歌曲会暂时保留。在设置的“发行日期过滤”中，可分别勾选每日推荐、私人 FM 和其他播放（搜索、歌单等）。

### 2. 封面氛围视觉与双可选滚动顶栏

- **柔和封面背景**：歌单、每日推荐与专辑页顶部随封面取色生成柔和背景，可在「界面」中随时开关。
- **两种滚动顶栏样式**：默认「渐进雾幕」在滚动时自然渐进模糊并融入背景色调，消除侧栏交界硬缝；也可切换为「液态玻璃浮岛」，让内容直达顶部、仅在操作按钮周围凝结通透胶囊。
- **随封面变色的播放页与私人 FM**：播放页的歌名、歌手、进度条和逐字歌词随封面取色，文字自动适配深浅底色；私人 FM 随封面联动极光与动态字符背景，静止或切页时自动停帧以降低显卡占用。
- 点击封面切换歌词显示，在“更多”面板中查看待播清单和热评；面板支持折叠、拖动和调整分区高度。

### 3. 搜索、收藏与日常听歌

搜索提供“综合”、单曲、歌单、专辑、歌手和用户分类，也支持在歌单内查找歌曲。喜欢的歌曲可以收藏到歌单，歌单和专辑可以收藏，收藏的专辑可在“我的收藏”中查看；侧栏歌单支持直接拖动排序与拖拽调整侧栏宽度。

歌单与每日推荐页的「播放全部 / 播放」按钮会实时切换为带音律条的「正在播放」与悬停「暂停播放」状态；「随机播放」会真正从可播曲目中随机抽取歌曲开播并高亮提示，再次点击可立刻切换另一首随机曲目。

界面支持歌词翻译、浅色和深色主题、侧栏收起以及退出后恢复播放进度。Windows 任务栏悬停预览展示方形歌曲封面卡片，下方可直接切歌、播放暂停或喜欢歌曲；Alt+Tab 与分屏选窗保持显示实时主界面。

### 4. 音质选择与播放

可在设置中选择标准、较高、极高、无损、Hi-Res 和超清母带音质。实际音质取决于歌曲提供的音源和账号权限；部分音质需要会员。播放器会对非 48 kHz 音源进行采样率转换，因此不能保证与官方客户端的输出完全相同。

在线歌曲先缓冲再播放，断流后积累缓冲再继续；听过的歌曲可缓存到本机。点选歌曲加载失败时，播放条会保留选中的歌曲并提示原因。较早的歌单或 FM 加载请求也不会覆盖你后来点选的歌曲。

### 5. 本地音乐

在设置的“本地音乐”中添加存放音乐的文件夹，其中的 MP3、FLAC 与 M4A 会按歌手、专辑、歌名排列在侧栏的“本地音乐”中。播放时读取文件内的标签和封面，同名 `.lrc` 歌词随歌曲滚动，可以直接当作本地播放器使用。本地歌曲不进在线缓存，也不参与每日推荐、私人 FM 和发行日期过滤。

## Quick Start | 快速开始

### 环境要求

- Windows 或 Linux，支持 amd64 和 arm64 架构。
- 使用网易云音乐账号扫码登录，会员曲目和音质按账号权限提供。

### 安装

前往 [GitHub Releases](https://github.com/Denis-Tang/mygo-cloudmusic/releases/latest)，下载适用于 Windows 或 Linux 的安装包，按提示安装并启动。

## Usage | 使用指南

### 开始听歌

1. 使用网易云音乐账号扫码登录。
2. 在首页查看每日推荐，或搜索歌曲、打开自己的歌单。
3. 打开设置，选择需要的音质和发行日期过滤范围。
4. 点击歌曲开始播放，展开播放页查看封面、歌词和待播清单。

### 收藏与更新

在底部播放条或播放页把当前歌曲添加到歌单；在歌单、专辑详情页点击收藏。打开“我的收藏”查看收藏的专辑。

在设置中点击“检查更新”，或开启自动检查更新和自动下载安装。也可以从 [GitHub Releases](https://github.com/Denis-Tang/mygo-cloudmusic/releases/latest) 下载最新安装包。

## Architecture | 技术架构

使用 Go 和 [MyGo](https://github.com/egoist/mygo) 构建原生桌面界面，不使用 WebView。播放器负责音频解码、缓存和播放；网易云音乐接口提供登录、歌曲和推荐等数据。安装包和签名更新包通过 GitHub Releases 分发。

## Project Structure | 项目结构

```text
main.go             程序入口
internal/app/       界面与交互
internal/netease/   网易云音乐接口
internal/player/    播放、解码与缓存
internal/lyrics/    歌词解析
docs/               界面预览与说明
website/            项目网站
```

## Configuration | 配置说明

日常使用在应用设置中调整，无需编辑配置文件。

| 设置项 | 作用 |
| --- | --- |
| 外观 | 跟随系统，或选择浅色、深色主题 |
| 歌单封面背景 | 开关歌单、每日推荐与专辑页顶部的柔和虚化封面背景 |
| 滚动顶栏样式 | 在「渐进雾幕」与「液态玻璃浮岛」两种滚动顶栏风格间切换 |
| AI 歌曲过滤 | 智能识别并拦截每日推荐与私人 FM 中的批量 AI 歌手，支持恢复已屏蔽歌手 |
| 发行日期过滤 | 分别勾选每日推荐、私人 FM 和其他播放；默认勾选前两项 |
| 音质 | 选择标准、较高、极高、无损、Hi-Res 或超清母带 |
| 音量均衡 | 按歌曲响度调整播放音量 |
| 歌曲缓存 | 选择本机缓存大小，或清除已缓存的歌曲 |
| 本地音乐 | 添加或移除本机音乐文件夹，支持重新扫描 |
| 更新 | 检查新版本，调整自动检查和下载安装设置 |

## Development | 开发指南

构建源码需要 Go 1.27.3 或更高版本。

```bash
git clone https://github.com/Denis-Tang/mygo-cloudmusic.git
cd mygo-cloudmusic
```

在仓库目录运行：

```bash
go tool mygo dev       # 开发模式运行
go tool mygo build     # 打包到 build/
go test ./internal/... # 运行项目测试
go vet ./...           # 检查 Go 代码
```

要一并启用 MyGo 的局部重绘补丁，先执行 `go mod download`，再用 `go run ./scripts/gpu build` 打包。普通构建保留应用层优化。两种构建的区别、画面对照和显卡计时方法见[渲染性能验证](docs/gpu-profiling.md)。

私人 FM 的极光和字符背景保持原有动画节奏。播放时复用纹理并跳过被遮住的区域。封面停稳后，歌词和进度条变化只重画需要更新的部分。

持续集成会运行代码检查和测试，跳过刘海播放器相关测试，避免依赖真实音频设备。

### 调试与自动化

程序会把日志写到用户数据目录下的 `logs/app-<日期>.log`，保留 7 天；界面绘制时崩溃会记下堆栈到 `logs/crash-*.log`，并把错误显示在窗口里，不会反复崩溃。

设置环境变量后，可以用本机 HTTP 接口控制程序，不必移动鼠标，也不必盯着屏幕：

| 变量 | 作用 |
| --- | --- |
| `MYGO_CONTROL=1` | 在 `127.0.0.1` 的随机端口启动控制接口，把端口和令牌写入用户数据目录的 `control.json` |
| `MYGO_HEADLESS=1` | 启动后不显示窗口，只跑逻辑，适合无人值守测试 |

接口都需要带令牌（请求头 `X-Control-Token`，或查询参数 `token`）：

| 请求 | 作用 |
| --- | --- |
| `GET /state` | 当前页面、播放状态、进度、队列数量、最近错误 |
| `GET /screenshot.png?w=1200&h=800` | 按当前状态在后台渲染一张截图 |
| `POST /click?label=为你推荐` | 点击带有该无障碍标签的控件 |
| `POST /type?text=晴天` / `POST /key?key=Enter` | 向当前输入框输入文字或按键 |
| `POST /open?page=local` | 打开页面：`home`、`fm`、`collected`、`local` 等 |
| `POST /play?index=0` | 播放当前页面列表的第几条 |
| `POST /search?q=周杰伦` | 在当前页面搜索 |
| `POST /seek?sec=120` | 跳转到指定秒数 |
| `GET /errors` / `POST /quit` | 读取最近错误、退出程序 |

例如：

`scripts/debug.ps1` 会用这两个变量启动 `build/release-local` 里的程序，打印控制地址和令牌；程序退出后把退出码写进 `logs/exit.log`，并列出最近的崩溃文件。加 `-Visible` 显示窗口，加 `-Restart` 退出后自动重启。

```bash
TOKEN=$(jq -r .token "$APPDATA/MyGo 云音乐/control.json")
PORT=$(jq -r .port "$APPDATA/MyGo 云音乐/control.json")
curl -s "http://127.0.0.1:$PORT/state?token=$TOKEN"
curl -s -X POST "http://127.0.0.1:$PORT/open?page=local&token=$TOKEN"
curl -s "http://127.0.0.1:$PORT/screenshot.png?token=$TOKEN" -o shot.png
```

## FAQ | 常见问题

**为什么搜索到的新歌仍然可以播放？**

搜索和歌单等播放入口默认不启用日期过滤。要在这些入口过滤，勾选设置中的“其他播放（搜索、歌单等）”；取消勾选“每日推荐”或“私人 FM”则会关闭对应范围的过滤。

**为什么点歌后没有开始播放？**

先查看歌曲是否被标为不可播放，以及播放条中的提示。平台临时限制、登录失效、会员或购买权限、试听、网络和解码错误会分别提示原因。连续播放会跳过明确无完整播放权限或命中日期过滤的歌曲；平台和网络异常会保留选中歌曲并停止连续跳过。

**为什么选择了高音质，播放时仍可能不是该音质？**

歌曲的可用音源和账号权限各不相同，网易云音乐可能返回较低的音质。

**支持 macOS 吗？**

项目面向 Windows 和 Linux；后续不再开发或适配 macOS 版本。

## Contributing | 参与贡献

欢迎通过 [Issue](https://github.com/Denis-Tang/mygo-cloudmusic/issues) 反馈问题，或提交 Pull Request 改进项目。

## License | 开源协议

本项目采用 [AGPL-3.0](LICENSE) 许可证。

## Acknowledgements | 致谢

- [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic)：本项目 fork 自这个上游仓库，界面与功能都从它而来；感谢原作者 EGOIST 与所有贡献者
- [MyGo](https://github.com/egoist/mygo)：原生 UI 与应用框架
- [Lucide](https://lucide.dev)：菜单的复制、链接与编辑图标，许可见 [lucide-license.txt](icon/lucide-license.txt)
- [NeteaseCloudMusicApi](https://github.com/Binaryify/NeteaseCloudMusicApi)：eapi 加密与登录流程的参考
- [go-m4a](https://github.com/tphakala/go-m4a)（MIT）与 [go-aac](https://github.com/tphakala/go-aac)（LGPL-2.1-or-later）：M4A 容器的解析与 AAC 解码
- [dhowden/tag](https://github.com/dhowden/tag)：本地音乐的标签与封面读取
- [folia-major](https://github.com/chthollyphile/folia-major)：歌词动画效果的参考
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx)、[Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) 与 [Silero VAD](https://github.com/snakers4/silero-vad)：本机语音识别

本项目与网易云音乐官方无关，音乐版权归各权利人所有。
