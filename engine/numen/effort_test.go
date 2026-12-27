package numen

import (
	"math/big"
	"os"
	"strings"
	"testing"
)

func TestEffortShare(t *testing.T) {
	if got := effortShare(25, big.NewInt(100)); got != 25 {
		t.Fatal(got)
	}
	if got := effortShare(50, big.NewInt(200)); got != 25 {
		t.Fatal(got)
	}
}

func TestEffortAnchorAppend(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "journal")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.WriteString("first\n"); err != nil {
		t.Fatal(err)
	}
	a, err := effortAnchor(f, 6)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("second\n"); err != nil {
		t.Fatal(err)
	}
	b, err := effortAnchor(f, 6)
	if err != nil || a != b {
		t.Fatal(b, err)
	}
	if _, err = f.WriteAt([]byte("X"), 0); err != nil {
		t.Fatal(err)
	}
	c, err := effortAnchor(f, 6)
	if err != nil || a == c {
		t.Fatal(c, err)
	}
}

func TestEffortLateFinality(t *testing.T) {
	markers := []effortMarker{
		{Share: taggedShare{PreHash: "a", Policy: "p"}, Key: "p", Segment: 10},
		{Share: taggedShare{PreHash: "b", Policy: "p"}, Key: "p", Segment: 20},
		{Share: taggedShare{PreHash: "c", Policy: "p"}, Key: "p", Segment: 30},
	}
	// Use valid seal suffixes and matching evidence.
	candidates := map[string]blockRecord{}
	for _, i := range []int{0, 2} {
		a := &markers[i].Share
		a.Work = strings.Repeat("0", 64)
		c := blockRecord{PolicyID: "p", Seal: strings.Repeat("0", 128)}
		c.ID = a.PreHash
		candidates[a.PreHash] = c
	}
	if got := effortResults(markers, candidates)["c"]; got != 50 {
		t.Fatal(got)
	}
	a := &markers[1].Share
	a.Work = strings.Repeat("0", 64)
	c := blockRecord{PolicyID: "p", Seal: strings.Repeat("0", 128)}
	c.ID = "b"
	candidates["b"] = c
	got := effortResults(markers, candidates)
	if got["b"] != 20 || got["c"] != 30 {
		t.Fatal(got)
	}
}
