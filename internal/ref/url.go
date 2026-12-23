package ref

import (
	"net/url"
	"strings"
)

// FromURL converts the URL of a Copr web page into its host and the reference
// it shows: a build, a package, or the project for any other project page. ok
// is false when s is not a Copr page URL, and the reference is empty when the
// page is not about any of these.
func FromURL(s string) (host, reference string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", "", false
	}
	path := strings.Split(strings.Trim(u.Path, "/"), "/")
	if path[0] != "coprs" {
		return "", "", false
	}
	path = path[1:]
	if len(path) >= 2 && path[0] == "build" {
		return u.Host, path[1], true
	}
	group := ""
	if len(path) > 0 && path[0] == "g" {
		group, path = "@", path[1:]
	}
	if len(path) < 2 {
		return u.Host, "", true
	}
	project := group + path[0] + "/" + path[1]
	if len(path) >= 4 {
		switch path[2] {
		case "build":
			return u.Host, path[3], true
		case "package":
			return u.Host, project + "/" + path[3], true
		}
	}
	return u.Host, project, true
}
