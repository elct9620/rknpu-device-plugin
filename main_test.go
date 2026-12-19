package main

import "testing"

func TestParseReplicas(t *testing.T) {
	for value, want := range map[string]int{"": 1, "1": 1, "4": 4} {
		got, err := parseReplicas(value)
		if err != nil || got != want {
			t.Fatalf("parseReplicas(%q) = %d, %v; want %d", value, got, err, want)
		}
	}

	for _, value := range []string{"0", "-1", "two", "1.5"} {
		if _, err := parseReplicas(value); err == nil {
			t.Fatalf("parseReplicas(%q) should fail", value)
		}
	}
}
