// Package version holds the machinery version.
package version

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime/debug"
)

// Version and BuildDate may be set at link time by the Makefile.
var (
	Version   = "dev"
	BuildDate = "unknown"
)

// Commit reports the source revision embedded by the Go toolchain.
func Commit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return "unknown"
	}
	if modified {
		revision += "-dirty"
	}
	return revision
}

//go:embed toolchain.json
var lock []byte

type selection struct {
	Version, URL, SHA256, Minimum, Before string
}

func selected() map[string]selection {
	var doc struct{ Tools map[string]selection }
	if err := json.Unmarshal(lock, &doc); err != nil {
		panic(err)
	}
	return doc.Tools
}

var (
	pins         = selected()
	ModelithMin  = pins["modelith"].Minimum
	ModelithVer  = pins["modelith"].Version
	XStateMin    = pins["xstate"].Minimum
	XStateVer    = pins["xstate"].Version
	XStateBefore = pins["xstate"].Before
	TLAVersion   = "v" + pins["tla2tools"].Version
	TLASHA256    = pins["tla2tools"].SHA256
	TLAURL       = pins["tla2tools"].URL
	AlloyVer     = "v" + pins["alloy"].Version
	AlloySHA256  = pins["alloy"].SHA256
	AlloyURL     = pins["alloy"].URL
)

// AtLeast compares validated three-part release numbers with a locked bound.
func AtLeast(got [3]int, bound string) bool {
	var want [3]int
	if _, err := fmt.Sscanf(bound, "%d.%d.%d", &want[0], &want[1], &want[2]); err != nil {
		panic(err)
	}
	for i := range got {
		if got[i] != want[i] {
			return got[i] > want[i]
		}
	}
	return true
}
