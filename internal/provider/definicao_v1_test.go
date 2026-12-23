package provider

import "testing"

func TestDefinicaoV1(t *testing.T) {
	casos := map[string]bool{
		``:                                false,
		`{"gravitee":"1.0.0","paths":{}}`: true,
		`{"gravitee":"2.0.0","flows":[]}`: false,
		`{"paths":{}}`:                    false,
		`nao e json`:                      false,
	}
	for in, quer := range casos {
		if got := definicaoV1(in); got != quer {
			t.Errorf("definicaoV1(%q) = %v, quer %v", in, got, quer)
		}
	}
}
