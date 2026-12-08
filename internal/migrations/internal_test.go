package migrations

import "testing"

func TestUriPath(t *testing.T) {
	tests := []struct{ name, path, volume, want string }{
		{"unix", "/tmp/a.db", "", "/tmp/a.db"},
		{"drive letter", "C:/dir/f.db", "C:", "/C:/dir/f.db"},
		{"unc", "//host/share/f.db", `\\host\share`, "////host/share/f.db"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := uriPath(tc.path, tc.volume); got != tc.want {
				t.Errorf("uriPath(%q, %q) = %q, want %q", tc.path, tc.volume, got, tc.want)
			}
		})
	}
}
