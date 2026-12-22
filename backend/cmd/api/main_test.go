package main

import "testing"

func TestLivezURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{":8080", "http://127.0.0.1:8080/api/livez"},
		{":9090", "http://127.0.0.1:9090/api/livez"},
		{"0.0.0.0:9090", "http://127.0.0.1:9090/api/livez"},
		{"[::]:9090", "http://127.0.0.1:9090/api/livez"},
		{"127.0.0.1:7000", "http://127.0.0.1:7000/api/livez"},
		{"::1:7000", ""}, // alamat tidak valid
		{"[::1]:7000", "http://[::1]:7000/api/livez"},
		{"localhost:7000", "http://localhost:7000/api/livez"},
		{"tanpa-port", ""},
	}
	for _, tt := range tests {
		got, err := livezURL(tt.addr)
		if tt.want == "" {
			if err == nil {
				t.Errorf("livezURL(%q) = %q, want error", tt.addr, got)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("livezURL(%q) = %q, %v; want %q", tt.addr, got, err, tt.want)
		}
	}
}
