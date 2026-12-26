# 移植说明

`go-textual` 是 Python [Textual](https://github.com/Textualize/textual) 的 Go 重写。`ref/textual/` 是上游仓库的 git submodule（当前 8.2.8）：`ref/textual/src/textual/` 定义行为，`ref/textual/tests/` 是行为基准。

## 模块映射

每个 Python 模块对应一个 Go 文件；拆出的子包保持同样的划分。

| Python | Go |
|---|---|
| `geometry.py` | `geometry/geometry.go` |
| `_xterm_parser.py` | `xterm_parser.go` |
| `css/scalar.py` | `css/scalar/css_scalar.go` |
| `css/parse.py` | `css/css_parse.go` |
| `widgets/_button.py` | `widgets_button.go` |
| `widgets/_data_table.py` | `widgets_data_table.go` |

导出标识符与 Python 公共名对应并转 PascalCase，私有辅助函数不导出。Python 的 keyword arguments 用函数选项（`With...`）或结构体字段表达，方法语义与默认值保持一致。

## 行为对齐

- 布局、CSS 解析与优先级、事件与消息、焦点、渲染输出（ANSI、换行、宽度、裁剪、样式叠加）以 Python 实现为准。
- 存疑时直接运行上游代码作对照，Python 侧依赖 `markdown-it-py` 与 `pygments`：

```bash
PYTHONPATH=ref/textual/src python -c "..."
```

## Go 原生差异

- 不保留 Python 兼容层，也不移植只在解释型语言中有意义的概念（异常类型、局部变量捕获等）。
- Traceback 只处理 Go 的 panic 与 error：`texterrors` 把恢复的 panic 包装为携带 `runtime/debug.Stack` 栈帧的 `*traceback.PanicError`，普通 error 沿 `Unwrap` 链展开，渲染由 `go-rich/traceback` 完成。框架栈帧由 `AppFrameSuppressed` 过滤。
- 跨包边界使部分原本未导出的符号必须导出（如 `keys.IsAlnum`、`css.ProcessEnum`）。这些符号没有 facade 重导出，稳定性弱于面向用户的公开 API。
- 运行时类型名包含子包路径，如 `*geometry.Offset` 而非 `*textual.Offset`。
- 根包测试仍是较大的测试包，`go test .` 的编译时间是主要耗时来源。

## 验证

```bash
gofmt -l .                         # 忽略 ref/
go build ./...
go vet ./...
go test ./...                      # 全量较慢，可分批：go test ./geometry ./color ./css
golangci-lint run ./...
```
