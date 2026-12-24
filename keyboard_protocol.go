package textual

// keyboard_protocol.go corresponds to textual/_keyboard_protocol.py.
//
// The two tables defined by the Python module:
//
//	FUNCTIONAL_KEYS         -> FunctionalKeys (map[string]string)
//	MODIFIER_FUNCTIONAL_KEYS -> ModifierFunctionalKeys (map[string]struct{})
//
// are declared in xterm_parser.go, which is the only consumer of the kitty
// keyboard protocol functional key definitions. They are intentionally not
// redeclared here to avoid duplicate declarations in the package.
