package domain

func CanTransition(from, to string) bool {
	switch to {
	case "closed":
		return from == "created" || from == "assigned" || from == "paused" || from == "working"
	case "working":
		return from == "assigned" || from == "paused"
	case "paused":
		return from == "working"
	}
	return false
}
func Staff(role string) bool { return role == "owner" || role == "moderator" }
func ValidPreset(name string) bool {
	return name == "anonymous" || name == "standard" || name == "custom"
}
