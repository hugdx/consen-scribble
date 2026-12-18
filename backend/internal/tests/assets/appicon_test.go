package assets_test

import (
	"bytes"
	"os"
	"testing"
)

func TestAppIconCopyMatchesBuildIcon(t *testing.T) {
	copyBytes, err := os.ReadFile("../../../appicon.png")
	if err != nil {
		t.Fatal(err)
	}
	orig, err := os.ReadFile("../../../../build/appicon.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(copyBytes, orig) {
		t.Fatal("backend/appicon.png differs from build/appicon.png: re-copy build/appicon.png to backend/appicon.png")
	}
}
