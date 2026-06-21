package cpulist

import (
	"reflect"
	"testing"
)

func TestParseFormat(t *testing.T) {
	cases := []struct {
		in   string
		cpus []int
		out  string
	}{
		{"", []int{}, ""},
		{"0", []int{0}, "0"},
		{"0-2,5", []int{0, 1, 2, 5}, "0-2,5"},
		{" 3,1-2,2 \n", []int{1, 2, 3}, "1-3"},
		{"0,2,4", []int{0, 2, 4}, "0,2,4"},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if !reflect.DeepEqual(got, c.cpus) {
			t.Errorf("Parse(%q) = %v, want %v", c.in, got, c.cpus)
		}
		if f := Format(got); f != c.out {
			t.Errorf("Format(%v) = %q, want %q", got, f, c.out)
		}
	}
	for _, bad := range []string{"a", "3-1", "-1", "1,,2"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}
