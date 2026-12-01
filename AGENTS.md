# 项目工作约定

供编码代理使用的仓库说明。本项目以 Go + MyGo 重建固定旧版基线的领域能力与对外工作流；[重建计划](docs/rebuild-plan.md)定义产品范围，[覆盖矩阵](docs/coverage.md)维护功能 ID、状态与缺口，领域细节按[文档索引](docs/README.md)进入。

## 项目概览

用 Go + MyGo 原生界面重建 Fire Emblem GBA ROM 编辑器，覆盖 FE8U、FE8J、FE7U、FE7J 和 FE6，首阶段面向 macOS。模块路径 `github.com/woxQAQ/febuildergba-mygo`，应用入口 `cmd/app/main.go`。

- 领域核心（`rom`、`romwrite`、`gba`、`game/...`）不依赖 MyGo；界面由 `internal/app` 组合 `internal/pages`，页面消费 `internal/components` 与 `internal/editor`。
- 旧版 C# 编辑器在 `FEBuilderGBA/` 子模块中，只读，仅用于核对行为与重新生成自带数据。
- 仓库没有 CI 工作流，检查在本地按本文执行。

## 环境与工具

工具链由 Nix + devenv 提供（`devenv.nix`、`devenv.yaml`、`devenv.lock`）。不要手工安装或升级 Go、golangci-lint、oxfmt、pnpm；工具缺失时更新 Nix 输入。Go 与 MyGo 版本要求查 `go.mod`（当前 Go 1.27.3、MyGo v0.10.0）。

```nu
devenv shell                 # 或首次 direnv allow，之后进入仓库自动加载
just --list                  # 浏览全部 recipe
```

`justfile` 统一设置 `GOTOOLCHAIN=local`。直接调用 Go 或语言服务器时同样设置该变量，不启用 Go 自动下载工具链。Linux 的 `LD_LIBRARY_PATH` 与 `XDG_DATA_DIRS` 由 `devenv.nix` 提供，供 MyGo 的 purego 后端加载 GTK 3；运行应用需要图形桌面会话。

## 常用命令

`justfile` 是命令、参数和包范围的唯一依据，下表只列常用入口。

| 目的             | 命令                                                |
| ---------------- | --------------------------------------------------- |
| 启动编辑器       | `just run /path/to/FE8U.gba`                        |
| 开发模式热重编译 | `just dev -lang zh-Hans`                            |
| 全量默认检查     | `just check`                                        |
| 全量测试         | `just test`                                         |
| 单包或单测试     | `GOTOOLCHAIN=local go test ./rom/... -run TestName` |
| 领域核心测试     | `just test-core`                                    |
| 数据竞争检查     | `just test-race`                                    |
| 真实 ROM 集成    | `just test-integration`                             |
| 格式化           | `just fmt`                                          |
| 静态检查         | `just lint`、`just vet`                             |
| 翻译生成与检查   | `just i18n`                                         |
| 图标生成         | `just icons`                                        |
| 打包             | `just build`                                        |
| 旧版来源索引     | `just inventory`                                    |

带参数的 recipe 把 `"$@"` 追加在固定包范围之前，因此 `just test ./rom` 仍会运行 `./...`；缩小范围时直接调用 `go test`。

`just lint` 含自动修复（`go fix` 与 `golangci-lint --fix`），`just fmt` 会格式化整个仓库；已有其他修改时改用包级 `golangci-lint fmt` 或 `oxfmt`，并复核 diff。

## 仓库布局

| 路径                                          | 内容                                                 |
| --------------------------------------------- | ---------------------------------------------------- |
| `cmd/app/`                                    | 进程入口，只负责启动                                 |
| `internal/app/`                               | 窗口、菜单、文件对话框、外部修改检测、模拟器启动     |
| `internal/pages/`、`internal/components/`     | 页面工作流与共享控件                                 |
| `internal/editor/`                            | 窗口编辑状态，仅 UI 线程修改                         |
| `internal/applog/`、`internal/appstate/`      | 应用日志、自有的原子状态文件                         |
| `internal/input/`、`internal/locales/`        | 纯数值与地址解析、翻译目录                           |
| `game/`                                       | 版本身份、会话装配与各领域编辑器                     |
| `rom/`、`romwrite/`、`gba/`、`ups/`、`fault/` | ROM 文档、写入规划、GBA 编解码、UPS 格式、错误模型   |
| `tools/`                                      | 补丁树转换、图标生成、旧版索引、原生控件原型         |
| `tests/integration/`                          | `integration` 构建标签下的真实 ROM 工作流            |
| `testdata/`、`internal/testutil/`             | 合成样本约定与构造器                                 |
| `game/patch/patches/`                         | 由旧版基线转换的数据树，随基线重新生成               |
| `FEBuilderGBA/`                               | 只读旧版子模块，不参与格式化与检查                   |
| `.rom/`                                       | 本机 ROM，gitignored，集成测试动态发现，只改临时副本 |

