package helper

// PermissionSet membungkus snapshot map[role]map[permission]bool yang
// di-load sekali saat startup oleh main.go (lihat
// repository.RoleRepository.LoadPermissions).
//
// Semua method bersifat FAIL CLOSED: receiver nil, map nil, role tidak
// dikenal, atau permission tidak dikenal selalu memulangkan false.
// Fail closed memastikan middleware RequirePermission tidak pernah
// mengizinkan akses hanya karena struktur data belum siap atau rusak.
type PermissionSet struct {
	perms map[string]map[string]bool
}

// NewPermissionSet menerima snapshot izin per role. Nilai nil tetap
// valid dan menghasilkan PermissionSet yang menolak semua Has().
func NewPermissionSet(perms map[string]map[string]bool) *PermissionSet {
	return &PermissionSet{perms: perms}
}

// Has memulangkan true hanya jika role dikenal dan memiliki permission
// tersebut. Role atau permission kosong juga dianggap tidak dikenal.
func (p *PermissionSet) Has(role, permission string) bool {
	if p == nil || p.perms == nil {
		return false
	}
	if role == "" || permission == "" {
		return false
	}
	rp, ok := p.perms[role]
	if !ok || rp == nil {
		return false
	}
	return rp[permission]
}

// Roles memulangkan daftar role yang dikenal. Kosong ketika receiver
// nil atau map internal nil. Dipakai untuk logging startup.
func (p *PermissionSet) Roles() []string {
	if p == nil || p.perms == nil {
		return nil
	}
	out := make([]string, 0, len(p.perms))
	for r := range p.perms {
		out = append(out, r)
	}
	return out
}
