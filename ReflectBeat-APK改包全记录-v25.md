# ReflectBeat APK 改包全记录（v25）

> 适用对象：本机小米 24031PN0DC（Android 17 / arm64-v8a）上的 `ReflectBeat-v0.10.0-pre.2-20261207`。
>
> 本文记录的是**直接修改 APK** 的完整方案，不是修改游戏源码后重新编译。以后遇到同款 APK 或新版本，可以按本文的“改动清单 + 构建流程 + 验收方法”复现。

---

## 0. 结论速览

当前最终产物：

| 项目 | 值 |
|---|---|
| APK | `E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.2-final.apk` |
| 包名 | `com.dgbz.reflectbeat` |
| versionCode | `25` |
| versionName | `0.10.0-pre.2-rb25` |
| 启动 Activity | `com.reflectbeat.MainActivity` |
| APK 大小 | `31,918,326` 字节 |
| APK SHA-256 | `266F5ECAC77F7D99443D2091B327EE5A2307B1717797DE7319EBB041DAA61B85` |
| v4 idsig | 同目录 `ReflectBeat-rb-0.10.0-pre.2-final.apk.idsig`，255,415 字节 |
| 签名证书 SHA-256 | `3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1` |

最终数据布局：

```text
/sdcard/rb/
├── packs.idx                 曲库索引（必须在根目录）
├── .bundled-seed.v1          内置曲包种子标记
├── scores/                   分数、成绩、设置
│   └── reflectbeat.xml
├── songs/                    所有已安装曲包目录（rb-* / rbz-*）
│   ├── rb-<hash>/            .rb / .rbz / zip 合集导入后的曲包
│   └── imported/             导入源压缩包归档（按需）
├── skins/                    皮肤
├── match_history/            对战历史
└── share_cards/              分享图
```

实测结果：

- `/sdcard/rb/songs` 下有 **340 个 `rb-*` 曲包目录**；
- 游戏内曲库显示 **349 首**；
- 分数实际写入 `/sdcard/rb/scores/reflectbeat.xml`；
- 再次导入 `RBHOT AC VOLZZA PACK.zip`，新增 41 首，曲包直接落到 `songs`；
- 根目录不再保留 `rb-*` 曲包目录。

---

## 1. 基线信息

### 1.1 原始 APK

| 项目 | 值 |
|---|---|
| 原始文件 | `C:\Users\画画的\Downloads\ReflectBeat-v0.10.0-pre.2-20261207.apk.1` |
| 大小 | `31,904,574` 字节 |
| SHA-256 | `932BBC968A49BF95A48404F953F12F37E13EC9B1B1024F2206F6F6A84549A603` |
| 原包名 | `com.reflectbeat` |
| 原 versionCode | `7` |
| 原 versionName | `0.10.0-pre.2` |
| minSdk / targetSdk | `29 / 35` |
| ABI | `arm64-v8a` |

### 1.2 工具与环境

| 工具 | 路径 / 版本 |
|---|---|
| apktool | `E:\rbwork\tools\apktool.jar`，2.10.0 |
| JDK | `E:\000 app\Android_dev\jdk17\bin\java.exe`，OpenJDK 17 |
| Android SDK build-tools | `E:\000 app\Android_dev\android-sdk\build-tools\36.0.0` |
| adb | `E:\000 app\Android_dev\android-sdk\platform-tools\adb.exe` |
| 7-Zip | `C:\Program Files\7-Zip\7z.exe` |
| 解码工程 | `E:\rbwork\decoded` |
| 辅助源码 | `E:\rbwork\helper\src\com\reflectbeat\AutoImport.java` |
| 辅助 dex | `E:\rbwork\helper\dex4\classes.dex` |
| 真机无线 ADB | `192.168.2.170:38169`（本次也使用过 USB 序列号 `2f4eb0ad`） |

### 1.3 固定签名

| 项目 | 值 |
|---|---|
| Keystore | `E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks` |
| Alias | `reflectbeat` |
| Store / Key 密码 | `rb-repack-2026` |
| DN | `CN=ReflectBeat Repack, O=DGBZ, C=CN` |
| 有效期 | 36500 天 |
| 证书 SHA-256 | `3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1` |

> 以后升级必须继续使用同一个 keystore，否则无法覆盖安装。网页安装器还要同时提供与当前 APK 匹配的 `.idsig`。

---

## 2. 改动总览

