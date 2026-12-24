package dy

// SessionOf is the sessionid value among cs, or "" when there is none.
// Kept as a small compatibility helper for callers shared with newer upstream
// multi-account code.
func SessionOf(cs []Cookie) string {
	for _, c := range cs {
		if c.Name == "sessionid" && c.Value != "" {
			return c.Value
		}
	}
	return ""
}
