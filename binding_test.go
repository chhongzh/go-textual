package textual

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	txbinding "github.com/chhongzh/go-textualize/binding"
)

func mustBindingsMap(t *testing.T, bindings ...txbinding.BindingType) *txbinding.BindingsMap {
	t.Helper()
	result, err := txbinding.NewBindingsMap(bindings...)
	if err != nil {
		t.Fatalf("NewBindingsMap(%v) error: %v", bindings, err)
	}
	return result
}

func TestBindingDefaultsAndOptions(t *testing.T) {
	binding := txbinding.NewBinding("a", "act")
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

	group := txbinding.BindingGroup{Description: "Navigation", Compact: true}
	binding = txbinding.NewBinding("ctrl+q", "quit",
		txbinding.WithBindingDescription("Quit the app"),
		txbinding.WithBindingShow(false),
		txbinding.WithBindingKeyDisplay("^Q"),
		txbinding.WithBindingPriority(true),
		txbinding.WithBindingTooltip("Quit now"),
		txbinding.WithBindingID("app.quit"),
		txbinding.WithBindingSystem(true),
		txbinding.WithBindingGroup(group),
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
		modifiers, key := (txbinding.Binding{Key: test.key}).ParseKey()
		if !reflect.DeepEqual(modifiers, test.modifiers) || key != test.actual {
			t.Errorf("ParseKey(%q) = (%v, %q), want (%v, %q)",
				test.key, modifiers, key, test.modifiers, test.actual)
		}
	}
}

