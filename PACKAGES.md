# go-textualize 包结构（Package layout）

本文件记录 `go-textualize` 从单一根包 `textual` 拆分出的 Go 包、兼容 facade、
以及后续继续拆分的路线图。拆分目标：

- **加快编译**：改动落在底层小包时只需要重编该包（及其直接依赖），不再重编
  10 万行级别的整根包，GOCACHE 命中率显著提高。
- **映射 Python textual 的目录布局**：`geometry.py`、`color.py`、`css/scalar.py`、
  `css/tokenizer.py`、`binding.py` 等 Python 模块对应到语义清晰的 Go 包。
- **更清晰的语义与依赖方向**：依赖只能自上而下（见下方分层图），没有循环依赖。
- **公开 API 不破坏**：根包 `github.com/chhongzh/go-textualize`（`package textual`）
  继续导出原有全部公共标识符（`compat_*.go` facade），示例、外部测试和
  `go-textualize` 调用方无需修改即可编译。

## 1. 分层与依赖方向

```
                        ┌──────────────────────────────────────────────┐
                        │ textual (root / 兼容 facade + 运行时核心)     │
                        │ app, screen, dom, widget, layout, compositor, │
                        │ message pump, stylesheet/query, widgets_*,    │
                        │ events, timer, worker, drivers, ...           │
                        └───────┬───────────┬───────────┬──────────────┘
                                │           │           │
        ┌───────────────────────┘           │           └────────────────────────┐
        ▼                                   ▼                                    ▼
  reactive                           css (core)                           selection
  (reactive, signal)         (styles, parser, builder,                    (Selection)
        │                     declarations, resolve)                            │
        │                    │        │         │                               │
        │                    ▼        ▼         ▼                               ▼
        │              css/tokenizer  css/types  render                  css/tokenizer
        │                    │           │     (strip, canvas, segment_tools,
        │                    │           │      box_model, extrema, opacity, ...)
        │                    ▼           ▼
        │              css/errors   css/scalar
        │                    │           │
        │                    ▼           ▼
        │              css/constants  geometry
        │
        ├── texterrors (errors, panic/traceback filter, DOM errors)
        ├── internal/appctx (typed ContextVar, active app/pump)
        ├── internal/pycompat (caches, repr helpers, easing, hooks, loop, ...)
        └── contracts (MessageTarget/EventTarget, AnimationLevel, callback types)

  binding (binding, actions, dispatch_key, event_broker) ──► keys, texterrors
  validation ──► internal/pycompat
  navigation ──► internal/pycompat
  design ──► color
  cells ──► go-rich
  ansi ──► keys
  color, keys, geometry ──► stdlib (+ go-rich for cells/render/...)
  duration ──► css/scalar, internal/pycompat
  sleep ──► stdlib
  internal/binaryencode, internal/writerthread ──► stdlib
```

分层规则（导入方向）：

1. `geometry`, `keys`, `color`, `cells`, `ansi`, `internal/*`, `contracts`,
   `texterrors` 是最底层（只依赖标准库 / `go-rich` / 彼此）。
2. `css/*` 下层包只依赖第 1 层；`css` 核心包依赖 `css/*`、`color`、`geometry`、
   `render`、`contracts`、`internal/pycompat`。
3. `render`, `selection`, `reactive`, `binding`, `validation`, `design`,
   `navigation`, `duration` 位于中间层。
4. 根包 `textual` 位于最上层，可以导入以上任意包；**任何子包都不得导入根包**。
   根包的 `compat_*.go` 只做转发，不被任何子包依赖。

## 2. 已拆出的包（26 个）

