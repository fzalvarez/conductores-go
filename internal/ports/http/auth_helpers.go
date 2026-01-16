package http

func hasAnyRole(roles []string, want ...string) bool {
	if len(want) == 0 {
		return true
	}
	m := map[string]struct{}{}
	for _, r := range roles {
		m[r] = struct{}{}
	}
	for _, w := range want {
		if _, ok := m[w]; ok {
			return true
		}
	}
	return false
}
