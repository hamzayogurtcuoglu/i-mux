package sidebar

import (
	"strings"
	"testing"

	"github.com/hamzayogurtcuoglu/i-mux/internal/i18n"
)

// TestRailSymmetric (D195): on the 11-column rail every label has a blank
// on each side, its two sides at most one column apart, and every icon
// sits in the item's middle, in both languages and both icon themes.
func TestRailSymmetric(t *testing.T) {
	defer i18n.SetLocale("en")
	const iw = railW - 1
	for _, loc := range []string{"en", "tr"} {
		i18n.SetLocale(loc)
		for _, theme := range []string{IconsEmoji, IconsNerd} {
			m := model()
			m.View, m.Icons, m.Update = "none", theme, ""
			top, bottom := railItems(theme)
			for _, it := range append(top, bottom...) {
				icon, label := railCells(it, m)
				lt, _, _ := strings.Cut(Plain(label.Text), "│")
				if DisplayWidth(lt) != iw {
					t.Errorf("%s %s %q: %d columns", loc, theme, lt, DisplayWidth(lt))
					continue
				}
				text := strings.TrimSpace(lt)
				left := len(lt) - len(strings.TrimLeft(lt, " "))
				right := len(lt) - len(strings.TrimRight(lt, " "))
				if left < 1 || right < 1 || right-left > 1 || left > right {
					t.Errorf("%s %s %q: %d blanks left, %d right", loc, theme, text, left, right)
				}
				ic, _, _ := strings.Cut(Plain(icon.Text), "│")
				lead := len(ic) - len(strings.TrimLeft(ic, " "))
				if lead != (iw-2)/2 || lead != iw-2-lead {
					t.Errorf("%s %s %s: icon after %d blanks in a %d-column item", loc, theme, it.icon, lead, iw)
				}
			}
		}
	}
}
