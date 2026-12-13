# ReflectBeat pre9 改包记录（rb33 → rb34）

本文记录在 **ReflectBeat v0.10.0-pre.9（20261211）** 上复刻 v25 改包方案的完整过程，方便以后对新版 APK 再做同样的修改。

最终测试包：

- APK：`E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.9-rb33.apk`
- idsig：`E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.9-rb33.apk.idsig`
- 包名：`com.dgbz.reflectbeat`
- versionCode：`33`
- versionName：`0.10.0-pre.9-rb33`
- 签名证书 SHA-256：`3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1`
- APK SHA-256：`B4ECE13CE32A3704E26509F7EC81432422C409AB1C0BA729FF2CFCF560762792`

最终数据目录：

```text
/sdcard/rb/
├── songs/                 曲包目录，只放 rb-* / rbz-* 曲包
├── scores/                分数备份目录
│   └── reflectbeat.xml
├── imported/              已导入的源文件归档
├── match_history/         对战历史
├── share_cards/           分享图
├── packs.idx              曲库索引
└── .bundled-seed.v1       内置种子标记
```

---

## 1. 目标

1. 数据根目录从应用私有目录改为 `/sdcard/rb`。
2. 曲包目录改为 `/sdcard/rb/songs`。
3. 分数目录改为 `/sdcard/rb/scores`，不再放在 `songs` 里面。
4. 支持标准 `.rb` 单曲包。
5. 支持 `.rbz` 单曲包。
6. 支持 zip 内包含多个 `.rb` 的合集包。
7. 根目录 `rb` 里的曲包在启动时自动扫描、导入。
8. 固定签名，包名改为 `com.dgbz.reflectbeat`，可覆盖升级。

---

## 2. 原始 APK 信息

原始文件：

`C:\Users\画画的\Downloads\ReflectBeat-v0.10.0-pre.9-20261211.apk.1`

- 原始包名：`com.reflectbeat`
- 原始 versionCode：`7`
- 原始 versionName：`0.10.0-pre.9`
- minSdk：`29`
- targetSdk：`35`
- ABI：`arm64-v8a`
- 大小：约 12.4 MB

---

## 3. pre9 与 v25 的混淆类对应关系

pre9 的混淆名和 v25 不完全一样，核心类对应如下：

| 用途 | v25 | pre9 |
|---|---|---|
| 曲库/数据目录管理 | `w1.1/o0.smali` | `w1.1/o0.1.smali` |
| 设置扫描协程 | `u1/t0.smali` | `u1/z0.smali` |
| 扫描器 | `B/l0.1.smali` 的 `D` | `B/m0.1.smali` 的 `D` |
| 入口 Activity | `com/reflectbeat/MainActivity.smali` | 同左 |
| 自建存储根 | `com/reflectbeat/StorageRoot.smali` | 同左 |

pre9 的 `w1/o0.1` 字段比 v25 简化：

- `a`：曲包根目录
- `b`：`Lw1/Z`
- `c`：`packs.idx`
- `d`：`LX/a`，以曲包目录为基准的曲库索引对象

---

## 4. 具体改动

### 4.1 新增 `StorageRoot.smali`

路径：

`E:\rbwork\pre9\decoded\smali\com\reflectbeat\StorageRoot.smali`

从 v25 复制后保留：

- `dir()` 固定返回 `/sdcard/rb`
- `songs()` 返回 `/sdcard/rb/songs`
- `scores()` 返回 `/sdcard/rb/scores`
- `check(Activity)` 检查目录是否可写；不可写时 Toast 提示并回落到应用外部目录

关键点：

```smali
const-string v1, "/sdcard/rb"
```

`check()` 会：

1. 检查 `/sdcard/rb` 是否存在且可写；
2. 不可写时尝试 `mkdirs()`；
3. 仍失败则 Toast：
   `无法写入 /sdcard/rb，请授予「所有文件访问」后重启`
4. 回落到 `getExternalFilesDir(null)/rb` 或 `getFilesDir()`。

### 4.2 关闭 `songs()` 里的旧文件搬移