func TestBindingWithKeyAndEqual(t *testing.T) {
	original := txbinding.NewBinding("a", "act",
		txbinding.WithBindingDescription("Desc"),
		txbinding.WithBindingKeyDisplay("A"),
		txbinding.WithBindingID("id1"),
		txbinding.WithBindingGroup(txbinding.NewBindingGroup("Group", true)),
	)
	display := "B"
	updated := original.WithKey("b", &display)
	if original.Key != "a" || original.KeyDisplay == nil || *original.KeyDisplay != "A" {
		t.Fatalf("original binding mutated: %+v", original)
	}
	if updated.Key != "b" || updated.KeyDisplay == nil || *updated.KeyDisplay != "B" {
		t.Fatalf("WithKey result: %+v", updated)
	}
	if !updated.Equal(txbinding.NewBinding("b", "act",
		txbinding.WithBindingDescription("Desc"),
		txbinding.WithBindingKeyDisplay("B"),
		txbinding.WithBindingID("id1"),
		txbinding.WithBindingGroup(txbinding.NewBindingGroup("Group", true)),
	)) {
		t.Fatalf("Equal should compare values")
	}
	cleared := original.WithKey("a", nil)
	if cleared.KeyDisplay != nil {
		t.Fatalf("WithKey(nil) should clear key display, got %v", cleared.KeyDisplay)
	}

	base := txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"))
	otherDisplay := "x"
	variants := []txbinding.Binding{
		txbinding.NewBinding("b", "act"),
		txbinding.NewBinding("a", "other"),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("x")),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingKeyDisplay(otherDisplay)),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingPriority(true)),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingTooltip("tip")),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingID("id")),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingSystem(true)),
		txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("d"), txbinding.WithBindingGroup(txbinding.NewBindingGroup("g"))),
	}
	for index, variant := range variants {
		if base.Equal(variant) || variant.Equal(base) {
			t.Errorf("variant %d should not equal base: %+v", index, variant)
		}
	}
	groupBinding := txbinding.NewBinding("a", "act", txbinding.WithBindingGroup(txbinding.NewBindingGroup("g", false)))
	groupBindingOther := txbinding.NewBinding("a", "act", txbinding.WithBindingGroup(txbinding.NewBindingGroup("g", true)))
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
		input   []txbinding.BindingType
		want    []wantBinding
		wantErr string
	}{
		{
			name:  "compound binding",
			input: []txbinding.BindingType{txbinding.NewBinding("a,b", "action1", txbinding.WithBindingDescription("description1"))},
			want: []wantBinding{
				{"a", "action1", "description1", true},
				{"b", "action1", "description1", true},
			},
		},
		{
			name:  "spaced list",
			input: []txbinding.BindingType{txbinding.NewBinding(" d   , e ", "action3", txbinding.WithBindingDescription("description3"))},
			want: []wantBinding{
				{"d", "action3", "description3", true},
				{"e", "action3", "description3", true},
			},
		},
		{
			name:  "single character normalization",
			input: []txbinding.BindingType{txbinding.NewBinding("?,space", "help")},
			want: []wantBinding{
				{"question_mark", "help", "", false},
				{"space", "help", "", false},
			},
		},
		{
			name:  "punctuation normalized",
			input: []txbinding.BindingType{txbinding.NewBinding(".,!", "act")},
			want: []wantBinding{
				{"full_stop", "act", "", false},
				{"exclamation_mark", "act", "", false},
			},
		},
		{
			name:  "uppercase single char kept",
			input: []txbinding.BindingType{txbinding.NewBinding("A", "act")},
			want:  []wantBinding{{"A", "act", "", false}},
		},
		{
			name:  "modifier key kept",
			input: []txbinding.BindingType{txbinding.NewBinding("ctrl+a", "act")},
			want:  []wantBinding{{"ctrl+a", "act", "", false}},
		},
		{
			name:  "show requires description",
			input: []txbinding.BindingType{txbinding.NewBinding("x", "act", txbinding.WithBindingShow(true))},
			want:  []wantBinding{{"x", "act", "", false}},
		},
		{
			name:  "show false hides described binding",
			input: []txbinding.BindingType{txbinding.NewBinding("x", "act", txbinding.WithBindingDescription("Desc"), txbinding.WithBindingShow(false))},
			want:  []wantBinding{{"x", "act", "Desc", false}},
		},
		{
			name:  "tuple 2",
			input: []txbinding.BindingType{txbinding.BindingTuple2{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "tuple 3",
			input: []txbinding.BindingType{txbinding.BindingTuple3{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:  "array 2",
			input: []txbinding.BindingType{[2]string{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "array 3",
			input: []txbinding.BindingType{[3]string{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:  "string slice 2",
			input: []txbinding.BindingType{[]string{"c", "action2"}},
			want:  []wantBinding{{"c", "action2", "", false}},
		},
		{
			name:  "string slice 3",
			input: []txbinding.BindingType{[]string{"c", "action2", "description2"}},
			want:  []wantBinding{{"c", "action2", "description2", true}},
		},
		{
			name:    "empty binding",
			input:   []txbinding.BindingType{txbinding.NewBinding(",,,", "foo", txbinding.WithBindingDescription("Broken"))},
			wantErr: "Can not bind empty string in ',,,'",
		},
		{
			name:    "empty binding with spaces",
			input:   []txbinding.BindingType{txbinding.NewBinding(", ,", "foo", txbinding.WithBindingDescription("Broken"))},
			wantErr: "Can not bind empty string in ', ,'",
		},
		{
			name:    "short tuple",
			input:   []txbinding.BindingType{[]string{"a"}},
			wantErr: "BINDINGS must contain a tuple of two or three strings, not ('a',)",
		},
		{
			name:    "long tuple",
			input:   []txbinding.BindingType{[]string{"a", "action", "description", "too much"}},
			wantErr: "BINDINGS must contain a tuple of two or three strings, not ('a', 'action', 'description', 'too much')",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := txbinding.MakeBindings(test.input)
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
	if _, err := txbinding.MakeBindings([]txbinding.BindingType{[]string{"a"}}); err == nil {
		t.Fatal("expected error")
	} else {
		var bindingError *txbinding.BindingError
		if !errors.As(err, &bindingError) {
			t.Fatalf("expected *BindingError, got %T", err)
		}
	}
	if _, err := txbinding.MakeBindings([]txbinding.BindingType{txbinding.NewBinding(", ,", "foo")}); err == nil {
		t.Fatal("expected error")
	} else {
		var invalidBinding *txbinding.InvalidBinding
		if !errors.As(err, &invalidBinding) {
			t.Fatalf("expected *InvalidBinding, got %T", err)
		}
	}
	if _, err := txbinding.MakeBindings([]txbinding.BindingType{42}); err == nil {
		t.Fatal("expected error for unsupported binding type")
	}
}

func TestBindingsMapLookup(t *testing.T) {
	BINDING1 := txbinding.NewBinding("a,b", "action1", txbinding.WithBindingDescription("description1"))
	BINDING2 := txbinding.NewBinding("c", "action2", txbinding.WithBindingDescription("description2"))
	BINDING3 := txbinding.NewBinding(" d   , e ", "action3", txbinding.WithBindingDescription("description3"))

	bindings := mustBindingsMap(t, BINDING1, BINDING2)
	b, err := bindings.GetBindingsForKey("b")
	if err != nil {
		t.Fatalf("lookup b: %v", err)
	}
	wantB := []txbinding.Binding{txbinding.NewBinding("b", "action1", txbinding.WithBindingDescription("description1"))}
	if !reflect.DeepEqual(b, wantB) {
		t.Errorf("bindings for b = %+v, want %+v", b, wantB)
	}
	c, err := bindings.GetBindingsForKey("c")
	if err != nil {
		t.Fatalf("lookup c: %v", err)
	}
	wantC := []txbinding.Binding{txbinding.NewBinding("c", "action2", txbinding.WithBindingDescription("description2"))}
	if !reflect.DeepEqual(c, wantC) {
		t.Errorf("bindings for c = %+v, want %+v", c, wantC)
	}
	if _, lookupErr := bindings.GetBindingsForKey("control+meta+alt+shift+super+hyper+t"); lookupErr == nil {
		t.Fatal("expected NoBinding error")
	} else {
		var noBinding *txbinding.NoBinding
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
	binding1 := txbinding.NewBinding("a,b", "action1", txbinding.WithBindingDescription("description1"))
	binding2 := txbinding.NewBinding("c", "action2", txbinding.WithBindingDescription("description2"))
	bindings := mustBindingsMap(t, binding1, binding2)

	left := mustBindingsMap(t, binding1)
	right := mustBindingsMap(t, binding2)
	merged := txbinding.BindingsMapMerge([]*txbinding.BindingsMap{left, right})
	if !reflect.DeepEqual(merged.KeyToBindings, bindings.KeyToBindings) {
		t.Errorf("simple merge = %+v, want %+v", merged.KeyToBindings, bindings.KeyToBindings)
	}
	if !reflect.DeepEqual(merged.Keys(), []string{"a", "b", "c"}) {
		t.Errorf("merged keys = %v", merged.Keys())
	}

	another := txbinding.NewBinding("a", "another_action", txbinding.WithBindingDescription("another_description"))
	leftOverlap := mustBindingsMap(t, binding1)
	mergedOverlap := txbinding.BindingsMapMerge([]*txbinding.BindingsMap{leftOverlap, mustBindingsMap(t, another)})
	want := map[string][]txbinding.Binding{
		"a": {
			txbinding.NewBinding("a", "action1", txbinding.WithBindingDescription("description1")),
			another,
		},
		"b": {txbinding.NewBinding("b", "action1", txbinding.WithBindingDescription("description1"))},
	}
	if !reflect.DeepEqual(mergedOverlap.KeyToBindings, want) {
		t.Errorf("overlap merge = %+v, want %+v", mergedOverlap.KeyToBindings, want)
	}
	if !reflect.DeepEqual(mergedOverlap.Keys(), []string{"a", "b"}) {
		t.Errorf("overlap merge keys = %v", mergedOverlap.Keys())
	}
	// MergeBindings is an alias.
	alias := txbinding.MergeBindings([]*txbinding.BindingsMap{left, right})
	if !reflect.DeepEqual(alias.KeyToBindings, bindings.KeyToBindings) {
		t.Errorf("MergeBindings alias differs: %+v", alias.KeyToBindings)
	}
}

func TestBindingsMapFromKeysAndCopy(t *testing.T) {
	bindings := map[string][]txbinding.Binding{
		"z": {txbinding.NewBinding("z", "zact")},
		"a": {txbinding.NewBinding("a", "aact")},
		"m": {txbinding.NewBinding("m", "mact")},
	}
	fromKeys := txbinding.BindingsMapFromKeys(bindings)
	if got := fromKeys.Keys(); !reflect.DeepEqual(got, []string{"a", "m", "z"}) {
		t.Errorf("FromKeys order = %v, want sorted", got)
	}
	entries := []txbinding.BindingKeyEntry{
		{Key: "z", Bindings: []txbinding.Binding{txbinding.NewBinding("z", "zact")}},
		{Key: "a", Bindings: []txbinding.Binding{txbinding.NewBinding("a", "aact")}},
	}
	ordered := txbinding.BindingsMapFromKeysOrdered(entries)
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
	var bindings []txbinding.BindingType
	var shownCount int
	for index := 0; index < 26; index++ {
		key := string(rune('a' + index))
		show := index%2 == 1
		if show {
			shownCount++
		}
		bindings = append(bindings, txbinding.NewBinding(key, "action_"+key,
			txbinding.WithBindingDescription("Emits "+key), txbinding.WithBindingShow(show)))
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
	bindings, err := txbinding.NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	bindings.Bind("x, y", "act", txbinding.WithBindingDescription("Desc"), txbinding.WithBindingPriority(true))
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

	noDescription, err := txbinding.NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	noDescription.Bind("q", "quit")
	q, _ := noDescription.GetBindingsForKey("q")
	if len(q) != 1 || q[0].Show {
		t.Errorf("binding without description should not show: %+v", q)
	}

	// Bind does not normalize single-character keys (unlike MakeBindings).
	punct, err := txbinding.NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	punct.Bind("?", "help")
	if _, lookupErr := punct.GetBindingsForKey("?"); lookupErr != nil {
		t.Errorf("Bind should keep raw key: %v", lookupErr)
	}

	// Explicit show false option.
	hidden, err := txbinding.NewBindingsMap()
	if err != nil {
		t.Fatalf("NewBindingsMap: %v", err)
	}
	hidden.Bind("h", "hide", txbinding.WithBindingDescription("Hidden"), txbinding.WithBindingShow(false))
	h, _ := hidden.GetBindingsForKey("h")
	if len(h) != 1 || h[0].Show {
		t.Errorf("WithBindingShow(false) ignored: %+v", h)
	}
}

func TestBindingsMapZeroValue(t *testing.T) {
	var bindings txbinding.BindingsMap
	bindings.Bind("a", "act", txbinding.WithBindingDescription("A"))
	if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("zero value keys = %v", got)
	}
	// Keys added directly to KeyToBindings still work (sorted after known keys).
	bindings.KeyToBindings["b"] = []txbinding.Binding{txbinding.NewBinding("b", "bact")}
	if got := bindings.Keys(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("keys with direct map insertion = %v", got)
	}
}

func summarizeKeymap(m *txbinding.BindingsMap) map[string][]string {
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
	increment := txbinding.NewBinding("i,up", "increment", txbinding.WithBindingID("app.increment"))
	decrement := txbinding.NewBinding("d,down", "decrement", txbinding.WithBindingID("app.decrement"))

	t.Run("replace old binding", func(t *testing.T) {
		bindings := mustBindingsMap(t, increment, decrement)
		result := bindings.ApplyKeymap(txbinding.Keymap{"app.increment": "right,k"})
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
		result := bindings.ApplyKeymap(txbinding.Keymap{"app.increment": "d"})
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
			txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")),
			txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("desc")),
		)
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "b"})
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
			txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")),
			txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "b", "id2": "a"})
		want := map[string][]string{"b": {"act:id1"}, "a": {"act:id2"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("multiple keymap keys", func(t *testing.T) {
		bindings := mustBindingsMap(t, txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")))
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "x,y"})
		want := map[string][]string{"x": {"act:id1"}, "y": {"act:id1"}}
		if got := summarizeKeymap(bindings); !reflect.DeepEqual(got, want) {
			t.Errorf("bindings = %v, want %v", got, want)
		}
		if len(result.ClashedBindings) != 0 {
			t.Errorf("unexpected clashes: %+v", result.ClashedBindings)
		}
	})

	t.Run("empty keymap value is ignored", func(t *testing.T) {
		bindings := mustBindingsMap(t, txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")))
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": ""})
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
		result := bindings.ApplyKeymap(txbinding.Keymap{"this.is.an.unknown.id": "d"})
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
			txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")),
			txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "b"})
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
			txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")),
			txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "b", "id2": "b"})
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
			txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id1")),
			txbinding.NewBinding("b", "act", txbinding.WithBindingDescription("desc"), txbinding.WithBindingID("id2")),
		)
		result := bindings.ApplyKeymap(txbinding.Keymap{"id1": "b", "id2": "c"})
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
	binding := txbinding.NewBinding("q", "quit", txbinding.WithBindingDescription("Quit"))
	active := txbinding.ActiveBinding{Node: node, Binding: binding, Enabled: true, Tooltip: "Quit"}
	if active.Node != node || !active.Enabled || active.Tooltip != "Quit" || !active.Binding.Equal(binding) {
		t.Errorf("ActiveBinding fields not preserved: %+v", active)
	}
	if active.Node == nil {
		t.Errorf("ActiveBinding.Node should preserve a typed value")
	}

	result := txbinding.KeymapApplyResult{ClashedBindings: []txbinding.Binding{binding}}
	if len(result.ClashedBindings) != 1 {
		t.Errorf("unexpected result: %+v", result)
	}
}

func TestBindingErrorHelpers(t *testing.T) {
	if got := txbinding.NewBindingError("boom").Error(); got != "boom" {
		t.Errorf("BindingError = %q", got)
	}
	if got := txbinding.NewInvalidBinding("bad").Error(); got != "bad" {
		t.Errorf("InvalidBinding = %q", got)
	}
	if got := txbinding.NewNoBinding("x").Error(); got != "No binding for x" {
		t.Errorf("NoBinding = %q", got)
	}
	if got := (&txbinding.NoBinding{Key: "x", Message: "custom"}).Error(); got != "custom" {
		t.Errorf("NoBinding custom = %q", got)
	}
	if got := (&txbinding.BindingError{Message: "b"}).Error(); got != "b" {
		t.Errorf("BindingError value = %q", got)
	}
	if got := txbinding.NewBindingGroup("g").Compact; got {
		t.Errorf("NewBindingGroup default compact should be false")
	}
}

func TestBindingsMapErrorsFromConstructor(t *testing.T) {
	if _, err := txbinding.NewBindingsMap([]string{"only"}); err == nil {
		t.Fatal("expected error from NewBindingsMap with invalid tuple")
	}
	if _, err := txbinding.NewBindingsMap(txbinding.NewBinding(",,,", "foo")); err == nil {
		t.Fatal("expected error from NewBindingsMap with invalid key")
	}
	// Valid: variadic binding values.
	m, err := txbinding.NewBindingsMap(txbinding.NewBinding("a", "act", txbinding.WithBindingDescription("A")), txbinding.BindingTuple2{"b", "be"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m.Keys(), ","); got != "a,b" {
		t.Errorf("keys = %q", got)
	}
}

func TestNewBindingsMapFromBindings(t *testing.T) {
	first := txbinding.NewBinding("a", "first", txbinding.WithBindingDescription("First"))
	second := txbinding.NewBinding("b", "second")
	m := txbinding.NewBindingsMapFromBindings(first, second)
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
	empty := txbinding.NewBindingsMapFromBindings()
	if len(empty.Keys()) != 0 {
		t.Fatalf("empty map keys = %v", empty.Keys())
	}
}
