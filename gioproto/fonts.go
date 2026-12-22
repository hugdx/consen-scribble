package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
)

// family is a font that may be installed. files are alternatives; bold may be
// missing.
type family struct {
	name  string
	files []string
	bold  string
}

// The first installed one is the default.
var (
	uiFamilies = []family{{"Segoe UI", []string{"segoeui.ttf"}, "segoeuib.ttf"}, {"Tahoma", []string{"tahoma.ttf"}, "tahomabd.ttf"}, {"Arial", []string{"arial.ttf"}, "arialbd.ttf"},
		{"Verdana", []string{"verdana.ttf"}, "verdanab.ttf"}, {"Calibri", []string{"calibri.ttf"}, "calibrib.ttf"},
		{"Ubuntu", []string{"Ubuntu-R.ttf"}, "Ubuntu-B.ttf"}, {"Noto Sans", []string{"NotoSans-Regular.ttf"}, "NotoSans-Bold.ttf"}, {"DejaVu Sans", []string{"DejaVuSans.ttf"}, "DejaVuSans-Bold.ttf"},
		{"Liberation Sans", []string{"LiberationSans-Regular.ttf"}, "LiberationSans-Bold.ttf"}}
	codeFamilies = []family{{"Consolas", []string{"consola.ttf"}, ""}, {"Cascadia Mono", []string{"CascadiaMono.ttf"}, ""}, {"Courier New", []string{"cour.ttf"}, ""}, {"Lucida Console", []string{"lucon.ttf"}, ""},
		{"Ubuntu Mono", []string{"UbuntuMono-R.ttf"}, ""}, {"DejaVu Sans Mono", []string{"DejaVuSansMono.ttf"}, ""}, {"Noto Sans Mono", []string{"NotoSansMono-Regular.ttf"}, ""},
		{"Liberation Mono", []string{"LiberationMono-Regular.ttf"}, ""}}
	symbolFamilies = []family{{"Segoe UI Symbol", []string{"seguisym.ttf"}, ""}, {"DejaVu Sans", []string{"DejaVuSans.ttf"}, ""}, {"Noto Sans Symbols2", []string{"NotoSansSymbols2-Regular.ttf"}, ""}}
)

// fontFiles are the installed font files by name.
var fontFiles = sync.OnceValue(func() map[string]string {
	home, _ := os.UserHomeDir()
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		dirs = []string{filepath.Join(os.Getenv("WINDIR"), "Fonts")}
	case "darwin":
		dirs = []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	default:
		dirs = []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts")}
	}
	out := map[string]string{}
	for _, d := range dirs {
		_ = filepath.WalkDir(d, func(path string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				out[strings.ToLower(e.Name())] = path
			}
			return nil // a folder that cannot be read has no fonts for us
		})
	}
	return out
})

func (f family) file() string {
	for _, n := range f.files {
		if p := fontFiles()[strings.ToLower(n)]; p != "" {
			return p
		}
	}
	return ""
}

// installed are the names of the families that exist here.
func installed(list []family) (out []string) {
	for _, f := range list {
		if f.file() != "" {
			out = append(out, f.name)
		}
	}
	return out
}

func readFont(path string) []font.FontFace {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	faces, err := opentype.ParseCollection(b)
	if err != nil {
		return nil
	}
	return faces
}

// covers reports whether the font has the letters of Vietnamese.
func covers(f font.FontFace) bool {
	o, ok := f.Face.(opentype.Face)
	if !ok {
		return false
	}
	for _, r := range "ađếữợỷ" {
		if _, ok := o.Face().NominalGlyph(r); !ok {
			return false
		}
	}
	return true
}

// pickFont loads the wanted family or the first usable one.
func pickFont(list []family, want string, letters bool) ([]font.FontFace, font.Typeface) {
	order := list
	for i, f := range list {
		if f.name == want {
			order = append([]family{f}, append(append([]family(nil), list[:i]...), list[i+1:]...)...)
		}
	}
	for _, f := range order {
		faces := readFont(f.file())
		if len(faces) == 0 || letters && !covers(faces[0]) {
			continue
		}
		name := faces[0].Font.Typeface
		if p := fontFiles()[strings.ToLower(f.bold)]; f.bold != "" && p != "" {
			faces = append(faces, readFont(p)...)
		}
		return faces, name
	}
	return nil, ""
}

// loadFonts reads just the fonts the UI uses. Scanning every installed font
// (the Gio default) is the fallback when they are missing.
func loadFonts() (faces []font.FontFace, ui, mono font.Typeface) {
	normal, name := pickFont(uiFamilies, prefs.UIFont, true)
	code, codeName := pickFont(codeFamilies, prefs.CodeFont, false)
	if normal == nil || code == nil {
		return nil, "", "monospace"
	}
	faces = append(normal, code...)
	ui, mono = name, codeName
	if more, symbol := pickFont(symbolFamilies, "", false); more != nil {
		if symbol != name {
			faces = append(faces, more...)
		}
		ui, mono = ui+", "+symbol, mono+", "+symbol
	}
	return faces, ui, mono + ", monospace"
}
