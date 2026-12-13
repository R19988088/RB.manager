# ReflectBeat 分类目录与分组同步

## 目标

在「动感弹珠铺面管理器」手机模式里提供一套分类：

- 左侧分类栏：全部曲目 / 未归类 / 自定义分类；
- 连接手机后自动读取游戏已有的「曲包分组」，生成同名分类；
- 分类栏右上角 `↻` 重新读取游戏分组，`＋` 新建分类；
- 每个自定义分类右侧：`◉ / ○` 显示开关、`×` 删除；
- 把歌曲缩略图拖到分类名上即可切换分类；
- 删除分类时，分类里的歌曲回到「未归类」；
- 归入分类会同步改曲包 `manifest.json` 的 `packGroup`，游戏「筛选与分组 → 曲包分组」会出现同名分组；
- 关闭分类显示时，曲包目录改名为 `hidden-rb-...`，游戏重启重扫后不显示。

分类不删除曲包，也不改成绩。

## 数据文件

路径：`/sdcard/rb/categories.json`

```json
{
  "categories": [
    { "id": "c1760000000000000000", "name": "喜欢的曲子", "visible": true }
  ],
  "assign": {
    "120000527": "c1760000000000000000"
  },
  "packs": {
    "120000527": "/sdcard/rb/songs/rb-71e85e50..."
  },
  "origGroups": {
    "120000527": "RBHOT AC VOLZZA PACK"
  },
  "packGroups": {
    "/sdcard/rb/songs/rb-71e85e50...": "RBHOT AC VOLZZA PACK"
  },
  "initialized": true
}
```

- `categories[].id`：创建时用纳秒时间戳生成，稳定不变。
- `categories[].visible`：分类显示开关；`false` 表示 APK 内隐藏。
- `assign`：歌曲数字 ID → 分类 ID。空字符串表示未归类。
- `packs`：歌曲数字 ID → 曲包目录（文件夹曲库）或 `.rb` 文件路径。
- `origGroups`：歌曲数字 ID → 修改前的 `packGroup`，删除分类或移出分类时用于恢复。
- `packGroups`：曲包目录 → 游戏里的 `packGroup`。即使 manifest 还没拉取，管理器也能按目录判断分类。
- `initialized`：是否已从游戏读取过分组；首次连接为 `false`，读取后置 `true`。

## 管理器实现位置

- `src/categories.go`
  - `categoryFile`、`loadCategories`、`saveCategories`
  - `phoneCreateCategory` / `phoneDeleteCategory` / `phoneSetCategoryVisible` / `phoneAssignSong`
  - `setPackHidden`（改名隐藏）、`readPackGroup` / `setPackGroup`（同步游戏分组）
- `src/app.go`
  - `Song.PackGroup`
  - `applyFilter` 里按 `phoneCategoryMatch` 过滤
- `src/ui.go`
  - `computeLayout` 预留 `catRail`（200px）和成绩栏（78px）
  - `drawCategoryRail`、`categoryRows`、`categoryRowRect/At`
  - `onMouseDown/Move/Up` 的分类点击、拖拽、开关、删除
  - `openNewCategoryDialog` 复用新建文件夹弹窗，用 `newCategoryMode` 区分
- `src/phone.go`
  - `phoneState.cats` / `catSel`，扫描完成后从手机读取 `categories.json`
  - `songFromDirManifest` 把 `packGroup` 写进 `Song.PackGroup`
  - `phoneEnterFolder` 用 `packGroups` 给尚未拉取 manifest 的曲包补 `PackGroup`
- `src/locallib.go`
  - 本地曲库保留分类、开关和 `packGroups`，拔掉手机也能显示
  - `categoryOf` 在数字 ID 没有分配时回落到 `packGroup`

## 自动读取游戏分组

第一次连接手机时，管理器会执行一次：

1. `adb shell` 循环读取 `/sdcard/rb/songs/*/manifest.json`；
2. 按每首歌的 `packGroup` 创建同名分类；
3. 数字 `songId` 写入 `assign`，同时记录 `packs` / `origGroups`；
4. 所有曲包目录写入 `packGroups`，供 manifest 尚未拉取时使用；
5. 设置 `initialized=true` 并保存。

