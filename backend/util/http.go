package util

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ReleaseClient validates the flag before release discovery. The same client
// follows redirects and downloads the selected archive.
func ReleaseClient(proxy string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5") || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("invalid release proxy URL")
		}
		if port := u.Port(); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return nil, fmt.Errorf("invalid release proxy port")
			}
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &http.Client{Transport: transport, Timeout: 10 * time.Minute}, nil
}

func GetReleaseResponse(c *http.Client, location string) (*http.Response, error) {
	r, err := c.Get(location)
	if err != nil {
		return nil, err
	}
	if r.StatusCode != http.StatusOK {
		r.Body.Close()
		return nil, fmt.Errorf("release request returned %s", r.Status)
	}
	return r, nil
}
