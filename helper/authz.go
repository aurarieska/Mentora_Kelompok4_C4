package helper

// PermissionSet stores role-to-permission mappings and fails closed on nil or unknown roles.
type PermissionSet struct {
	roles map[string]map[string]bool
}

func NewPermissionSet(roles map[string]map[string]bool) *PermissionSet {
	return &PermissionSet{roles: roles}
}

func (p *PermissionSet) Has(role, perm string) bool {
	if p == nil || p.roles == nil {
		return false
	}
	perms, ok := p.roles[role]
	if !ok {
		return false
	}
	return perms[perm]
}