| # | 位置 | 改动 | 目的 |
|---|---|---|---|
| 1 | 新增 `com/reflectbeat/StorageRoot.smali` | 注入存储根目录类 | 把数据根目录改到 `/sdcard/rb`，并提供 `dir()`、`songs()`、`scores()`、`check()` |
| 2 | `com/reflectbeat/MainActivity.smali` | `onCreate` 权限 gate 修正 | 存储不可写时不再继续进入灰屏；正常才继续 |
| 3 | `com/reflectbeat/MainActivity.smali` | `onCreate` 末尾调用 `AutoImport.scan(this)` | 启动后自动扫描根目录曲包 |
| 4 | `w1/o0.smali` | 构造函数改用 `StorageRoot.songs()`，并让内部 `LD/t c` 也以 `songs` 为基准 | 曲包目录和导入目标都落到 `songs` |
| 5 | `w1/o0.smali` | 去掉 Android 不存在的 `File(File)` 单参构造 | 修复运行时构造异常 |
| 6 | `u1/t0.smali` | 扫描入口由 `getExternalFilesDir(null)` 改为 `StorageRoot.dir()` | 设置里的扫描真正扫 `/sdcard/rb` |
| 7 | `B/l0.smali` | `D(File,...)` 允许 `.rb`，并把 `.locals` 调为 18 | 扫描器识别旧格式 `.rb` |
| 8 | `B/l0.smali` | 扫描完成后可调用 `AutoImport.importRootNow()` | 手动扫描复用自动导入链 |
| 9 | 新增 `com/reflectbeat/AutoImport.java` | 启动/手动扫描、构造 `content://`、调用 `MainActivity.k(Intent)` | 不直接调混淆导入器，改用游戏官方导入入口 |
| 10 | `AndroidManifest.xml` | 包名改为 `com.dgbz.reflectbeat`；增加 FileProvider | 与原版共存，并提供可读 URI |
| 11 | `res/xml/file_paths.xml` | 增加 `external-path name="rb" path="rb/"` | 把 `/sdcard/rb` 映射为 FileProvider URI |
| 12 | `classes2.dex` | 将 AutoImport 作为第二个 dex 打入 APK | 避免修改主 dex 的复杂合并 |
| 13 | `apktool.yml` | versionCode/版本名提升 | v25 覆盖升级 |
| 14 | 签名 | 固定 keystore + v4 签名 | 可覆盖安装，网页安装器可用 |

---

## 3. 关键改动详解

### 3.1 `StorageRoot`：新的存储根目录

文件：

```text
E:\rbwork\decoded\smali\com\reflectbeat\StorageRoot.smali
```

这个类是后来注入的，不属于原包。它提供四个静态入口：

```java
public static File dir();       // /sdcard/rb
public static File songs();     // /sdcard/rb/songs
public static File scores();    // /sdcard/rb/scores
public static boolean check(Activity activity);
```

#### 行为

1. `dir()` 懒加载 `/sdcard/rb`，并 `mkdirs()`。
2. `check(Activity)`：
   - 先判断 `/sdcard/rb` 是否可写；
   - 不可写则尝试 `mkdirs()`；
   - 仍失败则退回到：
     - `/sdcard/Android/data/com.dgbz.reflectbeat/files/rb/`，或
     - 应用 `filesDir`；
   - 返回 `true` 表示“可以继续启动”，但此时可能使用的是私有回退目录。
3. `songs()`：
   - 创建 `/sdcard/rb/songs`；
   - 遍历 `/sdcard/rb` 根目录；
   - 把以 `rb-` 或 `rbz-` 开头的目录 `renameTo` 到 `songs`；
   - 这样旧版本留在根目录的曲包会自动迁移。
4. `scores()`：
   - 创建 `/sdcard/rb/scores`；
   - 分数不再放 `songs`。

#### 重要细节

`songs()` 的迁移使用 `renameTo`，**目标已存在时不会覆盖，也不会自动合并**。如果根目录和 `songs` 里有同名目录，根目录会残留一份。v25 实测曾出现 210 个根目录重复副本，后来按 `manifest.json` 内容比对后清理。以后处理这种情况必须：

1. 先备份；
2. 确认同名目录的 `manifest.json` 和文件大小一致；
3. 只删除确认重复的根目录副本；
4. 不要删 `songs` 中唯一的一份。

#### `MainActivity` 中的 gate

`onCreate` 中现在是：

```smali
invoke-static {p0}, Lcom/reflectbeat/StorageRoot;->check(Landroid/app/Activity;)Z
move-result v0
if-nez v0, :rb_storage_ok
return-void
:rb_storage_ok
```

逻辑是：`check()` 返回真才继续；返回假直接退出，避免进入一个没有数据目录的灰屏界面。

早期这里用过 `if-eqz`，会在 `check()` 返回 false 时反而继续执行，是灰屏问题的一部分。

---

### 3.2 `MainActivity`：启动时挂自动导入

文件：

```text
E:\rbwork\decoded\smali\com\reflectbeat\MainActivity.smali
```

