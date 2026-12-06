# 核对来源

本页记录格式参考和设计文档使用的代码版本。旧版编辑器定义需要覆盖的能力；原生游戏代码用于交叉核对结构和运行语义。反编译源码的某一版本不能自动证明其他游戏版本或改版具有相同行为，各版本字节仍由当前适配器和固定样本核对。

## 旧版编辑器基线

[FEBuilderGBA 子模块](../FEBuilderGBA)固定在 `8e3557912ddab708d11bf85ad311b41bb6630fd1`。更新基线时重新生成[来源索引](legacy-inventory.md)，核对新增、删除和改名的入口。

| 领域       | 基线文件                                                                                                                                                                                                                                                                                                                                        |
| ---------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 项目与 CLI | [FEBuilderGBA.csproj](../FEBuilderGBA/FEBuilderGBA/FEBuilderGBA.csproj)、[Program.cs](../FEBuilderGBA/FEBuilderGBA/Program.cs)                                                                                                                                                                                                                  |
| 补丁系统   | [PatchForm.cs](../FEBuilderGBA/FEBuilderGBA/PatchForm.cs)、[patch2 目录](../FEBuilderGBA/FEBuilderGBA/bin/Debug/config/patch2)（由 `tools/patchconvert` 转换入库，见[补丁参考](reference/patches.md)）                                                                                                                                          |
| 表与写入   | [InputFormRef.cs](../FEBuilderGBA/FEBuilderGBA/InputFormRef.cs)、[Rom.cs](../FEBuilderGBA/FEBuilderGBA/Rom.cs)、[MainFormUtil.cs](../FEBuilderGBA/FEBuilderGBA/MainFormUtil.cs)、[MoveToFreeSapceForm.cs](../FEBuilderGBA/FEBuilderGBA/MoveToFreeSapceForm.cs)                                                                                  |
| 版本布局   | [FE8U](../FEBuilderGBA/FEBuilderGBA/ROMFE8U.cs)、[FE8J](../FEBuilderGBA/FEBuilderGBA/ROMFE8JP.cs)、[FE7U](../FEBuilderGBA/FEBuilderGBA/ROMFE7U.cs)、[FE7J](../FEBuilderGBA/FEBuilderGBA/ROMFE7JP.cs)、[FE6](../FEBuilderGBA/FEBuilderGBA/ROMFE6JP.cs)                                                                                           |
| 人物与职业 | [UnitForm.cs](../FEBuilderGBA/FEBuilderGBA/UnitForm.cs)、[ClassForm.cs](../FEBuilderGBA/FEBuilderGBA/ClassForm.cs)、[GrowSimulator.cs](../FEBuilderGBA/FEBuilderGBA/GrowSimulator.cs)                                                                                                                                                           |
| 文本       | [FETextDecode.cs](../FEBuilderGBA/FEBuilderGBA/FETextDecode.cs)、[FETextEncode.cs](../FEBuilderGBA/FEBuilderGBA/FETextEncode.cs)、[TextForm.cs](../FEBuilderGBA/FEBuilderGBA/TextForm.cs)                                                                                                                                                       |
| 图像       | [ImagePortraitForm.cs](../FEBuilderGBA/FEBuilderGBA/ImagePortraitForm.cs)、[ImagePortraitFE6Form.cs](../FEBuilderGBA/FEBuilderGBA/ImagePortraitFE6Form.cs)、[ImageGenericEnemyPortraitForm.cs](../FEBuilderGBA/FEBuilderGBA/ImageGenericEnemyPortraitForm.cs)、[ImageItemIconForm.cs](../FEBuilderGBA/FEBuilderGBA/ImageItemIconForm.cs)        |
| 地图       | [MapEditorForm.cs](../FEBuilderGBA/FEBuilderGBA/MapEditorForm.cs)、[ImageUtilMap.cs](../FEBuilderGBA/FEBuilderGBA/ImageUtilMap.cs)、[MapPointerForm.cs](../FEBuilderGBA/FEBuilderGBA/MapPointerForm.cs)、[MapSettingForm.cs](../FEBuilderGBA/FEBuilderGBA/MapSettingForm.cs)、[MapChangeForm.cs](../FEBuilderGBA/FEBuilderGBA/MapChangeForm.cs) |
| 部署与条件 | [EventUnitForm.cs](../FEBuilderGBA/FEBuilderGBA/EventUnitForm.cs)、[EventUnitFE7Form.cs](../FEBuilderGBA/FEBuilderGBA/EventUnitFE7Form.cs)、[EventUnitFE6Form.cs](../FEBuilderGBA/FEBuilderGBA/EventUnitFE6Form.cs)、[EventCondForm.cs](../FEBuilderGBA/FEBuilderGBA/EventCondForm.cs)                                                          |
| 动画       | [ImageBattleAnimeForm.cs](../FEBuilderGBA/FEBuilderGBA/ImageBattleAnimeForm.cs)、[ImageUtilOAM.cs](../FEBuilderGBA/FEBuilderGBA/ImageUtilOAM.cs)、[ClassForm.cs](../FEBuilderGBA/FEBuilderGBA/ClassForm.cs)（职业记录的战斗动画字）                                                                                                             |
| 事件编码   | [event_FE6.en.txt](../FEBuilderGBA/FEBuilderGBA/bin/Debug/config/data/event_FE6.en.txt)、[event_FE7.en.txt](../FEBuilderGBA/FEBuilderGBA/bin/Debug/config/data/event_FE7.en.txt)、[event_FE8.en.txt](../FEBuilderGBA/FEBuilderGBA/bin/Debug/config/data/event_FE8.en.txt)                                                                       |

## 原生结构与语义

以下提交于本轮整理时从本地干净 checkout 核实，链接固定到该提交。它们提供可复查的依据入口，不代表本轮重新验证了全部游戏行为。

| 仓库与提交                                                                  | 文件与用途                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| --------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| StanHash/fe6，`f9ea5f67f3f1048ca9836d7350077231ba54b589`                    | [unit.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/unit.h) 与 [unit.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/unit.c)：人物、职业、`GetUnitFid`、`GetUnitChibiId`；[face.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/face.h) 与 [face.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/face.c)：头像和 `GetFactionFaceImg`                                                                                                                                                                                  |
| StanHash/fe7_us，`5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`                 | [unit.h](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/include/unit.h)、[unit.c](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/src/unit.c)、[face.h](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/include/face.h)：`PInfo`／`JInfo`、单位和头像结构；日版偏移另查旧版 FE7J 适配及真实样本                                                                                                                                                                                                                                                                                 |
| FireEmblemUniverse/fireemblem8u，`04d1edb163d14bd10777a065697e1a9f17be65f2` | [bmunit.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmunit.h)、[bmunit.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmunit.c)、[bmitem.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmitem.h)：单位结构、头像来源、武器 EXP；[face.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/face.h) 与 [face.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/face.c)：眼口绘制 |

FE8 路径使用同一固定提交的 [muctrl.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/muctrl.h) 和 [muctrl.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/muctrl.c)，核对 `REDA`、`CopyEventMoveREDAs`、`MuCtr_ExecREDA_807A358` 的绝对目标、缓冲区和等待语义；条件事件参考 [eventinfo.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventinfo.c) 中的 `EvCheck02_TURN` 等执行逻辑。

## 道具类型、等级与射程

道具表字段与旧版入口按固定基线 `8e3557912ddab708d11bf85ad311b41bb6630fd1` 的 `ItemForm.cs`／`ItemForm.Designer.cs`、`ItemFE6Form.cs`／`ItemFE6Form.Designer.cs` 以及五版 `ROMFE*` 核对。原生语义交叉核对：

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/item.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/item.h) 的 `ITEM_KIND_*`，以及 [src/item.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/item.c) 的 `GetItemMinRange`／`GetItemMaxRange`／`GetItemRangeString`。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/bmitem.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmitem.h) 的 `ITYPE_*`／`WPN_EXP_*`，以及 [src/bmitem.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmitem.c) 的 `GetItemRequiredExp`／`GetItemMinRange`／`GetItemMaxRange` 与射程字符串分支。

