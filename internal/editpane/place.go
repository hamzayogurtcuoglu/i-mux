package editpane

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hamzayogurtcuoglu/i-mux/internal/cellwidth"
)

// placeSep joins the folders of a place, as VS Code's breadcrumbs do.
const placeSep = " › "

// Place is where path is, without its name (D185): the project's folder and
// the folders down to path's (`i-mux › internal › editview`); a file outside
// the project from home (`~ › .imux › env`), or from the root. Cut from the
// left to width columns (`… › internal › editview`); width 0 does not cut.
func Place(root, path string, width int) string {
	if path == "" {
		return ""
	}
	return cutPlace(placeParts(root, filepath.Dir(filepath.Clean(path))), width)
}

// Label is Place as the editor pane's border label: a # doubled, as the
// engine's formats read ## as one.
func Label(root, path string, width int) string {
	return strings.ReplaceAll(Place(root, path, width), "#", "##")
}

// Label is the label of the editor showing t's active file.
func (t Tabs) Label(root string) string {
	if t.Active < 0 || t.Active >= len(t.Files) {
		return ""
	}
	return Label(root, t.Files[t.Active].Path, 0)
}

// placeParts are dir's folders from the project's (root), home's or the
// root's.
func placeParts(root, dir string) []string {
	under := func(base string) ([]string, bool) {
		if base == "" {
			return nil, false
		}
		r, err := filepath.Rel(base, dir)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
			return nil, false
		}
		if r == "." {
			return nil, true
		}
		return strings.Split(r, string(filepath.Separator)), true
	}
	if root != "" {
		root = filepath.Clean(root)
		if parts, ok := under(root); ok {
			return append([]string{filepath.Base(root)}, parts...)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if parts, ok := under(filepath.Clean(home)); ok {
			return append([]string{"~"}, parts...)
		}
	}
	vol := filepath.VolumeName(dir)
	first := vol
	if first == "" {
		first = string(filepath.Separator)
	}
	rest := strings.Trim(dir[len(vol):], `/\`)
	if rest == "" {
		return []string{first}
	}
	return append([]string{first}, strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' })...)
}

// cutPlace joins parts, dropping folders from the left ("… › ") until it
// fits width columns; the last folder alone is cut from its left.
func cutPlace(parts []string, width int) string {
	s := strings.Join(parts, placeSep)
	if width <= 0 || cellwidth.String(s) <= width {
		return s
	}
	const more = "…" + placeSep
	for i := 1; i < len(parts); i++ {
		if s := more + strings.Join(parts[i:], placeSep); cellwidth.String(s) <= width {
			return s
		}
	}
	last := []rune(parts[len(parts)-1])
	for len(last) > 0 && cellwidth.String("…"+string(last)) > width {
		last = last[1:]
	}
	if len(last) == 0 {
		return ""
	}
	return "…" + string(last)
}
