package helper

import "testing"

func TestPermissionSetHas(t *testing.T) {
	seed := map[string]map[string]bool{
		"admin": {
			"category:manage": true,
			"mentor:manage":   true,
			"mentor:read":     true,
		},
		"peserta": {
			"mentor:read":       true,
			"enrollment:create": true,
		},
	}
	set := NewPermissionSet(seed)

	cases := []struct {
		name string
		role string
		perm string
		want bool
	}{
		{"admin has category:manage", "admin", "category:manage", true},
		{"admin has mentor:read", "admin", "mentor:read", true},
		{"peserta has mentor:read", "peserta", "mentor:read", true},
		{"peserta misses category:manage", "peserta", "category:manage", false},
		{"unknown role fails closed", "superadmin", "mentor:read", false},
		{"unknown permission fails closed", "admin", "unknown:perm", false},
		{"empty role fails closed", "", "mentor:read", false},
		{"empty permission fails closed", "admin", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := set.Has(tc.role, tc.perm); got != tc.want {
				t.Fatalf("Has(%q, %q) = %v, want %v", tc.role, tc.perm, got, tc.want)
			}
		})
	}
}

func TestPermissionSetHasFailClosed(t *testing.T) {
	// Receiver nil, map nil, dan map kosong harus semua menolak akses.
	var nilSet *PermissionSet
	if nilSet.Has("admin", "category:manage") {
		t.Fatal("nil receiver must return false")
	}

	nilMap := NewPermissionSet(nil)
	if nilMap.Has("admin", "category:manage") {
		t.Fatal("nil internal map must return false")
	}

	empty := NewPermissionSet(map[string]map[string]bool{})
	if empty.Has("admin", "category:manage") {
		t.Fatal("empty map must return false")
	}

	withNilInner := NewPermissionSet(map[string]map[string]bool{"admin": nil})
	if withNilInner.Has("admin", "category:manage") {
		t.Fatal("nil inner map must return false")
	}
}

func TestPermissionSetRoles(t *testing.T) {
	var nilSet *PermissionSet
	if got := nilSet.Roles(); got != nil {
		t.Fatalf("nil receiver roles = %v, want nil", got)
	}

	seed := map[string]map[string]bool{"admin": {"x": true}, "peserta": {"y": true}}
	set := NewPermissionSet(seed)
	got := set.Roles()
	if len(got) != 2 {
		t.Fatalf("roles len = %d, want 2 (%v)", len(got), got)
	}
}
