package auth

import (
	"fmt"
	"strings"
)

// DeviceInfo holds structured metadata parsed from a request's User-Agent.
type DeviceInfo struct {
	ID      string
	Name    string
	Type    string // desktop | mobile | tablet | bot | cli | unknown
	Browser string
	OS      string
}

// ParseUserAgent extracts a human-readable device summary without external deps.
func ParseUserAgent(ua string) DeviceInfo {
	raw := strings.TrimSpace(ua)
	if raw == "" {
		return DeviceInfo{Name: "Unknown Device", Type: "unknown"}
	}
	lower := strings.ToLower(raw)

	info := DeviceInfo{
		Type:    detectDeviceType(lower),
		OS:      detectOS(lower),
		Browser: detectBrowser(raw, lower),
	}

	switch {
	case info.Browser != "" && info.OS != "":
		info.Name = fmt.Sprintf("%s on %s", info.Browser, info.OS)
	case info.Browser != "":
		info.Name = info.Browser
	case info.OS != "":
		info.Name = info.OS
	default:
		info.Name = "Unknown Device"
	}
	return info
}

func detectDeviceType(lower string) string {
	switch {
	case strings.Contains(lower, "bot") || strings.Contains(lower, "crawler") || strings.Contains(lower, "spider"):
		return "bot"
	case strings.Contains(lower, "curl/") || strings.Contains(lower, "httpie") ||
		strings.Contains(lower, "postman") || strings.Contains(lower, "insomnia") ||
		strings.Contains(lower, "go-http-client") || strings.Contains(lower, "python-requests"):
		return "cli"
	case strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") ||
		(strings.Contains(lower, "android") && !strings.Contains(lower, "mobile")):
		return "tablet"
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipod") ||
		strings.Contains(lower, "android") || strings.Contains(lower, "mobile"):
		return "mobile"
	case strings.Contains(lower, "macintosh") || strings.Contains(lower, "windows") ||
		strings.Contains(lower, "linux") || strings.Contains(lower, "cros"):
		return "desktop"
	default:
		return "unknown"
	}
}

func detectOS(lower string) string {
	switch {
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipod"):
		return "iOS"
	case strings.Contains(lower, "ipad"):
		return "iPadOS"
	case strings.Contains(lower, "android"):
		return "Android"
	case strings.Contains(lower, "mac os x") || strings.Contains(lower, "macintosh"):
		return "macOS"
	case strings.Contains(lower, "windows"):
		return "Windows"
	case strings.Contains(lower, "cros"):
		return "ChromeOS"
	case strings.Contains(lower, "linux"):
		return "Linux"
	default:
		return ""
	}
}

func detectBrowser(raw, lower string) string {
	// Order matters because Chromium UAs include Chrome and Safari tokens.
	switch {
	case strings.Contains(lower, "edg/"):
		return nameWithMajor(raw, "Edg/", "Edge")
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera/"):
		if v := nameWithMajor(raw, "OPR/", "Opera"); v != "Opera" {
			return v
		}
		return nameWithMajor(raw, "Opera/", "Opera")
	case strings.Contains(lower, "firefox/"):
		return nameWithMajor(raw, "Firefox/", "Firefox")
	case strings.Contains(lower, "chrome/"):
		return nameWithMajor(raw, "Chrome/", "Chrome")
	case strings.Contains(lower, "safari/") && strings.Contains(lower, "version/"):
		return nameWithMajor(raw, "Version/", "Safari")
	case strings.Contains(lower, "curl/"):
		return nameWithMajor(raw, "curl/", "curl")
	case strings.Contains(lower, "postmanruntime/"):
		return "Postman"
	case strings.Contains(lower, "insomnia/"):
		return "Insomnia"
	case strings.Contains(lower, "go-http-client/"):
		return "Go HTTP Client"
	default:
		return ""
	}
}

func nameWithMajor(raw, token, label string) string {
	idx := strings.Index(strings.ToLower(raw), strings.ToLower(token))
	if idx == -1 {
		return label
	}
	rest := raw[idx+len(token):]
	end := strings.IndexAny(rest, " .;/")
	if end > 0 {
		return label + " " + rest[:end]
	}
	if rest != "" {
		return label + " " + rest
	}
	return label
}

func newDeviceID() (string, error) {
	return randomHex(16)
}