pre9 原来的 `songs()` 会把根目录下所有**不是** `rb-` / `rbz-` 开头的文件搬进 `songs`。  
这会把用户刚放到 `/sdcard/rb` 的 `.rb` 提前藏进 `songs`，导致自动导入看不到。

在 `songs()` 的 `mkdirs()` 后直接跳到 `:done`：

```smali
invoke-virtual {v1}, Ljava/io/File;->mkdirs()Z

# 不再把根目录下的文件自动搬进 songs；根目录的 .rb/.zip 交给 AutoImport 处理。
goto :done
```

后面的搬移循环保留为死代码，不再执行。

### 4.3 修改 `w1/o0.1.smali` 构造函数

文件：

`E:\rbwork\pre9\decoded\smali\w1.1\o0.1.smali`

把：

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->songs()Ljava/io/File;
move-result-object v0

invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object v1
```

分别用于：

- `iput-object v0, p0, Lw1/o0;->a`：曲包根目录 = `/sdcard/rb/songs`
- `packs.idx` = `new File(StorageRoot.dir(), "packs.idx")`
- `LX/a` 构造参数 = `v0`，即 `/sdcard/rb/songs`

这样曲包目录和曲库索引都以 `songs` 为基准，索引仍然放在根目录。

### 4.4 修改 `u1/z0.smali`

文件：

`E:\rbwork\pre9\decoded\smali\u1.1\z0.smali`

扫描入口由：

```smali
invoke-virtual {v8}, Landroid/content/Context;->getExternalFilesDir(...)
```

改为：

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object v0
```

即扫描根目录 `/sdcard/rb`，不再扫描应用私有目录。

### 4.5 修改 `B/m0.1.smali` 的扫描器

文件：

`E:\rbwork\pre9\decoded\smali\B\m0.1.smali`

`D(File, ...)` 中：

- 扫描根目录使用传入的 `File`，也就是 `/sdcard/rb`
- `imported` 目录建在根目录下，而不是 `<songs>/imported`
- 不把扫描根目录强行改成 `<dir>/import`

这样根目录里的 `.rb`、`.rbz`、`.zip` 都能被扫描器看到。

> 注意：不要在这里直接调用 `AutoImport.importRootNow()` 后 `return-object p2`。  
> 实测 pre9 的 `D` 同时承担正常扫描/导入逻辑，提前 return 会让 `.rb` 留在根目录、无法导入。  
> v25 可以这样插，但 pre9 不行。

### 4.6 修改 `MainActivity.onCreate`

文件：

`E:\rbwork\pre9\decoded\smali\com\reflectbeat\MainActivity.smali`

在 `invoke-super` 之后加入存储根检查：

```smali
invoke-static {p0}, Lcom/reflectbeat/StorageRoot;->check(Landroid/app/Activity;)Z
move-result v0
if-nez v0, :rb_storage_ok
return-void
:rb_storage_ok
const/4 v0, 0x0
```

并在：

```smali
iput-object v1, p0, Lcom/reflectbeat/MainActivity;->B:LB/m0;
```

之后加入：

```smali
:try_start_rbauto
invoke-static {p0}, Lcom/reflectbeat/AutoImport;->scan(Landroid/app/Activity;)V
:try_end_rbauto
.catch Ljava/lang/Throwable; {:try_start_rbauto .. :try_end_rbauto} :catch_rbauto
goto :goto_rbauto
```

作用：

- 启动时先确认 `/sdcard/rb` 可写；
- 再启动辅助自动导入线程；
- 辅助线程异常不会导致主界面崩溃。

### 4.7 修改 AndroidManifest.xml

文件：

`E:\rbwork\pre9\decoded\AndroidManifest.xml`

改动：

- `package="com.dgbz.reflectbeat"`
- 增加：

```xml
<uses-permission android:name="android.permission.MANAGE_EXTERNAL_STORAGE"/>
<uses-permission android:name="android.permission.READ_EXTERNAL_STORAGE"
    android:maxSdkVersion="32"/>
<uses-permission android:name="android.permission.WRITE_EXTERNAL_STORAGE"
    android:maxSdkVersion="29"/>
```

