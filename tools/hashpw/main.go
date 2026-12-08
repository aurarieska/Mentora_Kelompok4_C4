// Command hashpw mencetak bcrypt cost 12 hash untuk password yang diberikan.
//
// Dipakai sekali untuk membangkitkan hash seed admin pada migrasi
// 003_rbac.sql agar password asli TIDAK pernah ikut masuk repo.
//
// Pemakaian:
//
//	go run ./tools/hashpw "<password>"
//
// Output adalah satu baris berisi hash bcrypt saja (tanpa trailing
// newline), siap disalin menggantikan placeholder <BCRYPT_HASH_COST_12>
// di migrasi.
package main

import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

func main() {
	if len(os.Args) != 2 || os.Args[1] == "" {
		fmt.Fprintln(os.Stderr, "usage: hashpw <password>")
		os.Exit(2)
	}
	pw := os.Args[1]

	// bcrypt hanya menerima maksimal 72 byte.
	if len(pw) > 72 {
		fmt.Fprintln(os.Stderr, "password melebihi 72 byte")
		os.Exit(2)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gagal hash:", err)
		os.Exit(1)
	}
	// Tanpa newline supaya mudah dialihkan atau disalin ke SQL.
	fmt.Print(string(hash))
}
