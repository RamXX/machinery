package formal

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Witness represents relations directly. Atom labels are opaque, and only
// meaningful within a single solution. Int and seq/Int have implicit domains.
type Witness struct {
	Command    string      `json:"command"`
	Bitwidth   int         `json:"bitwidth"`
	MaxSeq     int         `json:"maxseq"`
	Signatures []Signature `json:"signatures"`
	Relations  []Relation  `json:"relations"`
}

type Signature struct {
	Name         string   `json:"name"`
	Parent       string   `json:"extends,omitempty"`
	Bounds       []string `json:"subset_of,omitempty"`
	Multiplicity string   `json:"multiplicity,omitempty"`
	Abstract     bool     `json:"abstract,omitempty"`
	Atoms        []string `json:"atoms"`
}

type Relation struct {
	Owner  string     `json:"owner,omitempty"` // absent for skolems
	Name   string     `json:"name"`
	Types  [][]string `json:"types"`
	Tuples [][]string `json:"tuples"`
}

type xmlAtom struct {
	Label string `xml:"label,attr"`
}
type xmlType struct {
	ID string `xml:"ID,attr"`
}
type xmlDecl struct {
	ID       string `xml:"ID,attr"`
	Label    string `xml:"label,attr"`
	Parent   string `xml:"parentID,attr"`
	Variable string `xml:"var,attr"`
}
type xmlSignature struct {
	xmlDecl
	One      string    `xml:"one,attr"`
	Lone     string    `xml:"lone,attr"`
	Some     string    `xml:"some,attr"`
	Abstract string    `xml:"abstract,attr"`
	Atoms    []xmlAtom `xml:"atom"`
	Bounds   []xmlType `xml:"type"`
}
type xmlRelation struct {
	xmlDecl
	Types []struct {
		Columns []xmlType `xml:"type"`
	} `xml:"types"`
	Tuples []struct {
		Atoms []xmlAtom `xml:"atom"`
	} `xml:"tuple"`
}
type xmlInstance struct {
	Command  string         `xml:"command,attr"`
	Length   int            `xml:"tracelength,attr"`
	Min      int            `xml:"mintrace,attr"`
	Max      int            `xml:"maxtrace,attr"`
	Bitwidth int            `xml:"bitwidth,attr"`
	MaxSeq   int            `xml:"maxseq,attr"`
	Sigs     []xmlSignature `xml:"sig"`
	Fields   []xmlRelation  `xml:"field"`
	Skolems  []xmlRelation  `xml:"skolem"`
	Other    []xml.Name     `xml:",any"`
}

func readWitness(file, command string, skeleton []byte) (*Witness, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("missing or unreadable solution XML")
	}
	var doc struct {
		XMLName   xml.Name      `xml:"alloy"`
		Instances []xmlInstance `xml:"instance"`
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid solution XML: %w", err)
	}
	for {
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if b, ok := t.(xml.CharData); e != nil || !ok || len(bytes.TrimSpace(b)) != 0 {
			return nil, fmt.Errorf("extra data after solution XML")
		}
	}
	if len(doc.Instances) != 1 {
		return nil, fmt.Errorf("expected one static XML instance, got %d", len(doc.Instances))
	}
	x := doc.Instances[0]
	if x.Command != command {
		return nil, fmt.Errorf("unexpected XML command %q", x.Command)
	}
	if x.Length != 1 || x.Min != -1 || x.Max != -1 || len(x.Other) > 0 {
		return nil, fmt.Errorf("unsupported solution, use a static Alloy model")
	}
	w := &Witness{Command: x.Command, Bitwidth: x.Bitwidth, MaxSeq: x.MaxSeq, Relations: []Relation{}}
	names := map[string]string{}
	ids := map[string]bool{}
	register := func(d xmlDecl) error {
		if d.ID == "" || ids[d.ID] || d.Label == "" || d.Variable != "" {
			return fmt.Errorf("invalid, repeated or variable declaration %q", d.Label)
		}
		ids[d.ID] = true
		return nil
	}
	for _, s := range x.Sigs {
		if err := register(s.xmlDecl); err != nil {
			return nil, err
		}
		names[s.ID] = s.Label
	}
	for _, s := range x.Sigs {
		sig := Signature{Name: s.Label, Parent: names[s.Parent], Atoms: []string{}, Abstract: s.Abstract == "yes"}
		if s.Parent != "" && sig.Parent == "" {
			return nil, fmt.Errorf("%s: unknown parent ID %s", s.Label, s.Parent)
		}
		for _, b := range s.Bounds {
			sig.Bounds = append(sig.Bounds, names[b.ID])
		}
		switch {
		case s.One == "yes":
			sig.Multiplicity = "one"
		case s.Some == "yes":
			sig.Multiplicity = "some"
		case s.Lone == "yes":
			sig.Multiplicity = "lone"
		}
		for _, a := range s.Atoms {
			sig.Atoms = append(sig.Atoms, a.Label)
		}
		slices.Sort(sig.Atoms)
		slices.Sort(sig.Bounds)
		w.Signatures = append(w.Signatures, sig)
	}
	for i, f := range append(x.Fields, x.Skolems...) {
		if err := register(f.xmlDecl); err != nil {
			return nil, err
		}
		r := Relation{Owner: names[f.Parent], Name: f.Label, Tuples: [][]string{}}
		if (i < len(x.Fields)) != (r.Owner != "") || (i >= len(x.Fields) && f.Parent != "") {
			return nil, fmt.Errorf("%s: invalid owner", f.Label)
		}
		for _, t := range f.Types {
			var cols []string
			for _, c := range t.Columns {
				cols = append(cols, names[c.ID])
			}
			r.Types = append(r.Types, cols)
		}
		for _, t := range f.Tuples {
			var row []string
			for _, a := range t.Atoms {
				row = append(row, a.Label)
			}
			r.Tuples = append(r.Tuples, row)
		}
		slices.SortFunc(r.Tuples, slices.Compare[[]string])
		slices.SortFunc(r.Types, slices.Compare[[]string])
		w.Relations = append(w.Relations, r)
	}
	slices.SortFunc(w.Signatures, func(a, b Signature) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(w.Relations, func(a, b Relation) int {
		if a.Owner != b.Owner {
			return strings.Compare(a.Owner, b.Owner)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return w, w.validate(skeleton)
}
