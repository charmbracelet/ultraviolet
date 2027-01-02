package uv

import "testing"

func TestEnvironLookupEnv(t *testing.T) {
	env := Environ{"TERM=vt100", "TERM_PROGRAM=xterm", "TERM=xterm-256color", "EMPTY=", "VALUE=a=b"}
	for _, tc := range []struct {
		key, want string
		found     bool
	}{
		{"TERM", "xterm-256color", true},
		{"EMPTY", "", true},
		{"VALUE", "a=b", true},
		{"TER", "", false},
	} {
		if got, ok := env.LookupEnv(tc.key); got != tc.want || ok != tc.found {
			t.Errorf("LookupEnv(%q) = %q, %t; want %q, %t", tc.key, got, ok, tc.want, tc.found)
		}
	}
}

func BenchmarkEnvironLookupEnv(b *testing.B) {
	env := Environ{
		"TERM=xterm-256color", "HOME=/home/user", "SHELL=/bin/sh", "USER=user",
		"LANG=en_US.UTF-8", "PATH=/usr/local/bin:/usr/bin", "PWD=/home/user",
		"EDITOR=vim", "PAGER=less", "COLORTERM=truecolor", "TERM_PROGRAM=WezTerm",
	}
	for _, key := range []string{"TERM", "UV_DEBUG", "TERM_PROGRAM"} {
		b.Run(key, func(b *testing.B) {
			for b.Loop() {
				env.LookupEnv(key)
			}
		})
	}
}
