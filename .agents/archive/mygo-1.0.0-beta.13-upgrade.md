# MyGo v0.10.0 → v1.0.0-beta.13 升级迁移计划

**已实施并归档。** 迁移提交为 `d2ffdd0`，当前依赖见 [go.mod](../../go.mod)。 本文记录以 `9f43f34c91bb9e23b905247153c0d117c6a3c3ce` 为基线，从 [v0.10.0][old] 迁到 [v1.0.0-beta.13][target] 的调研和原始方案。下文的代码现状、预检结果和命令均针对迁移前的基线。当前窗口和历史路由见[架构](../../docs/architecture.md#撤销路由)，环境和复核要求见[开发说明](../../docs/development.md#原生界面复核)。

**建议在独立分支直接迁到 beta.13，主线保留 v0.10.0，直至完整工作流通过。** v0.11.1 能原样编译，可用来定位回归。它仍使用逐帧构建的 UI，先发布这个中间版本也省不掉 1.0 的状态迁移。项目通过 `go.mod` 同时锁定运行库和 CLI，预检时 Go 的 `@latest` 解析为 v0.11.1，必须显式指定 beta 标签。

最容易漏掉的是**编译通过却停止刷新的界面**。例如 `internal/pages/workspace.go` 现在靠每次 `View` 重新判断有无会话、当前页和撤销目标。1.0 的视图函数通常只在挂载时运行一次。若沿用这段分支逻辑，从空窗口打开 ROM 后，即使调用 `Invalidate()`，窗口仍可能只显示空白页。[旧视图模型][old] · [新视图模型][new] · [窗口更新实现][update]

## 版本之间发生了什么

以下按实际发布顺序选取与编辑器有关的变化。区间内有两个 0.11 版本和十二个 1.0 beta。上游在发布前取消了 beta.3，改动并入 [beta.4][b4]。

| 发布                                     | 上游变化                                                                                                                                                                                                             | 对本项目的意义                                                                                                                                |
| ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| [v0.11.0][r110]、[v0.11.1][r111]         | 改进节点与弹层身份、macOS 长段落换行。表格支持冻结列和列虚拟化，失焦选中行转灰，读过状态再设 `Key` 会被报告。新增命令面板、从网页向 Go 传输数据的类型化流和 IPC 中间件。补丁版修复 Markdown 表格、编辑器缩进检测等。 | 检查失焦行的文字对比度和弹层焦点。WebView、插件及命令面板无须随本次迁移接入。                                                                 |
| [beta.1][b1]、[beta.2][b2]               | [原生 UI 改成常驻控件树和信号][first]，样式移到 `style` 包，Linux 换用 GTK 4 并加入 Vulkan。beta.2 [修正新建项目时的版本选择][init]。                                                                                | 主要断点在 beta.1。控件构造、输入、生命周期、列表、绘制、开发工具都要复核。                                                                   |
| [beta.4][b4]、[beta.5][b5]、[beta.6][b6] | 修复 Linux/NVIDIA 启动、尺寸订阅、横向滚动、菜单缩放、卸载后仍运行的动态内容和 Diff 绑定，修正组合框回车选择，改进迁移工具。                                                                                         | 在目标版上试迁，覆盖反复切页、关闭弹层和切换比较条目。                                                                                        |
| [beta.7][b7]、[beta.8][b8]               | 新增 `ZStack` 和响应式网格。修复动态子树焦点、弹窗拒绝关闭、`FocusBind` 重绑，恢复列表 `KeepOffset`。                                                                                                                | 验证筛选、插入和重排后的选择与滚动位置，以及取消审核后的焦点。                                                                                |
| [beta.9][b9]、[beta.10][b10]             | 修复侧栏快捷键、滚轮、Tester 环境隔离、文本区滚动条与 Diff 主题，优化长候选列表过滤。Windows 支持精确触控板滚动。                                                                                                    | 复核长列表、正文滚动和深浅色导入审核。上游性能数字不能推算本应用的收益。                                                                      |
| [beta.11][b11]                           | 表格支持键入编辑、滚动区支持跟随末尾，新增 `KeyboardASCII` 和 macOS `.pkg`。macOS、Linux 按需加载 WebKit。                                                                                                           | 保留数值格的确认、取消和校验规则。表格内建编辑、日志跟随、安装包格式可以单独评估。                                                            |
| [beta.12][b12]、[beta.13][b13]           | 增加动态子树重建计数，修复重建时文本选区与撤销、列表滚动、只读组合框选择和控件禁用时的按压处理。新增可折叠分栏、搜索高亮、显示缩放读取、编辑器组字状态与 Diff 横向滚动查询。                                         | 用 `Tester.Remakes()` 检查输入时是否反复重建详情。`Split.Collapsed` 会隐藏整个面板，不能直接代替项目保留图标的 48 宽导航轨。[分栏语义][split] |

## 隔离预检

在 macOS arm64、Go 1.27.3 上，从同一应用提交分别导出两份干净快照。没有修改主工作区依赖和生成件。

| 目标                     | 实际结果                                                                                                                                                                                                                                                     |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [v0.11.1][middle]        | `go get` 和 `go mod tidy` 后，`go.mod` 只改变 MyGo 版本。`just i18n`、`go build ./...`、`just vet` 通过，`catalog_gen.go` 与基线逐字节一致。                                                                                                                 |
| [beta.13][target]        | `go.mod` 同时把间接依赖 `golang.org/x/sys` 从 v0.48.0 升到 v0.50.0，Go、`purego`、`x/text` 版本不变。`just i18n` 检查了 en、zh-Hans 的 2,576 条消息，生成的访问函数改用 `i18n.Say`。图标包和图标生成工具可编译。                                             |
| beta.13 应用构建         | 直接 `go build ./...` 首先报 `ui.Handle`、`ui.Color` 未定义。在快照里运行 `migrate-ui -write` 后仍然失败，`internal/components` 还留有 `ui.Handle`、`.Bind`、传给 `TextInput` 的 `*string` 和按两个返回值读取的 `c.Size()`。依赖该包的上层页面尚未完整编译。 |
| beta.13 可独立验证的部分 | `just test-core` 及 `go test ./internal/editor/... ./internal/locales/... ./rom ./gba` 通过，使用默认合成样本，部分结果来自 Go 测试缓存。未验证整应用 `just check`、原生窗口、安装包、其他平台、真实 ROM 或游戏内行为。                                      |

[目标版迁移工具][cli]的预览与试写合计涉及 **129 个文件、1,209 条人工复核提示**。提示按工具输出计数，同类问题会重复，工具也会漏报。

| 路径                       | 将改写的文件 |  提示 | 优先看的位置                                                                       |
| -------------------------- | -----------: | ----: | ---------------------------------------------------------------------------------- |
| `internal/app`             |            3 |     3 | `window.go`、`hex_editor.go` 的刷新路径                                            |
| `internal/components`      |           22 |   161 | `actions.go`、`form.go`、`number_cells.go`、`mapview/`                             |
| `internal/pages`           |          103 | 1,040 | `navigation.go` 45 条、`animations/page.go` 40 条、`records/table_layout.go` 36 条 |
| `tools/ui-probe`           |            1 |     5 | 缩放、像素坐标、输入框                                                             |
| `cmd`、`tools/iconify-gen` |            0 |     0 | 无自动改写                                                                         |

`internal` 中有 338 条 `if`、50 条循环和 8 条 `switch` 提示。逐处判断条件在挂载后会不会变化，常量和固定字段定义仍可用普通 Go 控制流。另有 **9 处** `Window.Invalidate()` 分布在 `internal/app` 的 `app.go`、`menus.go`、`window.go`、`hex_editor.go`，工具只标出 3 处。试写也保留了 `Workspace.View` 里的历史清空和焦点结算。清完 TODO 后仍须复核这些路径。[自动改写范围][migrate] · [容易静默失效的调用][silent]

## 迁移设计

### 谁持有状态，谁通知界面

`rom.Document` 和 `game.Session` 继续负责数据、修订和写入。`internal/editor/state.go` 保留普通 Go 状态、历史路由与通知入口。信号是让界面知道某个值发生了变化的容器，放在 `internal/pages` 和 `internal/components`。窗口共用文档事实，各自持有焦点、筛选、收起状态和当前操作目标。页面继续按资源身份保存未提交输入、原始值和审核计划，切页卸载控件时保留这些数据。[架构约束](../../docs/architecture.md#约束) · [信号与观察回调][signals]

```mermaid
flowchart TD
    A[控件事件或原生菜单] --> B[UI 线程执行操作]
    C[后台 I/O] --> D[Window.Update]
    D --> E{窗口和来源仍有效}
    E -->|是| B
    E -->|否| F[丢弃过期结果]
    B --> G[更新编辑状态并完成会话刷新]
    G --> H[Changed 发布文档展示值]
    H --> I[主窗口与工具窗口各自更新绑定]
    B --> J[更新本页选择或草稿信号]
    J --> K[局部属性或对应子树更新]
    I --> L[各窗口重新计算菜单可用性]
    J --> L
```

1. **文档变化。** 复用 `editor.State.Changed`，参照 `internal/app/hex_editor.go` 的 `hexWindowState`，把会话身份、文档修订与脏状态、忙碌、外部变化、错误、历史代次分发给相关窗口。相同会话指针下内容也会变化，单独设置同一个指针不会唤醒绑定。错误展示仍从结构化错误生成。主窗口最小化时，十六进制窗口也必须收到更新。
2. **通知时机。** `State.Edit` 内已经通知，但 `internal/pages/records/chapters/map_editor.go`、`internal/pages/texteditor/files.go` 等在它返回后还会清理草稿并执行 `HistoryEpoch++`。把这些直接递增收回到能通知的编辑状态操作中，确保最后一次发布包含操作完成后的值。会话切换时完成页面重置后再呈现新会话。保留原有历史代次含义，不能让每次普通键入都重置编辑器。
3. **界面变化。** 筛选、选择、当前页和缩放分别更新自己的信号。文本、样式、禁用条件在绑定中读取，派生值用 `ui.NewMemo`。`ui.Show` 切换显隐，`ui.For` 处理短集合，`ui.DynamicOn` 只在会话、页面或记录身份改变时换对应子树。避免用全局修订号重建整个窗口，否则一次编辑就可能打断输入和滚动。[动态结构][flow]
4. **异步与副作用。** 继续在 `Window.Update` 中核对窗口归属、文档、修订及适用布局再回传。页面任务额外核对请求代次。`ui.Watch` 的计算部分只读，执行部分可以更新信号，首次挂载也会执行。实际 ROM 写入、保存和导入确认只由明确操作触发。取消定时器、订阅和页面任务用 `ui.OnCleanup`。绘制回调和 `ui.Effect` 不写信号。[回传][update] · [生命周期][signals]

### 需要人工决定的 API

| 现有写法                                       | 目标写法与约束                                                                                                                                                                                                                                                                                                                                           |
| ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ui.View(func(c *ui.Context))`、`c.Services()` | 入口改为 `func()`，在所属窗口通过 `ui.Current()` 取得上下文。日志复制改用 `c.WriteClipboard`。后台线程不调用 `ui.Current()`。[窗口上下文][context]                                                                                                                                                                                                       |
| 链式样式、`ui.Grid`、`ui.Scroll`               | 使用 `style` 包和 `.Style(...)`，依项目约定使用包名，检查工具生成的 `s` 别名。网格改为带列轨道的 `ui.Box`，滚动用 `ui.ScrollView` 或 `style.Overflow`，持久滚动状态用 `ui.NewScrollState()` 和 `TrackScroll`。输入框的 `OnTextKey`、`ReadOnly` 等专用方法先于返回普通元素的 `Style`、`Label`。[样式迁移][migrate] · [方法顺序][methods] · [滚动][scroll] |
| `&draft.text`、`.Changed()`、`.Clicked()`      | 输入绑定 `*ui.Signal[T]`，使用 `OnChange`、`OnSubmit`、`OnClick`。`OnChange` 只响应用户操作，程序回填不会触发它。加载、撤销、重读均要显式同步显示值。程序设置文本会清除组字和重做历史，禁止无条件回写。[变更回调][change] · [文本输入][text]                                                                                                             |
| `ui.Handle`、`.Bind`、`ui.Local`、`ui.Modal`   | 已挂载元素通过 `.Ref(&el)` 引用，卸载后释放引用。需要等待目标出现时用 `FocusBind` 绑定窗口自己的信号，零值表示无目标。弹层用 `ui.Dialog` 或 `ui.Popover` 加打开信号。保留取消、拒绝关闭与恢复发起字段的路径。[焦点][focus] · [弹层][dialog]                                                                                                              |
| `ui.ListState`、`ui.Selection`、行号选择       | `List`、`Table` 接收数据、唯一键和行或单元格构造函数。`Select` 绑定主选键，`SelectMany` 绑定 `ui.Set`。合法 ID 可为 0，空选用不匹配任何行的键。行内容改变可能重建该行，未确认输入保存在行外。读取索引和选中状态放在绑定中。[列表][list] · [表格][table]                                                                                                  |
| `Dragged`、`PointerPosition`、`DrawOver`       | 用 `OnPointer` 处理按下、移动、释放、取消。绘制中用 `Peek` 读取当前值，处理器或读取相关信号的 `Effect` 调用 `Repaint`。`Painter.Stroke` 换为 `Border` 时线宽和圆角顺序互换。[指针事件][pointer] · [绘制][paint]                                                                                                                                          |

## 实施顺序

### 1. 固定对照并试写

在干净的升级工作树记录 `git status --short`，用 v0.10.0 跑 `just check`，留存下文关键交互的对照结果。该命令含自动修复。先在旧版收拢历史代次通知，核对 `internal/editor` 的工作流，独立审阅后再切依赖。以下 Nushell 命令使用项目开发环境，预览限定源码目录，避开只读子模块。

```nu
with-env { GOTOOLCHAIN: local } {
    go get github.com/egoist/mygo@v1.0.0-beta.13
    go mod tidy
    go list -m github.com/egoist/mygo golang.org/x/sys
    for dir in [internal cmd tools/ui-probe tools/iconify-gen] {
        go tool mygo migrate-ui $dir
    }
}
git diff -- go.mod go.sum
```

复核范围后在同一工作树试写。把生成件与手工修改分开审阅，生成件只通过生成器更新。

```nu
with-env { GOTOOLCHAIN: local } {
    go tool mygo migrate-ui -write internal
    go tool mygo migrate-ui -write tools/ui-probe
}
just i18n
git diff --stat
rg -n 'TODO\(mygo 1\.0\)|\.Invalidate\(|c\.After\(|HistoryEpoch\+\+' internal tools/ui-probe
```

### 2. 先打通共享控件和第一条编辑流程

- 从 `internal/components/chrome.go`、`actions.go`、`form.go` 开始，迁完 `internal/components/...`。用 `SetThemes(light, dark)` 安装两套应用主题，保留 `internal/app/appearance.go` 的外观偏好。`SetTheme` 固定单套主题后会停止跟随系统。混色先取得具体颜色。[主题实现][theme] · [颜色注意事项][silent]
- 迁移 `NumberCells`、`TextDraft`、`DocumentField`、`TextChoice`、`DraftReview`。把原来逐帧调用的失焦提交改为焦点事件。区分程序回填、用户确认和 Esc 取消，保留非法输入和待恢复的焦点。迁移 `tools/ui-probe`，单独编译控件和原型，先用合成图块、长文本及输入框复核。
- 先迁 `internal/pages/texteditor`。该包可直接使用共享组件和领域数据，在工作区其余页面编译前独立验证。按文本 ID 保留草稿和原文，编辑后令旧预览失效。`files.go` 按导入对象、条目和前后正文复用 `DiffState`，宽度变化后若修改 `Layout` 字段，调用 `Refresh()`。写入继续使用原 `filePlan`，审核过期时禁止应用。[编辑器刷新][diff]
- 检查 `texteditor/page.go` 等页面的 `Reset`。当前 `*p = *New(...)` 会替换整份页面数据。若控件仍挂载，它们可能继续订阅旧信号。切换会话时按会话身份重新挂载页面，同一会话内重读数据时保留仍被订阅的信号，只更新其值。
- 以 `go build ./internal/components/... ./tools/ui-probe ./internal/pages/texteditor` 通过为第一步。用临时 Tester 装配文本页，走完搜索、输入、预览、应用、切条目和过期拒绝，核对文档修订与未提交正文。移除临时入口。

### 3. 改造工作区与窗口之间的状态传递

`internal/pages/workspace.go` 直接组合各页，整应用要等第 4 步迁完所有页面才能联编。本步先定好窗口与页面之间传递的数据和事件，在升级分支内分批审阅。

- **导航与布局。** `navigation.go`、`history.go`、`zoom.go` 用 `c.Size().Get()`、标题栏尺寸和页面选择驱动布局。记录导航历史改由选择变化触发，去掉 `syncNavigation` 的 `c.After(0)` 补帧。保留前进、后退、面包屑、窄窗图标轨与展开宽度。`SetZoom` 控制内容缩放，`Scale()` 读取屏幕倍率，地图坐标只再换算自身倍率。[缩放实现][zoom]
- **撤销与菜单。** 把 `Workspace.View` 和 `HexEditor.View` 每帧清空再声明的历史目标，改为按窗口跟踪 `Focused()`／`FocusWithin()`、草稿可用性和卸载。`FocusTakesText()` 是即时查询，单独读取它无法订阅焦点变化。保留外层 `TextDraft` 优先、即时提交字段通过 `OnTextKey` 路由到文档、空或过期地图草稿仍占有目标的规则。菜单和快捷键共用 `State.History()`，命令执行时重查，菜单仍经 `Window.Update` 延后更新。[当前规则](../../docs/architecture.md#撤销路由) · [焦点订阅][hooks] · [即时查询][takes] · [快捷键优先级][keys]
- **窗口联动。** 逐一处理主窗口、十六进制、诊断、日志四个入口及 9 处 `Invalidate`。覆盖打开、重载、保存、外部变更、字节跳转、播放状态与语言变化。诊断窗口保留扫描快照和显式重扫，日志窗口保留独立筛选。多个 ROM 窗口之间不共享控件引用和未提交输入。
- **语言与开发重启。** 提交 `internal/locales/catalog_gen.go`。组合文案放在绑定内，避免切换语言重建整棵树。保留 `internal/app/app.go` 的菜单和标题更新。1.0 开发重启保留窗口位置，视图重新创建。继续让 `internal/appstate/session.go` 只恢复 ROM 路径，复测后更新[开发说明](../../docs/development.md#开发启动)中 v0.10.0 的描述。[语言切换][lang] · [开发重启][dev]

### 4. 按交互类型迁完页面

| 批次               | 迁移重点与完成条件                                                                                                                                                                                                                                                                                                                                                        |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 记录与多选         | `records` 依赖 `records/chapters`，先完成章节子包。`records/page.go`、`batch.go` 以记录 ID 关联主选项与多选集合。查询改变后按原规则重置多选，列表为空时清空详情。检查人物、职业、道具、章节的字段编辑、批量预览和表搬迁作用于正确的记录和来源。                                                                                                                           |
| 脚本与关联表       | 迁移 `eventeditor`、`quotes`、`supports`、`shops`、`arenas`。脚本以指令 ID、重复属性以原表行和字段区分。增删重排后详情、非法输入和选择仍属于原记录。                                                                                                                                                                                                                      |
| 图像与手势         | `components/mapview`、`records/chapters`、`worldmaps`、`portraits` 迁移点选、平移、笔画及坐标拖动。一次真实释放只提交一次草稿操作，取消、禁用和卸载都丢弃未完成手势。画布刷新不触发领域写入。                                                                                                                                                                             |
| 后台任务与定时更新 | `patches/page.go` 把 `View` 内的 `refresh()` 改为跟踪会话和修订的受控加载。旧请求完成时若来源已变，丢弃旧结果并确保最新请求能启动。`animations/page.go`、`sound/player.go`、`logviewer/page.go` 把 `c.After(d)` 改为可取消的 `c.After(d, fn)`，按原有 120、60、250 ms 节奏按需续订，暂停或卸载后停止。`hexeditor`、`diagnostic` 验证重载和跳回领域页。[计时器实现][timer] |

各子包分别编译通过后，执行 `go build ./...` 联编主窗口、工具窗口与原型，再运行 `just vet`。逐项解决迁移提示，核对无提示的调用，尤其是挂载时捕获的旧记录、旧计划和旧禁用条件。保留所有现有页面入口。

### 5. 验收、合入与回退

按[原生界面复核约定](../../docs/development.md#原生界面复核)使用合成样本和有界临时 Tester。查看 `Untracked()`、`OwnedWrites()`、`StaticEffects()` 和 `Remakes()`，逐项解释非预期读写与子树重建，检查操作后的真实目标和值。输入法、系统菜单和窗口行为在 macOS 原生窗口复核。开发重启隔离缓存，真实 ROM 只用临时副本。[新版 vet 检查范围][vet] · [Tester 诊断][tester]

| 操作                                                                                          | 合入前应观察到的结果                                                                                               |
| --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| 空窗打开 ROM，搜索人物，切到脚本插入、移动、删除至空表，再前进后退                            | 当前页、面包屑、选中 ID 和详情一致。输入一个字符不会重建整个工作区，空表无越界。                                   |
| 数值格双击或 F2，替换、取消、失焦，随后在台词中用中文输入法组字，再用菜单和键盘撤销           | 数值只提交一次。Esc 保留原值，组字不被回填打断，文本、即时字段、地图草稿各走自己的历史，空或过期草稿不会撤销 ROM。 |
| 打开两个 ROM 和其中一个的十六进制窗口，交替编辑、保存、重载，在后台任务中切换来源或关闭工具窗 | 相关窗口同步脏状态、忙碌和撤销能力，焦点与草稿各自独立。换会话后旧草稿失效，迟到结果不能更新另一文档。             |
| 文本导入切条目、缩窄窗口、切换语言与主题，再使审核过期                                        | 比较内容和布局正确，输入与选择保留，过期计划不能写入，失败后文档字节和历史不变。                                   |
| 在不同界面及地图倍率下画一笔、取消一笔，拖动头像定位，反复切换播放页与日志窗口                | 命中正确，只有完成的笔画进入草稿历史。暂停、切页和关窗后无重复订阅，重新打开能恢复更新。                           |
| macOS 系统菜单、缩放、窄窗导航、读屏状态及双窗口开发重启                                      | 菜单跟随焦点窗口，标题栏不遮挡控件，状态变化无重复播报，显式路径优先。重启不把未保存草稿写回文件。                 |

移除临时入口，核对 `go mod tidy`、`just i18n` 可重复执行。运行 `just check` 和 `git diff --check`，复核自动修复的差异。`just check` 已含 MyGo vet、默认测试、普通与 `CGO_ENABLED=0` 构建。另跑 `just build` 并在 macOS 上打开产物，目标 CLI 打包的应用最低支持 macOS 13。若改到 `rom.Document` 历史或 race 覆盖包的并发，按 [AGENTS](../../AGENTS.md#命令与验证) 追加 `just test-race`。[打包要求][mac]

Linux 的 `devenv.nix` 目前提供 GTK 3。迁移时同步调整动态库搜索路径和 GSettings schema 至 GTK 4.14 或更新版本，在 Linux 图形会话复核启动、文件选择器、输入与渲染。纯原生窗口运行时无需 WebKitGTK 6.0，Linux 安装包默认仍会声明该依赖，打包时单独核对 `linux.webview`。缺少 Linux 实机结果时单列未验证范围。[Linux 加载条件][linux] · [打包依赖][dist]

合入前同步 `docs/architecture.md` 的历史与线程说明、`docs/development.md`、`AGENTS.md` 及仓库中的 MyGo 维护指引，避免继续采用 0.x 的元素寿命与 `Handle` 规则。若发现错写记录、撤销目标错误、丢失草稿或过期计划仍可提交，停止合入，用相同输入对照 v0.10.0，必要时增加 v0.11.1 定位。合入后需回退时，整体撤回依赖、生成件、UI 和环境改动，恢复到升级前可构建的提交并重跑检查。新增控件和打包选项另行提交。完成或替代后按[文档生命周期](../../AGENTS.md#文档维护)撤下本提案入口。

[old]: https://github.com/egoist/mygo/blob/ebde9399baf2734b3361856a53f4036859973d1d/ui/doc.go
[middle]: https://github.com/egoist/mygo/blob/a6b1443931c10e6308c5fec726ec9544ee54bba5/go.mod
[target]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/go.mod
[r110]: https://github.com/egoist/mygo/releases/tag/v0.11.0
[r111]: https://github.com/egoist/mygo/releases/tag/v0.11.1
[b1]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.1
[b2]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.2
[b4]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.4
[b5]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.5
[b6]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.6
[b7]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.7
[b8]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.8
[b9]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.9
[b10]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.10
[b11]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.11
[b12]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.12
[b13]: https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.13
[first]: https://github.com/egoist/mygo/blob/33c5893ec71bc46c39bd8dee411b7673e59b2ddc/ui/doc.go
[init]: https://github.com/egoist/mygo/blob/5a4a5d184b8baa1fe4917e4c28d6000d839cf873/cmd/mygo/init.go#L177-L190
[new]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/doc.go
[update]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/content.go#L160-L201
[cli]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/cmd/mygo/migrate_ui.go
[migrate]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L200-L308
[silent]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L30-L199
[signals]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/reactive.go#L105-L207
[flow]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/views.md#L269-L399
[context]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L482-L551
[methods]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L752-L776
[scroll]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L868-L882
[change]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/onchange.go
[text]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/text-input.md#L179-L235
[focus]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/focus.go#L194-L242
[dialog]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L611-L665
[list]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/list.md#L21-L111
[table]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/table.md#L175-L212
[pointer]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/input.md#L45-L65
[paint]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L916-L944
[theme]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/engine.go#L1429-L1470
[zoom]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/zoom.go#L34-L83
[hooks]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/hooks.go#L310-L335
[takes]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/focus.go#L537-L565
[keys]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/input.md#L238-L280
[lang]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/i18n.md#L160-L205
[dev]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/views.md#L527-L533
[diff]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L1044-L1057
[timer]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/ui/services.go#L10-L16
[split]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/split.md#L72-L85
[vet]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/migration.md#L309-L363
[tester]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/ui/testing.md#L174-L213
[mac]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/distribution.md#L438-L439
[linux]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/architecture.md#L396-L407
[dist]: https://github.com/egoist/mygo/blob/fbcf77d06fc99d7571974b5dc8e1c98bbdc32995/docs/distribution.md#L766-L816
