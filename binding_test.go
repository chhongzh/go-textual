package textual

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func mustBindingsMap(t *testing.T, bindings ...BindingType) *BindingsMap {
	t.Helper()
	result, err := NewBindingsMap(bindings...)
	if err != nil {
		t.Fatalf("NewBindingsMap(%v) error: %v", bindings, err)
	}
	return result
}

func TestBindingDefaultsAndOptions(t *testing.T) {
	binding := NewBinding("a", "act")
	if binding.Key != "a" || binding.Action != "act" {
		t.Fatalf("unexpected key/action: %+v", binding)
	}
	if !binding.Show {
		t.Fatalf("NewBinding should default Show to true")
	}
	if binding.Description != "" || binding.KeyDisplay != nil || binding.Priority ||
		binding.Tooltip != "" || binding.ID != nil || binding.System || binding.Group != nil {
		t.Fatalf("unexpected defaults: %+v", binding)
	}

	group := BindingGroup{Description: "Navigation", Compact: true}
	binding = NewBinding("ctrl+q", "quit",
		WithBindingDescription("Quit the app"),
		WithBindingShow(false),
		WithBindingKeyDisplay("^Q"),
		WithBindingPriority(true),
		WithBindingTooltip("Quit now"),
		WithBindingID("app.quit"),
		WithBindingSystem(true),
		WithBindingGroup(group),
	)
	if binding.Description != "Quit the app" || binding.Show || !binding.Priority || !binding.System {
		t.Fatalf("options not applied: %+v", binding)
	}
	if binding.KeyDisplay == nil || *binding.KeyDisplay != "^Q" {
		t.Fatalf("key display = %v", binding.KeyDisplay)
	}
	if binding.ID == nil || *binding.ID != "app.quit" {
		t.Fatalf("id = %v", binding.ID)
	}
	if binding.Tooltip != "Quit now" {
		t.Fatalf("tooltip = %q", binding.Tooltip)
	}
	if binding.Group == nil || *binding.Group != group {
		t.Fatalf("group = %+v", binding.Group)
	}
	// The group is copied into the binding.
	group.Description = "Changed"
	if binding.Group.Description != "Navigation" {
		t.Fatalf("group should be copied, got %+v", binding.Group)
	}
}

func TestBindingParseKey(t *testing.T) {
	tests := []struct {
		key       string
		modifiers []string
		actual    string
	}{
		{"a", []string{}, "a"},
		{"ctrl+a", []string{"ctrl"}, "a"},
		{"ctrl+shift+a", []string{"ctrl", "shift"}, "a"},
		{"", []string{}, ""},
		{"+", []string{""}, ""},
		{"ctrl+shift+left", []string{"ctrl", "shift"}, "left"},
	}
	for _, test := range tests {
		modifiers, key := (Binding{Key: test.key}).ParseKey()
		if !reflect.DeepEqual(modifiers, test.modifiers) || key != test.actual {
			t.Errorf("ParseKey(%q) = (%v, %q), want (%v, %q)",
				test.key, modifiers, key, test.modifiers, test.actual)
		}
	}
}

