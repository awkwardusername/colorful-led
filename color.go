package main

import (
	"fmt"
	"strconv"
	"strings"
)

const hexDigits = "0123456789ABCDEF"

// RGB represents an 8-bit sRGB color in R, G, B channel order.
type RGB struct {
	R uint8
	G uint8
	B uint8
}

// String returns the uppercase 6-digit hex representation (RRGGBB).
func (c RGB) String() string {
	buf := [6]byte{
		hexDigits[c.R>>4], hexDigits[c.R&0x0F],
		hexDigits[c.G>>4], hexDigits[c.G&0x0F],
		hexDigits[c.B>>4], hexDigits[c.B&0x0F],
	}
	return string(buf[:])
}

// ParseColor parses a color string in "RRGGBB", "#RRGGBB", "0xRRGGBB", or "R,G,B" format.
func ParseColor(s string) (RGB, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return RGB{}, fmt.Errorf("empty color")
	}

	if strings.ContainsRune(s, ',') {
		parts := strings.Split(s, ",")
		if len(parts) != 3 {
			return RGB{}, fmt.Errorf("invalid RGB color %q: expected R,G,B", s)
		}
		var vals [3]uint8
		for i, p := range parts {
			v, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || v < 0 || v > 255 {
				return RGB{}, fmt.Errorf("invalid RGB component %q in %q: must be 0..255", p, s)
			}
			vals[i] = uint8(v)
		}
		return RGB{R: vals[0], G: vals[1], B: vals[2]}, nil
	}

	hexStr := s
	switch {
	case strings.HasPrefix(hexStr, "#"):
		hexStr = hexStr[1:]
	case strings.HasPrefix(hexStr, "0x"), strings.HasPrefix(hexStr, "0X"):
		hexStr = hexStr[2:]
	}
	if len(hexStr) != 6 {
		return RGB{}, fmt.Errorf("invalid hex color %q: expected 6 hex digits (RRGGBB) or R,G,B", s)
	}

	v, err := strconv.ParseUint(hexStr, 16, 24)
	if err != nil {
		return RGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return RGB{
		R: uint8(v >> 16),
		G: uint8(v >> 8),
		B: uint8(v),
	}, nil
}

// ClampInt clamps v to [minVal, maxVal].
func ClampInt(v, minVal, maxVal int) int {
	return min(max(v, minVal), maxVal)
}

// ScaleColor applies host-side percentage brightness (clamped to 0..100)
// using exact integer truncation (ch * bri) / 100.
func ScaleColor(c RGB, brightnessPct int) RGB {
	bri := ClampInt(brightnessPct, 0, 100)
	return RGB{
		R: uint8((int(c.R) * bri) / 100),
		G: uint8((int(c.G) * bri) / 100),
		B: uint8((int(c.B) * bri) / 100),
	}
}