保留当前版本的等级门槛声明。`10` 的随魔力范围不统一假定计算公式，`FF` 保留全体编码；其他编号由自定义输入保留，不由原版预设推断补丁行为。固定五版样本验证原生字节、其他字段保留及历史，格式边界见[道具字段预设](reference/rom-editing.md#道具字段预设)。

## 道具效果

固定旧版提交 `8e3557912ddab708d11bf85ad311b41bb6630fd1` 的 `ItemForm.cs`／`ItemFE6Form.cs` 从 `bin/Debug/config/data/item_staff_use_effect_FE6.en.txt`、`item_staff_use_effect_FE7.en.txt`、`item_staff_use_effect_FE8.en.txt`、`item_weapon_effect_ALL.en.txt` 和 `item_weapon_effect_FE8.en.txt` 读取选项。旧版 `PreLoadResource_item_staff_use_effect` 对 IER 单独追加 `37`／`38`，不属于原生编号表；问号项保持未确认。实际消费者交叉核对：

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[src/item.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/item.c) 的 `GetItemEffect`／`GetItemWeaponEffect`，[src/itemuse.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/itemuse.c) 的 `CanUnitUseItem` 与 [src/battle.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/battle.c) 的 `ComputeBattleUnitSpecialWeaponStats`／`BattleGenerateHitEffects`。FE6 Eclipse 以目标当前生命减 1 计算；恶魔反噬使用本版概率。
- `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `GetItemEffect`／`GetItemWeaponEffect`、`func_08022530`（使用菜单判定）、`func_08026CD0`（按道具 ID 跳转），以及 `func_08028EEC` 对效果 `3` 的 `(HP+1)>>1` 处理。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/bmitem.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmitem.h) 的 `WPN_EFFECT_*`，[src/data_items.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/data_items.c) 的 `useEffectId`，[src/bmmenu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmmenu.c) 的 `ItemSubMenu_IsUseAvailable`，[src/bmitemuse.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmitemuse.c) 的 `CanUnitUseItem` 及按 `GetItemIndex` 分派的使用操作；[src/bmbattle.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmbattle.c) 的特殊伤害和命中效果确认半血、吸血、反噬与石化。原版 Latona 没有普通 `useEffectId` 标记仍有按道具 ID 的独立处理，不添加 IER 的 Latona 代码来替代它。

日版沿用固定旧版对应世代的编号表与版本字段布局，不据美版源码推断补丁消费者。格式及编辑边界见[道具效果](reference/rom-editing.md#道具效果)。

## 道具特性

固定旧版基线 `8e3557912ddab708d11bf85ad311b41bb6630fd1` 的 `ItemForm.cs`／`ItemFE6Form.cs` 通过 `InputFormRef.LoadCheckboxesResource` 读取 `bin/Debug/config/data/item_checkbox_FE6.en.txt`、`item_checkbox_FE7.en.txt`、`item_checkbox_FE8.en.txt`。这些定义区分角色锁、Prf 显示和补丁预留位；旧版不明确的标签另按实际消费者核对：

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/item.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/item.h) 的 `ITEM_ATTR_*` 与 [src/item.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/item.c) 的 `CanUnitUseWeapon`／`IsItemRepairable`，确认低 15 位及 FE6 独立的罗伊、龙族和塞菲尔限制。
- `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `CanUnitUseWeapon`、`IsItemRepairable`、`BreakItemSealForPid` 和 `func_08017178`。修复排除掩码 `0x608` 确认第 9 位，解封分支按武器类型与人物 ID 查询运行时记录；不将旧版的“Unusable”直接解释为永久禁止使用。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/bmitem.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmitem.h) 的 `IA_*`；[src/bmitem.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmitem.c) 的 `CanUnitUseWeapon`、`GetItemDisplayRankString`、`IsItemHammernable`、`IsItemUnsealedForUnit`；[src/bmbattle.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmbattle.c) 的 `BattleInitTargetCanCounter`、`ComputeBattleUnitEffectiveCritRate` 与 `ComputeBattleUnitSpecialWeaponStats`。飞行及必杀无效依据持有物判定；Prf 位不单独限制装备；魔法剑和无视防御仍有特殊分支。

