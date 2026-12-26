# 包布局

模块 `github.com/chhongzh/go-textual`。根包 `textual` 承载运行时核心，其余能力拆为子包，调用方直接导入子包；根包不提供兼容 facade。

## 依赖方向

1. 最底层：`geometry`、`keys`、`color`、`cells`、`ansi`、`contracts`、`texterrors`、`internal/*`，只依赖标准库、`go-rich` 或彼此。
2. `css/*` 下层包只依赖第 1 层；`css` 核心包依赖 `css/*`、`color`、`geometry`、`render`、`contracts`、`internal/pycompat`。
3. 中间层：`render`、`selection`、`reactive`、`binding`、`validation`、`design`、`navigation`、`duration`。
4. 根包 `textual` 在最上层，可以导入以上任意包；任何子包都不得导入根包。

## 子包

| 包 | 职责 |
|---|---|
| `geometry` | 坐标、尺寸、区域、间距与空间映射 |
| `keys` | 按键名称、解析与格式化，含 Unicode 字符名查询 |
| `color` | 颜色解析、混合、CSS 颜色名与 ANSI 颜色 |
| `cells` | 终端单元格宽度与制表符展开 |
| `ansi` | ANSI 转义序列到按键的映射与 ANSI 主题 |
| `css` | TCSS 解析、样式模型、选择器匹配、样式构建与解析 |
| `css/tokenizer` | TCSS 词法分析 |
| `css/scalar` | CSS 标量类型（带单位的数值、百分比等） |
| `css/constants` | CSS 合法取值集合 |
| `css/types` | CSS 公共类型 |
| `css/errors` | CSS 解析错误 |
| `render` | 渲染基础：strip、segment 工具、canvas、盒模型、透明度 |
| `selection` | 文本选择模型 |
| `reactive` | 响应式属性与信号 |
| `binding` | 键绑定、动作分发与事件代理 |
| `validation` | 校验辅助（整数、数字、范围等） |
| `design` | 设计令牌与主题常量 |
| `navigation` | 焦点导航 |
| `duration` | 时长类型与解析 |
| `sleep` | 可取消的休眠 |
| `texterrors` | 错误与 panic 过滤（隐藏框架栈帧） |
| `contracts` | 内部回调与目标接口类型 |
| `internal/appctx` | 当前 App 与消息泵的上下文访问 |
| `internal/pycompat` | Python 语义辅助（缓存、repr、缓动、队列、循环等） |
| `internal/binaryencode` | 二进制编码辅助 |
| `internal/writerthread` | 终端写入线程 |

## 根包 `textual`

根包保留运行时核心：App、Screen、DOM、Widget、消息泵、事件、布局、合成器、样式表与 CSS 查询、命令系统、驱动器以及 `widgets_*.go` 内置 widget。

## 已知限制

- 运行时类型名（`%T`、`reflect.Type.String()`）包含子包路径，如 `*geometry.Offset` 而非 `*textual.Offset`。
- 根包测试是较大的测试包，`go test .` 的编译时间占主要部分；子包测试位于各自目录。
