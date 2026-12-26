package updater

import "testing"

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"v4.3.0", "4.2.0", true},
		{"v5.0.0", "v4.9.9", true},
		{"v4.2.0", "v4.2.0", false},
		{"v4.1.9", "v4.2.0", false},
		{"", "v1.0.0", false},
	}
	for _, tc := range cases {
		if got := isNewer(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}
