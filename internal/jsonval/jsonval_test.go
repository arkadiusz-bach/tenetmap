package jsonval

import "testing"

func TestEqualNilObjects(t *testing.T) {
	var none Dict
	if !Equal(none, none) {
		t.Fatal("two nil objects should be equal")
	}
	if Equal(none, NewDict("a", 1)) || Equal(NewDict("a", 1), none) {
		t.Fatal("a nil object should not equal a non-empty one")
	}
	if Equal(none, NewDict()) {
		t.Fatal("a nil object should not equal an empty one")
	}
	if !Equal(NewDict("a", 1), NewDict("a", 1)) {
		t.Fatal("equal objects should compare equal")
	}
}
