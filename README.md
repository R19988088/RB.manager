# 动感弹珠 · 铺面管理器（RB PACK STUDIO）

一个纯 Go 写的 REFLEC BEAT（`.rb` 曲包）管理器。双击 exe 就能用，不需要安装 .NET、不需要浏览器内核、不联网。
![界面预览](docs/preview.png)

## 它能做什么

- **左侧曲库**：把文件夹或压缩包直接拖进窗口，就会自动扫描里面的 `.rb` 曲包（`.rb` 本身就是个 zip，压缩包里套 `.rb` 也能读，实测 923MB 的 PACK.zip 里 300 多首一次全部列出）。滚轮或拖右侧滚动条都能翻。
- **右侧歌曲信息**：封面、曲名、假名、罗马音、艺术家、BPM、三个难度等级，还有 BAS/MED/HAR 铺面预览（7 轨 × P1/P2 双面板），难度点卡片顶部右侧的 BAS/MED/HAR 切换。
- **试听**：封面右上角一个圆按钮，点一下就从当前进度开始播 `bgm`，再点暂停；下面的时钟和细进度条可以直接点、直接拖，松手就从新位置继续放。空格键也能播放/暂停。
- **手机直连**：用 USB 或无线调试连上装了 `com.reflectbeat` 或改包版 `com.dgbz.reflectbeat` 的手机，直接浏览手机里的曲库；左侧可以按游戏里的文件夹切换、返回上级，也能新建文件夹（见下面「手机直连」）。
- **手机成绩**：选中手机曲目后，右侧显示这首歌 BASIC / MEDIUM / HARD 的分数、AAA+ 等级、AR、FC、游玩次数和最后游玩时间；有成绩的歌曲会在列表封面左侧按已游玩难度显示 B/M/H 小图标和对应分数，只读，不会改手机里的数据。
- **手机分类**：连接手机后自动读取游戏「曲包分组」，在左侧分类栏生成同名分类；也可以新建、删除分类，把歌曲缩略图拖进分类，或把分类开关关掉。分类名会写进曲包 `manifest.json` 的 `packGroup`，游戏「曲包分组」里能看到；关掉的分类会在改包 APK 里隐藏，曲包文件本身不删。
- **曲库和开关都在本地**：曲库清单、分类关系、每一首歌和每一个分类的显示开关都存在 `%LOCALAPPDATA%\RBManager\library\手机序列号.json`；改开关只改这份本地文件，点「同步」才一次性写进手机。手机没连时照样能翻曲库、看信息、点开关（见下面「本地曲库与同步」）。
- **编辑并保存**：右侧信息全部可改，点「保存并覆盖源文件」直接写回原来的 `.rb`，并且**在压缩包内自动留备份**。
- **谱面解密另存**：导入 / 打开曲包后，后台自动把每个 `.rb` 里加密的 `note_bas` / `note_med` / `note_har` 解密成明文 RBFF，按歌名存到 `%LOCALAPPDATA%\RBManager\decrypted\<歌名>\*.rbff`；**不改源包**，已经存过的直接跳过（见下面「谱面解密另存」）。

## 怎么用

1. 双击 `动感弹珠铺面管理器.exe`。
2. 把 `E:\下载\动感弹珠 铺面` 这样的文件夹（或某个 `.rb` / `.zip`）拖到窗口里；也可以用右上角「打开文件夹 / 打开文件」。
3. 左边点一首歌，右边就能看信息和铺面。
4. 改完信息按 `Ctrl + S` 或点右下角「保存并覆盖源文件」。

快捷键：`Ctrl+O` 打开文件夹、`Ctrl+S` 保存、`空格` 播放/暂停、`↑ ↓` 上下选歌、`Esc` 清掉提示。

## 手机直连（USB / 无线调试）

点顶部的「手机曲库」进入手机模式，左边会出现连接面板。

**USB**

1. 手机打开「开发者选项 → USB 调试」，用数据线连电脑；
2. 手机上弹出「允许 USB 调试」时点允许；
3. 点「刷新 USB 设备」。程序会自动找 `adb.exe`（程序目录、`platform-tools`、Android SDK、PATH 和本机常见安装位置都会找）。

**无线（Android 11+）**

1. 手机和电脑连同一个 Wi-Fi，打开「开发者选项 → 无线调试」；
2. 点「使用配对码配对」，把显示的 `IP:端口` 和 6 位配对码填到左边的「配对 IP:端口 / 6 位配对码」，点「配对」；
3. 再把无线调试页的「IP:端口」填到「手机 IP:端口」，点「连接」。

连上后，左侧搜索框下面就是文件夹栏：

