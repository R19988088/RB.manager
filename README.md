# 动感弹珠 · 铺面管理器（RB PACK STUDIO）

一个纯 Go 写的 REFLEC BEAT（`.rb` 曲包）管理器。双击 exe 就能用，不需要安装 .NET、不需要浏览器内核、不联网。

![界面预览](docs/preview.png)

## 它能做什么

- **左侧曲库**：把文件夹或压缩包直接拖进窗口，就会自动扫描里面的 `.rb` 曲包（`.rb` 本身就是个 zip，压缩包里套 `.rb` 也能读，实测 923MB 的 PACK.zip 里 300 多首一次全部列出）。滚轮或拖右侧滚动条都能翻。
- **右侧歌曲信息**：封面、曲名、假名、罗马音、艺术家、BPM、三个难度等级，还有 BAS/MED/HAR 铺面预览（7 轨 × P1/P2 双面板），难度点卡片顶部右侧的 BAS/MED/HAR 切换。
- **试听**：封面右上角一个圆按钮，点一下就从当前进度开始播 `bgm`，再点暂停；下面的时钟和细进度条可以直接点、直接拖，松手就从新位置继续放。空格键也能播放/暂停。
- **编辑并保存**：右侧信息全部可改，点「保存并覆盖源文件」直接写回原来的 `.rb`，并且**在压缩包内自动留备份**。

## 怎么用

1. 双击 `动感弹珠铺面管理器.exe`。
2. 把 `E:\下载\动感弹珠 铺面` 这样的文件夹（或某个 `.rb` / `.zip`）拖到窗口里；也可以用右上角「打开文件夹 / 打开文件」。
3. 左边点一首歌，右边就能看信息和铺面。
4. 改完信息按 `Ctrl + S` 或点右下角「保存并覆盖源文件」。

快捷键：`Ctrl+O` 打开文件夹、`Ctrl+S` 保存、`空格` 播放/暂停、`↑ ↓` 上下选歌、`Esc` 清掉提示。

## 备份是这样做的

每次保存，程序会先把**旧的** `info`（原始密文，一个字节都不动）写进同一个 `.rb` 里：

- `info.bak` —— 上一次保存前的内容，覆盖式，只留最近一份；
- `backup/info_年月日-时分秒.bak` —— 每次一份，最多留 10 份。

包里的其他文件（`bgm`、`pre`、`artwork`、`note_*`、`title_*`、`artist_*`）会被**原样复制**，不会重新压缩，保存前后逐字节一致（已用 SHA-1 逐个比对验证过）。

改坏了想退回？点「从 info.bak 还原」把备份读回编辑框，再保存一次即可。

## 支持的曲包

- REFLEC BEAT plus 的 `.rb`（BFCodec 加密，两套口令 `Konami ReflecBeat For iOS.` / `Konami ReflecBeatplus.` 都支持）；
- 新版本没加密的明文 `.rb`；
- iOS 特有的 CgBI 格式 PNG 封面会自动还原成正常颜色；
- `info` 是 Apple XML plist，键的顺序、缩进、换行都会按原样写回，不会把文件搞乱。

## 自己编译

需要 Go 1.22+ 和 MinGW-w64（提供 gcc/g++/windres）。

```powershell
# 1. 生成 DPI / 控件清单资源（只需一次，仓库里已带 rsrc.syso）
windres.exe -i app.rc -o rsrc.syso

# 2. 编译
$env:CGO_ENABLED='1'
$env:TMP='E:\cgotmp'; $env:TEMP='E:\cgotmp'   # 用户名是中文时必须指到纯英文路径
$env:Path="D:\app\MSYS2\mingw64\bin;$env:Path"
cd src
go build -o RBManager.exe .
```

自测（不改动任何原包）：

```powershell
go test -run TestSaveRoundTrip -v      # 保存 / 备份 / 其余条目不变
go build -o rbtest.exe . ; .\rbtest.exe -selftest "某个.rb"   # 解析信息
.\rbtest.exe -audiotest "某个.rb"                              # MCI 播放自检
```

## 技术说明

- **界面**：纯 Win32 + GDI+ 自绘（`window.go` / `ui.go` / `gfx.go` + `gdip.cpp` 的 cgo 胶水），没有任何 WebView、没有 Qt、没有 Electron。exe 约 7.5MB，全部资源编译进程序，单文件可拷走。
- **绘制分层**：整窗分成「静态场景」和「实时层」两张位图。曲库列表、播放按钮/时钟、提示条是实时层，其余（背景、面板、封面、铺面预览、编辑框）画一次就缓存起来；滚动列表时只重画实时层，一帧从 200ms 级降到 15ms 级。
- **输入框**：用原生 `EDIT` 控件叠在自绘圆角框里，所以能正常用输入法打日文、能选中复制；字号按窗口 DPI 重建，175% 屏上不会被系统默认小字顶掉。
- **音频**：`MCI`（`mciSendStringW`）直接播 M4A，`bgm` 按需解密到 `%LOCALAPPDATA%\RBManager\audio` 缓存，第二次秒开。拖动进度条用 `play ... from` 一步到位，不会停在暂停状态。
- **换歌**：一次开包读出 plist + 封面 + 当前难度谱面 + 音频，结果进内存 LRU 缓存（80 首），并预取下一首；点歌先用扫描到的元信息立刻铺满界面，细节随后补上。
- **DPI**：manifest 声明 PerMonitorV2，窗口按 `GetDpiForWindow` 重算 1500×920 逻辑客户区，175% 屏上字和线都是清晰的物理像素。
- **源文件**：`bf.go`/`bf_tables.go` 加密，`plist.go` plist，`pkg.go` 包读写与备份，`chart.go` 铺面解析，`cgbi.go` 封面，`app.go` 状态与扫描，`ui.go` 绘制与交互。

## 已知限制

- 铺面预览只是「看一眼分布」，不做判定线动画和打击音。
- `free` 类谱面在文件里没有写死轨道（轨道交给游戏随机），预览用固定规则布轨，所以和游戏里实际跑的可能不完全一样，但疏密和节奏是对得上的。
- 保存时如果曲包正被别的程序占用（比如解压软件开着），会提示写入失败，关掉再存即可。
