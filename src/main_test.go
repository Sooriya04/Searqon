package main

import "testing"

func TestResolveServerAddr(t *testing.T) {
	cases := []struct {
		host string
		port string
		want string
	}{
		{"", "7493", ":7493"},
		{"127.0.0.1", "7493", "127.0.0.1:7493"},
		{" 127.0.0.1 ", "8080", "127.0.0.1:8080"},
		{"::1", "7493", "[::1]:7493"},
		{"0.0.0.0", "7493", "0.0.0.0:7493"},
	}
	for _, tc := range cases {
		if got := resolveServerAddr(tc.host, tc.port); got != tc.want {
			t.Errorf("resolveServerAddr(%q, %q) = %q, want %q", tc.host, tc.port, got, tc.want)
		}
	}
}