日版使用固定旧版的对应世代定义和版本字段布局，不据美版源码推断未识别补丁。第 22–31 位及 FE6 第 15–21 位保留未解释状态；旧版被动加成、双倍武器三角及自定义武器锁等补丁预留位不自动赋予原生语义。写入边界见[道具特性](reference/rom-editing.md#道具特性)。

## 道具图标与空道具

原生图标表槽位与道具编号分别解释；不能因为两者都有零值就将它们视为同一哨兵。

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589` 的 [src/item.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/item.c) 中 `GetItemIcon` 对空道具返回 `ICON_NONE`，否则读取道具记录的图标字段。
- `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b` 的 [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 中 `GetItemIcon`（`08017400`）先检查空道具，返回 -1；非空道具按记录 +1D 字节读取图标编号。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2` 的 [src/bmitem.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmitem.c) 中 `GetItemIconId` 对空道具返回 -1；[src/data_items.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/data_items.c) 分别声明 `ITEM_NONE` 与 `ITEM_SWORD_IRON`，后者的图标为 00；`ITEM_DANCE` 和部分占位条目也使用图标 00。

图标使用者查询及 PNG 共享用途排除原生无道具记录 0，保留图标 0 和其他记录的实际引用；不依据名称、全零内容或已知道具清单过滤。该规则适用于当前原生适配，自定义引擎变更需另行确认。

## 文本文件

固定旧版基线的 `TextForm.cs` 中 `Export_Click`／`Import_Click` 进入 `ToolTranslateROM.cs` 的 `ExportallText`／`ReadTextDataDic`／`WriteText`。`ExportText` 写 `[十六进制 ID]` 和正文，`ReadTextDataDic` 用物理行组成正文，忽略空行、注释及其他游戏语言行；`WriteText` 去除最后追加的一次物理换行。`TranslateTextUtil.cs` 的 `IsTextIDCode` 和 `U.cs` 的 `OtherLangLine`／`ClipComment` 提供标题及 `{J}`／`{U}`／`//` 规则。`TextForm.ConvertFEditorToEscape` 和 `TextEscape.cs` 的固定表提供原生 `@NNNN`、FEditor 参数、位置别名及 `[N]`／`[X]` 的处理依据。

新版采用其中的 UTF-8、已有非零 ID 和原生／共有 FEditor 控制码子集，严格拒绝重复 ID，不沿用旧版字典最后一项覆盖前项的行为；不接受 `[XXXX]` 无效段、原始地址段、UTF-16、自定义文本引擎或自动安装反 Huffman 补丁。导出使用显式原生标记保存真实游戏换行、字面分隔符及名称填充，不沿用多字节导出删除 `@001F` 的有损步骤。格式和写入边界见[文件参考](reference/text-and-images.md#文本文件)，这些约定不改变现有 ROM 编码和主表入口规则。

## 列表缩略图与武器类别图标

五版入口、我方调色板地址、形状及武器裁图依据固定旧版提交 `8e3557912ddab708d11bf85ad311b41bb6630fd1` 的 `ROMFE6JP.cs`、`ROMFE7U.cs`、`ROMFE7JP.cs`、`ROMFE8U.cs`、`ROMFE8JP.cs`、[ImageUnitWaitIconFrom.cs](https://github.com/FEBuilderGBA/FEBuilderGBA/blob/8e3557912ddab708d11bf85ad311b41bb6630fd1/FEBuilderGBA/ImageUnitWaitIconFrom.cs) 和 [ImageSystemIconForm.cs](https://github.com/FEBuilderGBA/FEBuilderGBA/blob/8e3557912ddab708d11bf85ad311b41bb6630fd1/FEBuilderGBA/ImageSystemIconForm.cs)。旧版 FE8 的候选入口选择只用于只读读取。

原生编号掩码、三种帧尺寸和首帧 tile 顺序交叉核对：

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/unitsprite.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/unitsprite.h) 的 `GetUnitSpriteInfo` 与 [src/unitsprite.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/unitsprite.c)。
- `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_08024D60`（`7F` 掩码、8 字节步长和形状分支）及后续图块复制函数。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[src/bmudisp.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmudisp.c) 的 `GetInfo`、`StartUiSMS` 和 `ApplyUnitSpriteImage*`。

属性图标按同一固定旧版 `ImageSystemIconForm.Attribute` 和 `ImageItemIconForm.DrawIconWhereID_UsingWeaponPalette` 核对：非零原生属性使用道具图标 `79 + 属性`，配色使用武器图标调色板。编号规则交叉核对同一固定 FE6 提交的 [src/support.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/support.c) 与 [include/constants/icons.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/constants/icons.h)、固定 FE7U 的 [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 中 `func_08026B24`／`func_08026B38`，以及固定 FE8U 的 [src/bmreliance.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmreliance.c) 中 `GetUnitAffinityIcon`／`GetCharacterAffinityIcon`；零属性不显示图标。

日版入口同时按固定旧版定义和动态 ROM 资源读取核对，不以美版反编译证明所有日版补丁的消费者。格式与读取边界见[图像参考](reference/text-and-images.md#列表缩略图与武器类别图标)。

## 地图布局

地图布局写入依据旧版基线的 `MapEditorForm.WriteMapData`：宽、高各一字节，逐格 16 位小端图块值，整体 LZ77 压缩，再更新地图 PLIST 项。`MapPointerForm.GetBasePointer` 及五版 `ROMFE*` 定义各资源类型的实时列表入口，用于区分共用列表、拆分列表和跨资源类型的入口冲突。

布局与地形另外核对 FE8 同一固定提交的 [src/bmmap.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmmap.c)：`UnpackChapterMap` 读取宽高，`InitBaseTilesBmMap` 逐行读取 16 位图块，`RefreshTerrainBmMap`／`GetTrueTerrainAt` 用图块值右移两位索引地形，`DisplayBmTile` 读取四个连续的 8×8 图块。五版入口与文件写入分别由独立合成样本及动态发现的真实 ROM 文件流程核对；文件流程不等于游戏内执行验证。

尺寸操作另参考旧版 `MapEditorForm` 的地图大小修改及 `MapChangeForm.N_Init` 的条目布局。地图变化的实际读取核对固定 FE6 提交的 [src/chapterinfo.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/chapterinfo.c)、[src/trap.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/trap.c)、[include/unknown_types.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/unknown_types.h)，固定 FE7U 提交的 [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 中的 `GetChapterMapChanges`／`GetMapChangeIdAt`，以及固定 FE8 提交的 [src/chapterdata.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/chapterdata.c)、[src/bmtrick.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmtrick.c) 和实际消费的 [include/types.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/types.h)。原生按 PLIST 值是否为空判定有无变化表，条目 ID 为有符号字节，所有负值均终止；旧版仅检查 `FF`，FE8 的另一份 `MapChangeInfo` 声明也不足以代表消费函数的有符号语义。FE7J 与 FE8J 另以原版对应循环的 `ldrsb`／`bge` 核对，日美条件一致。

坐标影响复用下述部署、REDA、条件事件及脚本来源。锚点和奇数差额的分配是编辑器的明确操作契约；不据此自动改变原生事件坐标或推断运行时状态。

## 图块定义

固定旧版基线的 [MapStyleEditorForm.cs](../FEBuilderGBA/FEBuilderGBA/MapStyleEditorForm.cs) 中 `ToConfigData`、`Config_W0/2/4/6_ValueChanged`、`ConfigTerrain_SelectedIndexChanged` 和 `WriteMapConfig` 确认四个半字组成项、地形段、LZ77 配置写入及选定 CONFIG PLIST 更新。`PARTS_MAP_PALETTE_COUNT = 5` 与常规／迷雾配色的切换区分五组原生配色及另一套迷雾色；图块定义流程只编辑配置，图像与配色 PNG 见后续两节。`MapChipExportButton_Click` 将 `ConfigUZ` 原样写为 `.mapchip_config`；`MapChipImportButton_Click` 读取完整文件并检查至少 9216 字节，`OverraideMapConfig`／`WriteMapConfig` 重新压缩并更新 CONFIG PLIST。新版兼容原生完整文件的原始字节格式，导入保持当前长度与已有项数；短配置按原长处理，未解释区须与原 ROM 一致，额外尾部与扩容不在本次范围，边界见[配置文件参考](reference/chapters-and-events.md#图块配置文件)。

原生图像放置与显示另核对固定来源：

- `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[src/map.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/map.c) 的 `ApplyChapterMapGraphics`／`PutMapMetatile` 及 [include/constants/videoalloc_global.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/constants/videoalloc_global.h)，图块根为 `0x400`／`0x600`，配色起点为 6。
- `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `ApplyChapterMapGraphics`（`080191D4`）分别解压到 VRAM `06008000`／`0600C000`，复制 320 字节配色；`PutMapMetatile`（`080193E0`）按迷雾状态加上 `6000`／`B000` 后写入四个半字。
- `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[src/bmmap.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmmap.c) 的 `UnpackChapterMapGraphics`／`DisplayBmTile` 同样固定两份图像的加载地址，并按四个连续半字及两套五组配色绘制；`RefreshTerrainBmMap` 消费配置的地形字节。

两份图像相差 `0x4000` 字节，即 512 个 8×8 图块，第二份覆盖同一加载区的旧内容，不能把短资源直接拼接。未加载间隙保留为不可确认图块；定义的新图块引用在全部共用配置入口的章节中检查。日版入口沿用固定旧版版本配置，五版独立合成流程核对字节与资源操作；配置文件另通过动态真实 ROM 流程核对导入、原子历史及保存重开，游戏内显示未由这些检查证明。

## 地图配色

固定旧版基线的 [MapStyleEditorForm.cs](../FEBuilderGBA/FEBuilderGBA/MapStyleEditorForm.cs) 中 `PaletteExportButton_Click`、`PaletteImportButton_Click`、`MapPaletteImport`、`PaletteImportFull`／`PaletteImportOne` 确认常规五组、迷雾五组、完整十组以及 PALETTE PLIST 的更新。旧版还能从其他图像提取色表并按 `_swap_` 文件名交换色序；新版本次声明的是色格索引 PNG，只替换选定颜色，未声称兼容这些额外工作流。

原生加载长度沿用前节固定提交，并核对 `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589` 的 [src/map.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/map.c) 中 `ApplyChapterMapGraphics`／`ApplyChapterMapPalettes`，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b` 的 [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 中同名函数，及 `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2` 的 [src/bmmap.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmmap.c) 中 `UnpackChapterMapGraphics`／`UnpackChapterMapPalette`：十组共 320 字节；绘制按常规／迷雾选择相差五组的基址。日版根指针仍由固定旧版版本定义提供，五版合成样本独立验证文件操作。

读取和会话资源声明仅覆盖这 320 字节，后方 192 字节没有原生色表依据。PNG 的 128×40／128×80 色格尺寸、固定索引及仅替换颜色是新版明确的外部契约；不通过 PNG 内容猜测入口、资源共享或自定义引擎配色长度。未执行的真实 ROM、原生文件面板和游戏内验证不由这些来源替代。

## 地图图像

固定旧版基线的 [MapStyleEditorForm.cs](../FEBuilderGBA/FEBuilderGBA/MapStyleEditorForm.cs) 中 `ObjExportButton_Click`、`ObjImportButton_Click`、`WriteMapChipImage`／`WriteMapChipPalette` 确认索引图像导出、仅图像或连同配色导入、图像 LZ77 与 OBJECT PLIST 更新。旧版组合文件宽 256，并按导入总长度的一半拆分两份资源；新版分别操作原始流、保持各自已有数量，不把总长度折半作为原生加载位置依据，联合配色仅提取完整 16 色到显式选定的一组，不迁移多组映射、色序交换或自动减色工作流。

加载位置与 4bpp 解释沿用[图块定义](#图块定义)列出的固定仓库、提交和文件：FE6 `src/map.c`／`include/constants/videoalloc_global.h`、FE7U `asm/code.s`、FE8U `src/bmmap.c`。两份通过同一图像资源表分别加载到 `06008000`／`0600C000`，映射当前编号 0／512；以原生 BG 区界限固定最大 1024／512 图块。同一具体入口可以被两种位置消费，写入所有者据图像种类及指针项确认，而非据章节字段名拆成两个所有者。日版入口来自固定旧版配置，五版合成流程核对各自字段、像素与历史，不由美版源码代替日版游戏执行验证。

128 宽、每行 16 图块、末行补索引 0、按索引导入且固定数量是新版 PNG 契约，兼容范围见[图像参考](reference/chapters-and-events.md#地图图像-png)。默认仅替换像素；联合导入将 PNG 完整 16 色按原索引转换为 GBA 颜色，并替换选定原生配色组，其他九组与原半字最高位保留。原生文件面板、真实 ROM 和游戏内显示未由合成或临时无窗口复核替代。

## 地图变化与事件引用

变化表与图块编辑依据旧版基线的 [MapChangeForm.cs](../FEBuilderGBA/FEBuilderGBA/MapChangeForm.cs) 及上述三套原生资源消费者。FE6 的 `GetMapChange`／`ApplyMapChange`、FE7 的对应汇编和 FE8 的 `GetMapChange`／`GetMapChangeIdAt`／`ApplyMapChangesById` 确认逐行 uint16 载荷、零格不替换、ID 首条匹配及坐标最后覆盖 ID 再查首项的顺序。

脚本编码和副作用核对固定 FE6 的 [src/event.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/event.c) 中 `EvtCmd_MapChange`／`EvtCmd_MapChangePosition`，固定 FE7U 的 [src/event.c](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/src/event.c) 中变化、立即、静默、水面阴影及刷新函数，以及固定 FE8 的 [src/eventscr.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr.c) 的 `Event27_MapChange` 和 [src/eventscr_utils.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr_utils.c) 的 `TriggerMapChanges`／`UntriggerMapChange`，以及 [src/bmtrick.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmtrick.c) 的 `RevertMapChange`。FE7 日美分发表分别核对 5D–62／5F–64 的编号与一字长度；FE6 的 ID／坐标指令均为两字，FE8 两版使用 27 的应用／恢复子码。

FE6／FE7 坐标未命中退回事件参数，FE8 则返回事件错误。FE7 高位控制前一 ID 的启用状态，静默模式另有不启用当前 ID 的分支；FE8 恢复整个矩形，并按 signed halfword 消费队列 ID。以上规则分别有独立五版字节样本与动态文件流程；实际游戏内执行仍未验证。

## 地点条件与执行

地点表入口、12 字节记录、对象分类及商店引用依据固定旧版 `EventCondForm.InitObject`、`SupportOtherSeries`、`MakeShopPointerListBox` 和 `ItemShopForm.Init`。原生语义使用上表同一固定提交：

- FE6：[src/eventinfo.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/eventinfo.c) 的 `EvtListCmd_Tile`／`TileWithMapChange`／`ItemChest`／`Door`／`Shop` 与 `StartAvailableTileEvent`；[include/constants/iids.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/constants/iids.h) 确认金币标记 `6F`。
- FE7U：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_080784C0`、`func_0807850C`、`func_08078520`、`func_0807856C`、`func_080785F4` 核对坐标、命令单字节和关联数据；`08078CD8…08078DF2` 的地点执行分支确认事件宝箱、门、访问、商店和金币标记 `76`。FE7J 的表入口、命令及记录结构另核对固定旧版日版配置。
- FE8：[src/eventinfo.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventinfo.c) 的 `EvCheck05_LOCA`／`06_VILL`／`07_CHES`／`08_DOOR`／`0A_SHOP` 和 `StartAvailableTileEvent` 确认半字命令、门的单字节命令、随机奖励表与自动地图变化；[include/constants/items.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/constants/items.h) 确认金币标记 `77`。FE8J 的入口和记录布局另查固定旧版日版配置。

金币数量以实际消费者为准：FE8 同一提交的 [src/eventscr.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr.c) 中 `EventScr_OpenChest` 在 255 处分流道具和金币，因此新金币至少为 256、新道具最多为 255；FE6 的 [src/event.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/event.c) 中 `StartChestMoneyEvent`／`EventScr_MoneyChest` 和 FE7U 的 [asm/event.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/event.s) 中 `func_0800F044`／`func_0800F06C` 使用独立奖励脚本，不套用旧版界面统一的 256 提示。五版独立合成记录验证固定字节，动态 ROM 流程验证当前输入的条件修改和保存重开；这些检查不等于游戏内执行。

## 商店货物

旧版来源仍为子模块固定基线：`ItemShopForm.Init` 的双字节条目及低字节结束规则、`MakeShopListLow` 的章节／准备／世界地图入口、`B0_ValueChanged` 与 `PatchUtil.ItemUsingExtendsPatchLow` 的 IER 高字节解释。章节类型由 `EventCondForm.MakeShopPointerListBox` 和各版地点执行器交叉核对；原生容量与读取长度以实际游戏消费者为准：

- FE6，`StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[asm/code.s](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/asm/code.s) 的 `func_fe6_08095E10`／`30`／`50` 传入商店类型 0／1／2，`func_fe6_08095E90` 从下标 0 复制到 `0x14`，每项调用 [src/item.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/item.c) 的 `CreateItem`。
- FE7U，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_080B03D4`／`03F4`／`0414` 和 `func_080B0454`，同样复制 21 个半字并调用 `CreateItem`；`func_080B0520` 扫描生成后的结束项。FE7J 对应原版循环以 `cmp #0x14`／`ble` 和双字节步进核对，与旧版日版地点类型定义组合使用。
- FE8，`FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[src/bmshop.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmshop.c) 的 `StartShopScreen`／`UpdateShopItemCounts`，以及 [include/bmshop.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmshop.h) 的 20 项货物与紧随半字；[src/bmitem.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmitem.c) 的 `MakeNewItem` 按道具定义重建耐久。FE8J 由旧版准备商店指针处调用追踪到同类加载器，确认从 `0x14` 递减至 0 的 21 次双字节复制。

因此新分配保留完整 42 字节读取范围，20 项之后必须有结束项；原货物高字节和结束项高字节保留，未知尾部留在原位置。日版原生字节核对和五版动态文件流程不替代游戏内购买验证。

默认货物从上述加载器的空指针分支定位；FE8 准备界面另查同一固定提交的 [src/prep_itemscreen.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/prep_itemscreen.c) 中 `StartPrepArmory`／`gPrepShopInventory`。以下值是保存指针的 ROM 偏移，内容按当前 ROM 读取：

| 版本 | 引擎默认货物指针 | 准备商店指针 | 世界地图节点表指针 |
| ---- | ---------------- | ------------ | ------------------ |
| FE6  | 0x95F10          | 无           | 无                 |
| FE7U | 0xB04D4          | 无           | 无                 |
| FE7J | 0xB12FC          | 无           | 无                 |
| FE8U | 0xB42B0          | 0x99E64      | 0xBE84             |
| FE8J | 0xB8E38          | 0x9C144      | 0xC8DC0            |

旧版 FE6 配置将 `0x95F10` 命名为 `item_shop_hensei_pointer`；原生 `func_fe6_08095E90` 的零参数分支确认它是加载器默认列表。FE7J 以对应复制循环前的默认列表字面量核对；FE8J 从准备调用跟踪到加载器，并以其 PC 相对加载定位默认列表字面量。

世界地图原生结构核对 FE8 同一固定提交的 [include/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/worldmap.h) 中 `GMapNodeData`、[include/constants/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/constants/worldmap.h) 的 `NODE_MAX = 0x1D`，以及 [src/worldmap_node_data.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_node_data.c)／[src/worldmap_shop_data.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_shop_data.c)。节点步长 32、货物指针 +12／+16／+20、名称 ID +28，另与固定旧版 `WorldMapPointForm.Init`／`GetShopAddr` 及日版根指针对照。

[src/worldmap_path.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_path.c) 的 `WMMenu_IsArmoryAvailable`／`WMMenu_IsVendorAvailable`／`WMMenu_IsSecretShopAvailable` 直接读货物首个半字判定菜单，秘密商店另查通关标志；[src/worldmap_basemenu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_basemenu.c) 的进入函数将对应列表交给加载器。FE8J 原生 `0xC14B4`／`0xC14EC`／`0xC1524` 的相同指令段交叉确认节点乘 32、三个字段偏移及半字读取与零值分支；不能把零指针当成已关闭的节点商店。

## 世界地图据点

旧版按游戏提供不同入口：`MainFE8Form.WorldMapEventPointButton_Click` 打开 `WorldMapPointForm`，窗口标题为世界地图据点，包含地图及道路叠加；`MainFE6Form`／`MainFE7Form` 分别打开各自的世界地图事件和图像窗口。对应 `ROMFE6JP`、`ROMFE7JP`、`ROMFE7U` 的 `worldmap_point_pointer` 为零，`ROMFE8JP`／`ROMFE8U` 声明原生据点根。这些版本定义证明可读取的数据格式，不证明某个改版游戏流程仍使用大地图行走。

旧版来源为固定子模块 `WorldMapPointForm.cs`／`WorldMapPointForm.Designer.cs` 和 `ROMFE8U.cs`／`ROMFE8JP.cs`。两版根指针、32 字节记录、地名与商店字段沿用上节的交叉核对；新版原地编辑不假定其他消费者都通过该根指针读取，也不据旧版扫描结果推断可扩容。

原生语义依据 FireEmblemUniverse/fireemblem8u 提交 `04d1edb163d14bd10777a065697e1a9f17be65f2`：

- [include/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/worldmap.h) 的 `GMapNodeData` 声明有符号坐标、分支标志、四个有符号后继、遭遇字段及保留字节；节点状态位定义同在此处。
- [src/worldmap_screen2.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_screen2.c) 的 `WMLoc_GetChapterId` 按路线读取 +4／+5；`WMLoc_GetNextLocId` 在 `CheckFlag` 成立时选择 +10／+11，否则 +8／+9。`GetNodeAtPosition`、节点绘制与旗帜绘制均在状态位 2 成立时取 +2 图标，否则取 +3。其结构成员名称和旧版表单的“前／后”标签与该分支相反，新版以消费者为依据。
- [src/worldmap_node_data.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_node_data.c) 提供 17 个原生图标、29 个节点、分支标志 FFFF 和后继 FF 的实际定义；[src/worldmap_main.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_main.c) 核对放置类型与剧情状态共同控制进入行为。
- [src/worldmap_mapmu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_mapmu.c) 的两端 `shipTravelFlag & 1` 判定支持只修改乘船低位，保留其他位；[src/eventinfo.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventinfo.c) 核对 `CheckFlag` 及零标志行为，不据此把任意有符号值解释为安全的运行时标志。

字段与写入契约见[节点参考](reference/worldmap.md)。文件编辑证据与游戏内验证分别记录，不由 FE8U 来源推断任意改版消费者仍相同。

## 世界地图路线与底图

路线入口、表项偏移和旧版工作流依据固定子模块 `WorldMapPathForm.cs`、`WorldMapPathMoveEditorForm.cs`、`WorldMapPathEditorForm.cs`、`WorldMapImageForm.cs` 和 `ImageUtilMap.cs`。版本根指针位于 `game/fe8u.go`／`game/fe8j.go`，不从图形地址相邻关系推导布局。

| 根指针位置                   | FE8U                            | FE8J                            |
| ---------------------------- | ------------------------------- | ------------------------------- |
| 路线表                       | `0xC2C0`                        | `0xC598`                        |
| 日间底图／调色板／调色板地图 | `0xBA7FC`／`0xBA808`／`0xBA800` | `0xBF698`／`0xBF6A4`／`0xBF69C` |
| 道路图块／道路调色板         | `0xB8F98`／`0xB8F94`            | `0xBDE60`／`0xBDE5C`            |

原生规则使用 FireEmblemUniverse/fireemblem8u 固定提交 `04d1edb163d14bd10777a065697e1a9f17be65f2`：

- [include/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/worldmap.h) 的 `GMapPathData`／`GMapMovementPathData` 声明 12 字节路线与 8 字节中间点，`GMapNodeLink` 声明七槽邻接表；[include/constants/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/constants/worldmap.h) 的 `WM_PATH_MAX` 为 32。
- [src/worldmap_path.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_path.c) 的 `gWMPathData`、`sub_80BC3D4` 与 `sub_80BCE34` 确认空轨迹、负进度终止、4096 比例及反向进度换算；`sub_80BCDE4` 首个无向节点对匹配，`RefreshGmNodeLinksExt` 对节点 0 额外写一个槽。`sub_80BBBF4` 消费道路头的两个计数字节，连续写入 60 列地图；旧版预览忽略第四字节，新版按消费者读取。消费者逐格覆盖，同一格的后续写入替换之前值，包括透明图块；省略格子则不写入。`WorldMapPathEditorForm.WritePathData` 的按 Y 分组不能单独证明格子连续，新编码仅合并同一行内实际相邻的格子，不以透明图块填补空隙。
- [src/worldmap_mapmu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_mapmu.c) 的 `GmMuPrim_80BD444` 为每单位保留十六个坐标字，首尾加中间点最多八对；由此限定六个中间点。`GmMuPrim_80BD830` 调用 [src/spline.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/spline.c) 的 `sub_800A950`，页面仅展示控制点连线，不声称复制样条和帧量化。
- [src/worldmap_screen.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_screen.c) 核对底图逐行 60 图块、调色板地图每行 32 字节及四组日间调色板；[src/worldmap_main.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_main.c) 的 `sub_80B8E60` 将独立道路调色板 `gUnknown_08A97FA4` 加载到 BG bank 14。旧版 `GetPathImage` 使用节点调色板，新版使用该原生道路调色板。FE8U `0xB8EC6` 与 FE8J `0xBDD8E` 的当前文件指令均为从上述独立根加载 r0、把 r1 设为 `0x1C0`、r2 设为 `0x20` 后调用调色板复制，核对 bank 14 的 32 字节来源；不据地址邻接关系自动发现新根。

PNG 替换另核对固定旧版 `WorldMapImageForm.ImportButton_Click`／`ExportButton_Click`：480×320、四组 16 色、未压缩像素及调色板、LZ77 调色板地图。调色板编号按索引 PNG 保留，不依靠 RGB 颜色去合并重复项。同一原生固定提交的 [src/worldmap_palette_fade.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_palette_fade.c) 中 `StartGmPalFade_` 使用独立日间／暗色色表；日间 PNG 替换不推断暗色颜色，也不更新其独立入口。`worldmap_screen.c` 的 `sub_80BAB0C` 另按标志位重新加载日间色表。实际 PC 相对加载确认 FE8U 的重载／压暗日间入口为 `0xBABEC`／`0xBF7AC`，FE8J 为 `0xBFA3C`／`0xC4590`；对应日版压暗包装函数 `0xC456C` 与美版 `0xBF788` 都传入 64 色及 BG 起点 144。暗色入口分别为 `0xBF7B0`／`0xC4594`。只有已确认日间消费者仍指向当前初始化色表时才一起更新，独立重定向的消费者保留。

道路图块 PNG 工作流参照固定旧版 `WorldMapImageForm` 的 `WMRoad`，暗色配色参照 `DarkMAPImportButton_Click`／`DrawWorldMapDark`。新版道路图块表采用每行 16 个图块的索引 PNG，固定当前数量与编号，并使用原生道路调色板，不复制旧版的节点配色绑定。图块消费者另核对同一固定提交的 [src/worldmap_rm.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_rm.c) 中 `GmapRm_80C214C`：返回地图时再次解压 `Img_GmapPath` 到 BG VRAM `0x5000`。当前文件反汇编确认 FE8U 函数 `0xC214C` 的 PC 相对图块入口为 `0xC2238`，FE8J 对应函数 `0xC6F04`、入口 `0xC6FF0`；与初始化图块仍共享时一起重定向，已独立入口保留。共享关系按声明入口读取，不扫描整个 ROM 推断消费者。

FE8J 的入口沿用固定旧版版本定义，并通过当前 FE8J 文件的记录、底图、道路读取及修改保存重开核对；FE8U 原生消费者不自动证明所有日版或改版运行语义相同。功能与游戏内验证边界见[世界地图参考](reference/worldmap.md)。

## 世界地图事件

旧版入口为固定子模块 `WorldMapEventPointerForm.cs`、`ROMFE8U.cs`、`ROMFE8JP.cs` 及 `FEBuilderGBA/FEBuilderGBA/bin/Debug/config/data/event_FE8.en.txt`。按实际消费者解释目录索引，不沿用旧快捷查询直接以章节编号查开始表的假设。

| 指针位置           | FE8U      | FE8J      |
| ------------------ | --------- | --------- |
| 开始事件目录根     | `0xBA3D0` | `0xBF264` |
| 进入章节事件目录根 | `0xBA41C` | `0xBF2B0` |
| 艾瑞珂结局入口     | `0x9EC0`  | `0x9E20`  |
| 艾弗拉姆结局入口   | `0x9ED8`  | `0x9E38`  |

原生规则使用同一 `FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：

- [src/worldmap_main.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_main.c) 的 `WorldMap_CallBeginningEvent` 和 `CallChapterWMIntroEvents` 分别取下一目的地章节与当前章节的 `gmapEventId`；开场分支使用开始表 1。[data/data_8B363C.s](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/data/data_8B363C.s) 声明两张 59 项目录；[src/gamecontrol.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/gamecontrol.c) 核对独立的两个结局调用。
- [src/eventscr_gmap.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr_gmap.c) 和 [include/eventscript.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/eventscript.h) 核对 `83–89` 镜头、`90–9D` 路线与地点、`9E–AC` 单位及 `C3` 主角指令的长度、参数读取宽度和未用半字。`EventAC_WmUnitMoveWait` 只消费有符号低半字；`EventC3_SpawnLord` 的提前返回依赖现有单位类型和人物 ID，不能把人物 0 一律解释为保留当前人物。
- [src/worldmap_automu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_automu.c) 核对淡入／淡出／脚步音三个位；[src/worldmap_mapmu.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_mapmu.c) 的显示进程循环创建七个单位，虽然 [include/worldmap.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/worldmap.h) 的持久化数组有八槽。沿路线负计时以端点距离乘绝对值计算；直线负计时分支把坐标用于节点索引，新输入不使用该语义。`_DivArm2` 在 [src/spline.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/spline.c) 按加速参数迭代曲线，参数经原生结构截为低八位。

- [src/eventscr_gmap.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr_gmap.c) 的 `EventC4_WmShowPortrait`、`EventC5_WmClearPortrait` 分别从 +4／+2 读取槽位，显示延迟为有符号半字、清除延迟为无符号半字；`EventC6_WmDisplayText` 把 +4 和 +6 的半字按位或，直接传给文本流程。当前 FE8J 文件的 `0xCF5C`、`0xCFB4`、`0xD014` 指令分别核对了这些读取方式（FE8U 对应 `0xCC8C`、`0xCCF0`、`0xCD50`），不按旧版显示模板把第二半字当作未用填充。
- [src/worldmap_face.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_face.c) 的两槽控制器、`WmDrawFace`、`WmClearFace` 核对横坐标、滑动、镜像和对象层级位；[src/worldmap_main.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_main.c) 的 `WmMergeFace` 核对延迟进程及非正计时。[src/worldmap_text.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_text.c) 的 `StartWmTextMsg`、`ShowWmText`、`HideWmText` 区分正文、位置和可见性。
- [src/worldmap_palette_fade.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_palette_fade.c)、[src/worldmap_entry.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_entry.c)、[src/worldmap_line_fade.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/worldmap_line_fade.c) 核对压暗、旁白背景展开、扫描线转场与等待；后者把模式截为八位，2 使用 100 帧，其余为 50 帧。旁白背景曲线保存为有符号半字，再交给 [src/spline.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/spline.c) 的 `_DivArm1`。`GmMuEntryStartHide` 跳往没有声明的流程标签 2，因此不把 `B0` 开放成正常隐藏命令。
- `Event81_WmFadeOut` 的普通执行与跳过分支分别阻塞淡出和关闭显示；`Event82_WmEnd` 调用 `EndWM` 后返回继续执行，故不作为事件脚本终止符。`C0` 初始化已有世界地图进程的显示资源，`C1`／`C2` 设置后续流程标志。

FE8J 入口与字段偏移另对照固定旧版定义，两版当前文件的 59 项目录、独立结局及静态调用均进行了有界读取；动态文件流程按能力验证事件参数修改及完整旁白场景的文本／头像替换、路线指令插入、整体搬迁、历史和保存重开。这些证据不替代日版／改版执行器的完整审核或游戏内开放路线、移动及触发验证。格式与编辑边界见[世界地图事件](reference/worldmap.md#事件目录与章节归属)。

## FE6 世界地图演出来源

旧版来源为固定子模块的 `WorldMapEventPointerFE6Form.cs`、`ROMFE6JP.cs` 与 `event_FE6.en.txt`。原生依据为 `StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：

- [asm/code.s](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/asm/code.s) 的 `StartWorldMapIntroScen` 从当前章节 +3B 取得索引，经独立字面量根 `0x9310C` 查 `ChapterAssets`，仅检查结果指针是否非零。索引 0 不是原生的禁用哨兵，不沿用旧版表单跳过零索引的发现规则。
- [src/event.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/event.c) 的 `sEventCmdInfoTable`、`EvtCmd_WmStart` 至 `EvtCmd_WmRemoveMapText` 核对 4D–63 的字数、直接文本字、坐标高位到 -1 的转换，以及头像的低半字／完整字差异。`WmMoveFace_OnLoop` 只修改 X；初始化 4D 的第二字没有消费。4A 的 `EvtCmd_DisableAutoClear` 为一字，4B 的 `EvtCmd_FuncOnSkip` 为两字 ASM 回调；保持只读边界。
- [include/face.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/face.h) 的 `FACE_SLOT_COUNT` 与事件头像配置为四槽。[asm/code.s](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/asm/code.s) 的 `func_fe6_0809331C` 初始化旗帜四槽、圆点两槽、高亮两槽及图像标签两槽；各 Get／Set 函数核对偏移，不能把邻接内存当作额外槽位。
- `func_fe6_080934BC` 以轨迹编号索引 12 字节记录，配色经过有符号坐标转换后传给箭头对象；不是像素坐标。`StartWMHighlight` 和 `func_fe6_080937D4` 核对区域图像索引；`StartWMMapText`、`func_fe6_08093C24` 的标签使用预绘图形。[data/data.s](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/data/data.s) 中对应数组边界确认为 47 条轨迹、7 个区域、35 个标签。当前编辑保留箭头配色及标签方向／引线配置。
- `func_fe6_080939F0` 和 `StartWMFlag` 确认配色只使用低四位；已有圆点的移动分支固定使用其原生参数，不消费新建时的配色操作数。事件处理函数中的实参次序与汇编消费为坐标、坐标、配色、槽位；不采纳 `unknown_funcs.h` 中相互矛盾的形参名称。

动态 `worldmap-fe6-scenes` 流程按能力选择当前可读取的旁白、头像和缩放参数，核对精确字节、共享预览、撤销重做与保存重开；含回调的原版／翻译版场景仍不可搬迁。合成流程验证可重定位场景、索引 0 新建、混合 PLIST 交叉资源保护及失败原子性。未执行游戏内演出验证。格式见[FE6 章节演出](reference/worldmap.md#fe6-章节演出)。

## FE7 世界地图演出来源

旧版来源为固定子模块的 `WorldMapEventPointerFE7Form.cs`、`ROMFE7U.cs`、`ROMFE7JP.cs` 与 `bin/Debug/config/data/event_FE7.en.txt`。原生核对使用 `StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：

- [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_080B55E4` 按当前章节 +79 的事件 ID 索引目录。U 根为 `0xB561C`，J 根为 `0xB643C`；两版原生目录均为 45 项。U 原目录结束于 `0xC9CE58`，后续六个指针由 `func_0806DB94` 等单位调色板调用消费，不是脚本。旧版按连续指针扫描的终止规则不能作为新表长度依据。结局根 U 为 `0x12A94/0x12ADC`，J 为 `0x1314C/0x13194`。
- [asm/event.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/event.s) 的 `EvtCmd_0800F36C`、`F3D4/F418`，`func_0800F560/F5B4/F61C`、`F65C/F67C/F69C`、`F6B8/F730` 与 `FAF0` 核对初始化、淡出／结束、头像、旁白、单位和滚动。U 分发表在 `0xB90E48`，J 在 `0xC00038`；U AC–C9 与 J AD–CA 的长度分别核对。对应处理函数在排除 BL 重定位与 PC 加载的地址字面量后，日美原版字节相同。特别是淡出 U AD／J AE 仅一字，不采纳旧版冲突的四字模式。
- 同一 `asm/event.s` 的 `EvtCmd_OnSkipFunc`（U 99／J 97）设置跳过回调，长度两字；保留为只读 ASM，不跟踪为静态脚本调用。它允许后续指令边界继续解析，但不证明回调内的引用可重定位。
- 同一 `asm/code.s` 的 `func_080B4310` 初始化五个对象记录，`func_080B4510` 消费四个头像槽；`func_080B4D4C/4E88` 的配置低半字对应位置、滑动、镜像和层级。`func_080B4904` 核对新建职业及调色板位；`func_080B4F9C` 保存镜头时长低半字，`func_080B565C/5760` 保存有符号 32 位延迟并在计数非正时执行。`func_080B4FE4` 接收直接文本编号并调用旁白流程。
- 标记指令另核对同一 `asm/event.s` 的 `func_0800F770/F7B8/F804/F828/F9B0/FA30`：U B9–BE 与 J BA–BF 的原生长度为 4／3／1／2／5／2 字。U BB 立即清除全部高亮，U BC 启动淡出，第二字不消费但必须保留长度；旧版把 U BC／J BD 标为解除高亮的模板不能代表立即清除语义。六个日美原生处理函数在排除 BL 重定位后指令相同，圆点坐标的常数字面量也一致。
- 同一 `asm/code.s` 的 `func_080B3918/39D8/3AFC/3B70/3BE8/3940` 确认高亮四槽、空槽创建、单个移除、立即全部清除与异步淡出。`func_080B39D8` 以 20 字节步长读取区域描述；U `0x5E99B4`、J 对应消费者 `0xB4810` 读取的 `0x622B38`，分别到独立的配色动画序列 `0x5E9A68`／`0x622BEC` 恰好各九项。后者由 U `func_080B4738`／J `0xB5558` 的复制操作确认用途，不能把相邻数据当作额外区域，只开放区域 0–8。日美对应消费者在排除 BL、ROM／RAM 地址字面量后相同。
- `func_080B4310/4328/4738` 初始化并逐帧访问五个圆点记录；`func_080B4C60/4D14` 处理地点圆点的创建／重定位与移除，配色仅消费低四位，已有圆点不更新配色。它们与 U BF／C0 的另一组四槽对象不同，不能合并槽位或套用地图单位规则。`func_080B565C/5760` 的队列类型 2／3／5 分别调度高亮、移除高亮与地点圆点，延迟按有符号 32 位保存。

动态文件流程按可用指令和资源选择场景，验证旁白及标记参数修改和历史／保存重开；合成样本另验证空入口和可重定位场景、目录重定向、字节保留与失败原子性。未执行游戏内演出验证。格式与操作见[FE7 世界地图演出](reference/worldmap.md#fe7-章节演出)。

## 职业移动与地形

旧版入口为固定基线的 `ClassForm.cs`、`ClassFE6Form.cs`、`MoveCostForm.cs`、`MoveCostFE6Form.cs`；后两者分别声明 65 与 51 个地形项，职业页提供普通／雨雪移动和回避／防御／魔防指针。`MoveCostForm` 的筛选 6–9 另有全职业共通的地形回复、状态异常回复、地形信息显示与弩车移动；FE6 版筛选不含弩车。四者的指针站点取自五版 `ROMFE*` 定义，表内容已与动态发现的真实 ROM 逐版核对：信息显示表同时被一个职业的普通移动列引用（FE8 `43`、FE7 `3B`、FE6 `33`），其余三表不被职业字段引用。

- FE6，`StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/unit.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/unit.h) 的职业结构、[include/constants/terrains.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/constants/terrains.h) 的地形编号，以及 [src/unit.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/unit.c)／[src/mapwork.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/mapwork.c) 的移动表读取；只有一列职业移动入口。
- FE7U，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[include/unit.h](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/include/unit.h)、[include/constants/terrain.h](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/include/constants/terrain.h) 与 [asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `GetUnitMovementCost` 及调用后的字节符号扩展／非正检查。
- FE8，`FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/bmunit.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmunit.h)、[include/constants/terrains.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/constants/terrains.h)、[src/data_terrains.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/data_terrains.c)，以及 [src/bmunit.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmunit.c)／[src/bmidoten.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmidoten.c)：有符号表、按天气取表、−1 不可通行及独立弩车移动来源；`data_terrains.c` 的 `TerrainTable_HealAmount`／`TerrainTable_HealsStatus`／`Unk_TerrainTable_0880BC18` 分别对应地形回复、状态回复与弩车移动表。

FE7J／FE8J 的偏移和长度另对照固定旧版日版适配及当前 ROM 文件流程。五版文件检查验证各列可读、按所选指针独立写入及保存重开，不代表所有日版／改版移动消费者或游戏内战斗已经验证。详细布局及保留规则见[地形参考](reference/terrain.md)。

## 支援关系与对话

旧版依据为固定子模块的 `SupportUnitForm.cs`、`SupportUnitFE6Form.cs`、`SupportTalkForm.cs`、`SupportTalkFE7Form.cs`、`SupportTalkFE6Form.cs`、`SupportAttributeForm.cs` 及五版 `ROMFE*`。人物 `+2C` 指针、关系槽位、自动同步选项和对话字段分别与实际消费者交叉核对；实现布局及全部入口见[支援参考](reference/supports.md)。

- FE6，`StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/support.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/support.h) 的 `SupportInfo`／`SupportBonuses`、[src/support.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/support.c) 的人数、增长和加成读取，以及 [src/eventinfo.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/eventinfo.c) 的 `StartAvailableSupportEvent`，确认首人物字节为零即结束、双方交换匹配、首项优先及 32 位文本。
- FE7U，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_08078A80`、`func_08078AF4`、`func_08078B4C` 确认对话匹配、20 字节步长及音乐字；`func_0809B15C`／`0809B184` 和 `0809EC2C`／`0809ECF4`／`0809EE00`／`0809EE70` 字面量的使用方确认回想及存档统计消费者。日版按旧版主入口定位对应循环，逐个核对 PC 相对加载、字段读取和步进，与美版九处已确认用途对应；不以相同指针值本身作为写入依据。
- FE8，`FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/bmreliance.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/bmreliance.h) 与 [src/bmreliance.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmreliance.c) 确认七个对象、人数及增长；[src/eventinfo.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventinfo.c) 的 `GetSupportTalkEntry`／`GetSupportTalkList` 与 [include/eventinfo.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/eventinfo.h) 确认表布局、终止及音乐位段；[src/uisupport.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/uisupport.c) 和 [src/bmsave-lib.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmsave-lib.c) 确认回想与存档依赖。日版 `86A50`／`86AC8` 另以对应匹配循环和 getter 的实际字节核对。

属性加成另核对上述固定提交中 FE6 的 `GetAffinityBonuses`／`ApplyAffinityBonuses`／`GetUnitSupportBonuses`、FE7U `asm/code.s` 的 `func_08026990`／`func_080269B0`／`func_08026A18`，以及 FE8 的 `GetAffinityBonuses`／`ApplyAffinitySupportBonuses`／`GetUnitSupportBonuses`。它们确认按属性 ID 首项匹配、零 ID 结束、六个无符号字节的等级乘积与字节累加、最终除以 2。五版实际查找器的 PC 相对加载和 `+8` 步进对应指针位置为 FE6 `22DBC`、FE7U `26998`、FE7J `26E24`、FE8U `28534`、FE8J `284C8`；FE6／FE7 三版循环除指针字面量外相同，FE8 日美循环同样一致。当前格式仅更新这些已确认消费者，其他形似指针的数据不作为引用依据。

五版合成字节与动态 ROM 文件流程验证读取和写入。没有把对话表增删排序纳入文本引用替换，也未执行已有存档迁移或游戏内支援验证。

## 斗技场规则

旧版依据为固定子模块的 `ArenaClassForm.cs`、`ArenaEnemyWeaponForm.cs`、`LinkArenaDenyUnitForm.cs` 与五版 `ROMFE*`。当前消费者清单及字节边界见[斗技场参考](reference/arena.md)。

- FE6，`StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[src/arena.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/arena.c) 的 `ArenaGenOpposingJid`、`ArenaGenBaseWeapons`、`ArenaGetUpgradedWeapon` 与 [data/arena_jids.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/data/arena_jids.h) 确认零结束职业池、重复权重、上级职业位及武器查找。实际生成函数按 8 字节复制基础表，升级函数按 26 字节复制；FE6 源码中的 `SHOULD_BE_STATIC` 不改变实际原生栈复制边界。
- FE7U，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_0802EB18` 确认职业统计、抽取和二次扫描；`func_0802ED74`、`func_0802EDC4`、`func_0802F180` 确认初始武器、升级查找及兜底选择。旧版 FE7U 基础武器入口只列了兜底处 `2F1C0`；实际初始生成还读取 `2EDBC`，搬迁必须一起更新。FE7J 实际 PC 相对加载分别定位 `2F288`／`2F68C`；升级复制入口为 `2F2A8`。
- FE8，`FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[src/bmarena.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmarena.c) 的 `ArenaGenerateOpposingClassId`、`ArenaGenerateBaseWeapons`、`ArenaGetUpgradedWeapon`、`ArenaSetFallbackWeaponForUnit` 确认同类职业池、武器表及两处消费者；[src/prep_utils.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/prep_utils.c) 的 `gLinkArenaBanList`／`CanUnitBeDeployedLinkArena` 确认固定 11 次有符号半字比较。旧版 UI 的低字节零结束扫描不能代表这项原生读取规则。

五版实际职业抽取器核对 `0x100` 层级位、字节步进、零结束统计与不带结束判断的第二次扫描。日版武器函数核对 `memcpy` 的 8／26 字节长度、首项匹配、后继零与 `FF` 分支。FE8J `9A14C` 与美版 `97E74` 的联机检查对应 `ldrsh`、`+2` 步进和 `cmp #10 / bls`，指针字面量分别为 `9A164`／`97E8C`。这些是原生代码与文件流程证据，不代表游戏内战斗和联机验证。

## 战斗与死亡对话

旧版入口为固定子模块的 [EventBattleTalkForm.cs](../FEBuilderGBA/FEBuilderGBA/EventBattleTalkForm.cs)、[FE7](../FEBuilderGBA/FEBuilderGBA/EventBattleTalkFE7Form.cs)、[FE6](../FEBuilderGBA/FEBuilderGBA/EventBattleTalkFE6Form.cs)，以及 [EventHaikuForm.cs](../FEBuilderGBA/FEBuilderGBA/EventHaikuForm.cs)、[FE7](../FEBuilderGBA/FEBuilderGBA/EventHaikuFE7Form.cs)、[FE6](../FEBuilderGBA/FEBuilderGBA/EventHaikuFE6Form.cs)。`ROMFE*` 的 `event_ballte_talk_pointer`、后续通用／三角攻击入口和 `event_haiku_pointer` 提供初始位置；表结束、匹配与全部原生消费者以游戏代码交叉核对。

- FE6，`StanHash/fe6@f9ea5f67f3f1048ca9836d7350077231ba54b589`：[include/eventinfo.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/eventinfo.h) 与 [src/eventinfo.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/eventinfo.c) 的 `GetAvailableBattleTalkExt`、`GetAvailableBattleTalk`、`CheckBattleTalk`、`StartBattleTalk`、`CheckBattleDefeatTalk`、`StartBattleDefeatTalk`。终章的额外消费者见 [src/eventfunctions.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/eventfunctions.c) 的 `func_fe6_0806D1FC`，读取死亡表 `unk_0C` 作为台词。原生 PC 相对加载确认死亡表字面量位于 `6B7FC`、`6B88C`、`6D2BC`，必须一起更新。
- FE7U，`StanHash/fe7_us@5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b`：[asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `func_080792C4`／`79320`／`79368`／`793B0` 核对双方、单人和死亡表的步长、标志与结束规则，`func_080793F8`／`79464` 核对战斗回退，`func_08079514`／`79624` 核对死亡检查与实际显示顺序。FE7J 对应代码从 `79A94` 开始；日美 `0x440` 字节窗口中，除调用目标、PC 加载的地址字面量及章节通配 `43 → 45` 外，其余指令逐半字一致，消费者字面量分别由实际 LDR 指令定位。
- FE8U，`FireEmblemUniverse/fireemblem8u@04d1edb163d14bd10777a065697e1a9f17be65f2`：[include/eventinfo.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/eventinfo.h) 与 [src/eventinfo.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventinfo.c) 的 `GetBattleQuoteEntry`、`GetDefeatTalkEntry`、`StartBattleTalk`、`CheckBattleDefeatTalk`、`DisplayDefeatTalkForPid`、`SetPidDefeatedFlag`；同提交的 [src/data_battlequotes.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/data_battlequotes.c) 中 `gDefeatTalkList` 确认 Pablo 的章节专用台词、终章 Lyon 的路线章节差异及 Eirika 的通用记录。FE8J 的查找器位于 `86918`／`869B0`，分别与美版 `8464C`／`846E4` 的 `0x98`／`0x64` 字节窗口对照：除调用目标和地址字面量外指令一致，确认字段读取宽度、`FF`／`FE` 条件及终止分支。

旧版 `EventHaikuForm.ShowKillerExtends` 在 `DeathQuoteAddKillerID` 扩展下将 `+1` 字节解释为击杀者。当前按原生半字读取角色，超出原生范围时保留该字并停止普通人物覆盖；没有将此扩展当作所有 ROM 的通用语义。消费者完整位置、字节布局和写入约束见[格式参考](reference/battle-and-defeat-dialogue.md)。上述指令与动态 ROM 文件核对不等于游戏内触发验证。

## 事件剧情指令

常用剧情指令沿用上表的固定提交，并与旧版事件目录交叉核对：

- FE6：[src/event.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/event.c) 的 `EvtCmd_MovePid`、`EvtCmd_SetFaction`、`EvtCmd_GiveItemTo`、`EvtCmd_CameraPosition/Pid`、`EvtCmd_FlashCursorPosition/Pid`、`EvtCmd_PutCursor/ClearCursors`、`EvtCmd_GotoIfnAlive/InTeam` 及音乐、背景与渐变处理；[include/eventscript.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/eventscript.h) 与 `sEventCmdInfoTable` 核对新增分支编号和长度；`EVTCMD_GET_X/Y` 明确坐标最高位的解释。
- FE7U：[src/event.c](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/src/event.c) 的 `EvtCmd_MovePid`／`EvtCmd_MovePidSpeed`、`EvtCmd_SetFaction`、`EvtCmd_GiveItemToPid`、镜头／光标和 `EvtCmd_GotoIfnAlive/InTeam`；[tools/fe7_us.cfg](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/tools/fe7_us.cfg) 提供函数位置，与日美原版分发表交叉核对编号及长度；[asm/event.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/event.s) 的音乐及黑白渐变函数；[fe7_us.lds](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/fe7_us.lds) 的 `gEventCmdTable` 定位分发表。FE7J 操作码分别查固定旧版目录中的 `{J}` 定义；日美原版分发表均将指定速度移动记为 4 个字。
- FE8：[src/eventscr.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr.c) 的 `Event2F_MoveUnit`、`Event34_MessWithUnitState`、`Event37_GiveItem`、`Event02_EvBitAndIdMod`、`Event26_CameraControl`、`Event33_CheckUnitVarious`、`Event3B_DisplayCursor`／`EventDisplayCursor_Loop` 及音乐／背景／渐变处理；[src/eventscr_utils.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr_utils.c) 的 `GetUnitStructFromEventParameter`；[include/eventscript.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/eventscript.h) 的原生指令参数布局；[src/bmlib.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmlib.c) 的 `FadeToCommon_OnLoop`／`FadeFromCommon_OnLoop` 及 [include/proc.h](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/include/proc.h) 核对渐变速度的有符号存储与停滞边界。

FE8 单位加载与队列继续核对同一提交的 [eventscr.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr.c)：`Event2C_LoadUnits`、`ShouldUNITBeLoaded`、`LoadUnit_800F704`、`Event05_SetSlot` 和 `Event07_SlotQueueOperations`；[eventscr3.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr3.c) 的 `sub_80125C0` 核对 LOAD3 模板人物替换；[bmunit.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/bmunit.c) 的 `ClearCutsceneUnits` 核对剧情单位清理。

[event.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/event.c) 的 `EventEngine_OnUpdate`、`SlotQueuePush/Pop` 确认槽 0 重置、队列计数与 FIFO 顺序；[sym_iwram.txt](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/sym_iwram.txt) 的相邻符号确认 14 个槽及 30 字队列。两个 FE8 版本分别对照固定旧版目录与独立原生字节样本，文件流程不替代游戏内行为验证。

FE8 槽位段与控制继续核对同一 [eventscr.c](https://github.com/FireEmblemUniverse/fireemblem8u/blob/04d1edb163d14bd10777a065697e1a9f17be65f2/src/eventscr.c) 的 `Event06_SlotOperation`、`Event0E_STAL`、`Event0F_CounterOps`、`Event10_ModifyEvBit`、`Event11_SetIgnoredKeys`、`Event19_Checks`、文本模式及 `Event34_MessWithUnitState`；音乐首字低 4 位与音量来自 `Event13_BgmFadeIn`、`Event15_BgmVolume`。

FE6／FE7 的结束与分支以各自 `EventGotoLabel` 及执行器为准；FE7 `EvtCmd_GotoIfnTalkYes/Yes2` 都检查非 YES。路线加载的 `EvtCmd_LoadUnitsFiltered` 和多路模板同时核对日美分发表。手动移动消费方是 `EvtCmd_MovePidScript`、`EvtCmd_MovePositionScript` 及 FE7 阵营分流函数；[FE6 src/mu.c](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/src/mu.c)、[include/unknown_types.h](https://github.com/StanHash/fe6/blob/f9ea5f67f3f1048ca9836d7350077231ba54b589/include/unknown_types.h) 和 [FE7 asm/code.s](https://github.com/StanHash/fe7_us/blob/5c8b3c5e254e00f0f3458b9772c27e1a5a326e3b/asm/code.s) 的 `SetMuMoveScript`、移动执行及 `ApplyMoveScriptToCoordinates` 确认 64 字节复制、停止边界和速度参数的二次解释。旧版入口为 [EventMoveDataFE7Form.cs](../FEBuilderGBA/FEBuilderGBA/EventMoveDataFE7Form.cs)。

## 验证证据

[测试说明](../tests/README.md)解释证据类型，[AGENTS](../AGENTS.md#命令与验证)规定检查选择与停止条件，[fixture 说明](../testdata/fixtures.md)记录独立样本构造。固定预期由合成数据提供；可选集成测试（`tests/integration/real_rom_test.go`）使用 `.rom/` 中动态发现的输入检查通用流程，不绑定某份 ROM 的具体内容。当前实现状态与各功能对应的证据入口见[覆盖矩阵](coverage.md#验证证据)。
