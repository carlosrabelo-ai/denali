package job

import "testing"

func TestPausedAndSpooling(t *testing.T) {
	if (Job{}).Paused() || (Job{}).Spooling() {
		t.Fatal("zero job must be neither paused nor spooling")
	}
	paused := Job{Status: StatusPaused}
	if !paused.Paused() || paused.Spooling() {
		t.Fatalf("paused job flags = (%t, %t), want (true, false)", paused.Paused(), paused.Spooling())
	}
	spooling := Job{Status: StatusSpooling}
	if spooling.Paused() || !spooling.Spooling() {
		t.Fatalf("spooling job flags = (%t, %t), want (false, true)", spooling.Paused(), spooling.Spooling())
	}
	both := Job{Status: StatusPaused | StatusSpooling}
	if !both.Paused() || !both.Spooling() {
		t.Fatalf("combined job flags = (%t, %t), want (true, true)", both.Paused(), both.Spooling())
	}
}

func TestControlCommands(t *testing.T) {
	if ControlPause != 1 || ControlResume != 2 || ControlCancel != 3 || ControlDelete != 5 {
		t.Fatalf("unexpected control commands: pause=%d resume=%d cancel=%d delete=%d",
			ControlPause, ControlResume, ControlCancel, ControlDelete)
	}
}
