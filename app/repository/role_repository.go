package repository

import "context"

type RoleRepository struct {
	db DBTX
}

func NewRoleRepository(db DBTX) *RoleRepository {
	return &RoleRepository{db: db}
}

func (r *RoleRepository) LoadPermissions(ctx context.Context) (map[string]map[string]bool, error) {
	const q = `
		SELECT rp.role_name, p.code
		FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	perms := make(map[string]map[string]bool)
	for rows.Next() {
		var role, code string
		if err := rows.Scan(&role, &code); err != nil {
			return nil, err
		}
		if perms[role] == nil {
			perms[role] = make(map[string]bool)
		}
		perms[role][code] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return perms, nil
}
