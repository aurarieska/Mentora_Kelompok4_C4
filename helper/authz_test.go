package helper

import "testing"

func TestPermissionSet_Has(t *testing.T) {
	var nilSet *PermissionSet
	if nilSet.Has("admin", "mentor:manage") {
		t.Fatal("nil PermissionSet must fail closed")
	}

	ps := NewPermissionSet(map[string]map[string]bool{
		"mentor": {"quota:update-own": true},
	})

	if !ps.Has("mentor", "quota:update-own") {
		t.Fatal("expected mentor to have quota:update-own")
	}
	if ps.Has("mentor", "category:manage") {
		t.Fatal("expected mentor not to have category:manage")
	}
	if ps.Has("unknown", "quota:update-own") {
		t.Fatal("unknown role must fail closed")
	}
}
