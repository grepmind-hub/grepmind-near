package healthcare

import (
	"strings"
	"testing"
	"time"
)

func TestValidAppointmentTransition(t *testing.T) {
	valid := [][2]string{
		{"requested", "accepted"},
		{"requested", "declined"},
		{"requested", "cancelled"},
		{"requested", "doctor_unavailable"},
		{"accepted", "checked_in"},
		{"accepted", "in_progress"},
		{"accepted", "rescheduled"},
		{"accepted", "no_show"},
		{"rescheduled", "accepted"},
		{"checked_in", "in_progress"},
		{"in_progress", "completed"},
	}
	for _, pair := range valid {
		if !ValidAppointmentTransition(pair[0], pair[1]) {
			t.Errorf("expected transition %s -> %s to be valid", pair[0], pair[1])
		}
	}

	invalid := [][2]string{
		{"completed", "cancelled"},
		{"declined", "accepted"},
		{"cancelled", "accepted"},
		{"no_show", "completed"},
		{"requested", "completed"},
	}
	for _, pair := range invalid {
		if ValidAppointmentTransition(pair[0], pair[1]) {
			t.Errorf("expected transition %s -> %s to be invalid", pair[0], pair[1])
		}
	}
}

func TestFreesAppointmentSlot(t *testing.T) {
	for _, s := range []string{"declined", "cancelled", "doctor_unavailable"} {
		if !freesAppointmentSlot(s) {
			t.Errorf("expected %s to free slot capacity", s)
		}
	}
	for _, s := range []string{"accepted", "checked_in", "in_progress", "completed", "no_show"} {
		if freesAppointmentSlot(s) {
			t.Errorf("expected %s not to free slot capacity", s)
		}
	}
}

func TestHasScheduleWindowConflict(t *testing.T) {
	// Monday (1) & Wednesday (3) 16:00-19:00 vs Wednesday (3) 18:00-20:00 -> conflict
	if !HasScheduleWindowConflict(
		"weekly", []int{1, 3}, "", "16:00", "19:00",
		"weekly", []int{3}, "", "18:00", "20:00",
	) {
		t.Fatal("expected overlapping Wednesday evening schedules to conflict")
	}

	// Monday (1) 16:00-19:00 vs Tuesday (2) 16:00-19:00 -> no conflict
	if HasScheduleWindowConflict(
		"weekly", []int{1}, "", "16:00", "19:00",
		"weekly", []int{2}, "", "16:00", "19:00",
	) {
		t.Fatal("expected different weekdays not to conflict")
	}

	// Adjacent Monday 09:00-13:00 vs Monday 13:00-17:00 -> no conflict
	if HasScheduleWindowConflict(
		"weekly", []int{1}, "", "09:00", "13:00",
		"weekly", []int{1}, "", "13:00", "17:00",
	) {
		t.Fatal("expected back-to-back non-overlapping intervals not to conflict")
	}
}

func TestGenerateRuleDates(t *testing.T) {
	ist := loadLocation("Asia/Kolkata")
	// 2026-12-07 is a Monday (Weekday == 1)
	start := time.Date(2026, 12, 7, 0, 0, 0, 0, ist)

	weekly := GenerateRuleDates("weekly", []int{1, 3}, nil, "", start, 14, ist)
	if len(weekly) != 4 {
		t.Fatalf("expected 4 Mon/Wed dates in 14 days, got %d", len(weekly))
	}

	alt := GenerateRuleDates("alternate_week", []int{1}, nil, "", start, 14, ist)
	if len(alt) != 1 {
		t.Fatalf("expected 1 alternate_week Monday in 14 days, got %d", len(alt))
	}

	spec := GenerateRuleDates("specific_date", nil, nil, "2026-12-10", start, 14, ist)
	if len(spec) != 1 || spec[0].Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("expected exact specific_date match, got %v", spec)
	}
}

func TestFormatPrivacySafeAppointmentNotification(t *testing.T) {
	title, body := FormatPrivacySafeAppointmentNotification("appointment.accepted", "Dr. A. Mohanty", "Chhatia Demo Pharmacy", "Mon 7 Dec, 4:30 PM")
	if title != "Appointment Confirmed" {
		t.Fatalf("unexpected title: %s", title)
	}
	if !strings.Contains(body, "Dr. A. Mohanty") || !strings.Contains(body, "Pay at location") {
		t.Fatalf("expected doctor name and pay-at-location in body, got: %s", body)
	}
}
