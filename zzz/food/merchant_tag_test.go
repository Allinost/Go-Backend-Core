package food

import (
	"context"
	"strings"
	"testing"
)

func TestValidateMerchantTag(t *testing.T) {
	typ, tag, err := validateMerchantTag("", "  出餐快  ")
	if err != nil {
		t.Fatalf("default pro tag should pass: %v", err)
	}
	if typ != "pro" || tag != "出餐快" {
		t.Fatalf("unexpected normalized tag: %q %q", typ, tag)
	}

	typ, _, err = validateMerchantTag(" CON ", "停车难")
	if err != nil || typ != "con" {
		t.Fatalf("con tag should pass: %q %v", typ, err)
	}

	for _, tc := range []struct {
		name    string
		typ     string
		tag     string
	}{
		{"bad type", "neutral", "好吃"},
		{"empty tag", "pro", "  "},
		{"too long", "pro", strings.Repeat("长", 65)},
	} {
		if _, _, err := validateMerchantTag(tc.typ, tc.tag); err == nil {
			t.Fatalf("%s should be rejected", tc.name)
		}
	}
}

func TestMerchantTagServiceValidationBeforeRepo(t *testing.T) {
	svc := NewService(nil)
	if _, err := svc.ListMerchantTags(context.Background(), &ListMerchantTagsReq{}); err == nil {
		t.Fatal("missing merchant_id should be rejected")
	}
	if _, err := svc.ListMerchantTags(context.Background(), &ListMerchantTagsReq{MerchantID: 1, TagType: "bad"}); err == nil {
		t.Fatal("invalid tag_type should be rejected")
	}
	if _, err := svc.CreateMerchantTag(context.Background(), &CreateMerchantTagReq{MerchantID: 0, TagType: "pro", Tag: "x"}); err == nil {
		t.Fatal("missing merchant_id should be rejected")
	}
	if _, err := svc.CreateMerchantTag(context.Background(), &CreateMerchantTagReq{MerchantID: 1, TagType: "x", Tag: "x"}); err == nil {
		t.Fatal("invalid tag_type should be rejected")
	}
	if _, err := svc.UpdateMerchantTag(context.Background(), 1, nil); err == nil {
		t.Fatal("nil update request should be rejected")
	}
}
