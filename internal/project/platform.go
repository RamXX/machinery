package project

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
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

// EvidencePlatforms returns evidence.platforms: the platforms on each of which
// an id must be proven, judged over the runs of that platform only (section
// 10.4); nil when the key is absent.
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
		return Errf("evidence.platforms: the list is empty: list the platforms on which an id must be proven, or leave the key out")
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

// nullPlatforms reports whether a machinery.yaml writes evidence.platforms
// with no value (platforms: or platforms: null), which section 2 reads as
// the empty list.
func nullPlatforms(data []byte) bool {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return false
	}
	ev := mappingValue(doc.Content[0], "evidence")
	if ev == nil {
		return false
	}
	v := mappingValue(ev, "platforms")
	return v != nil && v.Kind == yaml.ScalarNode && v.ShortTag() == "!!null"
}

// nullSettle reports whether a machinery.yaml writes evidence.settle with no
// value (settle:, settle: null or settle: ~), which YAML decodes as no key and
// section 2 refuses.
func nullSettle(data []byte) bool {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return false
	}
	v := mappingValue(mappingValue(doc.Content[0], "evidence"), "settle")
	return v != nil && v.Kind == yaml.ScalarNode && v.ShortTag() == "!!null"
}

// mappingValue returns the value of a key of a mapping node, nil when the
// node is no mapping or has no such key.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
