package dy

import "strings"

// CurrentCookies is the login in use as cookie name/value pairs. The App
// recommendation feed needs the same login as the web client; parsing the
// stored Cookie header keeps the old single-account client as the source of
// truth.
func (c *Client) CurrentCookies() []Cookie {
	l := c.cookies()
	if !l.signedIn || strings.TrimSpace(l.cookie) == "" {
		return nil
	}
	var out []Cookie
	for _, part := range strings.Split(l.cookie, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		out = append(out, Cookie{Name: strings.TrimSpace(name), Value: strings.TrimSpace(value)})
	}
	return out
}
