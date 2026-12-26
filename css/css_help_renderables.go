package css

// This file is a faithful Go port of textual/css/_help_renderables.py.
//
// Python's renderables implement rich's __rich_console__ protocol. The Go
// equivalents implement richcore.Renderable (Render(console, options) []Segment).
// rich's Tree, Panel and Syntax widgets are not part of go-rich yet, so
// HelpText renders a small tree-like layout directly (see HelpText.Render).

import (
	"strings"

	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
)

// helpHighlighter highlights repr-like content in help text (Python's
// _highlighter = ReprHighlighter()).
var helpHighlighter = richcore.NewReprHighlighter()

// helpGuideStyle is the dim style used for tree guides.
var helpGuideStyle = func() *richstyle.Style {
	style, err := richstyle.ParseStyle("dim")
	if err != nil {
		return nil
	}
	return &style
}()

// helpDefaultConsole is used when a renderable is rendered without a console.
var helpDefaultConsole = richconsole.NewConsole(
	richconsole.WithWidth(80),
	richconsole.WithNoColor(true),
)

// HelpConsole returns console, or a default 80-column console when nil.
func HelpConsole(console richcore.Console) richcore.Console {
	if console == nil {
		return helpDefaultConsole
	}
	return console
}

// HelpNormalizeOptions fills in a sensible width for zero-value options.
func HelpNormalizeOptions(console richcore.Console, options richgeometry.ConsoleOptions) richgeometry.ConsoleOptions {
	if options.MaxWidth <= 0 {
		options.MaxWidth = console.Width()
		if options.MaxWidth <= 0 {
			options.MaxWidth = 80
		}
	}
	if options.Size.Width <= 0 {
		options.Size.Width = options.MaxWidth
	}
	if options.Size.Height <= 0 {
		options.Size.Height = 24
	}
	return options
}

// HelpMarkupAndHighlight highlights and renders markup in a string of text,
// returning a styled Text object (Python's _markup_and_highlight).
func HelpMarkupAndHighlight(text string) *richcore.Text {
	rendered, err := richcore.RenderMarkup(text, "", true, "")
	if err != nil {
		// Internal help markup is always valid; fall back to plain text rather
		// than panicking like Python's rich would.
		return richcore.NewText(text)
	}
	helpHighlighter.Highlight(rendered)
	return rendered
}

// helpExampleMarkup returns the highlighted markup for an example line
// (Python's Example.__rich_console__).
func helpExampleMarkup(markup string) *richcore.Text {
	return HelpMarkupAndHighlight("  [dim]e.g. [/][i]" + markup + "[/]")
}

// helpRenderText renders a rich Text to segments using console and options.
func helpRenderText(console richcore.Console, options richgeometry.ConsoleOptions, text *richcore.Text) []richcore.Segment {
	console = HelpConsole(console)
	options = HelpNormalizeOptions(console, options)
	return console.Render(text, &options)
}

// helpRenderLines renders a rich Text into lines, wrapped to width (Python's
// Console.render_lines). Each line ends with a newline segment.
func helpRenderLines(console richcore.Console, options richgeometry.ConsoleOptions, text *richcore.Text) [][]richcore.Segment {
	console = HelpConsole(console)
	options = HelpNormalizeOptions(console, options)
	return console.RenderLines(
		text,
		&options,
		richcore.WithRenderLinesPad(false),
		richcore.WithRenderLinesNewLines(true),
	)
}

// Example is a renderable for an example, which can appear below bullet
// points in the help text (Python's Example).
type Example struct {
	// Markup is the markup to display for this example.
	Markup string
}

// NewExample creates an Example (Python's Example(markup)).
func NewExample(markup string) *Example {
	return &Example{Markup: markup}
}

// Render implements richcore.Renderable (Python's Example.__rich_console__).
func (e Example) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	text := helpExampleMarkup(e.Markup)
	return helpRenderText(console, options, text)
}

// String returns the markup of the example (a convenience not present in
// Python, where Example has no __str__).
func (e Example) String() string { return e.Markup }

// Bullet is a renderable for a single "bullet point" containing information
// and optionally some examples pertaining to that information (Python's Bullet).
type Bullet struct {
	// Markup is the markup to display.
	Markup string
	// Examples is an optional list of examples to display below this bullet.
	Examples []Example
}

