package normalize

import "github.com/thesyedbasim/detonate/internal/profile"

func keys(fs []profile.Feature) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Key())
	}
	return out
}

func keysWithout(fs []profile.Feature, drop string) []string {
	out := []string{}
	for _, k := range keys(fs) {
		if k != drop {
			out = append(out, k)
		}
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
