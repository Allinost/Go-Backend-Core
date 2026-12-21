package ia

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestCSVSafeTextLeadingWhitespaceAndControls(t *testing.T) {
	cases := map[string]string{
		"=SUM(A1)":    "'=SUM(A1)",
		"  @cmd":      "'  @cmd",
		"\t+1":        "'\t+1",
		"\r-2":        "'\r-2",
		"normal text": "normal text",
		"600519":      "600519",
	}
	for in, want := range cases {
		if got := csvSafeText(in); got != want {
			t.Errorf("csvSafeText(%q)=%q want %q", in, got, want)
		}
	}
}

func TestBuildImportReviewCSV(t *testing.T) {
	reviewed := time.Date(2026, 12, 21, 10, 30, 0, 0, time.UTC)
	rows := []ImportReviewRow{{
		ID: 7, BatchID: 3, LineNo: 4, Status: ImportRowConfirmed,
		Parsed: ImportTransactionItem{
			TradeDate: "2026-08-03", TradeType: "buy", Code: "=600519", Name: "贵州茅台",
			Market: "CN-SH", AssetType: "stock", Shares: 10, Price: 1500, Amount: 15000, Fee: 2,
			Remark: "@公式注入测试",
		},
		Errors: []string{"无"}, Warnings: []string{"重复?"}, TransactionID: 99,
		ReviewedBy: "tester", ReviewedAt: &reviewed, ReviewNote: "已确认",
	}}
	data, err := buildImportReviewCSV(rows)
	if err != nil {
		t.Fatalf("buildImportReviewCSV: %v", err)
	}
	reader := csv.NewReader(strings.NewReader(string(data)))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("expected header + 1 row, got %d", len(records))
	}
	if len(records[0]) != len(records[1]) {
		t.Fatalf("column mismatch: %d vs %d", len(records[0]), len(records[1]))
	}
	if records[1][6] != "'=600519" {
		t.Fatalf("expected formula-safe code, got %q", records[1][6])
	}
	if records[1][16] != "'@公式注入测试" {
		t.Fatalf("expected formula-safe remark, got %q", records[1][16])
	}
	if records[1][21] != "2026-12-21T10:30:00Z" {
		t.Fatalf("unexpected reviewed_at: %q", records[1][21])
	}
}
