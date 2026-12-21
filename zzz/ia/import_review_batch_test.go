package ia

import (
	"context"
	"errors"
	"testing"
)

func TestBatchReviewImportRowsValidation(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()

	cases := []struct {
		name string
		req  *BatchImportReviewReq
	}{
		{"nil request", nil},
		{"empty ids", &BatchImportReviewReq{Action: "confirm"}},
		{"invalid action", &BatchImportReviewReq{IDs: []int64{1}, Action: "delete"}},
		{"invalid id", &BatchImportReviewReq{IDs: []int64{0}, Action: "confirm"}},
		{"too many ids", &BatchImportReviewReq{IDs: makeIDs(201), Action: "ignore"}},
	}
	for _, tc := range cases {
		_, err := svc.BatchReviewImportRows(ctx, tc.req, "tester")
		if err == nil {
			t.Fatalf("%s should fail validation", tc.name)
		}
		var ie *IAError
		if !errors.As(err, &ie) || ie.Code != ErrInvalidParams {
			t.Fatalf("%s: expected ErrInvalidParams, got %v", tc.name, err)
		}
	}
}

func makeIDs(n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = int64(i + 1)
	}
	return out
}