之后点分类栏的 `↻` 会再次读取并补齐新分组，不会删除已有分类。

处理要点：

- 分类**先创建**，再判断 `songId` 能否转成数字。内置示范曲使用 `cyber_mirage`、`sakura_drive` 这类字符串 ID，不能因为 ID 不是数字就跳过整个分类。
- 分类过滤优先按 `packGroup` 匹配；字符串 ID 和还没拉取 manifest 的曲包也能归入正确分类。
- 分类计数：有数字 `assign` 的曲包按 ID 计数；没有数字 ID 的曲包按 `packGroups` 计数，避免重复。

真机核对（350 首）：

```
RBHOT AC limelight PACK 101
RBHOT AC VOLZZA PACK    227
RBHOT-SPECIAL            10
test-collection           1
TESTONE                   1
内置示范曲                9
单曲导入                  1
未归类                    0
```

## 拖拽与分组同步

1. 在歌曲列表按下鼠标：记录 `dragKey`、起点、`pressID="list"`，同时选中歌曲。
2. 移动超过 6px：`dragActive=true`，鼠标下的分类写入 `dragCat`，分类栏高亮。
3. 松开时如果 `dragCat` 非空：调用 `phoneAssignSong`；拖到「未归类」会清空 `assign`。
4. 拖到「全部曲目」不分配，只当作普通点击。

`phoneAssignSong` 依次做：

- 从 `manifest.json` 读取原 `packGroup`，第一次归入时写入 `origGroups`；
- 把该曲包 `manifest.json` 的 `packGroup` 改成分类名（单文件 `.rb` 跳过）；
- 如果分类是隐藏状态，把目录改名成 `hidden-rb-...`；
- 删除 `/sdcard/rb/packs.idx`，让游戏下次启动重扫；
- 保存 `categories.json`。

删除分类时反向执行：`packGroup` 恢复 `origGroups`，目录名恢复 `rb-...`，再清索引。

## 隐藏机制

### 文件夹曲库（`manifest.json` 曲包）

把：

```
/sdcard/rb/songs/rb-xxxx
```

改名为：

```
/sdcard/rb/songs/hidden-rb-xxxx
```

游戏扫描只把 `rb-` 开头的目录当有效曲包，所以 `hidden-rb-` 会被跳过。管理器仍然会 `find manifest.json`，所以隐藏的分类歌曲在管理器里还能看到，方便重新打开显示。

### 单文件 `.rb`

```
/sdcard/rb/songs/xxx.rb  ->  /sdcard/rb/songs/xxx.rb.hidden
```

APK 的 `.rb` 扫描不会命中；重新打开显示时改回 `.rb`。

### 索引

每次改目录名或 `packGroup` 后都会执行：

```
rm -f /sdcard/rb/packs.idx
```

游戏下次启动会重新扫描 `/sdcard/rb/songs` 并重建索引。实测：隐藏一个曲包后游戏曲库从 350 变 349，恢复后回到 350。

## 与 APK 版本的对应

- 目录改名方案不依赖 APK 改动，rb33/rb34 都能隐藏。
- rb34 额外在 `w1/o0.1.smali` 的 `c(File)Z` 里检查 `.hidden`，但实测只写 `.hidden` 并不会让已有曲包从游戏曲库消失，所以管理器**以目录改名为准**。
- APK 不需要读取 `categories.json`；分类名通过 `manifest.json` 的 `packGroup` 进入游戏分组。

## 已知边界

- 分类只影响改包 APK 的曲库显示，不影响原版 `com.reflectbeat`。
- 关闭分类显示不删除曲包，也不改成绩。
- 游戏正在运行时改分组/隐藏，需要重启游戏或让它重扫索引后才会更新。
- 单文件 `.rb` 没有 `manifest.json`，只能隐藏，不能同步 `packGroup` 分组名。
