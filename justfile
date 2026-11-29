# 命令在 justfile 所在目录执行；参数通过 "$@" 保留原始边界。
set positional-arguments

# 所有 recipe 及其子进程只使用 PATH 上的 Go，不自动下载工具链。
export GOTOOLCHAIN := "local"

# 列出可用命令。
default:
    @just --list

# 启动编辑器，可传入一个或多个 ROM 路径。
run *args:
    go run ./cmd/app "$@"

# 开发模式，代码或翻译修改后自动重编译；例如 just dev -lang zh-Hans。
dev *args:
    go tool mygo dev "$@"

# 生成应用和安装包，输出位置由 mygo.json 决定。
build *args:
    go tool mygo build "$@"

# 重新生成类型化翻译 API。
generate:
    go tool mygo generate

# 检查翻译目录。
i18n-check:
    go tool mygo i18n check

# 更新并检查翻译，只格式化翻译包的 Go 文件。
i18n: generate i18n-check
    golangci-lint fmt ./internal/locales/...

# 安装 @iconify-json 图标依赖并生成 Go 图标；生成的 *_gen.go 一起提交。
icons:
    pnpm install
    go run ./tools/iconify-gen

# 按 .golangci.yml 格式化 Go 代码。
fmt:
    rg --files "$PWD" -g "*.go" -g "!FEBuilderGBA/**" -g "!game/patch/patches/**" -g "!*_gen.go" -0 | xargs -0 go -C tools tool structfmt -split-fields -w
    golangci-lint fmt ./... && oxfmt . "!FEBuilderGBA/**" "!game/patch/patches/**"

# 运行项目配置的静态检查。
lint:
    go fix ./...
    golangci-lint run ./... --fix

# MyGo 检查包含 go vet ./... 和原生 UI 生命周期检查。
vet:
    go tool mygo vet .

# 运行所有默认测试；附加参数传给 go test，例如 just test -count=1。
test *args:
    go test "$@" ./...

# 只运行 ROM 文档、游戏会话、ROM 写入规划和图像核心测试。
test-core *args:
    go test "$@" ./rom ./game/... ./romwrite ./gba

# 检查 ROM、游戏会话、ROM 写入规划和应用日志的数据竞争，不覆盖 UI 线程回传。
test-race *args:
    go test -race "$@" ./rom ./game/... ./romwrite ./internal/applog

# 动态发现 .rom/ 中的 ROM，使用临时副本验证通用流程；禁用缓存。
test-integration *args:
    go test -tags=integration -count=1 -v "$@" ./tests/integration

# 验证默认构建和无 CGO 构建，不生成安装包。
check-build:
    go build ./...
    CGO_ENABLED=0 go build ./...

# 执行常规检查；集成与 race 测试按需单独运行。
check: lint vet i18n-check test check-build

# 生成旧版来源索引，默认写入仓库根目录的 .cache/。
inventory *args:
    go run ./tools/legacy-inventory "$@"

# 启动原生控件原型。
ui-probe:
    go run ./tools/ui-probe