包与文件划分见[架构](docs/architecture.md#包内文件划分)。

## 开始修改

1. 核对工作区并保留已有修改。旧版 `FEBuilderGBA/` 子模块只读，格式化和批量修改排除它。
2. 按[文档索引](docs/README.md)选择受影响领域；涉及版本、布局、能力或资源写入时，先读[架构约束](docs/architecture.md#约束)。元数据定义按[接入触发条件](docs/metadata-design.md#何时实施与如何接入)提取，设计暂缓期间不预建通用框架。
3. 用当前实现、测试和运行证据核对描述性文档。实现偏离明确约束时处理差异，保留约束；历史报告只用于追溯。

## 实现边界

- **组织**：优先使用标准库和 MyGo，新增依赖须有具体需求。导入默认使用包名，仅在同名包冲突时使用别名；局部变量按含义命名，避免为遮蔽包名而改别名。文件按具体对象、操作或工作流命名，同包多对象时保留必要限定；同一流程及紧密相关的私有辅助实现放在一起，不按行数、声明种类或前缀拆合。
- **兼容**：内部包和未发布实现可重设计；已发布文件契约、社区格式及旧版对外工作流须明确兼容策略。
- **依赖**：领域核心独立于 MyGo，页面消费领域结果，不从显示名称或控件推断 ROM 规则。`app` 通过 `pages` 组合界面，组件保持向下依赖；具体边界及检查范围见[依赖方向](docs/architecture.md#依赖方向)。
- **新鲜度**：`editor.State` 只在 UI 线程修改，后台 I/O 经 `Window.Update` 回传；缓存和异步结果核对文档、修订及适用布局。
- **原子性**：一次操作的字节、指针和文件长度一起提交、一起撤销。预览持有不可变计划，失败或过期操作不留部分修改。
- **未知数据**：保留未解释字节和未选定的独立引用。形似指针或全为 `00`／`FF` 不足以证明空间可搬迁、可复用。未命中补丁本身不禁止编辑；本次地址、长度或布局无法确认时停止自动写入。手动布局与原始编辑仍校验边界并使用统一历史。
- **领域交互**：使用结构化表单或可视化编辑；已有专用编辑器的资源使用该入口，独立十六进制页留给未解释数据，不设统管领域页面的原始数据模式。字段、简短说明和常用操作直接呈现，必要诊断只读，无任务价值的诊断删除。缺少领域能力时保留缺口，字节跳转不算支持。
- **错误**：使用稳定 `fault.Code` 并保留原因链，调用方按错误码处理，不解析 `Error()` 文本。新增错误或转换语义前读[错误设计](docs/error-design.md)。

## 代码风格

- Go 格式由 `.golangci.yml` 的 formatter 统一：gofumpt、goimports、gci（`github.com/woxQAQ` 单独分组）、golines（80 列）；`just fmt` 另用 `structfmt` 拆分结构体字段。非 Go 文件用 `oxfmt`。
- `FEBuilderGBA/` 与 `game/patch/patches/` 不参与格式化或检查；`*_gen.go` 由生成器产出，不手工改写，也不纳入 `structfmt`。
- 生成文件随源码提交，不手工编辑：`internal/locales/catalog_gen.go`、`internal/components/icons/lucide_gen.go`、`pnpm-lock.yaml`。
- 界面文案只经 `internal/locales` 生成的类型化函数；动态字段 ID 由 `labels.go` 映射，错误码由 `components/errtext.go` 映射，不硬编码界面字符串。
- 导入方向由 `.golangci.yml` 的 depguard 检查，覆盖子包与测试文件；规则改动按[隔离验证](docs/development.md#依赖边界验证)确认允许通过、违规失败两种结果。
- `gosec` 诊断优先用匹配类型、范围校验或原生位字段编码消除；静态分析无法表达时才用附可核对依据的局部 `#nosec`。

## 命令与验证

命令、参数和包范围以根目录 `justfile` 为准，工具使用 Nix 提供的 PATH。直接调用 Go 或语言服务器时设置 `GOTOOLCHAIN=local`；工具不足通过 Nix 处理，不启用 Go 自动下载。环境故障和打包操作见[开发说明](docs/development.md)。按下表叠加适用的验证项：

| 改动                                               | 必要验证                                                                                     |
| -------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| 行为、算法、数据结构                               | 相关工作流测试及 `just check`                                                                |
| `rom.Document` 历史，或 race recipe 所覆盖包的并发 | 另运行 `just test-race`，以 recipe 实际包范围解释结果                                        |
| UI 线程或异步回传                                  | `just vet` 与[有界临时复核](docs/development.md#原生界面复核)；不以领域 race 结果代替        |
| 导入边界规则                                       | [隔离验证](docs/development.md#依赖边界验证)：允许依赖通过、违规导入失败，覆盖子包及测试文件 |
| 翻译 JSON                                          | `just i18n`；生成的 `catalog_gen.go` 一起提交，不手工修改                                    |
| 纯文档                                             | 检查 diff 与受影响引用，无需 UI、模拟器或 ROM 回归                                           |
| 纯布局、间距、样式                                 | 无需专门测试；需要交互复核时限定受影响流程                                                   |

- **测试设计**：调用实际领域操作，检查结果、未知字节保留、冲突和失败原子性；不逐函数写单测或复制实现作预期。编解码使用独立构造的固定数据和期望，不能只靠往返测试。组织与证据解释见[测试说明](tests/README.md)。
- **测试输入**：默认使用合成数据。真实 ROM 流程动态发现 `.rom/` 的输入及能力，只修改临时副本，不绑定文件名、指定原版组合或某份 ROM 的地址、文本、像素常量。应用通过用户选择的路径读取 ROM。
- **UI 复核**：项目规则优先于技能通用建议；`ui.NewTester` 仅用于有界临时复现，完成后移除代码，不新增永久 UI 或模拟器测试。领域和文档变更不默认启动 UI、游戏或模拟器。
- **结束验证**：所需检查通过且无未解决问题即停止。报告区分合成样本、真实 ROM 文件、临时 UI 和游戏内证据；说明跳过项与临时复核范围，未执行的检查不记为通过。

## 构建与发布

`just build` 调用 MyGo CLI，按 `mygo.json` 生成应用与安装包（名称 `FEBuilderGBA`，输出到 `build/`）。`just check-build` 同时验证默认构建与 `CGO_ENABLED=0` 构建，后者说明程序不依赖 CGO。macOS 本地构建尚未公证；平台与分发状态由[覆盖矩阵](docs/coverage.md)维护，附加参数按[开发说明](docs/development.md#打包)核对。

## 提交与 PR

- 仓库没有 CI 工作流，合并前须在本地通过上表要求的检查，并在说明中区分合成样本、真实 ROM、临时 UI 与游戏内证据。
- 提交信息使用小写英文描述一次变更，多为动词开头的陈述句，例如 `carry a song's samples when importing it from another image`；跨全仓库的机械修改用 `treewide:` 前缀。
- 一次提交只包含一个可解释的变更。不要提交 `.rom/`、`build/`、`node_modules/`、`.cache/`、日志或临时入口。

## 排错

| 现象                    | 处理                                                                    |
| ----------------------- | ----------------------------------------------------------------------- |
| `go: downloading go1.x` | 没有设置 `GOTOOLCHAIN=local`                                            |
| 缺少 `just` 等工具      | 未进入 `devenv shell`，或 Nix 输入未更新                                |
| Linux 启动缺少 GTK／GL  | 在 `devenv shell` 内运行，不手工设置库路径                              |
| 集成测试大量跳过        | `.rom/` 缺少对应版本 ROM；跳过不计为通过                                |
| 开发模式恢复上次 ROM    | 读取 `os.UserCacheDir()/febuildergba-mygo/dev-session.json`，只保存路径 |
| 日志排查                | `FEBUILDER_LOG_LEVEL`、`FEBUILDER_LOG_DIR`；默认写缓存目录下的 JSONL    |
| 需要干净启动            | 生产构建或 `MYGO_ENV=production` 不读写开发者会话                       |
| 预览其他语言            | `with-env { MYGO_LOCALE: "zh-Hans" } { just run }`                      |

ROM 输入最小 16 MiB（FE6 为 8 MiB），上限 32 MiB。

## 文档维护

- **归属**：按[更新路由](docs/README.md#更新哪份文档)维护有变化的信息。功能 ID、状态和剩余工作只写覆盖矩阵，保留稳定 ID、版本／补丁前提、旧版入口、外部格式与未支持范围；按矩阵图例选状态，完整来源归类前保留“盘点未完成”。同一变更不另写实现总结。
- **来源**：源码位置使用仓库相对路径的行内代码；导航与追溯使用链接。当前文档不引用本机绝对路径或临时目录证据，外部来源固定到仓库、提交和文件。旧版盘点遵循[来源规则](docs/legacy-inventory.md)，生成索引留在 `.cache/`，不提交 CSV 或手改 `assessment`。
- **生命周期**：活动方案标明基线、提案状态与触发条件。完成或被替代后，仅将有追溯价值的内容归档到 `.agents/archive/` 并指向当前替代文档，其余可删除；未跟踪私有草稿先确认归属。归档冻结，不同步当前状态，也不恢复此前主动删除的验收报告。