| Go 包路径 | 包名 | 主要源文件（对应 Python textual） | 生产代码行数 |
|---|---|---|---|
| `geometry` | `geometry` | `geometry.go`, `coordinate.go`, `map_geometry.go`, `spatial_map.go` | 1,376 |
| `keys` | `keys` | `keys.go` | 4,158 |
| `color` | `color` | `color.go`, `color_constants.go`, `blend_colors.go` | 1,916 |
| `cells` | `cells` | `cells.go`, `expand_tabs.go` | 185 |
| `ansi` | `ansi` | `ansi_theme.go`, `ansi_sequences.go` | 479 |
| `internal/pycompat` | `pycompat` | `cache.go`, `compat.go`, `easing.go`, `features.go`, `files.go`, `immutable_sequence_view.go`, `line_split.go`, `loop.go`, `partition.go`, `queue.go`, `slug.go`, `two_way_dict.go`, `pyrepr.go` | 1,955 |
| `internal/appctx` | `appctx` | `context.go` | 173 |
| `internal/binaryencode` | `binaryencode` | `binary_encode.go` | 684 |
| `internal/writerthread` | `writerthread` | `drivers_writer_thread.go` | 159 |
| `contracts` | `contracts` | `types_internal.go` | 68 |
| `texterrors` | `texterrors` | `errors.go`, `panic.go`, `dom_errors.go` | 365 |
| `binding` | `binding` | `binding.go`, `actions.go`, `dispatch_key.go`, `event_broker.go` | 2,500 |
| `validation` | `validation` | `validation.go` | 1,207 |
| `css/scalar` | `cssscalar` | `css_scalar.go` | 945 |
| `css/constants` | `cssconstants` | `css_constants.go` | 265 |
| `css/types` | `csstypes` | `css_types.go` | 323 |
| `css/errors` | `csserrors` | `css_errors.go` | 148 |
| `css/tokenizer` | `csstokenizer` | `css_tokenizer.go`, `css_tokenize.go`, `css_error_tools.go` | 1,423 |
| `css` | `css` | `css_model.go`, `css_parse.go`, `css_styles.go`, `css_style_properties.go`, `css_styles_builder.go`, `css_scalar_animation.go`, `css_match.go`, `css_help_*.go`, `css_transition.go`, `resolve.go`, `layout_resolve.go` | 11,252 |
| `render` | `render` | `render.go`, `strip.go`, `segment_tools.go`, `canvas.go`, `box_drawing.go`, `opacity.go`, `pad.go`, `box_model.go`, `extrema.go` | 2,588 |
| `selection` | `selection` | `selection.go` | 896 |
| `reactive` | `reactive` | `reactive.go`, `signal.go` | 1,949 |
| `design` | `design` | `design.go` | 721 |
| `navigation` | `navigation` | `widget_navigation.go` | 226 |
| `duration` | `duration` | `duration.go` | 80 |
| `sleep` | `sleep` | `sleep.go` | 125 |

合计：**约 36.2k 行生产代码（约 23%）** 已从根包拆出，分布在 26 个子包。
根包仍保留约 122k 行运行时核心（另有 27 个兼容 facade 文件的约 4.9k 行，见第 5 节）。

已随包迁移的测试：`geometry/geometry_test.go`（原 `geometry_test.go`）、
`color/color_test.go`（原 `color_test.go`）。其余上游 Go 测试仍位于根包
（`package textual`），通过 facade 透传的公开 API 与测试专用 shim 编译运行，
不再直接访问子包内部实现。其余 24 个子包目前没有自带测试文件
（`go test` 显示 `[no test files]`），其行为由根包测试经 facade 间接覆盖。

## 3. 根包兼容 facade（`compat_*.go`）

根包不重新实现任何逻辑，只为每个子包生成一个兼容文件：

| 文件模式 | 作用 |
|---|---|
| `compat_[path].go` | 公共 API 再导出：`type X = pkg.X`（含泛型别名）、`const X = pkg.X`、`var X = pkg.X`（函数也用 `var`，避免额外栈帧影响 `runtime.Caller`）、泛型函数用薄包装 `func F[T ...](...) ... { return pkg.F[T](...) }`。 |
| `compat_[path]_shims_test.go` | 仅测试编译：为原根包中**未导出**、被根包测试引用的包级对象提供测试内别名 / 变量 shim，保证旧测试源码无需重写即可继续编译。 |
| `compat_dom_errors.go` | 手工 facade：DOM 错误层级（`DOMError`、`NoScreen`、`DOMTypeError` 等）已移入 `texterrors`。 |

使用建议：新代码可以直接导入对应子包（例如 `github.com/chhongzh/go-textualize/css/types`），
既有代码与示例继续使用根包即可。

### 3.1 跨包边界带来的导出变更

Go 没有包内 vs 包外的私有共享，原本同包使用的未导出标识符在拆包时必须导出。
以下变化由 codemod 自动完成并已在测试中通过：

- 被根包生产代码或测试引用的未导出包级对象导出为 PascalCase
  （如 `keys.isAlnum` → `keys.IsAlnum`、`css.processEnum` → `css.ProcessEnum`、
  `pycompat.pyStrRepr` → `pycompat.StrRepr`）。