在 `B/l0` 初始化完成之后插入：

```smali
:try_start_rbauto
invoke-static {p0}, Lcom/reflectbeat/AutoImport;->scan(Landroid/app/Activity;)V
:try_end_rbauto
.catch Ljava/lang/Throwable; {:try_start_rbauto .. :try_end_rbauto} :catch_rbauto
```

必须放在 Activity 和 `MainActivity.B` 初始化之后，不能放在 `onCreate` 最开头，否则 `AutoImport` 里拿不到可用的 Activity 上下文。

`onCreate` 同时保留原有的权限/存储检查：

```smali
invoke-static {p0}, Lcom/reflectbeat/StorageRoot;->check(Landroid/app/Activity;)Z
```

---

### 3.3 `w1/o0`：曲包目录和导入目标

文件：

```text
E:\rbwork\decoded\smali\w1\o0.smali
```

这是 v25 最关键的一处。构造函数当前有效逻辑（简化）：

```smali
# v0 = StorageRoot.dir()      根目录 /sdcard/rb
# v1 = StorageRoot.songs()    /sdcard/rb/songs
move-object v3, v1            # v3 保存 songs

iput-object v1, p0, Lw1/o0;->a   # a = songs

new-instance p1, LD/t
const/16 v2, 0x19
invoke-direct {p1, v2, v3, v1}, LD/t;-><init>(ILjava/lang/Object;Ljava/lang/Object;)V
iput-object p1, p0, Lw1/o0;->c   # c 的基准目录 = songs

new-instance p1, Ljava/io/File;
const-string v1, "packs.idx"
invoke-direct {p1, v0, v1}, Ljava/io/File;-><init>(Ljava/io/File;Ljava/lang/String;)V
iput-object p1, p0, Lw1/o0;->d   # d = /sdcard/rb/packs.idx 仍在根目录

new-instance p1, Ljava/io/File;
const-string v1, ".bundled-seed.v1"
invoke-direct {p1, v0, v1}, Ljava/io/File;-><init>(Ljava/io/File;Ljava/lang/String;)V
iput-object p1, p0, Lw1/o0;->e   # e = /sdcard/rb/.bundled-seed.v1
```

字段含义：

| 字段 | 值 | 用途 |
|---|---|---|
| `a` | `/sdcard/rb/songs` | 已安装曲包目录、曲库元数据查找 |
| `b` | `w1/U` | 原逻辑需要的对象 |
| `c` | `LD/t`，基准 `songs` | **导入时创建曲包目录的基准** |
| `d` | `/sdcard/rb/packs.idx` | 曲库索引，保留在根目录 |
| `e` | `/sdcard/rb/.bundled-seed.v1` | 内置曲包种子，保留在根目录 |

#### 为什么只改 `a` 不够

实测 v23/v24 时只把 `o0.a` 改成 `songs`，新导入的曲包仍然落到根目录。原因是导入链路里的 `LD/t c` 也参与目录创建；`o0.a` 只覆盖“已安装曲包查找”，没有覆盖“新建曲包目录”。

必须同时把 `c` 的基准改成 `songs`，导入结果才会进入：

```text
/sdcard/rb/songs/rb-<hash>/
```

v25 修改后实测：导入 `RBHOT AC VOLZZA PACK.zip`，新增 41 首，全部进入 `songs`。

#### `File(File)` 构造问题

原包反编译出的 `w1/o0` 里存在 Android 上不存在的 `File(File)` 单参构造调用。已改为显式传入父目录和子路径，避免运行时 `NoSuchMethodError`。以后重新解码新版本时要用 `grep` 检查是否又出现：

```text
invoke-direct {vX, vY}, Ljava/io/File;-><init>(Ljava/io/File;)V
```

---

### 3.4 设置页“扫描导入目录”的路径

相关文件：

```text
E:\rbwork\decoded\smali\u1\0.smali
E:\rbwork\decoded\smali\B\l0.smali
```

#### `u1/t0`

原来的扫描入口会传：

```text
Context.getExternalFilesDir(null)
```

