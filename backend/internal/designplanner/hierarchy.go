package designplanner

func blockEmphasis(in Input, g Group, p Plan) string {
	// Use a common heading weight across comparable stages and alternatives.
	if !p.Mismatch && has("sequence timeline cycle comparison", p.Reason) {
		return "equal heading weight"
	}
	switch g.Priority {
	case "high":
		return "prominent"
	case "low":
		return "supporting"
	}
	return "standard"
}
