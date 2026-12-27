package pm

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/RamXX/machinery/v2/internal/backlog"
	"github.com/RamXX/machinery/v2/internal/report"
)

// Attestation is one portable, attributed statement about a specific outcome.
type Attestation struct {
	Version     int    `json:"version"`
	Scope       string `json:"scope"`
	Kind        string `json:"kind"`
	Actor       string `json:"actor"`
	Session     string `json:"session,omitempty"`
	Agent       string `json:"agent,omitempty"`
	Observation string `json:"observation,omitempty"`
	Expect      string `json:"expect,omitempty"`
	Observed    string `json:"observed,omitempty"`
}

func (a Attestation) Validate(scope string) error {
	if a.Version != 1 || a.Scope != scope {
		return fmt.Errorf("record is for a different version or scope")
	}
	if a.Actor == "" || strings.IndexFunc(a.Actor+a.Session+a.Agent, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return fmt.Errorf("supply a single word for each identity, including --actor")
	}
	switch a.Kind {
	case "build":
		if a.Observation == "" && a.Expect == "" && a.Observed == "" {
			return nil
		}
	case "predict":
		if strings.TrimSpace(a.Observation) != "" && strings.TrimSpace(a.Expect) != "" && a.Observed == "" {
			return nil
		}
		return fmt.Errorf("predict requires --observation and --expect only")
	case "accept", "reject":
		if strings.TrimSpace(a.Observed) != "" && a.Observation == "" && a.Expect == "" {
			return nil
		}
		return fmt.Errorf("a verdict requires --observed only")
	}
	return fmt.Errorf("use --record build (no extra fields), predict, accept or reject")
}

// machinery:serves act:Candidate.authorize
func (o *Outcome) Review(r io.Reader) *report.Stage {
	s := report.New("review")
	if r == nil {
		if o.ReviewRequired {
			s.Errorf("independent review required: supply --review with build, predict and verdict records")
		} else {
			s.NotApplicable("routine and no contract changes")
		}
		return s
	}
	var records []Attestation
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		var a Attestation
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.DisallowUnknownFields()
		if len(records) >= 3 || dec.Decode(&a) != nil || dec.Decode(new(any)) != io.EOF {
			s.Errorf("invalid review line %d: expected exactly three JSON lines", len(records)+1)
			return s
		}
		if err := a.Validate(o.Scope); err != nil {
			s.Errorf("review line %d: %v", len(records)+1, err)
			return s
		}
		records = append(records, a)
	}
	if err := sc.Err(); err != nil {
		s.Errorf("read review: %v", err)
		return s
	}
	s.Count(len(records), "records")
	if len(records) != 3 || records[0].Kind != "build" || records[1].Kind != "predict" || (records[2].Kind != "accept" && records[2].Kind != "reject") {
		s.Errorf("review requires build, predict and verdict in order")
		return s
	}
	build, pred, v := records[0], records[1], records[2]
	if pred.Actor == build.Actor {
		s.Errorf("verifier is the builder: %s", pred.Actor)
	}
	judgeSessions(s, []backlog.Proof{{Actor: build.Actor, Session: build.Session, Agent: build.Agent}},
		[]backlog.Stamp{{Actor: pred.Actor, Fields: map[string]string{"session": pred.Session, "agent": pred.Agent}}})
	if v.Actor != pred.Actor || v.Session != pred.Session || v.Agent != pred.Agent {
		s.Errorf("verdict must come from the predicting context")
	}
	if v.Kind == "reject" {
		s.Errorf("rejected by %s: %s", v.Actor, v.Observed)
	}
	return s
}