- `<application>` 增加：

```xml
android:requestLegacyExternalStorage="true"
```

- FileProvider authority：

```xml
android:authorities="com.dgbz.reflectbeat.fileprovider"
```

- androidx-startup provider authority：

```xml
android:authorities="com.dgbz.reflectbeat.androidx-startup"
```

**这一条必须改。** 如果仍保留 `com.reflectbeat.androidx-startup`，安装时会报：

```text
INSTALL_FAILED_CONFLICTING_PROVIDER
```

### 4.8 修改 `res/xml/file_paths.xml`

文件：

`E:\rbwork\pre9\decoded\res\xml\file_paths.xml`

增加：

```xml
<external-path name="rb" path="rb/" />
```

用于把 `/sdcard/rb/*` 通过 FileProvider 暴露给游戏自己的导入入口。

### 4.9 辅助类 `AutoImport.java`

源码：

`E:\rbwork\pre9\helper\src\com\reflectbeat\AutoImport.java`

职责：

1. 启动后延迟 3 秒，扫描 `/sdcard/rb` 根目录；
2. 把 `.rb`、`.rbz`、`.zip`、`.7z`、`.osz`、`.rbskin` 交给游戏自己的 `MainActivity.k(Intent)`；
3. 通过 FileProvider 构造 content URI；
4. 导入后的源文件由游戏移动到 `/sdcard/rb/imported`；
5. 新增 `bootstrap()`，把旧版留在 `songs` 里的 `scores`、`match_history`、`share_cards`、`imported` 搬回根目录。

`bootstrap()` 关键逻辑：

```java
moveDir(new File(songs, "scores"), new File(root, "scores"));
moveDir(new File(songs, "match_history"), new File(root, "match_history"));
moveDir(new File(songs, "share_cards"), new File(root, "share_cards"));
moveDir(new File(songs, "imported"), new File(root, "imported"));
```

如果目标目录已经存在，就逐个文件合并；最后删除空的旧目录。

`scan()` 在启动线程前先调用 `bootstrap()`，因此每次启动都会自动纠正目录结构。

FileProvider 兼容：

pre9 的 `androidx.core.content.FileProvider` 没有 v25 的三参数混淆方法 `d(Context, String, File)`，所以 helper 先尝试反射旧方法，失败后直接构造：

```java
content://<包名>.fileprovider/rb/<URL 编码的文件名>
```

### 4.10 版本号

文件：

`E:\rbwork\pre9\decoded\apktool.yml`

rb34 起改为：

```yaml
versionCode: 34
versionName: 0.10.0-pre.9-rb34
```

### 4.11 分类隐藏与分组（rb34，最终以改名/改 packGroup 为准）

文件：

`E:\rbwork\pre9\decoded\smali\w1.1\o0.1.smali` 的 `public static c(Ljava/io/File;)Z`

rb34 在方法最前面加过 `.hidden` 检查：

```smali
new-instance v0, Ljava/io/File;

const-string v1, ".hidden"

invoke-direct {v0, p0, v1}, Ljava/io/File;-><init>(Ljava/io/File;Ljava/lang/String;)V

invoke-virtual {v0}, Ljava/io/File;->exists()Z

move-result v0

if-eqz v0, :cond_hidden_ok

const/4 v0, 0x0

return v0

:cond_hidden_ok
```

但真机实测：给已有曲包写 `.hidden`、删掉 `packs.idx` 后重启，游戏曲库仍然是 350 首，说明这条路径没有覆盖已有曲包的扫描缓存。因此管理器最终改用下面两种不依赖 APK 改动的方式：

1. **隐藏**：把曲包目录从 `/sdcard/rb/songs/rb-xxxx` 改名为 `/sdcard/rb/songs/hidden-rb-xxxx`；游戏只把 `rb-` 开头的目录当有效曲包，改名后曲库从 350 变 349，恢复后回到 350。单文件 `.rb` 改成 `.rb.hidden`。
2. **分组**：把曲包 `manifest.json` 的 `packGroup` 改成分类名。实测改完后重启游戏，「筛选与分组 → 曲包分组」里会出现同名分组。

