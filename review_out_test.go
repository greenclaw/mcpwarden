package main

import "testing"

func TestReviewOut(t *testing.T) {
	for _, c := range []struct {
		args []string
		out  string
		bad  bool
	}{
		{nil, "", false},
		{[]string{"-out", "/tmp/x.json"}, "/tmp/x.json", false},
		{[]string{"-out"}, "", true},
		{[]string{"-out", ""}, "", true},
		{[]string{"-out", "a", "b"}, "", true},
		{[]string{"zephyro"}, "", true},
	} {
		out, err := reviewOut(c.args)
		if (err != nil) != c.bad || out != c.out {
			t.Errorf("reviewOut(%q) = %q, %v", c.args, out, err)
		}
	}
}
