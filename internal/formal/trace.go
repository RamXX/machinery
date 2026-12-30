package formal

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
)

func init() { design.ValidateAlloyTrace = validateAlloyTrace }

// Validate at inventory load, before any consumer can use the replay verdict.
// This is a consistency check. Only --verify establishes solver reproduction.
func validateAlloyTrace(p *project.Project, t design.TraceRef, data []byte) error {
	if !specNameRe.MatchString(t.Spec) || !specNameRe.MatchString(t.Run) {
		return fmt.Errorf("invalid spec or run")
	}
	s := loadOne(p, Dir(p)+"/"+t.Spec+Suffix)
	r := s.RunByName(t.Run)
	if t.Version != 2 {
		return fmt.Errorf("legacy or unknown Alloy trace version %d", t.Version)
	}
	if len(s.Problems) != 0 || s.Tool != "alloy" || r == nil || t.Path != s.TracePath(t.Run) || t.ID != "cx:"+t.Spec+":"+t.Run || t.Expect != expectOf(r) || !contains(r.Invariants, t.Violates) {
		return fmt.Errorf("trace does not match the Alloy manifest")
	}
	skeleton, e1 := p.Read(s.SkeletonPath())
	props, e2 := p.Read(s.PropsPath())
	if e1 != nil || e2 != nil {
		return fmt.Errorf("missing Alloy input")
	}
	var trace struct {
		Instance Witness `json:"instance"`
	}
	if err := json.Unmarshal(data, &trace); err != nil {
		return fmt.Errorf("invalid Alloy witness: %w", err)
	}
	if trace.Instance.Command != fmt.Sprintf("Check %s for %d", t.Violates, alloyScope(r)) {
		return fmt.Errorf("wrong Alloy command")
	}
	if err := trace.Instance.validate(skeleton); err != nil {
		return err
	}
	res, ok := LoadResult(p, s)
	if !ok || res.Spec != s.Spec || res.Tool != s.Tool || res.ToolVersion != AlloyTool.Label() || res.InputSHA256 != s.InputHash(skeleton, props) {
		return fmt.Errorf("missing or stale Alloy result")
	}
	rr := res.run(t.Run)
	if rr == nil || rr.Outcome != "violated" || rr.Violated != t.Violates || rr.Trace != strings.TrimPrefix(t.Path, s.Dir+"/") || rr.TraceSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return fmt.Errorf("no matching current Alloy finding and trace digest")
	}
	return nil
}
