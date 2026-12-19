// Package collector ships the PowerShell script that gathers hardware data on
// Windows. The same script is served by the web server (with the server URL
// filled in, so it can upload the report) and embedded in the Windows agent.
package collector

import (
	_ "embed"
	"errors"
	"net/url"
	"strings"
)

//go:embed collect.ps1
var script string

// Placeholder is replaced with the server URL when the script is served.
const Placeholder = "__HARDCHECK_SERVER__"

// Raw returns the script as stored: it does not upload anything.
func Raw() []byte { return []byte(script) }

// ForServer returns the script that uploads the report to serverURL.
func ForServer(serverURL string) ([]byte, error) {
	u, err := url.Parse(serverURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("collector: server URL must be an absolute http(s) URL")
	}
	clean := strings.TrimRight(u.Scheme+"://"+u.Host+u.EscapedPath(), "/")
	// The value lands in a single-quoted PowerShell string; a URL from url.Parse
	// cannot contain quotes or newlines, but escape anyway.
	clean = strings.ReplaceAll(clean, "'", "''")
	return []byte(strings.Replace(script, Placeholder, clean, 1)), nil
}
