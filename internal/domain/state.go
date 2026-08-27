package domain

type RevisionStatus string

const (
	StatusReceiving       RevisionStatus = "RECEIVING"
	StatusAwaitingProfile RevisionStatus = "AWAITING_PROFILE"
	StatusCorrecting      RevisionStatus = "CORRECTING"
	StatusPendingReview   RevisionStatus = "PENDING_REVIEW"
	StatusQuarantined     RevisionStatus = "QUARANTINED"
	StatusSealed          RevisionStatus = "SEALED"
	StatusVoided          RevisionStatus = "VOIDED"
)

func CanTransition(from, to RevisionStatus, approved bool, activeJob bool) bool {
	switch from {
	case StatusReceiving:
		return to == StatusAwaitingProfile || to == StatusQuarantined || (to == StatusVoided && !activeJob)
	case StatusAwaitingProfile:
		return to == StatusCorrecting || to == StatusVoided
	case StatusCorrecting:
		return to == StatusPendingReview || to == StatusQuarantined || to == StatusAwaitingProfile
	case StatusPendingReview:
		return to == StatusQuarantined || (to == StatusSealed && approved) || (to == StatusVoided && !activeJob)
	case StatusQuarantined:
		return to == StatusVoided && !activeJob
	default:
		return false
	}
}
