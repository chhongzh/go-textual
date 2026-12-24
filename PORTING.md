# Textual Go 移植约定（所有 workflow agent 必读）

- 目标目录：`C:\Users\chhongzh\Projects\go-textualize`，根包 `package textual`（所有 `.go` 文件直接放仓库根目录）。
- Python 源码权威：`ref/textual/src/textual/*.py`、`ref/textual/src/textual/css/*.py`、`ref/textual/src/textual/widgets/*.py`；测试参考：`ref/textual/tests/`。
- 模块路径：`github.com/chhongzh/go-textualize`，通过 `replace` 依赖本地 `github.com/chhongzh/go-rich`（`../go-rich`）。
- 文件映射：每个 Python 模块一个同名 Go 文件：
  - `geometry.py` -> `geometry.go`，`_xterm_parser.py` -> `xterm_parser.go`
  - `css/scalar.py` -> `css_scalar.go`，`css/parse.py` -> `css_parse.go`
  - `widgets/_button.py` -> `widgets_button.go`，`widgets/_data_table.py` -> `widgets_data_table.go`
- 导出标识符用 Go PascalCase 对应 Python 公共名；私有辅助函数不导出。
- Rich 互操作：`import rich "github.com/chhongzh/go-rich"`，使用 `rich.Style`、`rich.Color`、`rich.Segment`、`rich.Text`、`rich.Console` 等。
- 核心几何类型（由 geometry agent 在 geometry.go 实现，其他 agent 直接使用）：
  - `Offset{X, Y int}`、`Size{Width, Height int}`、`Region{X, Y, Width, Height int}`、`Spacing{Top, Right, Bottom, Left int}`、`Shape`、`Clamp[T]` 等，完整方法见 geometry.py。
- 核心 Color 类型（由 color agent 在 color.go 实现）：`Color{R, G, B, A float64}`（0..1，或按 Python 实际存储方式），`HSL`、`HSV`、`Lab`、`Gradient`、`ColorParseError` 及 color.py 全部方法。
- 兼容性原则：行为（布局、渲染、事件、错误、边界条件）以 Python 为准；Go 侧可用结构体字段/函数选项替代 Python kwargs，但方法语义与默认值保持一致。
- 不要修改不属于你负责的文件；需要跨文件改动时在返回结果里说明。
- 完成后用 `gofmt` 格式化你的文件；写表驱动 Go 测试到对应 `*_test.go`；可用 Python 作为 oracle（`PYTHONPATH=ref/textual/src python -c ...`）。
