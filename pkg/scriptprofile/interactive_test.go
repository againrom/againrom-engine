package scriptprofile

import "testing"

func TestInteractiveDialogueIsTheMessageRowWithItsParameter(t *testing.T) {
	for _, c := range []struct {
		id     uint32
		second int32
		want   bool
	}{{messageOp, InteractiveParam, true}, {messageOp, 0, false}, {SetGlobalOp, InteractiveParam, false}, {TeleportCellOp, InteractiveParam, false}, {9, InteractiveParam, false}} {
		if got := InteractiveDialogue(c.id, c.second); got != c.want {
			t.Errorf("InteractiveDialogue(%#x, %d) = %v, want %v", c.id, c.second, got, c.want)
		}
	}
}
