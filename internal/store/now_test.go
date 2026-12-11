package store

import "testing"

// Times of writes made one right after another never repeat and never go back (TEN-150): lists sorted newest first by
// time keep the order of the writes even within one millisecond.
func TestNowIsLaterOnEachCall(t *testing.T) {
	last := Now()
	for i := 0; i < 2000; i++ {
		next := Now()
		if next <= last {
			t.Fatalf("call %d: %s is not later than %s", i, next, last)
		}
		last = next
	}
}
