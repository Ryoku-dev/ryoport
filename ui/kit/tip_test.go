package kit

import (
	"testing"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// A button that was away for a frame may have missed the pointer leaving.
func TestTipForgetsWhileAway(t *testing.T) {
	var tip Tip
	tip.settle(7)
	tip.Preview = kit.StateHover
	if tip.settle(8); tip.Preview != kit.StateHover {
		t.Fatal("forgot between two frames in a row")
	}
	if tip.settle(10); tip.Preview == kit.StateHover {
		t.Fatal("still speaks after a frame without it")
	}
}
