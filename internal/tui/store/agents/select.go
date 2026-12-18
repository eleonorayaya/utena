package agents

// Blocked are the agents waiting on an answer.
func Blocked(s Store) []Agent {
	var out []Agent
	for _, a := range s.list {
		if a.State == "blocked" {
			out = append(out, a)
		}
	}
	return out
}
