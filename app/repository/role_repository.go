package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RoleRepository membaca pasangan role -> permission dari tabel RBAC.
type RoleRepository struct {
	db DBTX
}

func NewRoleRepository(db DBTX) *RoleRepository {
	return &RoleRepository{db: db}
}

func (r *RoleRepository) WithTx(tx pgx.Tx) *RoleRepository {
	return &RoleRepository{db: tx}
}

// LoadPermissions memuat seluruh pasangan (role_name, permission.code)
// dari role_permissions JOIN permissions. Hasilnya berbentuk
// map[role]map[code]bool agar Has() cukup satu lookup.
//
// Dipanggil SEKALI saat startup oleh main.go, lalu dibungkus
// helper.PermissionSet. Jika gagal, aplikasi tidak boleh start.
func (r *RoleRepository) LoadPermissions(ctx context.Context) (map[string]map[string]bool, error) {
	const q = `
		SELECT rp.role_name, p.code
		FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, mapPgError(err)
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
