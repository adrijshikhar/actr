package servers

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/adrijshikhar/actr/internal/service"
)

// The errors never repeat the input: it may hold a password.
var errBadAddress = errors.New("invalid address: use host, host:port, http://host or https://host, with no path")

// ParseAddress returns the base URL for an address as a person types or pastes it.
// Without a scheme it means http and the default port of actr.
func ParseAddress(raw string) (string, error) {
	scheme, rest, hasScheme := strings.Cut(strings.TrimSpace(raw), "://")
	if !hasScheme {
		scheme, rest = "http", scheme
	}
	rest = strings.TrimRight(rest, "/")
	if strings.ContainsAny(rest, "/?#@") {
		return "", errBadAddress
	}

	u, err := url.Parse(scheme + "://" + rest)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", errBadAddress
	}

	u.Host = strings.TrimSuffix(u.Host, ":")
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", errBadAddress
		}
	} else if !hasScheme {
		u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(service.DefaultWebPort))
	}
	return u.String(), nil
}
