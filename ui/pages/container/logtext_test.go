package container

import (
	"testing"
	"time"
)

func TestLogLinesTakeTheTimeOff(t *testing.T) {
	got := logLines("2026-12-22T21:02:40.5Z WARN slow\nplain words\n2026-12-22T21:02:41Z\n")
	if len(got) != 3 || got[0].Text != "WARN slow" || got[0].Time.Nanosecond() != int(500*time.Millisecond) || !got[1].Time.IsZero() || got[1].Text != "plain words" || got[2].Text != "" || got[2].Time.IsZero() {
		t.Fatalf("lines = %+v", got)
	}
	if got := logLines("\n"); got != nil {
		t.Fatalf("an empty log has lines: %+v", got)
	}
}
