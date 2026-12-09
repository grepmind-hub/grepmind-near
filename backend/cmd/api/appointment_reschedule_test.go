package main

import "testing"

func TestServiceRequestRescheduleUsesDedicatedWorkflow(t *testing.T) {
	tests := []struct {
		from string
		to   string
		want bool
	}{
		{from: "requested", to: "accepted", want: true},
		{from: "accepted", to: "in_progress", want: true},
		{from: "accepted", to: "rescheduled", want: false},
		{from: "rescheduled", to: "accepted", want: false},
		{from: "rescheduled", to: "cancelled", want: true},
		{from: "completed", to: "accepted", want: false},
	}
	for _, test := range tests {
		t.Run(test.from+"_to_"+test.to, func(t *testing.T) {
			if got := validServiceRequestTransition(test.from, test.to); got != test.want {
				t.Fatalf("validServiceRequestTransition(%q,%q)=%v, want %v", test.from, test.to, got, test.want)
			}
		})
	}
}

func TestServiceRequestPhase8BLifecycleTransitions(t *testing.T) {
	allowed := []struct{ from, to string }{
		{"requested", "scheduled"},
		{"requested", "rejected"},
		{"accepted", "scheduled"},
		{"scheduled", "professional_travelling"},
		{"professional_travelling", "arrived"},
		{"arrived", "inspection_completed"},
		{"inspection_completed", "quotation_submitted"},
		{"quotation_submitted", "quotation_approved"},
		{"quotation_submitted", "quotation_rejected"},
		{"quotation_rejected", "quotation_submitted"},
		{"quotation_approved", "in_progress"},
		{"in_progress", "disputed"},
		{"completed", "disputed"},
		{"scheduled", "cancelled"},
	}
	for _, tc := range allowed {
		if !validServiceRequestTransition(tc.from, tc.to) {
			t.Errorf("expected allowed %q -> %q", tc.from, tc.to)
		}
	}
	denied := []struct{ from, to string }{
		{"requested", "completed"},
		{"requested", "in_progress"},
		{"accepted", "completed"},
		{"completed", "in_progress"},
		{"cancelled", "requested"},
		{"rejected", "accepted"},
		{"quotation_submitted", "completed"},
	}
	for _, tc := range denied {
		if validServiceRequestTransition(tc.from, tc.to) {
			t.Errorf("expected denied %q -> %q", tc.from, tc.to)
		}
	}
}
