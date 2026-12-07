package config

import "testing"

func TestGetEnv(t *testing.T) {
	t.Setenv("TEST_ENV_STR", "hello")
	if got := GetEnv("TEST_ENV_STR", "default"); got != "hello" {
		t.Fatalf("got %q, want %q", got, "hello")
	}

	t.Setenv("TEST_ENV_EMPTY", "")
	if got := GetEnv("TEST_ENV_EMPTY", "default"); got != "default" {
		t.Fatalf("got %q, want %q", got, "default")
	}
}

func TestGetEnvInt(t *testing.T) {
	tests := []struct {
		name     string
		val      string
		fallback int
		want     int
	}{
		{name: "valid integer", val: "42", fallback: 10, want: 42},
		{name: "empty value", val: "", fallback: 10, want: 10},
		{name: "non-numeric", val: "abc", fallback: 10, want: 10},
		{name: "float value", val: "5.5", fallback: 10, want: 10},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_ENV_INT", tc.val)
			if got := GetEnvInt("TEST_ENV_INT", tc.fallback); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}