func TestBindingWithKeyAndEqual(t *testing.T) {
	original := NewBinding("a", "act",
		WithBindingDescription("Desc"),
		WithBindingKeyDisplay("A"),
		WithBindingID("id1"),
		WithBindingGroup(NewBindingGroup("Group", true)),
	)
	display := "B"
	updated := original.WithKey("b", &display)
	if original.Key != "a" || original.KeyDisplay == nil || *original.KeyDisplay != "A" {
		t.Fatalf("original binding mutated: %+v", original)
	}
	if updated.Key != "b" || updated.KeyDisplay == nil || *updated.KeyDisplay != "B" {
		t.Fatalf("WithKey result: %+v", updated)
	}
	if !updated.Equal(NewBinding("b", "act",
		WithBindingDescription("Desc"),
		WithBindingKeyDisplay("B"),
		WithBindingID("id1"),
		WithBindingGroup(NewBindingGroup("Group", true)),
	)) {
		t.Fatalf("Equal should compare values")
	}
	cleared := original.WithKey("a", nil)
	if cleared.KeyDisplay != nil {
		t.Fatalf("WithKey(nil) should clear key display, got %v", cleared.KeyDisplay)
	}

	base := NewBinding("a", "act", WithBindingDescription("d"))
	otherDisplay := "x"
	variants := []Binding{
		NewBinding("b", "act"),
		NewBinding("a", "other"),
		NewBinding("a", "act", WithBindingDescription("x")),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingShow(false)),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingKeyDisplay(otherDisplay)),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingPriority(true)),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingTooltip("tip")),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingID("id")),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingSystem(true)),
		NewBinding("a", "act", WithBindingDescription("d"), WithBindingGroup(NewBindingGroup("g"))),
	}
	for index, variant := range variants {
		if base.Equal(variant) || variant.Equal(base) {
			t.Errorf("variant %d should not equal base: %+v", index, variant)
		}
	}
	groupBinding := NewBinding("a", "act", WithBindingGroup(NewBindingGroup("g", false)))
	groupBindingOther := NewBinding("a", "act", WithBindingGroup(NewBindingGroup("g", true)))
	if groupBinding.Equal(groupBindingOther) {
		t.Errorf("bindings with different groups should not be equal")
	}
}

