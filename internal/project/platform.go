package project

import (
	"fmt"
	"strings"
)

// goPlatforms are the os/arch pairs Go builds for, as go tool dist list
// prints them (section 2, evidence.platforms).
var goPlatforms = []string{
	"aix/ppc64",
	"android/386", "android/amd64", "android/arm", "android/arm64",
	"darwin/amd64", "darwin/arm64",
	"dragonfly/amd64",
	"freebsd/386", "freebsd/amd64", "freebsd/arm", "freebsd/arm64",
	"illumos/amd64",
	"ios/amd64", "ios/arm64",
	"js/wasm",
	"linux/386", "linux/amd64", "linux/arm", "linux/arm64", "linux/loong64",
	"linux/mips", "linux/mips64", "linux/mips64le", "linux/mipsle",
	"linux/ppc64", "linux/ppc64le", "linux/riscv64", "linux/s390x",
	"netbsd/386", "netbsd/amd64", "netbsd/arm", "netbsd/arm64",
	"openbsd/386", "openbsd/amd64", "openbsd/arm", "openbsd/arm64", "openbsd/ppc64", "openbsd/riscv64",
	"plan9/386", "plan9/amd64", "plan9/arm",
	"solaris/amd64",
	"wasip1/wasm",
	"windows/386", "windows/amd64", "windows/arm64",
}

// PlatformRemedy follows every reason PlatformProblem gives.
const PlatformRemedy = "write os/arch as go tool dist list prints it, such as linux/amd64 or darwin/arm64"

// PlatformProblem says why a value is not a platform, starting with the
// value quoted, and "" when it is one: an os/arch pair Go builds for,
// compared exactly (section 2).
func PlatformProblem(v string) string {
	osName, arch, ok := strings.Cut(v, "/")
	if !ok || osName == "" || arch == "" || strings.Contains(arch, "/") {
		return fmt.Sprintf("%q is not os/arch", v)
	}
	knownOS, knownArch, pair := false, false, false
	for _, p := range goPlatforms {
		o, a, _ := strings.Cut(p, "/")
		knownOS = knownOS || o == osName
		knownArch = knownArch || a == arch
		pair = pair || p == v
	}
	switch {
	case !knownOS:
		return fmt.Sprintf("%q: unknown os %q", v, osName)
	case !knownArch:
		return fmt.Sprintf("%q: unknown arch %q", v, arch)
	case !pair:
		return fmt.Sprintf("%q: Go does not build for %s", v, v)
	}
	return ""
}

// EvidencePlatforms returns evidence.platforms: the platforms on which an id
// needs a pass (section 10.4); nil when the key is absent.
func (c *Config) EvidencePlatforms() []string {
	if c.Evidence == nil || c.Evidence.Platforms == nil {
		return nil
	}
	return *c.Evidence.Platforms
}

// validatePlatforms holds evidence.platforms to section 2.
func (c *Config) validatePlatforms() error {
	if c.Evidence == nil || c.Evidence.Platforms == nil {
		return nil
	}
	ps := *c.Evidence.Platforms
	if len(ps) == 0 {
		return Errf("evidence.platforms: the list is empty: list the platforms on which an id needs a pass, or leave the key out")
	}
	seen := map[string]bool{}
	for _, p := range ps {
		if why := PlatformProblem(p); why != "" {
			return Errf("evidence.platforms: %s; %s", why, PlatformRemedy)
		}
		if seen[p] {
			return Errf("evidence.platforms: %q is listed twice: list each platform once", p)
		}
		seen[p] = true
	}
	return nil
}