每次改动后执行 `rm -f /sdcard/rb/packs.idx`，让游戏下次启动重扫。`.hidden` 检查保留在 rb34 里不影响运行，但不再作为管理器的主要隐藏手段。

---

## 5. 构建流程

工具路径：

- apktool：`E:\rbwork\tools\apktool.jar` 2.10.0
- JDK：`E:\000 app\Android_dev\jdk17\bin\java.exe`
- build-tools：`E:\000 app\Android_dev\android-sdk\build-tools\36.0.0`
- adb：`E:\000 app\Android_dev\android-sdk\platform-tools\adb.exe`
- 7-Zip：`C:\Program Files\7-Zip\7z.exe`

### 5.1 编译辅助类

```powershell
$jdk='E:\000 app\Android_dev\jdk17\bin'
$aj='E:\000 app\Android_dev\android-sdk\platforms\android-35\android.jar'
$bt='E:\000 app\Android_dev\android-sdk\build-tools\36.0.0'

& "$jdk\javac.exe" -encoding UTF-8 -source 8 -target 8 `
  -classpath $aj `
  -d 'E:\rbwork\pre9\helper\classes' `
  'E:\rbwork\pre9\helper\src\com\reflectbeat\AutoImport.java'

& "$jdk\jar.exe" cf 'E:\rbwork\pre9\helper\classes.jar' `
  -C 'E:\rbwork\pre9\helper\classes' .

& "$bt\d8.bat" --lib $aj --min-api 29 `
  --output 'E:\rbwork\pre9\helper\dex' `
  'E:\rbwork\pre9\helper\classes.jar'
```

注意：

- `javac` 必须加 `-encoding UTF-8`，否则中文注释会按 GBK 解码失败。
- `d8` 不能直接接收 class 目录，必须先用 `jar` 打包。

### 5.2 重打包

```powershell
& $jdk '-Djava.io.tmpdir=E:\rbwork\tmp' -jar $apktool b `
  'E:\rbwork\pre9\decoded' `
  -o 'E:\rbwork\pre9\build-raw.apk'
```

注意：

- `-Djava.io.tmpdir` 必须指向 ASCII 路径，例如 `E:\rbwork\tmp`。
- 中文用户名路径会让 aapt2 临时文件报错。

### 5.3 合并辅助 dex

```powershell
Copy-Item 'E:\rbwork\pre9\build-raw.apk' 'E:\rbwork\pre9\build-merged.apk' -Force
Copy-Item 'E:\rbwork\pre9\helper\dex\classes.dex' 'E:\rbwork\pre9\classes2.dex' -Force

& 'C:\Program Files\7-Zip\7z.exe' a -tzip `
  'E:\rbwork\pre9\build-merged.apk' `
  'E:\rbwork\pre9\classes2.dex'
```

注意：

- 必须用 `-tzip`。
- 文件必须命名为 `classes2.dex`，不能叫 `pre9-classes2.dex`。
- 不能覆盖原 `classes.dex`。

### 5.4 对齐和签名

```powershell
& 'E:\000 app\Android_dev\android-sdk\build-tools\36.0.0\zipalign.exe' `
  -f -p 4 `
  'E:\rbwork\pre9\build-merged.apk' `
  'E:\rbwork\pre9\build-aligned.apk'

& 'E:\000 app\Android_dev\android-sdk\build-tools\36.0.0\apksigner.bat' sign `
  --ks 'E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks' `
  --ks-key-alias reflectbeat `
  --ks-pass pass:rb-repack-2026 `
  --key-pass pass:rb-repack-2026 `
  --out 'E:\rbwork\pre9\build-signed.apk' `
  'E:\rbwork\pre9\build-aligned.apk'
