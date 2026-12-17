package services

import (
	"strings"
	"testing"
)

func TestGetShard(t *testing.T) {
	us := UrlService{}
	cases := map[string]int{
		"a": 1, "z": 1, "A": 1, "E": 1,
		"F": 2, "Z": 2, "1": 2, "9": 2, "-": 2, "_": 2, "": 2,
	}
	for letter, want := range cases {
		if got := us.GetShard(letter); got != want {
			t.Errorf("GetShard(%q) = %d, want %d", letter, got, want)
		}
	}
}

func TestRandomString(t *testing.T) {
	us := UrlService{}
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ123456789"

	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		s := us.RandomString(7)
		if len(s) != 7 {
			t.Fatalf("RandomString(7) returned %q with length %d", s, len(s))
		}
		for _, c := range s {
			if !strings.ContainsRune(alphabet, c) {
				t.Fatalf("RandomString returned %q, with %q outside the alphabet", s, c)
			}
		}
		seen[s] = true
	}
	if len(seen) < 990 {
		t.Errorf("expected nearly 1000 distinct strings, got %d", len(seen))
	}

	if got := us.RandomString(0); got != "" {
		t.Errorf("RandomString(0) = %q, want empty", got)
	}
}
