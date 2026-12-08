package service

import "testing"

func TestIsMentorOwner(t *testing.T) {
	cases := []struct {
		name         string
		jwtUserID    int
		jwtRole      string
		mentorUserID int
		want         bool
	}{
		{"mentor owns row", 5, RoleMentor, 5, true},
		{"mentor does not own row", 5, RoleMentor, 6, false},
		{"admin is never owner", 5, RoleAdmin, 5, false},
		{"peserta is never owner", 5, RolePeserta, 5, false},
		{"empty role fails closed", 5, "", 5, false},
		{"unknown role fails closed", 5, "superadmin", 5, false},
		{"zero jwt user id fails closed", 0, RoleMentor, 5, false},
		{"negative jwt user id fails closed", -1, RoleMentor, 5, false},
		{"zero mentor user id fails closed", 5, RoleMentor, 0, false},
		{"negative mentor user id fails closed", 5, RoleMentor, -3, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IsMentorOwner(tc.jwtUserID, tc.jwtRole, tc.mentorUserID)
			if got != tc.want {
				t.Fatalf("IsMentorOwner(%d, %q, %d) = %v, want %v",
					tc.jwtUserID, tc.jwtRole, tc.mentorUserID, got, tc.want)
			}
		})
	}
}