func TestMakeBindings(t *testing.T) {
	type wantBinding struct {
		key, action, description string
		show                     bool
	}
	tests := []struct {
		name    string
		input   []BindingType
		want    []wantBinding
		wantErr string
	}{
		{
			name:  "compound binding",
			input: []BindingType{NewBinding("a,b", "action1", WithBindingDescription("description1"))},
			want: []wantBinding{
				{"a", "action1", "description1", true},
				{"b", "action1", "description1", true},
			},
		},
		{
			name:  "spaced list",
			input: []BindingType{NewBinding(" d   , e ", "action3", WithBindingDescription("description3"))},
			want: []wantBinding{
				{"d", "action3", "description3", true},
				{"e", "action3", "description3", true},
			},
		},
		{
			name:  "single character normalization",
			input: []BindingType{NewBinding("?,space", "help")},
			want: []wantBinding{
				{"question_mark", "help", "", false},
				{"space", "help", "", false},
			},
		},
		{
			name:  "punctuation normalized",
			input: []BindingType{NewBinding(".,!", "act")},
			want: []wantBinding{
				{"full_stop", "act", "", false},
				{"exclamation_mark", "act", "", false},
			},
		},
		{
			name:  "uppercase single char kept",
			input: []BindingType{NewBinding("A", "act")},
			want:  []wantBinding{{"A", "act", "", false}},
		},
		{
			name:  "modifier key kept",
			input: []BindingType{NewBinding("ctrl+a", "act")},
			want:  []wantBinding{{"ctrl+a", "act", "", false}},
		},
		{
			name:  "show requires description",
			input: []BindingType{NewBinding("x", "act", WithBindingShow(true))},
			want:  []wantBinding{{"x", "act", "", false}},
		},
		{
			name:  "show false hides described binding",
			input: []BindingType{NewBinding("x", "act", WithBindingDescription("Desc"), WithBindingShow(false))},
			want:  []wantBinding{{"x", "act", "Desc", false}},
		},
		{
			name:  "tuple 2",
			input: []BindingType{BindingTuple2{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "tuple 3",
			input: []BindingType{BindingTuple3{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:  "array 2",
			input: []BindingType{[2]string{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "array 3",
			input: []BindingType{[3]string{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:  "string slice 2",
			input: []BindingType{[]string{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "string slice 3",
			input: []BindingType{[]string{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:    "empty binding",
			input:   []BindingType{NewBinding(",,,", "foo", WithBindingDescription("Broken"))},
			wantErr: "Can not bind empty string in ',,,'",
		},
		{
			name:    "empty binding with spaces",
			input:   []BindingType{NewBinding(", ,", "foo", WithBindingDescription("Broken"))},
			wantErr: "Can not bind empty string in ', ,'",
		},
		{
			name:    "short tuple",
			input:   []BindingType{[]string{"a"}},
			wantErr: "BINDINGS must contain a tuple of two or three strings, not ('a',)",
		},
		{
			name:    "long tuple",
			input:   []BindingType{[]string{"a", "action", "description", "too much"}},
			wantErr: "BINDINGS must contain a tuple of two or three strings, not ('a', 'action', 'description', 'too much')",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := MakeBindings(test.input)
			if test.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error %q, got nil", test.wantErr)
				}
				if err.Error() != test.wantErr {
					t.Fatalf("error = %q, want %q", err.Error(), test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(test.want) {
				t.Fatalf("got %d bindings, want %d: %+v", len(got), len(test.want), got)
			}
			for index, want := range test.want {
				binding := got[index]
				if binding.Key != want.key || binding.Action != want.action ||
					binding.Description != want.description || binding.Show != want.show {
					t.Errorf("binding %d = %+v, want %+v", index, binding, want)
				}
			}
		})
	}
}

func TestMakeBindingsErrorsAreTyped(t *testing.T) {
	if _, err := MakeBindings([]BindingType{[]string{"a"}}); err == nil {
		t.Fatal("expected error")
	} else {
		var bindingError *BindingError
		if !errors.As(err, &bindingError) {
			t.Fatalf("expected *BindingError, got %T", err)
		}
	}
	if _, err := MakeBindings([]BindingType{NewBinding(", ,", "foo")}); err == nil {
		t.Fatal("expected error")
	} else {
		var invalidBinding *InvalidBinding
		if !errors.As(err, &invalidBinding) {
			t.Fatalf("expected *InvalidBinding, got %T", err)
		}
	}
	if _, err := MakeBindings([]BindingType{42}); err == nil {
		t.Fatal("expected error for unsupported binding type")
	}
}

func TestBindingsMapLookup(t *testing.T) {
	BINDING1 := NewBinding("a,b", "action1", WithBindingDescription("description1"))
	BINDING2 := NewBinding("c", "action2", WithBindingDescription("description2"))
	BINDING3 := NewBinding(" d   , e ", "action3", WithBindingDescription("description3"))

	bindings := mustBindingsMap(t, BINDING1, BINDING2)
	b, err := bindings.GetBindingsForKey("b")
	if err != nil {
		t.Fatalf("lookup b: %v", err)
	}
	wantB := []Binding{NewBinding("b", "action1", WithBindingDescription("description1"))}
	if !reflect.DeepEqual(b, wantB) {
		t.Errorf("bindings for b = %+v, want %+v", b, wantB)
	}
	c, err := bindings.GetBindingsForKey("c")
	if err != nil {
		t.Fatalf("lookup c: %v", err)
	}
	wantC := []Binding{NewBinding("c", "action2", WithBindingDescription("description2"))}
	if !reflect.DeepEqual(c, wantC) {
		t.Errorf("bindings for c = %+v, want %+v", c, wantC)
	}
	if _, lookupErr := bindings.GetBindingsForKey("control+meta+alt+shift+super+hyper+t"); lookupErr == nil {
		t.Fatal("expected NoBinding error")
	} else {
		var noBinding *NoBinding
		if !errors.As(lookupErr, &noBinding) {
			t.Fatalf("expected *NoBinding, got %T", lookupErr)
		}
		if lookupErr.Error() != "No binding for control+meta+alt+shift+super+hyper+t" {
			t.Errorf("message = %q", lookupErr.Error())
		}
	}

	more := mustBindingsMap(t, BINDING1, BINDING2, BINDING3)
	d, err := more.GetBindingsForKey("d")
	if err != nil {
		t.Fatalf("lookup d: %v", err)
	}
	e, err := more.GetBindingsForKey("e")
	if err != nil {
		t.Fatalf("lookup e: %v", err)
	}
	if d[0].Action != e[0].Action || d[0].Action != "action3" {
		t.Errorf("spaced list actions differ: %q vs %q", d[0].Action, e[0].Action)
	}
}

func TestBindingsMapMerge(t *testing.T) {
	binding1 := NewBinding("a,b", "action1", WithBindingDescription("description1"))
	binding2 := NewBinding("c", "action2", WithBindingDescription("description2"))
	bindings := mustBindingsMap(t, binding1, binding2)

	left := mustBindingsMap(t, binding1)
	right := mustBindingsMap(t, binding2)
	merged := BindingsMapMerge([]*BindingsMap{left, right})
	if !reflect.DeepEqual(merged.KeyToBindings, bindings.KeyToBindings) {
		t.Errorf("simple merge = %+v, want %+v", merged.KeyToBindings, bindings.KeyToBindings)
	}
	if !reflect.DeepEqual(merged.Keys(), []string{"a", "b", "c"}) {
		t.Errorf("merged keys = %v", merged.Keys())
	}

	another := NewBinding("a", "another_action", WithBindingDescription("another_description"))
	leftOverlap := mustBindingsMap(t, binding1)
	mergedOverlap := BindingsMapMerge([]*BindingsMap{leftOverlap, mustBindingsMap(t, another)})
	want := map[string][]Binding{
		"a": {
			NewBinding("a", "action1", WithBindingDescription("description1")),
			another,
		},
		"b": {NewBinding("b", "action1", WithBindingDescription("description1"))},
	}
	if !reflect.DeepEqual(mergedOverlap.KeyToBindings, want) {
		t.Errorf("overlap merge = %+v, want %+v", mergedOverlap.KeyToBindings, want)
	}
	if !reflect.DeepEqual(mergedOverlap.Keys(), []string{"a", "b"}) {
		t.Errorf("overlap merge keys = %v", mergedOverlap.Keys())
	}
	// MergeBindings is an alias.
	alias := MergeBindings([]*BindingsMap{left, right})
	if !reflect.DeepEqual(alias.KeyToBindings, bindings.KeyToBindings) {
		t.Errorf("MergeBindings alias differs: %+v", alias.KeyToBindings)
	}
}

func TestBindingsMapFromKeysAndCopy(t *testing.T) {
	bindings := map[string][]Binding{
		"z": {NewBinding("z", "zact")},
		"a": {NewBinding("a", "aact")},
		"m": {NewBinding("m", "mact")},
	}
	fromKeys := BindingsMapFromKeys(bindings)
	if got := fromKeys.Keys(); !reflect.DeepEqual(got, []string{"a", "m", "z"}) {
		t.Errorf("FromKeys order = %v, want sorted", got)
	}
	entries := []BindingKeyEntry{
		{Key: "z", Bindings: []Binding{NewBinding("z", "zact")}},
		{Key: "a", Bindings: []Binding{NewBinding("a", "aact")}},
	}
	ordered := BindingsMapFromKeysOrdered(entries)
	if got := ordered.Keys(); !reflect.DeepEqual(got, []string{"z", "a"}) {
		t.Errorf("FromKeysOrdered order = %v", got)
	}

	copied := ordered.Copy()
	if !reflect.DeepEqual(copied.Iter(), ordered.Iter()) {
		t.Errorf("copy differs")
	}
	delete(copied.KeyToBindings, "z")
	if _, err := ordered.GetBindingsForKey("z"); err != nil {
		t.Errorf("deleting from copy modified original: %v", err)
	}
	if got := copied.Keys(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("copy keys after delete = %v", got)
	}
}

func TestBindingsMapIterAndShownKeys(t *testing.T) {
	var bindings []BindingType
	var shownCount int
	for index := 0; index < 26; index++ {
		key := string(rune('a' + index))
		show := index%2 == 1
		if show {
			shownCount++
		}
		bindings = append(bindings, NewBinding(key, "action_"+key,
			WithBindingDescription("Emits "+key), WithBindingShow(show)))
	}
	collection := mustBindingsMap(t, bindings...)
	shown := collection.ShownKeys()
	if len(shown) != shownCount {
		t.Fatalf("shown keys = %d, want %d", len(shown), shownCount)
	}
	for _, binding := range shown {
		if !binding.Show {
			t.Errorf("ShownKeys returned hidden binding %+v", binding)
		}
	}
	pairs := collection.Iter()
	if len(pairs) != 26 {
		t.Fatalf("Iter returned %d pairs, want 26", len(pairs))
	}
	for index, pair := range pairs {
		wantKey := string(rune('a' + index))
		if pair.Key != wantKey || pair.Binding.Key != wantKey {
			t.Errorf("pair %d = %+v, want key %q", index, pair, wantKey)
		}
	}
	// The order of ShownKeys follows insertion order.
	shownOrder := make([]string, 0, len(shown))
	for _, binding := range shown {
		shownOrder = append(shownOrder, binding.Key)
	}
	if !reflect.DeepEqual(shownOrder, []string{"b", "d", "f", "h", "j", "l", "n", "p", "r", "t", "v", "x", "z"}) {
		t.Errorf("shown order = %v", shownOrder)
	}
}

func TestBindingsMapBind(t *testing.T) {
	bindings, err := NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	bindings.Bind("x, y", "act", WithBindingDescription("Desc"), WithBindingPriority(true))
	if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Fatalf("keys = %v", got)
	}
	x, err := bindings.GetBindingsForKey("x")
	if err != nil {
		t.Fatalf("lookup x: %v", err)
	}
	if len(x) != 1 || x[0].Key != "x" || x[0].Action != "act" || x[0].Description != "Desc" ||
		!x[0].Show || !x[0].Priority {
		t.Errorf("bound binding = %+v", x)
	}

	noDescription, err := NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	noDescription.Bind("q", "quit")
	q, _ := noDescription.GetBindingsForKey("q")
	if len(q) != 1 || q[0].Show {
		t.Errorf("binding without description should not show: %+v", q)
	}

	// Bind does not normalize single-character keys (unlike MakeBindings).
	punct, err := NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	punct.Bind("?", "help")
	if _, lookupErr := punct.GetBindingsForKey("?"); lookupErr != nil {
		t.Errorf("Bind should keep raw key: %v", lookupErr)
	}

	// Explicit show false option.
	hidden, err := NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	hidden.Bind("h", "hide", WithBindingDescription("Hidden"), WithBindingShow(false))
	h, _ := hidden.GetBindingsForKey("h")
	if len(h) != 1 || h[0].Show {
		t.Errorf("WithBindingShow(false) ignored: %+v", h)
	}
}

func TestBindingsMapZeroValue(t *testing.T) {
	var bindings BindingsMap
	bindings.Bind("a", "act", WithBindingDescription("A"))
	if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("zero value keys = %v", got)
	}
	// Keys added directly to KeyToBindings still work (sorted after known keys).
	bindings.KeyToBindings["b"] = []Binding{NewBinding("b", "bact")}
	if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("keys with direct map insertion = %v", got)
	}
}

func summarizeKeymap(m *BindingsMap) map[string][]string {
	result := map[string][]string{}
	for _, key := range m.Keys() {
		for _, binding := range m.KeyToBindings[key] {
			id := "<nil>"
			if binding.ID != nil {
				id = *binding.ID
			}
			result[key] = append(result[key], binding.Action+":"+id)
		}
	}
	return result
}

func TestBindingsMapApplyKeymap(t *testing.T) {
	increment := NewBinding("i,up", "increment", WithBindingID("app.increment"))
	decrement := NewBinding("d,down", "decrement", WithBindingID("app.decrement"))

	t.Run("replace old binding", func(t *testing.T) {
		bindings := mustBindingsMap(t, increment, decrement)
		result := bindings.ApplyKeymap(Keymap{"app.increment": "right,k"})
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
		if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"d", "down", "right", "k"}) {
			t.Errorf("keys = %v", got)
		}
		// Both original keys with the ID are processed, so the new bindings
		// are added twice (matching Python's apply_keymap).
		want := map[string][]string{
			"d":     {"decrement:app.decrement"},
			"down":  {"decrement:app.decrement"},
			"right": {"increment:app.increment", "increment:app.increment"},
			"k":     {"increment:app.increment", "increment:app.increment"},
		}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		for _, key := range []string{"right", "k"} {
			for _, binding := range bindings.KeyToBindings[key] {
				if binding.Key != key || binding.KeyDisplay != nil {
					t.Errorf("with_key result = %+v", binding)
				}
			}
		}
	})

	t.Run("clash with unkeyed binding", func(t *testing.T) {
		bindings := mustBindingsMap(t, increment, decrement)
		result := bindings.ApplyKeymap(Keymap{"app.increment": "d"})
		want := map[string][]string{
			"down": {"decrement:app.decrement"},
			"d":    {"increment:app.increment", "increment:app.increment"},
		}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 1 {
			t.Fatalf("clashes = %+v, want 1", result.ClashedBindings)
		}
		clash := result.ClashedBindings[0]
		if clash.Key != "d" || clash.Action != "increment" || clash.ID == nil || *clash.ID != "app.increment" {
			t.Errorf("clash = %+v", clash)
		}
		if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"down", "d"}) {
			t.Errorf("order = %v", got)
		}
	})

	t.Run("clash with binding without id", func(t *testing.T) {
		bindings := mustBindingsMap(t,
			NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")),
			NewBinding("b", "act", WithBindingDescription("desc")),
		)
		result := bindings.ApplyKeymap(Keymap{"id1": "b"})
		want := map[string][]string{"b": {"act:id1"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 1 || result.ClashedBindings[0].Key != "b" || result.ClashedBindings[0].ID != nil {
			t.Errorf("clashes = %+v", result.ClashedBindings)
		}
	})

	t.Run("swap ids have no clash", func(t *testing.T) {
		bindings := mustBindingsMap(t,
			NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")),
			NewBinding("b", "act", WithBindingDescription("desc"), WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(Keymap{"id1": "b", "id2": "a"})
		want := map[string][]string{"b": {"act:id1"}, "a": {"act:id2"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("multiple keymap keys", func(t *testing.T) {
		bindings := mustBindingsMap(t, NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")))
		result := bindings.ApplyKeymap(Keymap{"id1": "x,y"})
		want := map[string][]string{"x": {"act:id1"}, "y": {"act:id1"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("empty keymap value is ignored", func(t *testing.T) {
		bindings := mustBindingsMap(t, NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")))
		result := bindings.ApplyKeymap(Keymap{"id1": ""})
		want := map[string][]string{"a": {"act:id1"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("unknown id is a noop", func(t *testing.T) {
		bindings := mustBindingsMap(t, increment, decrement)
		result := bindings.ApplyKeymap(Keymap{"this.is.an.unknown.id": "d"})
		want := map[string][]string{
			"i":    {"increment:app.increment"},
			"up":   {"increment:app.increment"},
			"d":    {"decrement:app.decrement"},
			"down": {"decrement:app.decrement"},
		}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("id absent from keymap is treated as rebound", func(t *testing.T) {
		// Mirrors Python: keymap.get(id) returns None which differs from the
		// binding key, so the binding is treated as being rebound and is not
		// reported as a clash (but it is still removed when its key is used).
		bindings := mustBindingsMap(t,
			NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")),
			NewBinding("b", "act", WithBindingDescription("desc"), WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(Keymap{"id1": "b"})
		want := map[string][]string{"b": {"act:id1"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("same key leaves clashing ids", func(t *testing.T) {
		bindings := mustBindingsMap(t,
			NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")),
			NewBinding("b", "act", WithBindingDescription("desc"), WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(Keymap{"id1": "b", "id2": "b"})
		want := map[string][]string{"b": {"act:id1", "act:id2"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 2 {
			t.Errorf("clashes = %+v, want 2", result.ClashedBindings)
		}
	})

	t.Run("two ids moved without clash", func(t *testing.T) {
		bindings := mustBindingsMap(t,
			NewBinding("a", "act", WithBindingDescription("desc"), WithBindingID("id1")),
			NewBinding("b", "act", WithBindingDescription("desc"), WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(Keymap{"id1": "b", "id2": "c"})
		want := map[string][]string{"b": {"act:id1"}, "c": {"act:id2"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("nil keymap is a noop", func(t *testing.T) {
		bindings := mustBindingsMap(t, increment)
		result := bindings.ApplyKeymap(nil)
		if len(result.ClashedBindings) != 0 || !reflect.DeepEqual(bindings.Keys(), []string{"i", "up"}) {
			t.Errorf("nil keymap changed bindings: %v %+v", bindings.Keys(), result.ClashedBindings)
		}
	})
}

func TestActiveBindingAndKeymapResult(t *testing.T) {
	node := struct{ name string }{name: "node"}
	binding := NewBinding("q", "quit", WithBindingDescription("Quit"))
	active := ActiveBinding{Node: node, Binding: binding, Enabled: true, Tooltip: "Quit"}
	if active.Node != node || !active.Enabled || active.Tooltip != "Quit" || !active.Binding.Equal(binding) {
		t.Errorf("ActiveBinding fields not preserved: %+v", active)
	}
	if active.Node == nil {
		t.Errorf("ActiveBinding.Node should preserve a typed value")
	}

	result := KeymapApplyResult{ClashedBindings: []Binding{binding}}
	if len(result.ClashedBindings) != 1 {
		t.Errorf("unexpected result: %+v", result)
	}
}

func TestBindingErrorHelpers(t *testing.T) {
	if got := NewBindingError("boom").Error(); got != "boom" {
		t.Errorf("BindingError = %q", got)
	}
	if got := NewInvalidBinding("bad").Error(); got != "bad" {
		t.Errorf("InvalidBinding = %q", got)
	}
	if got := NewNoBinding("x").Error(); got != "No binding for x" {
		t.Errorf("NoBinding = %q", got)
	}
	if got := (&NoBinding{Key: "x", Message: "custom"}).Error(); got != "custom" {
		t.Errorf("NoBinding custom = %q", got)
	}
	if got := (&BindingError{Message: "b"}).Error(); got != "b" {
		t.Errorf("BindingError value = %q", got)
	}
	if got := NewBindingGroup("g").Compact; got {
		t.Errorf("NewBindingGroup default compact should be false")
	}
}

func TestBindingsMapErrorsFromConstructor(t *testing.T) {
	if _, err := NewBindingsMap([]string{"only"}); err == nil {
		t.Fatal("expected error from NewBindingsMap with invalid tuple")
	}
	if _, err := NewBindingsMap(NewBinding(",,,", "foo")); err == nil {
		t.Fatal("expected error from NewBindingsMap with invalid key")
	}
	// Valid: variadic binding values.
	m, err := NewBindingsMap(NewBinding("a", "act", WithBindingDescription("A")), BindingTuple2{"b", "be"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Keys(), ","); got != "a,b" {
		t.Errorf("keys = %q", got)
	}
}

func TestNewBindingsMapFromBindings(t *testing.T) {
	first := NewBinding("a", "first", WithBindingDescription("First"))
	second := NewBinding("b", "second")
	m := NewBindingsMapFromBindings(first, second)
	if got := strings.Join(m.Keys(), ","); got != "a,b" {
		t.Fatalf("keys = %q, want a,b", got)
	}
	bindings, err := m.GetBindingsForKey("a")
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 1 || bindings[0].Action != "first" || bindings[0].Description != "First" {
		t.Fatalf("bindings for a = %+v", bindings)
	}
	empty := NewBindingsMapFromBindings()
	if len(empty.Keys()) != 0 {
		t.Fatalf("empty map keys = %v", empty.Keys())
	}
}
