package textual

// This file is the Go counterpart of textual/types.py.
//
// In Python, types.py is a pure re-export module: it imports a number of
// public names from elsewhere so that they appear in the `textual.types`
// namespace, and declares __all__. Go has a single package namespace and no
// re-export mechanism, so the declarations listed in Python's __all__ live in
// the files that own them:
//
//	ActionParseResult          -> actions.go        (textual/actions.py)
//	Animatable                 -> animator.go       (textual/_animator.py)
//	AnimationLevel             -> types_internal.go (textual/_types.py)
//	CallbackType               -> types_internal.go (textual/_types.py)
//	CSSPathError               -> path.go           (textual/_path.py)
//	CSSPathType                -> path.go           (textual/_path.py)
//	DirEntry                   -> widgets_directory_tree.go
//	Direction                  -> widget_navigation.go
//	DuplicateID                -> widgets_option_list.go
//	EasingFunction             -> animator.go
//	IgnoreReturnCallbackType   -> types_internal.go (textual/_types.py)
//	InputValidationOn          -> widgets_input.go
//	MessageTarget              -> types_internal.go (textual/_types.py)
//	NoActiveAppError           -> context.go        (textual/_context.py)
//	NoSelection                -> widgets_select.go
//	OptionDoesNotExist         -> widgets_option_list.go
//	OptionListContent          -> widgets_option_list.go
//	PlaceholderVariant         -> widgets_placeholder.go
//	RenderStyles               -> css_styles.go     (textual/css/styles.py)
//	SelectType                 -> widgets_select.go
//	UnusedParameter            -> types_internal.go (textual/_types.py)
//	WatchCallbackType          -> types_internal.go (textual/_types.py)
//
// The types that originate in textual/_types.py are declared in
// types_internal.go; the remaining names are declared by the ports of the
// modules that define them to avoid duplicate declarations in the package.
