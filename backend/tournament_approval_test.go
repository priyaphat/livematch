package main

import "testing"

func approvalTestSettings() map[string]any {
	return map[string]any{"divisions": []any{
		map[string]any{"id": "doubles-open", "nameTh": "คู่ทั่วไป", "enabled": true, "formats": []any{"doubles"}, "entryFeeDoubles": 800, "quotaDoubles": 16},
		map[string]any{"id": "singles-open", "nameTh": "เดี่ยวทั่วไป", "enabled": true, "formats": []any{"singles"}, "entryFeeSingles": 500, "quotaSingles": 16},
		map[string]any{"id": "free-doubles", "nameTh": "คู่ฟรี", "enabled": true, "formats": []any{"doubles"}, "entryFeeDoubles": 0, "quotaDoubles": 16},
	}}
}

func TestTournamentDivisionReviewDetailsAllowsSameFormat(t *testing.T) {
	division, fee, err := tournamentDivisionReviewDetails(approvalTestSettings(), "doubles-open", "doubles")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stringValue(division["nameTh"], "") != "คู่ทั่วไป" || fee != 80000 {
		t.Fatalf("unexpected division or fee: %#v %d", division, fee)
	}
}

func TestTournamentDivisionReviewDetailsRejectsFormatChange(t *testing.T) {
	_, _, err := tournamentDivisionReviewDetails(approvalTestSettings(), "singles-open", "doubles")
	if err == nil || err.Code != "division_format_mismatch" {
		t.Fatalf("expected division_format_mismatch, got %#v", err)
	}
}

func TestTournamentDivisionReviewDetailsRejectsFreeEntry(t *testing.T) {
	_, _, err := tournamentDivisionReviewDetails(approvalTestSettings(), "free-doubles", "doubles")
	if err == nil || err.Code != "invalid_division_fee" {
		t.Fatalf("expected invalid_division_fee, got %#v", err)
	}
}
