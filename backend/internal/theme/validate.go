package theme

import (
	"bytes"
	"encoding/base64"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/example/be_jwt_golang/backend/internal/httpx"
)

const (
	maxDisplayName = 50
	MaxLogoBytes   = 200 << 10 // decoded logo size
	// minTextContrast is WCAG AA for normal text: white on buttons, menu text
	// on the sidebar.
	minTextContrast = 4.5
	// minAccentContrast: white on the active menu item and card headers, which
	// are bold. Slightly below AA so the default accent (#0f8a7e, 4.2) passes.
	minAccentContrast = 4
	// minAccentOnSidebar: the clinic name under "RME" is accent on the sidebar.
	minAccentOnSidebar = 3
)

var colorPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Logo formats: raster images only. SVG is refused, as it can carry scripts.
var logoFormats = map[string][]byte{
	"image/png":  []byte("\x89PNG\r\n\x1a\n"),
	"image/jpeg": {0xFF, 0xD8, 0xFF},
	"image/webp": []byte("RIFF"),
}

// Input is the look an Owner submits.
type Input struct {
	DisplayName  string `json:"displayName"`
	PrimaryColor string `json:"primaryColor"`
	AccentColor  string `json:"accentColor"`
	SidebarBg    string `json:"sidebarBg"`
	SidebarText  string `json:"sidebarText"`
	Logo         string `json:"logo"`
}

// Normalize trims the fields and lowercases the colors.
func (in *Input) Normalize() {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	for _, c := range []*string{&in.PrimaryColor, &in.AccentColor, &in.SidebarBg, &in.SidebarText} {
		*c = strings.ToLower(strings.TrimSpace(*c))
	}
	in.Logo = strings.TrimSpace(in.Logo)
}

// Validate checks a normalized input.
func (in Input) Validate() httpx.FieldErrors {
	errs := httpx.FieldErrors{}
	if utf8.RuneCountInString(in.DisplayName) > maxDisplayName {
		errs["displayName"] = "Display name must be at most 50 characters"
	}
	colors := map[string]string{
		"primaryColor": in.PrimaryColor, "accentColor": in.AccentColor,
		"sidebarBg": in.SidebarBg, "sidebarText": in.SidebarText,
	}
	for field, c := range colors {
		if !colorPattern.MatchString(c) {
			errs[field] = "Pick a color (#rrggbb)"
		}
	}
	if len(errs) == 0 {
		if Contrast(in.PrimaryColor, "#ffffff") < minTextContrast {
			errs["primaryColor"] = "Too light: white text on buttons is hard to read. Pick a darker color"
		}
		if Contrast(in.AccentColor, "#ffffff") < minAccentContrast {
			errs["accentColor"] = "Too light: white text on the active menu is hard to read. Pick a darker color"
		} else if Contrast(in.AccentColor, in.SidebarBg) < minAccentOnSidebar {
			errs["accentColor"] = "Too close to the sidebar background"
		}
		if Contrast(in.SidebarText, in.SidebarBg) < minTextContrast {
			errs["sidebarText"] = "Too close to the sidebar background: menu text is hard to read"
		}
	}
	if in.Logo != "" {
		if msg := checkLogo(in.Logo); msg != "" {
			errs["logo"] = msg
		}
	}
	return errs
}

func checkLogo(logo string) string {
	meta, data, ok := strings.Cut(logo, ",")
	mime, isBase64 := strings.CutSuffix(strings.TrimPrefix(meta, "data:"), ";base64")
	magic, known := logoFormats[mime]
	if !ok || !strings.HasPrefix(meta, "data:") || !isBase64 || !known {
		return "Logo must be a PNG, JPG or WebP image"
	}
	if base64.StdEncoding.DecodedLen(len(data)) > MaxLogoBytes+3 {
		return "Logo must be at most 200 KB"
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil || !bytes.HasPrefix(raw, magic) || (mime == "image/webp" && (len(raw) < 12 || string(raw[8:12]) != "WEBP")) {
		return "Logo must be a PNG, JPG or WebP image"
	}
	if len(raw) > MaxLogoBytes {
		return "Logo must be at most 200 KB"
	}
	return ""
}

// Contrast is the WCAG contrast ratio of two #rrggbb colors (1 to 21).
func Contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		return 0
	}
	ch := func(shift uint) float64 {
		c := float64((v>>shift)&0xff) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(16) + 0.7152*ch(8) + 0.0722*ch(0)
}
