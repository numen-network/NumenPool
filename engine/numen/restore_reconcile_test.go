package numen

import "testing"

func TestCompleteRestoreNonces(t *testing.T) {
	items := map[string]payoutItem{}
	if completeRestoreNonces(items, 0) != nil {
		t.Fatal("empty history")
	}
	if completeRestoreNonces(items, 1) == nil {
		t.Fatal("missing history accepted")
	}
	i := payoutItem{}
	i.Progress.State = "paid"
	items["a"] = i
	if completeRestoreNonces(items, 1) != nil {
		t.Fatal("complete history rejected")
	}
	items["b"] = i
	if completeRestoreNonces(items, 1) == nil {
		t.Fatal("duplicate nonce accepted")
	}
	delete(items, "b")
	i.Progress.State = "pending"
	items["a"] = i
	if completeRestoreNonces(items, 1) == nil {
		t.Fatal("pending accepted")
	}
}