现在改成：

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object v0
invoke-virtual {p1, v0, v9, v7, p0}, LB/l0;->D(Ljava/io/File;Lj/u;Lu1/s0;LE1/c;)Ljava/lang/Object;
```

这样设置页的扫描真正扫 `/sdcard/rb`，而不是应用私有目录。

#### `B/l0.D`

`D(File, Lj/u, Lu1/s0, LE1/c)` 是扫描协程。现有修改：

- `.locals` 从原来的值改为 `18`，因为加入了额外寄存器；
- 文件扩展名判断增加 `"rb"`：

```smali
:cond_rb_ext
const-string v6, "rb"
```

- 扫描对象由传入的 `p1` 决定；`u1/t0` 传入 `StorageRoot.dir()`；
- 在合适的分支调用：

```smali
invoke-static {}, Lcom/reflectbeat/AutoImport;->importRootNow()V
```

这样手动扫描和启动自动扫描使用同一个导入器，不再依赖 `w1/j.g` 对旧 `.rb` 的直连行为。

扩展名过滤保持：

```text
.rbz  .rb  .osz  .zip  .7z  .rbskin
```

> 注意：`.rb` 和“zip 里装很多 `.rb` 的合集包”必须走游戏自己的导入入口。直接反射 `w1.j.g(String, L1.a, int, ...)` 对旧 `.rb` 会静默 no-op，这是早期“日志成功但曲库不增加”的根因。

---

### 3.5 `AutoImport`：自动导入的实现

文件：

```text
E:\rbwork\helper\src\com\reflectbeat\AutoImport.java
```

打包后的类在：

```text
E:\rbwork\helper\dex4\classes.dex
```

#### 对外 API

```java
AutoImport.scan(Activity activity);       // 启动自动扫描，只执行一次
AutoImport.rescan(Activity activity);     // 允许重新扫描
AutoImport.importRootNow();               // 手动入口：立即扫根目录
```

#### 启动流程

```text
AutoImport.scan()
  -> started 单次守卫
  -> 启动 rb-auto-import 线程
  -> Task.run()
     -> sleep 3000ms（等主界面首帧）
     -> migrateLegacy()（旧 /sdcard/rb/packs 迁移到根目录）
     -> 检查 .no-auto-import
     -> 扫描 /sdcard/rb 根目录文件
        .rbz .rb .osz .zip .7z .rbskin
     -> importRoot()
```

#### `importRoot()` 核心

```java
File root = rootDir();                       // 反射 StorageRoot.dir()
List<File> files = root 下的曲包文件;
for (File file : files) {
    Uri uri = FileProvider.getUriForFile(
        activity,
        activity.getPackageName() + ".fileprovider",
        file
    );
    Intent intent = new Intent(Intent.ACTION_VIEW);
    intent.setDataAndType(uri, mimeFor(file.getName()));
    intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
    MainActivity.k(intent);                  // 反射调用现有导入入口
}
```

`MainActivity.k(Intent)` 是游戏原有的入口，能处理：

- 单个 `.rb`
- 单个 `.rbz`
- zip 里多个 `.rb` 的合集
- `.osz`
- `.7z`

#### 为什么用 `content://`

实测：

- `content://com.android.externalstorage.documents/...` + `--grant-read-uri-permission` 可以导入；
- `file:///sdcard/...` 不能导入。

`AutoImport` 使用 `androidx.core.content.FileProvider`，并通过反射调用它的混淆方法：

```java
Class.forName("androidx.core.content.FileProvider")
    .getMethod("d", Context.class, String.class, File.class)
```

如果以后新包的 FileProvider 混淆名变了，需要：

1. 先用 `d`；
2. 失败时遍历 `FileProvider` 的方法，找参数为 `(Context, String, File)` 且返回 `Uri` 的方法；
3. 回退到 `Uri.fromFile` 只适合调试，正式导入不要依赖它。

#### 日志

```text
/sdcard/rb/autoimport.log
```

典型内容：

```text
... scan files=1
... intent files=1
... intent sent RBHOT AC VOLZZA PACK.zip
... 已提交导入：1 个
```

#### 当前实现的注意点

1. `importRoot()` 不会自己移动源压缩包；注释里“移动到 imported”是早期设计。源包导入后仍留在 `/sdcard/rb` 根目录，方便保留原档。
2. `Task` 仍会创建 `/sdcard/rb/imported` 空目录；真正归档的压缩包可以在 `songs/imported`。
3. `lastImportTime` 有 15 秒去重，连续点击扫描可能显示 `skip duplicate intent`。
4. `started` 单次守卫意味着启动自动扫描只跑一次；手动扫描要调用 `rescan`/`importRootNow`。

---

### 3.6 Manifest、FileProvider 与包名

文件：

```text
E:\rbwork\decoded\AndroidManifest.xml
E:\rbwork\decoded\res\xml\file_paths.xml
```

#### 包名

```xml
<manifest package="com.dgbz.reflectbeat" ...>
```

Activity 仍然是：

```xml
<activity android:name="com.reflectbeat.MainActivity" ...>
```

这是正常的：**Android 应用包名由 manifest 的 `package` 决定，Activity 类名可以仍是 `com.reflectbeat.MainActivity`**。不要为了改包名去批量改 smali 里的 `com/reflectbeat/...`，否则会找不到类。

同时需要同步：

