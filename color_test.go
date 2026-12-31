package main

import "testing"

func TestParseColor(t *testing.T) {
	tests := []struct {
		in      string
		want    RGB
		wantErr bool
	}{
		{in: "FFFFFF", want: RGB{255, 255, 255}},
		{in: "#ffffff", want: RGB{255, 255, 255}},
		{in: "0x00fbff", want: RGB{0, 251, 255}},
		{in: "0X123456", want: RGB{0x12, 0x34, 0x56}},
		{in: " 000000 ", want: RGB{0, 0, 0}},
		{in: "255,255,255", want: RGB{255, 255, 255}},
		{in: "0, 251, 255", want: RGB{0, 251, 255}},
		{in: "0,0,0", want: RGB{0, 0, 0}},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "FFF", wantErr: true},
		{in: "#12345", wantErr: true},
		{in: "#0xFFFFFF", wantErr: true},
		{in: "0x#FFFFFF", wantErr: true},
		{in: "+12345", wantErr: true},
		{in: "-12345", wantErr: true},
		{in: "GGGGGG", wantErr: true},
		{in: "256,0,0", wantErr: true},
		{in: "-1,0,0", wantErr: true},
		{in: "1,2", wantErr: true},
		{in: "1,2,3,4", wantErr: true},
	}

	for _, tc := range tests {
		got, err := ParseColor(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseColor(%q): expected error, got %+v", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseColor(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseColor(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestRGBString(t *testing.T) {
	cases := []struct {
		in   RGB
		want string
	}{
		{RGB{0x00, 0x00, 0x00}, "000000"},
		{RGB{0xFF, 0xFF, 0xFF}, "FFFFFF"},
		{RGB{0x0A, 0xBC, 0x09}, "0ABC09"},
	}
	for _, tc := range cases {
		if got := tc.in.String(); got != tc.want {
			t.Errorf("%+v.String() = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestClampInt(t *testing.T) {
	if got := ClampInt(-5, 0, 100); got != 0 {
		t.Fatalf("ClampInt(-5) = %d, want 0", got)
	}
	if got := ClampInt(39, 0, 100); got != 39 {
		t.Fatalf("ClampInt(39) = %d, want 39", got)
	}
	if got := ClampInt(200, 0, 100); got != 100 {
		t.Fatalf("ClampInt(200) = %d, want 100", got)
	}
}

func TestScaleColor(t *testing.T) {
	tests := []struct {
		color RGB
		bri   int
		want  RGB
	}{
		{RGB{255, 255, 255}, 39, RGB{0x63, 0x63, 0x63}},
		{RGB{255, 255, 255}, 100, RGB{255, 255, 255}},
		{RGB{255, 255, 255}, 0, RGB{0, 0, 0}},
		{RGB{255, 255, 255}, -25, RGB{0, 0, 0}},
		{RGB{255, 255, 255}, 150, RGB{255, 255, 255}},
		{RGB{0, 251, 255}, 39, RGB{0, 97, 99}},
		{RGB{100, 100, 100}, 29, RGB{29, 29, 29}},
		{RGB{0x12, 0x34, 0x56}, 50, RGB{0x09, 0x1A, 0x2B}},
	}

	for _, tc := range tests {
		got := ScaleColor(tc.color, tc.bri)
		if got != tc.want {
			t.Errorf("ScaleColor(%+v, %d) = %+v, want %+v", tc.color, tc.bri, got, tc.want)
		}
	}
}

func BenchmarkParseColorHex(b *testing.B) {
	for b.Loop() {
		_, _ = ParseColor("#00FBFF")
	}
}
