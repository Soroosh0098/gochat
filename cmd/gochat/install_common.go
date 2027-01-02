package main

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

func parseOrigin(origin string) (*url.URL, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || u.ForceQuery || strings.ContainsAny(origin, "\r\n\t \"'\\") {
		return nil, errors.New("origin must be an absolute HTTP/HTTPS URL without path, e.g. http://192.168.1.10:8080")
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return nil, errors.New("invalid origin port")
		}
	}
	return u, nil
}
func originListen(origin, explicit string, directTLS bool) (string, error) {
	u, err := parseOrigin(origin)
	if err != nil {
		return "", err
	}
	if directTLS && u.Scheme != "https" {
		return "", errors.New("certificate requires an HTTPS origin")
	}
	if explicit != "" {
		if strings.ContainsAny(explicit, "\r\n\t \"'\\") {
			return "", errors.New("invalid listen address")
		}
		host, port, e := net.SplitHostPort(explicit)
		n, er := strconv.Atoi(port)
		if e != nil || er != nil || n < 1 || n > 65535 || (host != "" && host != "localhost" && net.ParseIP(host) == nil) {
			return "", errors.New("listen must be an IP and port, e.g. 0.0.0.0:8080")
		}
		return explicit, nil
	}
	if u.Scheme == "https" && !directTLS {
		return "127.0.0.1:8080", nil
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	host := "0.0.0.0"
	if u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" {
		host = "127.0.0.1"
	}
	if u.Hostname() == "::1" {
		host = "::1"
	} else if ip := net.ParseIP(u.Hostname()); ip != nil && ip.To4() == nil {
		host = "::"
	}
	return net.JoinHostPort(host, port), nil
}