- `‹` 返回上级目录；
- 中间显示当前文件夹，点 `▾` 可以从下拉里直接选文件夹；
- `＋` 在当前文件夹里新建目录，名字支持中文，不能包含 `/ \ : * ? " < > |`；
- 根目录会递归列出全部曲目，进入子文件夹只看该文件夹里的曲目。

### 分类目录

手机模式最左侧是「分类」栏，分类关系跟着本地曲库走，点「同步」时才写进手机。

- 第一次连接手机时，管理器读取 `/sdcard/rb/songs/*/manifest.json` 的 `packGroup`，自动生成游戏里已有的分组；已经存过本地曲库后不会再覆盖，点分类栏右上角 `↻` 可以重新读取并补齐；
- 点分类栏右上角 `＋` 新建分类，输入名字后点「创建」；
- 点分类名切换筛选；「全部曲目」显示所有歌，「未归类」只显示还没放进分类的歌；
- 把歌曲缩略图**拖到分类名上**，这首歌就归入该分类；拖到「未归类」会移出分类；
- 分类右侧的 `◉ / ○` 是分类的显示开关：`○` 表示这个分类在游戏里关掉，里面的歌全部隐藏；
- 每一行歌曲最右侧还有一个单独开关：`◉` 显示、`○` 隐藏那一首歌，行会变暗提示；
- 分类右侧 `×` 删除分类，分类里的歌自动回到「未归类」。

### 本地曲库与同步

开关全部先落在电脑上，手机只是被写入的一方：

1. **第一次连上**时，如果电脑上还没有这台手机的曲库，就从手机取一份回来（种子），之后每次连接只做合并：补新增的歌、更新改过的信息，**已经设好的开关一个都不动**；
2. 改分类、拖歌曲、点任何开关，都只改本地库，左上角「同步」变成青色并带一个圆点，表示手机还没收到；
3. 点「同步」，一次把这段时间的所有开关写进手机：关掉的曲包改名为 `hidden-rb-xxx`（单文件 `.rb` 改成 `.rb.hidden`），分类写回 `manifest.json` 的 `packGroup`，最后删掉 `/sdcard/rb/packs.idx` 让游戏下次启动重扫；
4. 同步时手机要是掉线（无线调试睡眠断开），会提示「手机没连上」，**圆点保留**，唤醒手机再点一次即可；已经写成功的部分不会丢；
5. **手机没连也能用**：点「手机曲库」会用本地曲库把列表、分类、封面重建出来，顶上显示「本地曲库 · 未连接」，照样能看信息、点开关，等连上再同步。

本地曲库存在 `%LOCALAPPDATA%\RBManager\library\<IP_端口>.json`，换手机（序列号不同）会各存一份，互不影响。第一次连上后台会把每个曲包 `manifest.json` 里的曲名、艺术家、BPM、难度一次性读回本地，所以断线后列表里显示的仍是真正的曲名，不是文件夹哈希。

右侧「歌曲信息」下面的「手机曲库 · 只读」只表示**歌曲信息和成绩不能在这里编辑**；分类栏和两个开关都可写，但写的是本地曲库，点「同步」才落到手机的 `categories.json`、`manifest.json` 的 `packGroup` 和隐藏时的目录名上。

### 成绩文件从哪来

程序会依次找：

- 改包版的 `/sdcard/rb/scores/reflectbeat.xml`，以及 `/sdcard/rb/songs` 下的曲库；
- `/sdcard/Android/data/com.reflectbeat/files` 及游戏的外部目录（不需要 root）；
- `/data/data/com.reflectbeat` 里的 `ScoreData.sqlite`、`databases/*.sqlite`、`shared_prefs/*.xml`（需要手机 root，或游戏是 debuggable 版本）。

改包版把每个曲包保存成 `manifest.json + charts/ + media/` 的文件夹；管理工具会读取 `manifest.json` 里的曲名、艺术家、BPM 和三档难度。成绩键形如 `score:rbplus_120000527:BASIC:...`，值里的 `battleScore`、`achievementRate`、`grade`、`clearLamp` 会被解析到对应难度。

支持三种常见格式：Core Data 风格的 `ZSCOREDATA` 表（`ZTUNEID` + `ZSCOBAS/MED/HAR`、`ZARBAS/MED/HAR` 等列）、一行一个难度的长表（`tune_id, difficulty, score, rate, fc, play_count`）、以及 JSON / SharedPreferences XML。

**普通零售版注意**：`com.reflectbeat` 是正式签名包，默认不允许 `run-as` 读内部数据；如果手机没有 root，而游戏又把成绩写在 `/data/data/com.reflectbeat` 里，程序只能读到外部目录。此时右侧会显示「手机里没有可读取的成绩文件：游戏成绩在应用私有目录，未 root 的手机无法直接读取」，不会假装有成绩。想读内部成绩需要 root，或换用可调试版游戏包。

命令行诊断（只读）：

