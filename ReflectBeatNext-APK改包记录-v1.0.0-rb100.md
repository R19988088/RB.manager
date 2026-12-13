# ReflecBeatNext v1.0.0 改包记录（rb100）

在 **ReflecBeat Next v1.0.0（20261213）** 上复刻 pre9 的改包方案。新版代码仍是同一套混淆结构（`w1/o0`、`u1/z0`、`B/m0`、`com/reflectbeat/MainActivity`），但默认存储路径全部改成了应用私有目录，需要重新指回 `/sdcard/rb`。

## 产物

- APK：`E:\000 app\动感弹珠\repack\ReflecBeatNext-rb-1.0.0-rb100.apk`
- idsig：同目录 `ReflecBeatNext-rb-1.0.0-rb100.apk.idsig`
- 包名：`com.dgbz.reflectbeat`
- versionCode：`100`
- versionName：`1.0.0-rb100`
- 原始 APK：`C:\Users\画画的\Downloads\ReflecBeatNext-v1.0.0-20261213.apk.1`
- 原始包名：`com.reflectbeat`，versionCode `7`，versionName `1.0.0`
- APK SHA-256：`710D81EB866766CE81F8C6AF12D3F3ED1AC7D25AA1E2074802C018C04B2CC80E`
- 签名证书 SHA-256：`3f37ede8232250a6221e724d83cfd23bffd516f4c30fb47671cae60a76ec71f1`

## 新版与 pre9 的差异

- `w1/o0` 构造函数的曲包根原本是 `Context.getFilesDir()/packs`。
- `u1/z0` 的扫描入口原本传 `Context.getExternalFilesDir(null)`。
- `B/m0.D` 原本先建 `<传入目录>/import`，再把 `imported` 放在 `import` 下面。
- `w1/W` 的 `match_history` 原本放在 `Context.getFilesDir()`。
- 新版没有 `ScoreExport`，分数/成绩由应用自己的 SharedPreferences 管理；管理器仍从 `/data/data/com.dgbz.reflectbeat/shared_prefs/reflectbeat.xml` 读取。

## 具体改动

### 1. 新增 `StorageRoot.smali`

路径：`decoded/smali/com/reflectbeat/StorageRoot.smali`

- `dir()` 固定 `/sdcard/rb`
- `songs()` 返回 `/sdcard/rb/songs`，并去掉旧的根目录搬移循环
- `scores()` 返回 `/sdcard/rb/scores`
- `check(Activity)` 检查可写，失败时 Toast 并回落到应用外部目录
- 不再调用 `ScoreExport`（新版没有这个类）

### 2. `w1/o0.1` 构造函数

把原来的：

```smali
invoke-virtual {p1}, Landroid/content/Context;->getFilesDir()Ljava/io/File;
const-string v1, "packs"
```

改为：

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->songs()Ljava/io/File;
move-result-object v0

invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object v1
```

`packs.idx` 仍用 `StorageRoot.dir()`，即 `/sdcard/rb/packs.idx`；`LX/a` 用 `songs` 目录。

### 3. `u1/z0`

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object v0
```

替换原来的 `getExternalFilesDir(null)`。

### 4. `B/m0.1.D`

```smali
:cond_3
move-object v2, v0

new-instance v0, Ljava/io/File;
const-string v5, "imported"
invoke-direct {v0, v2, v5}, Ljava/io/File;-><init>(Ljava/io/File;Ljava/lang/String;)V
```

去掉 `import` 中间层，扫描根目录直接用传入的 `/sdcard/rb`，导入归档落在 `/sdcard/rb/imported`。

### 5. `MainActivity.onCreate`

在 `invoke-super` 后插入：

```smali
invoke-static {p0}, Lcom/reflectbeat/StorageRoot;->check(Landroid/app/Activity;)Z
move-result v0
if-nez v0, :rb_storage_ok
return-void
:rb_storage_ok
const/4 v0, 0x0
```

在 `iput-object v1, p0, Lcom/reflectbeat/MainActivity;->B:LB/m0;` 后插入：

```smali
:try_start_rbauto
invoke-static {p0}, Lcom/reflectbeat/AutoImport;->scan(Landroid/app/Activity;)V
:try_end_rbauto
.catch Ljava/lang/Throwable; {:try_start_rbauto .. :try_end_rbauto} :catch_rbauto
goto :goto_rbauto
:catch_rbauto
move-exception v1
:goto_rbauto
```

### 6. `w1/W` 对战历史

```smali
invoke-static {}, Lcom/reflectbeat/StorageRoot;->dir()Ljava/io/File;
move-result-object p1
const-string v1, "match_history"
```

历史目录改为 `/sdcard/rb/match_history`。

### 7. AndroidManifest.xml

- `package="com.dgbz.reflectbeat"`
- 增加 `MANAGE_EXTERNAL_STORAGE`、`READ_EXTERNAL_STORAGE`、`WRITE_EXTERNAL_STORAGE`
- `<application>` 增加 `android:requestLegacyExternalStorage="true"`
- FileProvider：`com.dgbz.reflectbeat.fileprovider`
- androidx-startup：`com.dgbz.reflectbeat.androidx-startup`

### 8. `res/xml/file_paths.xml`

增加：

```xml
<external-path name="rb" path="rb/" />
```

### 9. `apktool.yml`

```yaml
versionInfo:
  versionCode: 100
  versionName: 1.0.0-rb100
```

## 构建

```powershell
$jdk='E:\000 app\Android_dev\jdk17\bin\java.exe'
$bt='E:\000 app\Android_dev\android-sdk\build-tools\36.0.0'

& $jdk '-Djava.io.tmpdir=E:\rbwork\next\tmp' -jar 'E:\rbwork\tools\apktool.jar' b `
  'E:\rbwork\next\decoded' -o 'E:\rbwork\next\build-raw.apk'

Copy-Item 'E:\rbwork\next\build-raw.apk' 'E:\rbwork\next\build-merged.apk' -Force
Copy-Item 'E:\rbwork\pre9\classes2.dex' 'E:\rbwork\next\classes2.dex' -Force
& 'C:\Program Files\7-Zip\7z.exe' a -tzip `
  'E:\rbwork\next\build-merged.apk' 'E:\rbwork\next\classes2.dex'

& "$bt\zipalign.exe" -f -p 4 `
  'E:\rbwork\next\build-merged.apk' 'E:\rbwork\next\build-aligned.apk'

& "$bt\apksigner.bat" sign `
  --ks 'E:\000 app\动感弹珠\repack\签名\reflectbeat-repack.jks' `
  --ks-key-alias reflectbeat `
  --ks-pass pass:rb-repack-2026 --key-pass pass:rb-repack-2026 `
  --out 'E:\000 app\动感弹珠\repack\ReflecBeatNext-rb-1.0.0-rb100.apk' `
  'E:\rbwork\next\build-aligned.apk'
```

## 真机验证

设备：Xiaomi `24031PN0DC`，Android 17，无线 ADB `192.168.2.170:38169`。

- 覆盖安装成功，版本 `100 / 1.0.0-rb100`
- 启动后曲库显示 **350 首**
- `/sdcard/rb/packs.idx` 已更新
- `/sdcard/rb/songs` 为曲包目录
- `/sdcard/rb/scores`、`/sdcard/rb/imported`、`/sdcard/rb/match_history` 均在根目录
- `/sdcard/rb/songs` 下没有 `scores`、`imported`、`match_history`、`packs.idx`
- 根目录放入测试 `.rb` 后自动进入 `/sdcard/rb/imported`，曲库未重复增加
- 签名校验通过（APK Signature Scheme v3）
