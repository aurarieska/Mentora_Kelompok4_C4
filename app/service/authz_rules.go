package service

func IsMentorOwner(mentorUserID, authUserID int) bool {
	return mentorUserID != 0 && mentorUserID == authUserID
}
