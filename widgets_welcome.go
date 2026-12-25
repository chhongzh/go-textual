package textual

// widgets_welcome.go is a faithful Go port of textual/widgets/_welcome.py (and
// the re-export shim textual/widgets/welcome.py).
//
// Welcome is a Static widget that can be used as a form of placeholder in an
// application: it displays a welcome message (rendered as Markdown) and an OK
// button which closes it.

import (
	richmarkdown "github.com/chhongzh/go-rich/markdown"
)

// WelcomeMarkdown is the Markdown text displayed by Welcome (Python's
// WELCOME_MD).
const WelcomeMarkdown = "# Welcome!\n" +
	"\n" +
	"Textual is a TUI, or *Text User Interface*, framework for Python inspired by modern web development. **We hope you enjoy using Textual!**\n" +
	"\n" +
	"## Dune quote\n" +
	"\n" +
	"> \"I must not fear.\n" +
	"Fear is the mind-killer.\n" +
	"Fear is the little-death that brings total obliteration.\n" +
	"I will face my fear.\n" +
	"I will permit it to pass over me and through me.\n" +
	"And when it has gone past, I will turn the inner eye to see its path.\n" +
	"Where the fear has gone there will be nothing. Only I will remain.\"\n"

// WelcomeMD is an alias of WelcomeMarkdown matching Python's WELCOME_MD name.
const WelcomeMD = WelcomeMarkdown

// welcomeDefaultCSS is Welcome's DEFAULT_CSS (Python: Welcome.DEFAULT_CSS).
const welcomeDefaultCSS = `
    Welcome {
        width: 100%;
        height: 100%;
        background: $surface;
    }

    Welcome Container {
        padding: 1;
        color: $foreground;
    }

    Welcome #text {
        margin:  0 1;
    }

    Welcome #close {
        dock: bottom;
        width: 100%;
    }
    `

// Welcome is a Textual welcome widget (Python's Welcome). It can be used as a
// form of placeholder within an application.
type Welcome struct {
	Static
}

// DOMCSSTypeName returns the CSS type name of the widget ("Welcome").
func (w *Welcome) DOMCSSTypeName() string { return "Welcome" }

// Init initializes the embedded Welcome for a type that embeds it (Python's
// Welcome.__init__ hook for subclasses).
func (w *Welcome) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = w
	}
	initStaticWidget(owner, &w.Static, "", staticConfig{}, options)
}

// NewWelcome creates a Welcome widget.
//
// Options may be WidgetOption values or StaticOption values.
func NewWelcome(options ...any) *Welcome {
	config, widgetOptions := applyStaticOptions(options)
	welcome := &Welcome{}
	initStaticWidget(welcome, &welcome.Static, "", config, widgetOptions)
	return welcome
}

// Compose composes the welcome content: the Markdown welcome text inside a
// Container and an OK Button which closes the welcome (Python's
// Welcome.compose).
func (w *Welcome) Compose() []any {
	// Python: Container(Static(Markdown(WELCOME_MD), id="text"), id="md")
	// where Markdown is richmarkdown.Markdown (a Rich renderable).
	markdown := richmarkdown.NewMarkdown(WelcomeMarkdown)
	text := NewStatic(markdown, WithID("text"))
	container := NewContainer(WithID("md"), WithChildren(text))
	button := NewButton("OK", WithID("close"), WithButtonVariant("success"))
	return []any{container, button}
}

func builtinWidgetConfigWelcome() *WidgetClassConfig {
	css := welcomeDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigWelcome() *DOMNodeClassConfig {
	css := welcomeDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}
