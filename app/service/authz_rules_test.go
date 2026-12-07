package service

import "testing"

func TestIsMentorOwner(t *testing.T) {
	tests := []struct {
		name         string
		mentorUserID int
		authUserID   int
		want         bool
	}{
		{name: "matching owner", mentorUserID: 5, authUserID: 5, want: true},
		{name: "different user", mentorUserID: 5, authUserID: 6, want: false},
		{name: "zero id", mentorUserID: 0, authUserID: 0, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsMentorOwner(tc.mentorUserID, tc.authUserID); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
