package wn

// ProjectLess returns a comparison that orders project names with defaultName
// first and all others ascending. An empty defaultName gives plain ordering.
func ProjectLess(defaultName string) func(a, b string) bool {
	return func(a, b string) bool {
		if defaultName != "" && a != b {
			if a == defaultName {
				return true
			}
			if b == defaultName {
				return false
			}
		}
		return a < b
	}
}
