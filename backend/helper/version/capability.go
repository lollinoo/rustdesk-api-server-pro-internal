package version

import (
	"strconv"
	"strings"
)

type Capability struct {
	TranslateMode bool `json:"translate_mode"`
}

func ResolveCapability(version string) Capability {
	return Capability{
		TranslateMode: versionGTE(version, "1.4.6"),
	}
}

func versionGTE(version string, target string) bool {
	v := parseVersion(version)
	t := parseVersion(target)
	for i := 0; i < 3; i++ {
		if v[i] > t[i] {
			return true
		}
		if v[i] < t[i] {
			return false
		}
	}
	return true
}

func parseVersion(version string) [3]int {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if !strings.Contains(version, ".") {
		// hbb_common encodes major*1,000,000 + minor*1,000 + patch*10 + build.
		n, err := strconv.Atoi(version)
		if err != nil || n < 0 {
			return [3]int{}
		}
		return [3]int{n / 1_000_000, n / 1_000 % 1_000, n / 10 % 100}
	}
	version, _, _ = strings.Cut(version, "-")
	parts := strings.Split(version, ".")
	parsed := [3]int{}
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return [3]int{}
		}
		parsed[i] = n
	}
	return parsed
}
