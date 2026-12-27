package theme

import (
	"bytes"
	"os"
	"testing"

	"github.com/shqingda/versta/internal/tokens"
)

// The generated files are what tokens.json says: run go generate ./theme
// after changing it.
func TestGeneratedFilesAreCurrent(t *testing.T) {
	src, err := os.ReadFile("../tokens/tokens.json")
	if err != nil {
		t.Fatal(err)
	}
	tk, err := tokens.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	goSrc, err := tk.Go("theme")
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{
		"tokens_gen.go":                        goSrc,
		"../packages/ui/styles/tokens.gen.css": tk.CSS(),
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run go generate ./theme", path)
		}
	}
}

func TestTokensMatchTheDesign(t *testing.T) {
	if TintLight != "#48688F" || TintDark != "#A2BCDD" || RadiusComposer != 14 {
		t.Fatal("tokens differ from the confirmed design")
	}
	if DurationQuick != 120 || DurationShort != 180 || DurationMedium != 260 || MotionRise != 6 {
		t.Fatal("motion tokens differ from the design's motion spec")
	}
}