- 被跨包访问的未导出字段/方法导出（如 `Strip.cellLength` → `Strip.CachedCellLength`、
  `TokenizerState.expect` → `TokenizerState.CurrentExpect`、
  `StylesBuilder.styles` → `StylesBuilder.StylesValue`、`Dict.entries` → `Dict.EntriesSlice`）。
- 接口方法导出后，实现方同步导出：`csstokenizer.TokenStream.Next`、
  `reactive.ReactiveAttribute.AttrSetAlwaysAny/AttrWatchAny/AttrSetRawAny`。
- 拆包后与已有导出方法同名的“私有别名方法”被删除（如 `SpatialMap.regionToGridCoordinates`、
  `Strip.applyLinkStyle`），调用点改指向既有导出方法。
- 跨包结构体字面量改为 keyed（`go vet` composites 要求），如
  `Offset{X: 1, Y: 2}`、`Region{Offset: ..., Size: ...}`。
- `texterrors.AppFrameSuppressed` 的栈过滤从“仅根包目录”扩展为“模块内所有非
  `examples/`、非 `_test.go` 源文件”，保证拆包后框架栈帧仍被正确隐藏。

## 4. 拆分工具（一次性 codemod，不随仓库发布）

拆分由临时目录中的 Go 工具完成（未提交到本仓库）：

- `cmd/scc`：基于 `go/types` 的文件级依赖图与 SCC 分析（避免标识符遮蔽误判）。
- `cmd/extract`：按“封闭文件集合”抽取包；自动完成导出重命名、`alias.` 限定、
  facade / 测试 shim 生成、清单维护。
- `cmd/keyed`：把跨包结构体的 unkeyed 字面量改写为 keyed 字面量。
- 每个波次后执行 `gofmt`、`go build .`、`go vet`、针对性 `go test` 并提交。

## 5. 仍留在根包的部分与后续路线图

剩余未拆分部分约 140 个生产文件 / 122k 行（不含 `compat_*.go` facade），
核心强连通分量（SCC）为：

```
app.go ── screen.go ── dom.go ── widget.go ── layout*.go ── compositor.go
   │            │           │           │
   ├── message_pump.go ── message.go ── events.go ── timer.go ── on.go
   ├── style.go ── markup.go ── content.go ── visual.go
   ├── css_stylesheet.go ── css_query.go ── css_query_generics.go
   ├── command.go ── notifications.go ── pilot.go
   ├── widgets_*.go (约 40 个文件)
   └── driver.go ── drivers*.go
```

### 5.1 后续可做的拆分（按收益排序）

1. **`message` 包**：`message.go`、`message_pump.go`、`events.go`、`timer.go`、
   `messages.go`、`on.go`。需要：
   - 把 `on.go` 中对各 widget 消息类型的引用改为接口/注册表（`handlerRegistry`、
     `builtinHandlerFor` 已具备接口化基础）；
   - `MessagePump` 方法集 `OnMessage/OnSelector/OnSelectorTarget` 跟随 `MessagePump` 迁移；
   - `events.go` 与 `timer.go` 的 `NewTimerEvent` 关系需要合并到同一包；
   - 处理 `messagePump` 的 `*App` 反向引用（引入 `AppHost` 接口，`contracts` 已预留）。
2. **`style` / `markup` / `content` / `visual` 合并包**（或 `content` 包 + `style`
   子包）：四者当前互成环，但对外只通过 `Style`、`Content`、`RenderOptions`
   等少量类型交互；可把 `style.go` 的样式解析与 `markup.go` 的标记解析拆成
   一个 `richstyle`/`content` 包，并用接口承接 `GetStyle`。
3. **`css/stylesheet` + `css/query` 包**：`css_stylesheet.go`、`css_query.go`、
   `css_query_generics.go`。当前 `css_stylesheet.go` 在 `*DOMNode` 上定义了
   `snapshotComponentStyles/publishComponentStyles/clearComponentStyles`，
   `fs.go` 在 `Stylesheet`/`Markdown` 上定义方法；需要：
   - 把 `*DOMNode` 方法迁回根包（或抽成 `StylesRefreshNode` 接口方法），
   - 把 `Stylesheet` 的 FS 方法随 `Stylesheet` 迁移，
   - 用 `CSSPathProvider` / `StylesScreenProvider` 等现有接口断开对 `DOMNode` 的依赖。
