package pixel

import "testing"

func TestTextSizeFollowsTheCell(t *testing.T) {
	cell := Cell{W: 17, H: 36}
	var size TextSize
	if got := size.In(cell); got != 30 {
		t.Errorf("the size by default is %v, want 30", got)
	}
	if err := size.Set("80"); err != nil {
		t.Fatal(err)
	}
	if got := size.In(cell); got != 24 {
		t.Errorf("80 percent is %v, want 24", got)
	}
}

func TestTextSizeRefuses(t *testing.T) {
	for _, s := range []string{"49", "151", "large", ""} {
		size := TextSize(90)
		if err := size.Set(s); err == nil || size != 90 {
			t.Errorf("Set(%q) = %v and the size is %d; want an error and 90", s, err, size)
		}
	}
}
