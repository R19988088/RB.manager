# rb6conv — 悠久のリフレシア → REFLEC BEAT plus `.rb` 还原工具

把 REFLEC BEAT 悠久のリフレシア（RB6）的 `contents` 数据目录还原成 REFLEC BEAT plus 的 `.rb` 曲包（ZIP，16 个条目）。

## 素材 → 条目对照

| `.rb` 条目 | 悠久素材 | 处理 |
| --- | --- | --- |
| `info` | `modules/reflecbeat.dll` 歌表（556 字节/条） | 曲名 / 作者 / BPM / 难度（Basic·Medium·Hard）/ 9 位 ID |
| `note_bas` / `note_med` / `note_har` | `data/sound/ply2/<snd>_b/_m/_h.ply` | 原样写入，是 RBFF v20 谱面（含 slide）；`_w`（White）plus 没有第四难度，不用 |
| `bgm` | `data/sound/2dx2/<snd>.2dx` | 切出内嵌 RIFF WAVE → ffmpeg 转 AAC-LC 44.1kHz 立体声 128k、`ftyp mp42`，去掉 `edts/sgpd/sbgp` 盒子 |
| `pre` | `data/sound/2dx2/<snd>_pre.2dx` | 同上（10 秒试听） |
| `artwork` | `data/graphics_jacket2/<id>.ifs` | ifstools 解出 PNG（214×214） |
| `artwork2x` | 上者 | CatmullRom 放大 2 倍（428×428） |
| `title_b/w`, `title_b2x/w2x` | 无（游戏里实时画字） | 用 `data/graphics_font/df-heiseigothic-w9.ttc` 渲染曲名，1x 18px / 2x 36px，黑字·白字两版，透明底 |
| `artist_b/w`, `artist_b2x/w2x` | 无 | 用 `df-heiseigothic-w7.ttc` 渲染作者，1x 14px / 2x 28px |

`ID` 由悠久 4 字符 id 编出：`9` + 章节号 + 类别字母（k0 l1 t2 m3 u4 z5 r6 w7）+ 序号 + `0000`，如 `1k01` → `910010000`。
输出文件名 `<曲名>.rb`，重名时追加 ` [<悠久id>]`。

## 跳过规则

- 曲名为空（歌表里 44 条，多已被官方下架）→ 跳过；其余 275 条无封面/无音频/无谱面的同属这些空条目。
- 可还原 = 有曲名 + 有封面 + 有 bgm + 有真实试听（`_pre.2dx` > 20KB）+ 有 b/m/h 三个 `.ply` → 613 首。

## 用法

```powershell
# 依赖：ffmpeg 在 PATH；ifstools（pip install ifstools，用于解 .ifs 贴图）
go build -o rb6conv.exe .
.\rb6conv.exe -contents "E:\下载\动感弹珠 rb 悠久 contents\contents" -out "E:\下载\动感弹珠 rb 谱面\悠久还原" ^
  -work "E:\cgotmp\rb6_work" -ifstools "E:\cgotmp\ifsenv\Scripts\ifstools.exe" -ffmpeg "C:\WINDOWS\system32\ffmpeg.exe" -jobs 6
```

- `-work`：缓存解出来的封面 PNG 和 ffmpeg 临时文件，重复跑不用重新解封面。
- `-only 1k01,1k22`：只转换指定曲目。`-force`：覆盖已存在的输出。
- 已存在的输出 `.rb` 默认跳过，可断点续跑。