```powershell
.\RBManager.exe -phone
```

会打印 adb 路径、设备、包路径、各候选曲库目录的 `.rb` 数量、`run-as` 结果和成绩候选文件，方便确认手机把数据放在哪。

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
- `info` 是 Apple XML plist，键的顺序、缩进、换行都会按原样写回，不会把文件搞乱；`Options` 这类嵌套 `<dict>` 也会原样保留。

### 加密是怎么处理的

打开曲包时程序会先拿 `info` 探一下：直接能当 plist 读就是**明文包**，读不了就依次用两套口令解，解通了就记住这把钥匙，包里其余条目（封面、谱面、音频）全部按同一状态透明读取。整个过程你不用管，界面上会显示当前包是「明文」还是「加密 · iOS 口令 / plus 口令」。

- 解密结果会落到 `%LOCALAPPDATA%\RBManager\dec`（按「包路径 + 文件大小 + 修改时间 + 条目名」索引，改包自动失效，总量超 512MB 自动清最旧的）。下次打开同一首、或者重启程序再点回来，就不用重新解一遍。
- 压缩包里套的 `.rb` 会连带解压结果一起留在内存里（最近 6 个），在 923MB / 2.18GB 的大 PACK 里换歌，开包从 31ms 降到 0.5ms。
- **写回时保持原来的加密状态**：加密包存回去还是密文，明文包还是明文，不会把包「洗」成另一种格式，游戏那边照常认。

想知道某个文件夹里哪些包是加密的，可以不开界面直接扫：

```powershell
.\RBManager.exe -scan "E:\下载\动感弹珠 铺面"
```

会逐包报告明文 / 口令① / 口令② / 无法识别，最后给出合计。扫描只读，不会改任何文件。

目前只剩一种封装读不了：

- 条目内容被 `=RBHOT=` 头包裹的包（`special.zip` 里的 806xxxxx 那批）。这类包连 `artwork`、`note_*` 都是同一套封装，不是标准 BFCodec，需要专门的解包规则。

> 注：之前误判为「第三把口令」的那几个包（`AXIS`、`Spica`、`THE FALLEN`、`FLOWER`、`打打打打打打…` 的第二版），实际用的是 plus 口令，只是 `info` 里带了一层嵌套 `<dict>` 的 `Options`，平铺 plist 解析器读不了。现在解析器已支持嵌套 `<dict>`/`<array>`，这几个包可以正常读取和编辑。

这些包不会进曲库，顶部统计里会显示「N 个无法读取」，不会被静默忽略。

### 谱面解密另存（RBFF）

