package formal

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/RamXX/machinery/v2/internal/project"
)

type Provenance struct {
	JarSHA256 string `json:"jar_sha256"`
	Reader    string `json:"reader"`
	Go        string `json:"go"`
	Java      string `json:"java"`
}

// Reader versions change when result interpretation changes, independently
// for each solver. The pure stage needs no installed Java runtime.
func (t Tool) Provenance(java string) Provenance {
	reader := "tlc-text-v2"
	if t.Name == "alloy" {
		reader = "alloy-xml-v2"
	}
	return Provenance{t.SHA256, reader, runtime.Version(), java}
}

func (r *Result) current(s *Spec, skeleton, props []byte) bool {
	t := ToolFor(s.Tool)
	return r.Version == 1 && r.Spec == s.Spec && r.Tool == s.Tool && r.ToolVersion == t.Label() &&
		r.Provenance.Java != "" && r.Provenance == t.Provenance(r.Provenance.Java) &&
		r.InputSHA256 == s.InputHash(skeleton, props, r.Provenance)
}

// Environment holds a single immutable selection for an entire formal command.
type Environment struct{ java, dir, version string }

func Prepare(p *project.Project, specs []*Spec) (*Environment, error) {
	var tools []Tool
	for _, s := range specs {
		tools = append(tools, ToolFor(s.Tool))
	}
	return resolve(p, tools)
}

func resolve(p *project.Project, tools []Tool) (*Environment, error) {
	e := &Environment{dir: p.ToolsDir()}
	if len(tools) == 0 {
		return e, nil
	}
	if dir, err := filepath.EvalSymlinks(e.dir); err == nil {
		e.dir = dir
	}
	seen := map[string]bool{}
	for _, t := range tools {
		if seen[t.Name] {
			continue
		}
		if err := t.Verify(e.dir); err != nil {
			return nil, &ToolError{err.Error()}
		}
		seen[t.Name] = true
	}
	java := p.Cfg.Tools.Java
	exe, err := exec.LookPath(java)
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	missing := &ToolError{fmt.Sprintf("java runtime not found (%s)", java)}
	if err != nil {
		return nil, missing
	}
	out, err := exec.Command(exe, "-XshowSettings:properties", "-version").CombinedOutput()
	if err != nil {
		return nil, missing
	}
	props := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " = "); ok {
			props[k] = v
		}
	}
	if props["java.runtime.version"] == "" || props["java.vendor"] == "" {
		return nil, &ToolError{"cannot identify Java runtime and vendor"}
	}
	e.java = exe
	e.version = props["java.vendor"] + " " + props["java.runtime.version"]
	return e, nil
}