- `<permission android:name="com.dgbz.reflectbeat.DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION" ...>`
- `<uses-permission ...>` 同上
- FileProvider authority

#### FileProvider

```xml
<provider
    android:name="androidx.core.content.FileProvider"
    android:authorities="com.dgbz.reflectbeat.fileprovider"
    android:exported="false"
    android:grantUriPermissions="true">
    <meta-data
        android:name="android.support.FILE_PROVIDER_PATHS"
        android:resource="@xml/file_paths"/>
</provider>
```

`file_paths.xml`：

```xml
<paths xmlns:android="http://schemas.android.com/apk/res/android">
    <cache-path name="share_cards" path="share_cards/" />
    <external-path name="rb" path="rb/" />
    <external-files-path name="app_files" path="." />
</paths>
```

`external-path` 的 `rb/` 把：

```text
/sdcard/rb/xxx.zip
```

映射成：

```text
content://com.dgbz.reflectbeat.fileprovider/rb/xxx.zip
```

如果换包名，必须同时改：

1. manifest 的 `package`
2. FileProvider 的 `android:authorities`
3. `file_paths.xml` 里 `external-path` 的名字可以不变，但路径必须是 `rb/`
4. `AutoImport` 里 authority 是运行时 `getPackageName() + ".fileprovider"`，通常不用改

#### 权限

```xml
<uses-permission android:name="android.permission.MANAGE_EXTERNAL_STORAGE"/>
```

Android 11+ 还需要在系统设置里授予“所有文件访问权限”。验证：

```powershell
adb shell appops get com.dgbz.reflectbeat MANAGE_EXTERNAL_STORAGE
# 期望：allow
```

`StorageRoot.check()` 在无权限时会退回到应用私有目录，所以“能进游戏但曲库为空/路径不对”不一定是崩溃，可能是权限没给或回退了。

---

## 4. 启动、扫描、导入的完整调用链

### 4.1 冷启动

```text
MainActivity.onCreate
  -> StorageRoot.check(this)
  -> 初始化 B/l0
  -> AutoImport.scan(this)
       -> 延迟 3 秒
       -> migrateLegacy()
       -> 扫描 /sdcard/rb 根目录曲包文件
       -> importRoot()
            -> FileProvider URI
            -> Intent(ACTION_VIEW)
            -> 反射 MainActivity.k(intent)
                 -> 游戏原有导入器
                 -> 曲包目录创建到 o0.c（songs）
                 -> 曲库索引写 /sdcard/rb/packs.idx
```

### 4.2 设置页“扫描导入目录”

```text
设置页点击
  -> u1/t0.m(...)
  -> StorageRoot.dir() 的 File 传给 B/l0.D
  -> B/l0.D 过滤 .rbz/.rb/.osz/.zip/.7z/.rbskin
  -> AutoImport.importRootNow()
  -> 同上 FileProvider -> MainActivity.k -> 导入到 songs
```

### 4.3 `.rb` 合集包

```text
xxx.zip (内部多个 .rb)
  -> AutoImport 送到 MainActivity.k
  -> 游戏识别 zip
  -> 逐个 .rb 展开
  -> 每个曲包生成 rb-<hash> 目录
  -> 目标目录 songs
```

---

## 5. 重新构建流程（从解码工程到可安装 APK）

以下命令是本次实际使用流程的整理。路径按本机环境写死，换机器时替换。

### 5.1 解码原始 APK

```powershell
$java = 'E:\000 app\Android_dev\jdk17\bin\java.exe'
& $java -jar 'E:\rbwork\tools\apktool.jar' d `
  'C:\Users\画画的\Downloads\ReflectBeat-v0.10.0-pre.2-20261207.apk.1' `
  -o 'E:\rbwork\decoded' -f
```

### 5.2 修改 smali / manifest

按本文第 3 节修改：

- `com/reflectbeat/StorageRoot.smali`
- `com/reflectbeat/MainActivity.smali`
- `w1/o0.smali`
- `u1/t0.smali`
- `B/l0.smali`
- `AndroidManifest.xml`
- `res/xml/file_paths.xml`

`StorageRoot` 如果没有源码，可以保留 smali；它是纯 Java 逻辑，不依赖 Kotlin。

### 5.3 编译 AutoImport（辅助 dex）

`AutoImport.java` 只依赖 Android SDK，不直接依赖游戏的混淆类；游戏类型全部通过反射。

```powershell
$androidJar = 'E:\000 app\Android_dev\android-sdk\platforms\android-35\android.jar'
$classes = 'E:\rbwork\helper\classes'
New-Item -ItemType Directory -Force $classes | Out-Null
& 'E:\000 app\Android_dev\jdk17\bin\javac.exe' `
  -source 8 -target 8 `
  -classpath $androidJar `
  -d $classes `
  'E:\rbwork\helper\src\com\reflectbeat\AutoImport.java'
```