```

固定签名：

- keystore：`E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks`
- alias：`reflectbeat`
- store/key 密码：`rb-repack-2026`
- 证书 SHA-256：`3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1`

---

## 6. 真机验证结果

设备：

- Xiaomi `24031PN0DC`
- Android 17
- arm64-v8a
- USB 序列号：`2f4eb0ad`
- 无线 ADB：`192.168.2.170:38169`

### 6.1 安装与启动

- 覆盖安装成功，版本 `33 / 0.10.0-pre.9-rb33`
- 启动后主界面正常显示
- 曲库总数：**350 首**
- 签名校验通过

### 6.2 目录

启动后确认：

```text
/sdcard/rb/scores
/sdcard/rb/imported
/sdcard/rb/songs
```

并且：

```text
/sdcard/rb/songs/scores 不存在
```

说明 `bootstrap()` 已把分数目录从 `songs` 搬回根目录。

### 6.3 `.rb` 导入

把 `800201090.rb` 推送到：

```text
/sdcard/rb/manual-test.rb
```

重启应用后：

- `/sdcard/rb/manual-test.rb` 消失
- 文件出现在 `/sdcard/rb/imported/manual-test.rb`
- 不会被错误移动到 `/sdcard/rb/songs/manual-test.rb`

### 6.4 `.rbz` 导入

把 `aether_breaker.rbz` 推送到 `/sdcard/rb/test-aether.rbz`，重启后：

- 文件出现在 `/sdcard/rb/imported/test-aether.rbz`
- 因为该曲目已存在，曲库数量不增加，属于正常去重

### 6.5 zip 内多个 `.rb` 合集

构造：

```text
test-collection.zip
├── a-800201090.rb
└── b-song_phone.rb
```

推送到 `/sdcard/rb/test-collection.zip`，重启后：

- 状态栏显示：`新增 1 · 跳过已存在 1 · 异常 0`
- 曲库从 349 增加到 350
- 新曲包目录生成在 `/sdcard/rb/songs/rb-b9ef...`
- 源 zip 移动到 `/sdcard/rb/imported/test-collection.zip`

### 6.6 新曲目可见性

搜索 `Val` 可以找到：

```text
Valanga 2017(Hidden Ver.)
DJ TOTTO
```

说明 `.rb` 单曲导入后的曲目已经进入曲库，不只是文件解压。

### 6.7 分数目录

确认存在：

```text
/sdcard/rb/scores/reflectbeat.xml
```

`songs` 下不再有 `scores` 子目录。

---

## 7. 重要坑与结论

### 7.1 不要让 `D` 提前 return

v25 的 `B/l0.1.D` 在 `:cond_3` 插入：

```smali
invoke-static {}, Lcom/reflectbeat/AutoImport;->importRootNow()V
return-object p2
```

pre9 如果照抄，会导致根目录 `.rb` 留在原地、无法导入。  
pre9 的 `B/m0.D` 同时承担正常扫描/导入逻辑，不能提前返回。

### 7.2 不要恢复 `songs()` 的旧搬移

`songs()` 里的搬移循环会把根目录 `.rb` 搬进 `songs`，导致：

- AutoImport 扫描不到；
- 用户以为“没有新曲包”；
- 文件留在 `songs` 根下，而不是 `imported`。

因此必须：

```smali
goto :done
```

### 7.3 `songs` 里的旧目录要搬回根目录

旧版可能把以下目录写到 `songs`：

```text
songs/scores
songs/match_history
songs/share_cards
songs/imported
```

`AutoImport.bootstrap()` 会在启动时把它们搬回：

```text
/sdcard/rb/scores
/sdcard/rb/match_history
/sdcard/rb/share_cards
/sdcard/rb/imported
```

### 7.4 androidx-startup authority 必须改

pre9 manifest 里有：

```xml
android:name="androidx.startup.InitializationProvider"
android:authorities="com.reflectbeat.androidx-startup"
```

如果包名改了但 authority 没改，会与原版冲突：

```text
INSTALL_FAILED_CONFLICTING_PROVIDER
```

必须改成：

```xml
android:authorities="com.dgbz.reflectbeat.androidx-startup"
```

### 7.5 屏幕黑屏不等于崩溃

测试中多次截图全黑，原因是手机进入 Doze/锁屏或距离传感器遮挡，不是应用崩溃。  
唤醒并 `wm dismiss-keyguard` 后能看到正常界面。不要仅凭黑屏截图判断应用崩溃。

### 7.6 分数文件说明

`/sdcard/rb/scores/reflectbeat.xml` 是分数备份文件。  
游戏实际结算数据仍由应用内部 `SharedPreferences` 管理；如果后续要求“每局结束立即同步到 `/sdcard/rb/scores`”，需要在 `MainActivity.onPause/onStop` 或结算回调里再加一次导出逻辑。当前版本保证的是：

- 分数目录在 `/sdcard/rb/scores`；
- 不再出现在 `songs` 里面；
- 备份文件可被用户看到和替换。

---

## 8. 以后改新版 APK 的检查清单

1. 解包后先找 `com/reflectbeat/MainActivity.smali`，确认 `onCreate`。
2. 找数据目录类：搜索 `getExternalFilesDir`、`packs.idx`、`songs`。
3. 找扫描器：搜索 `imported`、`D(File`、`扫描`。
4. 复制 `StorageRoot.smali`，确认 `dir/songs/scores` 三个路径。
5. 修改数据目录构造函数，确保：
   - 曲包根 = `/sdcard/rb/songs`
   - 索引 = `/sdcard/rb/packs.idx`
   - 分数 = `/sdcard/rb/scores`
6. 修改扫描入口，扫描 `/sdcard/rb`。
7. 修改 manifest：
   - 包名
   - FileProvider authority
   - androidx-startup authority
   - 存储权限
   - `requestLegacyExternalStorage`
8. 修改 `res/xml/file_paths.xml`，增加 `external-path rb/`。
9. 合并 `AutoImport` dex，确认 `classes2.dex`。
10. 用固定 keystore 签名。
11. 真机验证：
    - 启动不崩
    - 曲库数量正常
    - 根目录 `.rb` 能进 `imported`
    - `songs` 只出现 `rb-*` / `rbz-*`
    - `scores` 在根目录
    - zip 合集能新增曲目

---

## 9. 产物清单

| 文件 | 说明 |
|---|---|
| `repack\ReflectBeat-rb-0.10.0-pre.9-rb33.apk` | 最终测试 APK |
| `repack\ReflectBeat-rb-0.10.0-pre.9-rb33.apk.idsig` | v4 签名 idsig |
| `E:\rbwork\pre9\decoded` | pre9 解码工程，含全部 smali 改动 |
| `E:\rbwork\pre9\helper\src\com\reflectbeat\AutoImport.java` | 辅助导入源码 |
| `E:\rbwork\pre9\helper\dex\classes.dex` | 辅助 dex，打包时命名为 classes2.dex |
| `E:\rbwork\pre9\build-signed.apk` | 构建目录中的已签名包 |

---

## 10. 当前结论

pre9 这版已经完成：

- 数据根 `/sdcard/rb`
- 曲包 `/sdcard/rb/songs`
- 分数 `/sdcard/rb/scores`
- `.rb` / `.rbz` / 多 `.rb` zip 合集均可导入
- 固定签名
- 包名 `com.dgbz.reflectbeat`
- 真机曲库 350 首
- 新曲 `Valanga 2017(Hidden Ver.)` 可搜索到

这是一版可安装、可运行的测试包。后续如果要继续做“设置页手动扫描按钮”或“每局分数即时导出”，可以在这版基础上继续加。

---

## 11. rb34 增量（分类隐藏）

在 rb33 基础上只加了一处 APK 逻辑：`w1.1/o0.1.smali` 的 `c(File)Z` 开头检查曲包目录下的 `.hidden`，有则返回 `false`。详见 4.11。

版本：

```yaml
versionCode: 34
versionName: 0.10.0-pre.9-rb34
```

产物：

- `E:\000 app\动感弹珠\repack\ReflectBeat-rb-0.10.0-pre.9-rb34.apk`
- 12,467,777 字节
- SHA-256 `F224713F3F2A517AA01D4DD051ACFA719164A6BAB369679294566135C5787903`
- 包名 `com.dgbz.reflectbeat`
- 签名证书 SHA-256 `3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1`

构建顺序：`apktool b` → 7z 追加 `classes2.dex` → `zipalign -f 4` → `apksigner sign`（固定 keystore）。
