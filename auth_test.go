package main

import "testing"

func TestValidFullName(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "regular name", value: "Alex Morgan", valid: true},
		{name: "accented name", value: "Nguyễn Thị Mai", valid: true},
		{name: "hyphenated name", value: "Anne-Marie O'Neill", valid: true},
		{name: "curly apostrophe", value: "O’Connor", valid: true},
		{name: "short name", value: "Alex", valid: false},
		{name: "digits", value: "Alex2 Morgan", valid: false},
		{name: "symbols", value: "Alex <Morgan>", valid: false},
		{name: "only punctuation", value: "---", valid: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validFullName(test.value); got != test.valid {
				t.Fatalf("validFullName(%q) = %v, want %v", test.value, got, test.valid)
			}
		})
	}
}
