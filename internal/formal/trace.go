package formal

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/RamXX/machinery/v2/internal/design"
	"github.com/RamXX/machinery/v2/internal/project"
)

func init() {
	design.AlloyFindings = alloyFindings
	design.ValidateAlloyTrace = validateAlloyTrace
}

// Derive obligation identity independently of a potentially damaged trace.
// This fallback never authorizes replay, even for a current result.
func alloyFindings(p *project.Project) map[string]design.TraceRef {
	refs := map[string]design.TraceRef{}
	specs, _ := Load(p)
	for _, s := range specs {
		if s.Tool != "alloy" || len(s.Problems) > 0 {
			continue
		}
		res, ok := LoadResult(p, s)
		if !ok {
			continue
		}
		for _, run := range s.Runs {
			rr := res.run(run.Name)
			if rr == nil || rr.Outcome != "violated" {
				continue
			}
			path := s.TracePath(run.Name)
			refs[path] = design.TraceRef{Path: path, ID: "cx:" + s.Spec + ":" + run.Name, Spec: s.Spec, Run: run.Name,
				Tool: "alloy", Violates: rr.Violated, Expect: "undetermined"}
		}
	}
	return refs
}

// Validate at inventory load, before any consumer can use the replay verdict.
// This is a consistency check. Only --verify establishes solver reproduction.
func validateAlloyTrace(d *design.Design, t design.TraceRef, data []byte) error {
	p := d.P
	if !specNameRe.MatchString(t.Spec) || !specNameRe.MatchString(t.Run) {
		return fmt.Errorf("invalid spec or run")
	}
	s := loadOne(p, Dir(p)+"/"+t.Spec+Suffix)
	r := s.RunByName(t.Run)
	if t.Version != 2 || t.Tool != "alloy" {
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
	want, err := Skeleton(d, s)
	if err != nil || !bytes.Equal(want, skeleton) {
		return fmt.Errorf("stale Alloy skeleton; run machinery formal gen")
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
	if !ok || !res.current(s, skeleton, props) {
		return fmt.Errorf("missing or stale Alloy result")
	}
	rr := res.run(t.Run)
	if rr == nil || rr.Outcome != "violated" || rr.Violated != t.Violates || rr.Trace != strings.TrimPrefix(t.Path, s.Dir+"/") || rr.TraceSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return fmt.Errorf("no matching current Alloy finding and trace digest")
	}
	return nil
}
