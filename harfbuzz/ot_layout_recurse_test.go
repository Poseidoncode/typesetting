package harfbuzz

import "testing"

// A lookup of a broken or hostile font may call itself: the nesting limit
// and the operation budget must both stop it.
func TestRecurseIsBounded(t *testing.T) {
	calls := 0
	self := func(c *otApplyContext, i uint16) bool {
		calls++
		if calls > 1000 {
			t.Fatal("the recursion is not bounded")
		}
		return c.recurse(i)
	}

	c := &otApplyContext{buffer: &Buffer{maxOps: 1000}, nestingLevelLeft: maxNestingLevel, recurseFunc: self}
	c.recurse(0)
	if calls != maxNestingLevel || c.nestingLevelLeft != maxNestingLevel {
		t.Fatalf("%d calls, %d levels left", calls, c.nestingLevelLeft)
	}

	calls = 0
	c.buffer.maxOps = 2
	c.recurse(0)
	if calls != 2 {
		t.Fatalf("%d calls with a budget of 2", calls)
	}
}