打包成 dex：

```powershell
$bt = 'E:\000 app\Android_dev\android-sdk\build-tools\36.0.0'
& "$bt\d8.bat" `
  --lib $androidJar `
  --min-api 29 `
  --output 'E:\rbwork\helper\dex4' `
  "$classes\com\reflectbeat"
```

产物：

```text
E:\rbwork\helper\dex4\classes.dex
```

这个 dex 当前大小约 18 KB。

### 5.4 提升版本号

编辑：

```text
E:\rbwork\decoded\apktool.yml
```

```yaml
versionInfo:
  versionCode: 25
  versionName: 0.10.0-pre.2-rb25
```

覆盖安装必须保证新 `versionCode` 大于已安装版本。

### 5.5 构建未签名 APK

**本机中文用户名会导致 aapt2 临时文件路径问题**，必须把 TMP/TEMP 指到纯 ASCII 目录：

```powershell
New-Item -ItemType Directory -Force 'E:\rbwork\tmp' | Out-Null
$env:TMP = 'E:\rbwork\tmp'
$env:TEMP = 'E:\rbwork\tmp'

$java = 'E:\000 app\Android_dev\jdk17\bin\java.exe'
& $java '-Djava.io.tmpdir=E:\rbwork\tmp' `
  -jar 'E:\rbwork\tools\apktool.jar' b `
  'E:\rbwork\decoded' `
  -o 'E:\rbwork\build25-raw.apk' `
  --use-aapt2
```

否则可能报：

```text
could not open extensions file C:\Users\<中文用户名>\AppData\Local\Temp\...
```

### 5.6 加入辅助 dex

```powershell
$seven = 'C:\Program Files\7-Zip\7z.exe'
Copy-Item 'E:\rbwork\build25-raw.apk' 'E:\rbwork\build25-merged.apk' -Force
Copy-Item 'E:\rbwork\helper\dex4\classes.dex' 'E:\rbwork\tmp\classes2.dex' -Force

& $seven a -tzip 'E:\rbwork\build25-merged.apk' 'E:\rbwork\tmp\classes2.dex'
```

注意：必须显式 `-tzip`，否则 7-Zip 可能按扩展名误判为 gzip。

确认：

```powershell
& $seven l -tzip 'E:\rbwork\build25-merged.apk' | Select-String 'classes'
# classes.dex
# classes2.dex
```

### 5.7 对齐、签名

```powershell
$bt = 'E:\000 app\Android_dev\android-sdk\build-tools\36.0.0'

& "$bt\zipalign.exe" -f -p 4 `
  'E:\rbwork\build25-merged.apk' `
  'E:\rbwork\build25-aligned.apk'

& "$bt\apksigner.bat" sign `
  --ks 'E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks' `
  --ks-key-alias reflectbeat `
  --ks-pass pass:rb-repack-2026 `
  --key-pass pass:rb-repack-2026 `
  --v4-signing-enabled true `
  --out 'E:\rbwork\build25-signed.apk' `
  'E:\rbwork\build25-aligned.apk'
```

产物：

```text
E:\rbwork\build25-signed.apk
E:\rbwork\build25-signed.apk.idsig
```

### 5.8 校验

```powershell
$bt = 'E:\000 app\Android_dev\android-sdk\build-tools\36.0.0'
$apk = 'E:\rbwork\build25-signed.apk'

& "$bt\aapt2.exe" dump badging $apk |
  Select-String "package:|launchable-activity:"

& "$bt\apksigner.bat" verify --print-certs $apk |
  Select-String "Signer #1 certificate SHA-256|Verified using v3"