// NewBullet creates a Bullet (Python's Bullet(markup, examples=None)).
func NewBullet(markup string, examples ...Example) *Bullet {
	return &Bullet{Markup: markup, Examples: examples}
}

// Render implements richcore.Renderable (Python's Bullet.__rich_console__).
func (b Bullet) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	segments := helpRenderText(console, options, HelpMarkupAndHighlight(b.Markup))
	for _, example := range b.Examples {
		segments = append(segments, example.Render(console, options)...)
	}
	return segments
}

// String returns the markup of the bullet (a convenience not present in
// Python, where Bullet has no __str__).
func (b Bullet) String() string { return b.Markup }

// HelpText is a renderable for help text - the user is shown this when they
// encounter a style-related error, e.g. setting a style property to an invalid
// value (Python's HelpText).
type HelpText struct {
	// Summary is a succinct summary of the issue.
	Summary string
	// Bullets are bullet points which provide additional context around the
	// issue. These are rendered below the summary.
	Bullets []Bullet
}

// NewHelpText creates a HelpText (Python's HelpText(summary, *, bullets=None)).
func NewHelpText(summary string, bullets ...Bullet) *HelpText {
	return &HelpText{Summary: summary, Bullets: bullets}
}

// String returns the summary (Python's HelpText.__str__).
func (h *HelpText) String() string {
	if h == nil {
		return ""
	}
	return h.Summary
}

// Render implements richcore.Renderable (Python's HelpText.__rich_console__).
//
// Python builds a rich.tree.Tree with the summary as a "[b blue]" label and
// the bullets as children, using a dim guide style. go-rich does not yet
// provide Tree, so this method produces the equivalent tree layout directly:
// the summary line, then each bullet prefixed with a "├── " / "└── " guide and
// its examples on continuation lines.
func (h *HelpText) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	if h == nil {
		return nil
	}
	console = HelpConsole(console)
	options = HelpNormalizeOptions(console, options)

	var segments []richcore.Segment
	appendLines := func(lines [][]richcore.Segment, firstPrefix, restPrefix []richcore.Segment) {
		for index, line := range lines {
			if index == 0 {
				segments = append(segments, firstPrefix...)
			} else {
				segments = append(segments, restPrefix...)
			}
			segments = append(segments, line...)
		}
	}

	summaryLines := helpRenderLines(console, options, HelpMarkupAndHighlight("[b blue]"+h.Summary))
	appendLines(summaryLines, nil, nil)

	childOptions := options
	childWidth := options.MaxWidth - 4
	if childWidth < 1 {
		childWidth = 1
	}
	childOptions.MaxWidth = childWidth
	childOptions.Size.Width = childWidth

	for index, bullet := range h.Bullets {
		last := index == len(h.Bullets)-1
		guideText, continuationText := "├── ", "│   "
		if last {
			guideText, continuationText = "└── ", "    "
		}
		guide := []richcore.Segment{{Text: guideText, Style: helpGuideStyle}}
		continuation := []richcore.Segment{{Text: continuationText, Style: helpGuideStyle}}

		bulletLines := helpRenderLines(console, childOptions, HelpMarkupAndHighlight(bullet.Markup))
		appendLines(bulletLines, guide, continuation)
		for _, example := range bullet.Examples {
			exampleText := helpExampleMarkup(example.Markup)
			exampleLines := helpRenderLines(console, childOptions, exampleText)
			appendLines(exampleLines, continuation, continuation)
		}
	}
	return segments
}

// PlainText returns the rendered text of the help text without styling.
func (h *HelpText) PlainText() string {
	if h == nil {
		return ""
	}
	var builder strings.Builder
	builder.WriteString(HelpMarkupAndHighlight(h.Summary).Plain())
	builder.WriteByte('\n')
	for index, bullet := range h.Bullets {
		last := index == len(h.Bullets)-1
		guide := "├── "
		continuation := "│   "
		if last {
			guide = "└── "
			continuation = "    "
		}
		lines := strings.Split(HelpMarkupAndHighlight(bullet.Markup).Plain(), "\n")
		for lineIndex, line := range lines {
			if lineIndex == 0 {
				builder.WriteString(guide)
			} else {
				builder.WriteString(continuation)
			}
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
		for _, example := range bullet.Examples {
			builder.WriteString(continuation)
			builder.WriteString(helpExampleMarkup(example.Markup).Plain())
			builder.WriteByte('\n')
		}
	}
	return strings.TrimSuffix(builder.String(), "\n")
}
