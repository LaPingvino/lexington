package lex

import "strings"

// TitleDirection is the direction a script's title page gives it
// ("Direction: rtl", as Hekaya writes it): "rtl", "ltr" or "".
func TitleDirection(s Screenplay) string {
	for _, l := range s {
		if strings.EqualFold(l.Type, "Direction") {
			switch d := strings.ToLower(strings.TrimSpace(string(l.Contents))); d {
			case "rtl", "ltr":
				return d
			}
		}
		if l.Type == TypeScene {
			break
		}
	}
	return ""
}