```

期望：

```text
package: name='com.dgbz.reflectbeat' versionCode='25' versionName='0.10.0-pre.2-rb25'
Signer #1 certificate SHA-256 digest: 3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1
```

### 5.9 安装与真机验证

```powershell
$adb = 'E:\000 app\Android_dev\android-sdk\platform-tools\adb.exe'
& $adb -s 2f4eb0ad install -r 'E:\rbwork\build25-signed.apk'
& $adb -s 2f4eb0ad shell am force-stop com.dgbz.reflectbeat
& $adb -s 2f4eb0ad shell am start -W -n com.dgbz.reflectbeat/com.reflectbeat.MainActivity
```

检查：

```powershell
& $adb -s 2f4eb0ad shell 'ls -d /sdcard/rb/songs/rb-* | wc -l'
& $adb -s 2f4eb0ad shell 'cat /sdcard/rb/autoimport.log | tail -20'
& $adb -s 2f4eb0ad shell 'ls -l /sdcard/rb/scores'
```

---

## 6. 数据迁移与清理（危险操作，先备份）

### 6.1 推荐备份

在改动数据前：

```powershell
$adb = 'E:\000 app\Android_dev\android-sdk\platform-tools\adb.exe'
& $adb -s 2f4eb0ad pull /sdcard/rb 'E:\rbwork\rb-backup'
```

如果空间不足，至少备份：

```text
/sdcard/rb/packs.idx
/sdcard/rb/scores/reflectbeat.xml
/sdcard/rb/songs/
```

`packs.idx` 丢失会导致曲库重建；不要随手删除。

### 6.2 根目录旧曲包迁入 songs

`StorageRoot.songs()` 会自动迁移 `rb-*` / `rbz-*`，但目标同名时不会覆盖。也可以手动：

```powershell
& $adb -s 2f4eb0ad shell `
  'for d in /sdcard/rb/rb-*; do [ -d "$d" ] || continue; n=$(basename "$d"); [ -e "/sdcard/rb/songs/$n" ] || mv "$d" /sdcard/rb/songs/; done'
```

### 6.3 处理重复目录

如果根目录和 `songs` 有同名目录，先比较：

```powershell
& $adb -s 2f4eb0ad shell `
  'd=/sdcard/rb/rb-xxx; n=$(basename "$d"); md5sum "$d/manifest.json" "/sdcard/rb/songs/$n/manifest.json"; du -sk "$d" "/sdcard/rb/songs/$n"'
```

确认 `manifest.json` 和大小一致后，才删除根目录副本：

```powershell
& $adb -s 2f4eb0ad shell 'rm -rf /sdcard/rb/rb-xxx'
```

不要在没有比对的情况下批量 `rm -rf /sdcard/rb/rb-*`，否则可能删掉唯一曲包。

### 6.4 分数目录

最终只保留：

```text
/sdcard/rb/scores/reflectbeat.xml
```

旧副本 `/sdcard/rb/songs/scores` 可以删除；实际游玩后确认根目录文件时间戳更新。

---

## 7. v25 验收记录

真机（小米 24031PN0DC，Android 17）实测：

1. 安装 v25 后曲库显示 **349 首**；
2. `/sdcard/rb/songs` 下有 **340 个 `rb-*` 目录**；
3. 根目录 `rb-*` 目录数为 **0**；
4. `/sdcard/rb/scores/reflectbeat.xml` 存在，游玩后 mtime 更新；
5. 把 `RBHOT AC VOLZZA PACK.zip` 放入根目录并启动：
   - 导入界面显示 `805201080.rb` 等；
   - 新增 41 首；
   - 曲包目录落在 `songs`；
6. 根目录 `packs.idx`、`.bundled-seed.v1` 仍在；
7. 应用可正常进入游戏，无灰屏。

---

## 8. 常见问题与排查

### 8.1 安装后“没有新曲包”

按顺序检查：

1. 文件是否真的在 `/sdcard/rb` 根目录，而不是 `Download` 或 `songs`；
2. 扩展名是否是 `.rb`、`.rbz`、`.zip`、`.7z`、`.osz`、`.rbskin`；
3. 看日志：

```powershell
& $adb -s 2f4eb0ad shell 'tail -30 /sdcard/rb/autoimport.log'
```

4. 日志出现 `scan files=0`：根目录没有可识别文件；
5. 日志出现 `intent sent` 但曲库不增加：检查 `MainActivity.k` 是否收到 URI，优先试 content URI；
6. 检查 `packs.idx` 是否还在根目录。

### 8.2 手动用 `file://` 测试没有效果

不要用 `file://`。用 content URI 验证：

```powershell
& $adb -s 2f4eb0ad shell am start -W --grant-read-uri-permission `
  -a android.intent.action.VIEW `
  -d 'content://com.android.externalstorage.documents/document/primary%3ADownload%2FRBHOT-SPECIAL.zip' `
  -t application/zip `
  -n com.dgbz.reflectbeat/com.reflectbeat.MainActivity
```

这条命令只是验证系统导入链；`AutoImport` 自己用 FileProvider 生成 content URI。

### 8.3 启动灰屏 / 没有内容

- 检查“所有文件访问权限”：

```powershell
& $adb -s 2f4eb0ad shell appops get com.dgbz.reflectbeat MANAGE_EXTERNAL_STORAGE
```

- 如果不是 `allow`，到系统设置授予后重启；
- `StorageRoot.check()` 失败会回退私有目录，界面可能能进但数据路径不对；
- 检查 `MainActivity` 的 `if-nez` gate 是否被新反编译覆盖回 `if-eqz`；
- 检查 `w1/o0` 是否又出现 `File(File)` 构造。

