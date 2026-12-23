package ref

import "testing"

func TestFromURL(t *testing.T) {
	const h = "copr.example.org"
	tests := []struct {
		in, host, want string
		ok             bool
	}{
		{"https://" + h + "/coprs/build/42", h, "42", true},
		{"https://" + h + "/coprs/o/p/build/42/", h, "42", true},
		{"https://" + h + "/coprs/g/grp/p/build/42/", h, "42", true},
		{"https://" + h + "/coprs/o/p", h, "o/p", true},
		{"https://" + h + "/coprs/o/p/monitor/detailed?x=1#top", h, "o/p", true},
		{"https://" + h + "/coprs/g/grp/p/packages/", h, "@grp/p", true},
		{"https://" + h + "/coprs/o/p/package/x/", h, "o/p/x", true},
		{"https://" + h + "/coprs/o/p/package/x/rebuild", h, "o/p/x", true},
		{"https://" + h + "/coprs/o/", h, "", true},
		{"https://" + h + "/", "", "", false},
		{"https://github.com/o/p", "", "", false},
		{"o/p", "", "", false},
		{"42", "", "", false},
	}
	for _, tt := range tests {
		host, got, ok := FromURL(tt.in)
		if host != tt.host || got != tt.want || ok != tt.ok {
			t.Errorf("FromURL(%q) = %q, %q, %v, want %q, %q, %v", tt.in, host, got, ok, tt.host, tt.want, tt.ok)
		}
	}
}