数据格式和口令/解密算法参照 [LingFeng-bbben/reflect-beat-plus-rb-format](https://github.com/LingFeng-bbben/reflect-beat-plus-rb-format)（`csharp/RbDecrypt.cs`）核对过，同一套 BFCodec 口令、同一个 RBFF 规格。

**导入即导出**：拖入文件夹 / 压缩包、右上角「打开文件夹 / 打开文件」、带路径启动、手机曲库导入到本地，解析完曲库后后台都会把这一批曲包里加密的 `note_bas` / `note_med` / `note_har` 解密出来，以明文 RBFF（`.rbff`）另存到：

```
%LOCALAPPDATA%\RBManager\decrypted\<歌名>\note_bas.rbff
                                              \note_med.rbff
                                              \note_har.rbff
```

- 只写新文件，**不碰源 `.rb`**（源包保持原来的加密状态，游戏照常认）；
- 已经存过且非空的 `.rbff` 直接跳过，重复导入同一批曲包只是几次 `os.Stat`；
- 打不开 / 没有可解密谱面的包（比如 `=RBHOT=` 封装）计入失败，不会写半个文件；
- 状态栏会提示「已自动保存 N 首解密谱面（M 个 .rbff）→ 目录」，同时写进日志 `chart export: songs=… files=… skipped=… failed=…`；
- 输出根目录可以用环境变量 `RB_DECRYPT_DIR` 改；一首歌一个文件夹，用 `.rb` 文件名（大 PACK 里是内嵌成员名）去掉扩展名，非法字符替换成 `_`。

想整批导出也可以不开界面：

```powershell
.\RBManager.exe -decrypt "E:\下载\动感弹珠 rb 谱面\RBHOT AC 初代 PACK"
.\RBManager.exe -decrypt -o "D:\decrypted" "某个.zip" "某个文件夹"
```

实测（`-decrypt`，冷缓存）：初代 PACK 103 个包 → 101 首 / 303 个 `.rbff`，失败 2 首，约 0.2 秒；`RBHOT AC groovin!! PACK.zip`（923MB）→ 309 首 / 927 个 `.rbff`，18 秒；`special.zip`（2.18GB）→ 486 首 / 1458 个 `.rbff`，失败 194 首（`=RBHOT=` 那批），42 秒。再跑一遍全部跳过。

**支持的谱面版本**：v10–v14、v20（v20 在 v10+ 头之后还多 4 条 36 字节的 lane / fly-time 记录），以及初代 v6 / v7。v7 是定长结构——32 字节头 + 每个音符 40 字节（`spawn` / `travel` 帧、所属轨与音符、左右面板、类型、长条按帧的长度），没有 tempo / slide 表；`RBHOT AC 初代 PACK` 里的 `Shiny Sky`、`サマータイム！！` 和 `RBHOT AC SPECIAL PACK` 里的 `Survival games (DiGiTAL LiVE Ver.)` 就是 v7，之前报「铺面版本 7 暂不支持」，现在能正常预览了。v7 没有写轨道，预览用确定性的规则布轨。全曲库 4752 个谱面实测解析 0 错误（v11 1324、v13 1499、v14 1920、v7 9）。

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

- **界面**：纯 Win32 + GDI+ 自绘（`window.go` / `ui.go` / `gfx.go` + `gdip.cpp` 的 cgo 胶水），没有任何 WebView、没有 Qt、没有 Electron。exe 约 9.5MB，全部资源编译进程序，单文件可拷走。
- **绘制分层**：整窗分成「静态场景」和「实时层」两张位图。曲库列表、播放按钮/时钟、提示条是实时层，其余（背景、面板、封面、铺面预览、编辑框）画一次就缓存起来；滚动列表时只重画实时层，一帧从 200ms 级降到 15ms 级。
- **输入框**：用原生 `EDIT` 控件叠在自绘圆角框里，所以能正常用输入法打日文、能选中复制；字号按窗口 DPI 重建，175% 屏上不会被系统默认小字顶掉。
- **音频**：`MCI`（`mciSendStringW`）直接播 M4A，`bgm` 按需解密到 `%LOCALAPPDATA%\RBManager\audio` 缓存，第二次秒开。拖动进度条用 `play ... from` 一步到位，不会停在暂停状态。
- **换歌**：一次开包读出 plist + 封面 + 当前难度谱面 + 音频，结果进内存 LRU 缓存（80 首），并预取下一首；点歌先用扫描到的元信息立刻铺满界面，细节随后补上。解密过的条目另存一份到磁盘（`dec/`），跨进程复用。
- **读包缓存**：压缩包里的内嵌 `.rb` 解压后在内存里留最近 6 份，大 PACK 里换歌不用反复解同一个成员；明文包直接读，加密包第一次解密、之后走磁盘缓存。
- **DPI**：manifest 声明 PerMonitorV2，窗口按 `GetDpiForWindow` 重算 1500×920 逻辑客户区，175% 屏上字和线都是清晰的物理像素。
- **源文件**：`bf.go`/`bf_tables.go` 加密，`plist.go` plist，`pkg.go` 包读写与备份，`chart.go` 铺面解析（v6/v7/v10–v14/v20），`chartexport.go` 谱面解密另存与 `-decrypt`，`cgbi.go` 封面，`app.go` 状态与扫描，`ui.go` 绘制与交互；手机相关在 `adb.go`（adb 封装）、`phone.go`（设备/文件夹/曲库）、`score.go`（成绩模型与解析）、`categories.go`（分类与隐藏标记）、`sqlite.go`（纯 Go 只读 SQLite）。

## 已知限制

- 铺面预览只是「看一眼分布」，不做判定线动画和打击音。
- `free` 类谱面在文件里没有写死轨道（轨道交给游戏随机），预览用固定规则布轨，所以和游戏里实际跑的可能不完全一样，但疏密和节奏是对得上的。
- 保存时如果曲包正被别的程序占用（比如解压软件开着），会提示写入失败，关掉再存即可。
- 谱面解密另存只导出能解的包：`=RBHOT=` 封装的包解不开，计入失败数（参考仓库同样解不了）。v6 的结构是按 v7 推断的，手头没有真实 v6 样本。
- 手机模式不改曲包和成绩；分类功能会写 `/sdcard/rb/categories.json`，并在关闭分类显示时写曲包 `.hidden` 或把单文件 `.rb` 改名为 `.rb.hidden`。删除分类或重新打开显示会恢复。
- 手机曲库同时支持单文件 `.rb` 和改包版的文件夹曲库（`manifest.json`）。文件夹曲库会读取 `media/jacket.png` 封面和 `media/audio.m4a` 音频，选中歌曲时按需把音频拉到本地缓存；但目前不显示铺面预览，也不能在管理工具里编辑保存。
- 手机成绩能否读到取决于游戏把文件放在哪：改包版直接读 `/sdcard/rb/scores/reflectbeat.xml`；原版外部目录可直接读，内部目录需要 root 或 debuggable 包。