### 8.4 改了 `o0.a` 但导入还是根目录

必须同时改 `o0.c` 的 `LD/t` 基准为 `songs`。只改 `a` 只影响已安装曲包查找，不影响导入时创建目录。

### 8.5 根目录出现重复 `rb-*`

`songs()` 的 `renameTo` 目标已存在时会失败，根目录副本会留下。先比对 `manifest.json` 和大小，确认重复后再删；不要直接批量删。

### 8.6 网页安装器报 `INSTALL_PARSE_FAILED_NOT_APK`

通常是 `.idsig` 和 APK 不匹配：

- 用当前 APK 同一次签名生成的 `.idsig`；
- 不要拿旧版本 idsig；
- 确认 APK 和 idsig 文件名对应。

### 8.7 apktool 构建报临时文件/中文路径错误

把 `TMP`/`TEMP` 指到 `E:\rbwork\tmp`，并加：

```text
-Djava.io.tmpdir=E:\rbwork\tmp
```

### 8.8 新版本 FileProvider 反射失败

`AutoImport` 当前写死混淆方法名 `d`。新包混淆名变化时，需要按参数类型查找：

```text
(Context, String, File) -> Uri
```

不要继续用错误的固定方法名。

---

## 9. 修改新 APK 的检查清单

以后拿到新的 ReflectBeat APK，按这个顺序做：

1. **备份**原始 APK、`/sdcard/rb`、keystore；
2. 用 apktool 解码；
3. 确认包名、versionCode、启动 Activity；
4. 注入 `StorageRoot`；
5. 修改 `MainActivity.onCreate` gate 和 `AutoImport.scan`；
6. 修改 `w1/o0`：
   - `a = songs`
   - `c` 的基准 = `songs`
   - `d = root/packs.idx`
   - `e = root/.bundled-seed.v1`
   - 检查 `File(File)` 构造
7. 修改 `u1/t0` 扫描入口为 `StorageRoot.dir()`；
8. 修改 `B/l0.D` 接受 `.rb`；
9. 修改 manifest 包名、FileProvider、provider 配置；
10. 更新 `file_paths.xml` 的 `external-path rb/`；
11. 编译 AutoImport 到 `classes2.dex`；
12. 提升 versionCode；
13. apktool 构建、7z 加 dex、zipalign、apksigner；
14. 安装后验证：
    - 曲库能显示；
    - `.rbz` 单曲；
    - `.rb` 单曲；
    - zip 里多个 `.rb` 合集；
    - 设置页扫描；
    - 分数写入 `/sdcard/rb/scores`；
15. 最后才清理重复目录，先备份。

---

## 10. 文件清单

| 文件 | 说明 |
|---|---|
| `E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.2-final.apk` | v25 最终 APK |
| `E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.2-final.apk.idsig` | v4 签名 idsig |
| `E:\000 app\动感弹珠\repack\README-最终版说明.md` | 面向使用者的说明 |
| `E:\000 app\动感弹珠\ReflectBeat-APK改包全记录-v25.md` | 本文 |
| `E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks` | 固定签名 |
| `E:\rbwork\decoded` | apktool 解码工程 |
| `E:\rbwork\helper\src\com\reflectbeat\AutoImport.java` | 自动导入源码 |
| `E:\rbwork\helper\dex4\classes.dex` | AutoImport 编译产物 |
| `E:\rbwork\build25-signed.apk` | 本次签名中间产物 |
| `E:\rbwork\final-v20-backup.apk` | v20 备份 |

---

## 11. 版本备注

- v20：修复数据根目录与灰屏，曲库可正常显示。
- v21：增加启动自动扫描；普通 `.rbz` 可导入。
- v22-v24：继续调整扫描路径、导入入口和目录结构；期间确认 `.rb` 必须走 `MainActivity.k`，不能直连 `w1.j.g`。
- v25：导入目标改为 `/sdcard/rb/songs`；分数固定到 `/sdcard/rb/scores`；清理根目录旧曲包目录；真机曲库 349 首。

---

## 12. 安全与维护提醒

1. 这个 APK 修改的是游戏本地数据路径和导入入口，不修改游戏服务端。
2. `MANAGE_EXTERNAL_STORAGE` 是高风险权限，只在自己的设备上使用。
3. 不要删除 `/sdcard/rb/packs.idx`、`scores/reflectbeat.xml` 和用户曲包；修改前先备份。
4. keystore 和密码不要外传；丢失后无法覆盖升级，只能卸载重装。
5. 以后换新版本 APK 时，混淆类名可能变化，优先按**方法签名、字符串和调用关系**定位，不要只依赖 `w1/o0` 这类名字。