4. **`layout` 包**：`layout.go`、`arrange.go`、`layout_resolve.go`（后者已随 `css`
   拆出）、`layouts_*.go`。依赖 `Screen`/`Widget`/`DOMNode` 的区域计算接口。
5. **`widgets` 包（约 40 个 `widgets_*.go`）**：需要先完成 `widget`/`screen`/
   `message` 拆分，并把 `Widget` 的 `*App` 依赖改为 `AppHost` 接口；
   当前单个 widget 仍与 `Widget` 基类强耦合。
6. **`driver` 包**：`driver.go`、`drivers*.go`。阻塞点是 `BaseDriver.app *App`、
   `DriverInterface.App() *App`、`DriverFactory func(app *App, ...)`，需要引入
   `DriverApp` 接口（仅需 `PostMessage`、`InlinePadding`、`MessagePump`）。
7. **`timing` / `config` 包**：`time.go`、`clock.go`、`wait.go`、`eta.go`、
   `constants.go`、`debug.go`、`tree_sitter.go`、`profile.go`、`await_remove.go`。
   阻塞点是**可变包级变量**：`GetTime`、`Time`、`Debug`、`LogFile`、`ColorSystem`、
   `DefaultTheme`、`TreeSitter`、`MaxFPS` 等会被根包测试直接赋值；facade 的
   `var X = pkg.X` 只是快照，赋值不会反向传播。需要先用函数式 setter/getter
   或指针化配置对象替换这些变量（会改动少量测试与公共 API 形态），才能安全拆出。
8. **`internal/rlock`**：`rlock.go` 依赖 `message_pump.go` 内的 `currentGoroutineID`，
   把后者移到 `internal/goroutine` 后即可拆出。
9. **`doc` / `import_app` / `parser` / `drivers_byte_stream`**：仅被 `time.go`
   （`GetTime`）阻塞，随第 7 项一起拆分。

### 5.2 已知限制 / 保持兼容的权衡

- 根包 facade 的 `var` 再导出是值拷贝：对**导出变量本身**重新赋值
  （如 `textual.Debug = true`、`textual.GetTime = ...`）只改根包副本；
  map/slice 元素修改共享底层数据不受影响。当前已拆出的包中没有被外部重新赋值
  的导出变量；后续拆 `time`/`constants` 时需按 5.1-7 处理。
- 运行时类型名 `%T` / `reflect.Type.String()` 现在包含子包路径
  （如 `*geometry.Offset` 而非 `*textual.Offset`）；依赖类型名字符串的断言已随测试适配。
- 未导出方法的接口实现（如 `attrSetAlwaysAny`）必须随接口一起导出；外部自定义实现者
  会看到少量新增导出方法名，但不影响既有调用。
- 根包测试仍是大包（约 15 万行测试代码），`go test .` 编译时间仍是主要耗时；
  后续可把 `geometry_test.go`、`color_test.go` 之外与子包一一对应的测试文件
  继续迁入各子包，进一步降低根测试包体积。

## 6. 验证命令

```bash
gofmt -l .                       # 应为空（忽略 ref/）
timeout 90 go build .            # 根包
timeout 120 go vet .             # 根包 + 测试
timeout 120 go vet ./geometry ./color ./css/... ./reactive ./render ./selection ./binding ./validation ./navigation ./design ./keys ./ansi ./cells ./contracts ./duration ./sleep ./texterrors ./internal/...   # 子包，可分批
timeout 90 go build -o "$TEMP/tx-clock.exe" ./examples/clock   # 示例逐个构建
timeout 45 "$TEMP/tx-clock.exe" -test
timeout 120 go test ./geometry ./color
```

> 注意：不要一次性运行 `go build ./...` 或 `go test ./...`。根包测试包约 15 万行，
> 15 个 example 每个都要链接大二进制，单条命令很容易超过 1 分钟；请按包 / 示例
> 逐个带 `timeout` 执行，超时直接 kill。

拆分波次后的针对性测试通过示例：

```bash
go test . -run 'TestKeys|TestFormatKey|TestUnicodeName|TestUnicodeLookup'
go test . -run 'TestParseGolden|TestParseScope|TestTokenizeGolden|TestCoverageStylesBuilderGenericHelpers'
go test . -run 'TestStrip|TestCanvas|TestSegment|TestRender'
go test . -run 'TestReactive|TestSignal'
go test . -run 'TestBinding|TestAction|TestDispatchKey|TestEventBroker'
```
