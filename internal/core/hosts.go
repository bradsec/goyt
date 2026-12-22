package core

import (
	"net"
	"strings"
)

// BlockedDownloadHost reports whether a download target should be refused to
// limit SSRF. It blocks loopback, the unspecified address, and the cloud
// instance-metadata endpoints by literal host. Hostnames that resolve to those
// addresses via DNS are not caught here; yt-dlp resolves the name itself, so
// this is a best-effort guard against the obvious internal targets, not a
// complete SSRF defense (finding API-3).
func BlockedDownloadHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	// Cloud instance-metadata service addresses.
	// Equal also matches the IPv4-mapped form, ::ffff:169.254.169.254.
	return ip.Equal(net.IPv4(169, 254, 169, 254)) || ip.Equal(net.ParseIP("fd00:ec2::254"))
}
