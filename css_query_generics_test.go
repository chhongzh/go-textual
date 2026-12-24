package textual

import (
	"errors"
	"reflect"
	"testing"
)

func TestDOMQueryGenericAccessors(t *testing.T) {
	root := newDOMTestNode(WithDOMID("root"), WithDOMClasses("top"))
	alpha := newDOMTestNode(WithDOMID("alpha"), WithDOMClasses("item"))
	beta := newDOMTestNode(WithDOMID("beta"), WithDOMClasses("item special"))
	gamma := newDOMTestNode(WithDOMID("gamma"), WithDOMClasses("other"))
	delta := newDOMTestPseudoNode(WithDOMID("delta"))
	domTestMustAdd(t, root, alpha, beta, gamma)
	domTestMustAdd(t, gamma, delta)

	items, queryErr := root.Query(".item")
	if queryErr != nil {
		t.Fatalf("Query(.item): %v", queryErr)
	}
	if got, err := items.FirstAs[*DomTestNode](); err != nil || got != alpha {
		t.Errorf("FirstAs() = (%v, %v), want alpha", got, err)
	}
	if got, err := items.LastAs[*DomTestNode](); err != nil || got != beta {
		t.Errorf("LastAs() = (%v, %v), want beta", got, err)
	}
	if _, err := items.OnlyOneAs[*DomTestNode](); err == nil {
		t.Error("OnlyOneAs() with two matches returned no error")
	} else {
		var tooMany *TooManyMatches
		if !errors.As(err, &tooMany) {
			t.Errorf("OnlyOneAs() error = %T, want *TooManyMatches", err)
		}
	}

	single, queryErr := root.Query("#beta")
	if queryErr != nil {
		t.Fatalf("Query(#beta): %v", queryErr)
	}
	if got, err := single.OnlyOneAs[*DomTestNode](); err != nil || got != beta {
		t.Errorf("OnlyOneAs() = (%v, %v), want beta", got, err)
	}
	if got, err := single.FirstAs[*DomTestNode](); err != nil || got != beta {
		t.Errorf("FirstAs(#beta) = (%v, %v), want beta", got, err)
	}
	if got, err := single.LastAs[*DomTestNode](); err != nil || got != beta {
		t.Errorf("LastAs(#beta) = (%v, %v), want beta", got, err)
	}
	// Wrong type.
	if got, err := single.FirstAs[*DomTestPseudoNode](); err == nil {
		t.Errorf("FirstAs(wrong type) = (%v, nil), want error", got)
	} else {
		var wrongType *WrongType
		if !errors.As(err, &wrongType) {
			t.Errorf("FirstAs(wrong type) error = %T, want *WrongType", err)
		}
	}
	if _, err := single.LastAs[*DomTestPseudoNode](); err == nil {
		t.Error("LastAs(wrong type) returned no error")
	}
	if _, err := single.OnlyOneAs[*DomTestPseudoNode](); err == nil {
		t.Error("OnlyOneAs(wrong type) returned no error")
	}

	// Empty query errors.
	empty, queryErr := root.Query(".missing")
	if queryErr != nil {
		t.Fatalf("Query(.missing): %v", queryErr)
	}
	for name, accessor := range map[string]func() error{
		"FirstAs":   func() error { _, err := empty.FirstAs[*DomTestNode](); return err },
		"LastAs":    func() error { _, err := empty.LastAs[*DomTestNode](); return err },
		"OnlyOneAs": func() error { _, err := empty.OnlyOneAs[*DomTestNode](); return err },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("%s panicked: %v", name, recovered)
				}
			}()
			err := accessor()
			if err == nil {
				t.Fatalf("%s returned no error", name)
			}
			var noMatches *NoMatches
			if !errors.As(err, &noMatches) {
				t.Errorf("%s error = %T, want *NoMatches", name, err)
			}
		})
	}

	// ResultsAs / AllAs filter by type and yield typed values.
	var itemIDs []string
	for node := range items.ResultsAs[*DomTestNode]() {
		itemIDs = append(itemIDs, node.ID())
	}
	if !reflect.DeepEqual(itemIDs, []string{"alpha", "beta"}) {
		t.Errorf("ResultsAs[*DomTestNode] = %v, want [alpha beta]", itemIDs)
	}
	all, queryErr := root.Query(nil)
	if queryErr != nil {
		t.Fatalf("Query(nil): %v", queryErr)
	}
	var allIDs []string
	for node := range all.AllAs[*DomTestNode]() {
		allIDs = append(allIDs, node.ID())
	}
	if !reflect.DeepEqual(allIDs, []string{"alpha", "beta", "gamma"}) {
		t.Errorf("AllAs[*DomTestNode] = %v, want [alpha beta gamma]", allIDs)
	}
	var pseudoIDs []string
	for node := range all.ResultsAs[*DomTestPseudoNode]() {
		pseudoIDs = append(pseudoIDs, node.ID())
	}
	if !reflect.DeepEqual(pseudoIDs, []string{"delta"}) {
		t.Errorf("ResultsAs[*DomTestPseudoNode] = %v, want [delta]", pseudoIDs)
	}
	// Interface type parameter yields matching nodes.
	type ident interface{ ID() string }
	var domNodeIDs []string
	for node := range items.AllAs[ident]() {
		domNodeIDs = append(domNodeIDs, node.ID())
	}
	if !reflect.DeepEqual(domNodeIDs, []string{"alpha", "beta"}) {
		t.Errorf("AllAs[ident] = %v, want [alpha beta]", domNodeIDs)
	}
	// Early stop in the iterator.
	stopped := 0
	for range all.ResultsAs[*DomTestNode]() {
		stopped++
		break
	}
	if stopped != 1 {
		t.Errorf("ResultsAs early stop iterations = %d, want 1", stopped)
	}

	// NodesAs returns a typed slice.
	nodes := items.NodesAs[*DomTestNode]()
	if len(nodes) != 2 || nodes[0] != alpha || nodes[1] != beta {
		t.Errorf("NodesAs[*DomTestNode] = %v", nodes)
	}
	if got := all.NodesAs[*DomTestPseudoNode](); len(got) != 1 || got[0] != delta {
		t.Errorf("NodesAs[*DomTestPseudoNode] = %v", got)
	}
	if got := all.NodesAs[*Label](); len(got) != 0 {
		t.Errorf("NodesAs[*Label] = %v, want empty", got)
	}

	// AtAs supports negative indexes and returns WrongType for a mismatch.
	if got, err := items.AtAs[*DomTestNode](0); err != nil || got != alpha {
		t.Errorf("AtAs(0) = (%v, %v), want alpha", got, err)
	}
	if got, err := items.AtAs[*DomTestNode](-1); err != nil || got != beta {
		t.Errorf("AtAs(-1) = (%v, %v), want beta", got, err)
	}
	if _, err := items.AtAs[*DomTestPseudoNode](0); err == nil {
		t.Error("AtAs(wrong type) returned no error")
	} else {
		var wrongType *WrongType
		if !errors.As(err, &wrongType) {
			t.Errorf("AtAs(wrong type) error = %T, want *WrongType", err)
		}
	}
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Error("AtAs(out of range) did not panic")
			}
		}()
		_, _ = items.AtAs[*DomTestNode](10)
	}()

	// Nil DOMQuery.
	var nilQuery *DOMQuery
	if _, err := nilQuery.FirstAs[*DomTestNode](); err == nil {
		t.Error("nil FirstAs returned no error")
	} else if _, ok := errors.AsType[*QueryError](err); !ok {
		t.Errorf("nil FirstAs error = %T, want *QueryError", err)
	}
	if _, err := nilQuery.OnlyOneAs[*DomTestNode](); err == nil {
		t.Error("nil OnlyOneAs returned no error")
	}
	if _, err := nilQuery.LastAs[*DomTestNode](); err == nil {
		t.Error("nil LastAs returned no error")
	}
	if got := nilQuery.NodesAs[*DomTestNode](); got != nil {
		t.Errorf("nil NodesAs = %v", got)
	}
	count := 0
	for range nilQuery.ResultsAs[*DomTestNode]() {
		count++
	}
	if count != 0 {
		t.Errorf("nil ResultsAs yielded %d nodes", count)
	}
	for range nilQuery.AllAs[*DomTestNode]() {
		count++
	}
	if count != 0 {
		t.Errorf("nil AllAs yielded %d nodes", count)
	}
}

func TestQueryAsNilNode(t *testing.T) {
	var target *DomTestNode
	value, queryErr := queryAs[*DomTestNode](nil, "node")
	if value != target {
		t.Errorf("queryAs(nil) value = %v, want nil", value)
	}
	if queryErr == nil {
		t.Fatal("queryAs(nil) returned no error")
	}
	var wrongType *WrongType
	if !errors.As(queryErr, &wrongType) {
		t.Errorf("queryAs(nil) error = %T, want *WrongType", queryErr)
	}
	if node := newDOMTestNode(WithDOMID("ok")); true {
		value, err := queryAs[*DomTestNode](node, "node")
		if err != nil || value != node {
			t.Errorf("queryAs(node) = (%v, %v), want node", value, err)
		}
	}
}
