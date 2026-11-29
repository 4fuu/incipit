package vocab

import "testing"

// A feature kind declared after the primitives must not land on one of
// them: the names table and the kind constants stay in step.
func TestNewIntentKindDoesNotCollideWithPrimitives(t *testing.T) {
	k := NewIntentKind("CollisionProbe")
	if k.Primitive() {
		t.Fatalf("feature kind %d is a primitive", k)
	}
	for _, p := range IntentKinds() {
		if k == p {
			t.Fatalf("feature kind collides with primitive %d", p)
		}
	}
	if again := NewIntentKind("CollisionProbe"); again != k {
		t.Fatalf("same name declared twice: %d then %d", k, again)
	}
}
