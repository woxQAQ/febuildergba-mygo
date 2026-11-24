# MyGo v0.8.3 → v0.10.0 升级计划

> 已实施并归档（2026-11-24），下文保留实施前的评估与提案。当前依赖见 [go.mod](../../go.mod)，桌面交互见[界面设计](../../docs/DESIGN.md)，开发重启的实测限制见[开发说明](../../docs/development.md#开发启动)。
>
> 合成 FE8U 样本的临时 Tester 覆盖了脚本结构操作及空表、路径数值格、日志查询替换、状态播报、窄窗导航与引用取消、台词输入和过期导入审核。在 macOS 原生窗口复核了鼠须管组字与菜单撤销、地图与文档历史，以及双 ROM 热重启。人物页的滚动位置在同序重启时回到顶部，修正了提案对自动恢复的预期。macOS 无障碍树可读到状态项，实际 VoiceOver 语音未复核。

提案，2026-11-24。应用基线为 `6a9d126971d87dc560f7a6e42e60ec1125feb435`，MyGo 基线为 `5add3817c74bb7505d0b473bc5fb28abe2201b99`，目标为 `ebde9399baf2734b3361856a53f4036859973d1d`。开始下一次桌面依赖更新时执行第一步，第二步的交互改进可以逐项合入。[基线 go.mod](https://github.com/egoist/mygo/blob/5add3817c74bb7505d0b473bc5fb28abe2201b99/go.mod) · [目标 go.mod](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/go.mod)

建议直接升级。编辑器已经使用新版支持的 `ui.Handle`、`ui.TextArea` 和 `editor.DiffView`。版本跨度包含 v0.9.0、v0.9.1、v0.9.2 和 v0.10.0。v0.9.0 移除了 SQLite 插件的旧动态库配置，项目没有引用该插件。v0.9.1 的更新地址与 MIME 校验、v0.9.2 的单实例锁与公证变化在当前 `mygo.json` 和启动入口均无对应配置。Go 仍要求 1.27.3。[v0.9.0](https://github.com/egoist/mygo/releases/tag/v0.9.0) · [v0.9.1](https://github.com/egoist/mygo/releases/tag/v0.9.1) · [v0.9.2](https://github.com/egoist/mygo/releases/tag/v0.9.2) · [v0.10.0](https://github.com/egoist/mygo/releases/tag/v0.10.0)

## 现有工作流获得什么

**键盘导航与焦点恢复**　自 v0.9.0 起，键盘或程序改变焦点时，祖先滚动容器会滚动到刚好露出控件。文本引用选择任务取消后，发起字段更容易找回。章节标签还会因窗口宽度或语言变化而移动，`internal/pages/chapters/navigation.go` 的 `ScrollIntoView()` 仍有用途。只有复现了焦点恢复导致的位置跳动，才在具体 `ui.Element.Focus` 处评估 `FocusOptions{PreventScroll: true}`。`Handle.Focus(c)` 接收的是窗口上下文。[焦点行为](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/input.md#the-keyboard-focus) · [Handle 实现](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/ref.go)

**台词编辑和文件导入审核**　`internal/pages/texteditor/page.go` 的多行输入会将剪贴板中的单个 `\r` 转为换行，三击能选中整个自动折行的段落。`internal/pages/texteditor/files.go` 的只读 `DiffView` 会标出末尾换行的增删。显示中的新旧缓冲区合计超过 10,000 行或 1 MiB 时，首次完整比较可转入后台。阈值按选中的单条记录计算。计数与应用继续取自 `fileRows` 和 `filePlan`，比较期间暂空的 `Hunks()` 不参与写入判断。[粘贴测试](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/paste_test.go) · [段落选择](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/textselection_test.go) · [Diff 语义](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/diff-viewer.md) · [后台比较条件](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/editor/diffmodel.go)

**开发热重启**　`just dev` 可自动恢复滚动位置等控件状态。上游按可执行文件名和本次窗口创建序号读回，应用的 `internal/app/dev_session.go` 则对已打开的 ROM 路径排序去重，并优先采用显式路径。两者共存即可。创建顺序改变时，滚动位置可能来自上次的另一个窗口。ROM、草稿、历史和审核计划继续随对应文档建立。[控件恢复实现](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/devstate.go) · [KeepState 的序列化范围](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/restore.go)

v0.10.0 也修正了**外层面板附着于控件、内层列表独立滚动**时弹层越出窗口的问题。`internal/components/textreference.go` 使用标准 `ui.Combobox`，其弹层自身已经滚动，v0.8.3 就有相应限高逻辑。当前更有价值的是在低窗口、高缩放下复核选择与取消。上游报告的布局和绘制提速来自其基准，编辑器尚无前后对照数据。[旧版布局](https://github.com/egoist/mygo/blob/5add3817c74bb7505d0b473bc5fb28abe2201b99/ui/layout.go) · [新版弹层用例](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/attach_room_test.go) · [标准 Combobox](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/combobox.go)

## 第一步　升级依赖，复核桌面流程

1. 从届时的应用提交建立干净工作树。先检查 `git status --short` 及相对本提案基线的差异，尤其是翻译目录、十六进制工具窗口和脚本编辑页。`just check` 含自动修复。
2. 使用项目 Nix 环境中的 Go。`go.mod` 的 `tool` 指令让 MyGo CLI 与运行库一起升级。以下 Nushell 命令在升级工作树中执行。

   ```nu
   with-env { GOTOOLCHAIN: local } {
       go get github.com/egoist/mygo@v0.10.0
       go mod tidy
       go list -m github.com/egoist/mygo
       go mod why -m go.digitalxero.dev/rpm
       go tool mygo migrate-ui internal
       go tool mygo migrate-ui cmd
   }
   just generate
   git diff --stat
   just check
   git diff --check
   ```

   基线的预期差异只有 `go.mod` 与 `go.sum`。新增七个间接模块，`go mod why -m` 均可追溯至 CLI 的 RPM 打包支持，另一个直接依赖 `golang.org/x/text` 和 Go 版本均沿用基线。两次迁移预览均为空，翻译生成件和升级前一致。若届时预览列出文件，逐个检查控件的绑定和键，再决定改写范围。[CLI 打包入口](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/cmd/mygo/rpm.go) · [上游迁移说明](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/migration.md)

3. 在 macOS 用合成输入做一次有界复核。临时 Tester 可观察控件选择、文本值和历史。系统输入法、原生菜单和开发热重启使用原生窗口，开发重启复核使用隔离缓存。[项目复核约定](../../docs/development.md#原生界面复核)

   | 操作                                                                               | 验收观察                                                                                                                       |
   | ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
   | 缩窄窗口并放大界面，用键盘切到屏幕外的章节标签，在靠近边缘的引用框浏览长列表后取消 | 选中标签可见，候选可滚动到末尾，取消回到发起字段，原引用和未应用草稿保留。                                                     |
   | 在台词正文粘贴 `A\rB`，再用中文输入法组字、确认、撤销                              | 粘贴得到两行。组合期间的按键由输入法处理，确认后文本撤销只修改输入内容。记录字段与地图草稿分别用原有历史归属验证一次菜单撤销。 |
   | 导入含末尾换行差异的文本，切换审核条目，再令原计划过期                             | 宽窗并排与窄窗合并均显示当前条目的差异。切换或比较完成不会替换原计划，过期后“应用”禁用。                                       |
   | 用两份 ROM 临时副本验证开发重启，再以显式路径反序启动                              | 路径按原约定恢复，显式参数优先。用同一创建顺序观察滚动恢复，反序时分别核对文档身份与磁盘内容，未保存编辑不写入 ROM。           |

4. 单独审阅依赖变更、复核结果和 `just check` 输出后合入。若目标版出现会写错记录、错用历史或错认文档的回归，用相同输入在 v0.8.3 对照，将修正与依赖升级一起验证。将第一步作为独立提交，必要时可整体撤回。第二步若已合入，先撤回依赖新 API 的改动。

## 第二步　按收益采用桌面 API

以下三项均只依赖第一步，可以独立实现和验证。

### 1 · 事件脚本指令表

`internal/pages/eventeditor/page.go` 的 `structuralChanged` 在增删或移动后重置 `ui.ListState{}`。`table.go` 已用 `rows[index].ID` 给行标识身份。为同一份脚本保留列表状态，确保 `list.Selected` 已绑定 `&draft.selected` 后调用 `list.Choose(selected)`，再调用 `ScrollIntoView(selected)`。`Choose` 只更新选择并清除旧行键，初次未绑定时无效。保留原来的预览失效与按指令 ID 清理输入，表构建后读 `rows[draft.selected]` 前处理空选择。[Choose 实现](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/list.go#L407-L421)

验收时，从空脚本创建首条指令，在长表中段同索引插入、复制、移位及删除。逐步比对高亮行 ID 与右侧详情，确认选中行可见、旁行非法输入仍属原 ID，操作只修改草稿。

### 2 · 全选后替换

`internal/pages/log_viewer.go` 的 Cmd+F 当前仅调用 `viewer.search.Focus(c)`，改为 `SelectAll(c)`，便于重输已有查询。`internal/components/number_cells.go` 进入编辑时手动聚焦并按 rune 数设置选区，可在现有 `edit.fresh` 分支用同一 API 取代这两行。保留 `fresh` 对失焦提交的保护。[Handle.SelectAll](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/ref.go#L57-L68)

验收时，搜索框已有焦点时再按 Cmd+F，输入中文能替换整个旧查询。FE8 路径数值格通过 F2 和双击进入后，首个字符替换原值，后续字符追加，Esc 恢复原值且草稿不产生提交。

### 3 · 读屏状态播报

`internal/components/chrome.go` 的 `StatusBar` 已计算就绪、未保存和忙碌文字。只给该 `ui.Text` 稳定的键及 `ui.RoleStatus`，让读屏器按变化播报。底栏同时有定位表单和运行按钮，应保持各自语义。[播报规则](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/accessibility.md#landmarks-live-regions-and-rules) · [上游 Tester 用例](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/tester_live_test.go)

验收时，临时 Tester 启用 `UseScreenReader()`，首次显示无播报，状态变化后 `Announcements()` 只出现一次新文字，额外空帧无重复。用 VoiceOver 核对实际播报及焦点。

每项完成后移除临时 UI 代码，执行 `just check` 与 `git diff --check`。实际用户交互有变化时维护对应的界面设计或使用说明。升级和选定的采用项完成后，按项目文档生命周期撤下活动入口。[验证与归档规则](../../AGENTS.md)

## 后续触发条件

现阶段产品先交付 macOS 桌面编辑。若开始做 Windows 原生安装包，主窗口、日志和十六进制窗口都通过 `WindowOptions.Content` 构建，可试 `mygo_nowebview` 去掉 WebView2 加载代码，届时再做 Windows 实机复核。手机或平板出现具体编辑任务时，再设计移动端交互和多指绘图。地图显示出现可测量的绘制瓶颈时，再评估实例化绘制 `shader.DrawInstances`。[Windows 构建标志](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/windows.md#no-webview) · [移动端能力](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/mobile/README.md) · [批量绘制](https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/docs/ui/shaders.md)

## 本次预检证据

在 macOS arm64、Go 1.27.3 上，从上述应用提交导出的独立快照切到目标版本。`just check` 完整通过，覆盖 lint、MyGo vet、翻译检查、默认测试与两种构建（常规及 `CGO_ENABLED=0`）。另以 `just test -count=1` 禁用测试缓存重跑全部默认测试，通过。自动修复后核对了全部跟踪的 Go 源码，内容与基线一致。`just generate` 的产物与基线逐字节一致，`just i18n-check` 检查了 en 和 zh-Hans 的 2,113 条消息。另用临时模块文件编译了包含调研时未提交改动的工作区，`go build ./...` 通过。默认测试使用项目合成样本。原生窗口、读屏器、真实 ROM、安装包和其他操作系统留待相应实施阶段复核。
