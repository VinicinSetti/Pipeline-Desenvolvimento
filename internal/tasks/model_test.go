package tasks

import "testing"

func TestDAG(t *testing.T) {
	for _, tc := range []struct {
		name  string
		graph map[string][]string
		valid bool
	}{
		{"independent", map[string][]string{"a": {}, "b": {}}, true},
		{"diamond", map[string][]string{"a": {}, "b": {"a"}, "c": {"a"}, "d": {"b", "c"}}, true},
		{"cycle", map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}}, false},
		{"missing", map[string][]string{"a": {"b"}}, false},
		{"self", map[string][]string{"a": {"a"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateDAG(tc.graph); (err == nil) != tc.valid {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
func TestTransitions(t *testing.T) {
	for _, to := range []Status{Done, Review, Running} {
		if Transition(Pending, to) == nil {
			t.Fatalf("PENDING -> %s aceito", to)
		}
	}
	for _, p := range [][2]Status{{Pending, Queued}, {Queued, Running}, {Running, Review}, {Review, Done}, {Failed, Queued}} {
		if err := Transition(p[0], p[1]); err != nil {
			t.Fatal(err)
		}
	}
}
