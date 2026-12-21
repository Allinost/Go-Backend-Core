package ia

import (
	"strings"
	"testing"
	"time"
)

func TestDuplicateTransactionWarning(t *testing.T) {
	at := time.Date(2026, 8, 3, 15, 0, 0, 0, time.Local)
	msg := duplicateTransactionWarning(42, at, "原始备注", 100, 1500)
	if !strings.Contains(msg, "#42") || !strings.Contains(msg, "2026-08-03") || !strings.Contains(msg, "原始备注") {
		t.Fatalf("unexpected warning: %s", msg)
	}
	msg = duplicateTransactionWarning(43, at, "   ", 100, 1500)
	if strings.Contains(msg, "原备注") {
		t.Fatalf("empty remark should be omitted: %s", msg)
	}
	divMsg := duplicateTransactionWarning(44, at, "", 0, 0)
	if !strings.Contains(divMsg, "金额") {
		t.Fatalf("zero-share dividend warning should mention amount: %s", divMsg)
	}
}
