package service

// Role konstanta paten untuk pengecekan kepemilikan di service layer.
const (
	RoleAdmin   = "admin"
	RoleMentor  = "mentor"
	RolePeserta = "peserta"
)

// IsMentorOwner adalah fungsi murni untuk cek kepemilikan baris
// mentors. True hanya jika JWT subject adalah mentor dengan user_id
// yang sama dengan mentor.user_id (lihat paten §2 dan §3.3).
//
// Fail closed: role bukan "mentor", ID 0 atau negatif, atau ketidak-
// cocokan ID selalu memulangkan false.
//
// Pure: tidak menyentuh DB maupun fiber.Ctx — cocok untuk unit test
// table-driven.
func IsMentorOwner(jwtUserID int, jwtRole string, mentorUserID int) bool {
	if jwtRole != RoleMentor {
		return false
	}
	if jwtUserID <= 0 || mentorUserID <= 0 {
		return false
	}
	return jwtUserID == mentorUserID
}
