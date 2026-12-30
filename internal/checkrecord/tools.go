package checkrecord

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/RamXX/machinery/v2/internal/formal"
	"github.com/RamXX/machinery/v2/internal/project"
)

// status reads fingerprints without invoking tools from project configuration.
func toolInputs(p *project.Project) map[string]string {
	inputs := map[string]string{"go": runtime.Version()}
	if len(p.Cfg.Design.Models) > 0 {
		name, _ := exec.LookPath(p.Cfg.Tools.Modelith)
		inputs["modelith"] = digest(name)
	}
	if p.Cfg.Tools.XState && p.Cfg.HasMachines() {
		name, _ := exec.LookPath(p.Cfg.Tools.Node)
		inputs["node"] = digest(name)
		inputs["xstate"] = digest(filepath.Join(p.ToolsDir(), "xstate", "node_modules", "xstate"))
	}
	specs, _ := formal.Load(p)
	for _, s := range specs {
		t := formal.ToolFor(s.Tool)
		inputs[t.Name] = t.Label() + " " + t.SHA256 + " " + t.Provenance("").Reader
	}
	return inputs
}

func digest(name string) string {
	if name == "" {
		return "unavailable"
	}
	root, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "unavailable"
	}
	h := sha256.New()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported tool entry")
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		file := sha256.New()
		if _, err := io.Copy(file, f); err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %x\n", filepath.ToSlash(rel), file.Sum(nil))
		return nil
	})
	if err != nil {
		return "unavailable"
	}
	return hex.EncodeToString(h.Sum(nil))
}
