package formal

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type atomSet map[string]bool
type membership map[string]atomSet

func cardinality(mult string, n int) bool {
	switch mult {
	case "one":
		return n == 1
	case "lone":
		return n <= 1
	case "some":
		return n > 0
	case "", "set":
		return true
	}
	return false
}

func (w *Witness) members() (membership, error) {
	// Bound the explicit expansion of the implicit two's complement domain.
	if w.Bitwidth < 1 || w.Bitwidth > 16 || w.MaxSeq < 0 || w.MaxSeq > 1<<(w.Bitwidth-1) {
		return nil, fmt.Errorf("unsupported bitwidth or sequence bound")
	}
	m := membership{}
	parents := map[string]string{}
	for _, s := range w.Signatures {
		if s.Name == "" || m[s.Name] != nil || s.Atoms == nil {
			return nil, fmt.Errorf("invalid or duplicate signature %q", s.Name)
		}
		m[s.Name] = atomSet{}
		parents[s.Name] = s.Parent
	}
	if parents["Int"] != "univ" || parents["seq/Int"] != "Int" || parents["String"] != "univ" || m["univ"] == nil {
		return nil, fmt.Errorf("missing or invalid Alloy built-ins")
	}
	bound := 1 << (w.Bitwidth - 1)
	for n := -bound; n < bound; n++ {
		a := strconv.Itoa(n)
		m["Int"][a], m["univ"][a] = true, true
		if n >= 0 && n < w.MaxSeq {
			m["seq/Int"][a] = true
		}
	}
	for _, s := range w.Signatures {
		if len(s.Bounds) > 0 {
			continue
		}
		if s.Abstract && len(s.Atoms) > 0 {
			return nil, fmt.Errorf("%s: abstract signature has direct atoms", s.Name)
		}
		chain := []string{}
		for name := s.Name; ; name = parents[name] {
			if m[name] == nil || slices.Contains(chain, name) {
				return nil, fmt.Errorf("%s: missing or cyclic extends parent", s.Name)
			}
			chain = append(chain, name)
			if name == "univ" {
				break
			}
		}
		for _, a := range s.Atoms {
			if a == "" || m["univ"][a] {
				return nil, fmt.Errorf("%s: ambiguous atom %q", s.Name, a)
			}
			for _, name := range chain {
				m[name][a] = true
			}
		}
	}
	// A subset atom must already have a concrete declaration. Populate all
	// subsets before testing bounds so declaration order is immaterial.
	for _, s := range w.Signatures {
		if len(s.Bounds) == 0 {
			continue
		}
		if s.Parent != "" {
			return nil, fmt.Errorf("%s: both extends and subset", s.Name)
		}
		for _, a := range s.Atoms {
			if !m["univ"][a] || m[s.Name][a] {
				return nil, fmt.Errorf("%s: dangling or repeated subset atom %q", s.Name, a)
			}
			m[s.Name][a] = true
		}
	}
	for _, s := range w.Signatures {
		for _, b := range s.Bounds {
			if m[b] == nil {
				return nil, fmt.Errorf("%s: unknown subset bound %q", s.Name, b)
			}
		}
		if len(s.Bounds) > 0 {
			for _, a := range s.Atoms {
				if !slices.ContainsFunc(s.Bounds, func(b string) bool { return m[b][a] }) {
					return nil, fmt.Errorf("%s: %s outside subset bounds", s.Name, a)
				}
			}
		}
		if !cardinality(s.Multiplicity, len(m[s.Name])) {
			return nil, fmt.Errorf("%s: expected %s member(s)", s.Name, s.Multiplicity)
		}
	}
	return m, nil
}

func (r Relation) validate(m membership) error {
	if r.Name == "" || r.Tuples == nil || len(r.Types) == 0 {
		return fmt.Errorf("missing relation data")
	}
	arity := len(r.Types[0])
	if arity < 1 || r.Owner != "" && (arity < 2 || m[r.Owner] == nil) {
		return fmt.Errorf("invalid owner or arity")
	}
	for _, t := range r.Types {
		if len(t) != arity {
			return fmt.Errorf("inconsistent declared arity")
		}
		for _, name := range t {
			if m[name] == nil {
				return fmt.Errorf("unknown type %q", name)
			}
		}
	}
	for i, row := range r.Tuples {
		if len(row) != arity {
			return fmt.Errorf("tuple arity %d, expected %d", len(row), arity)
		}
		if i > 0 && slices.Compare(r.Tuples[i-1], row) >= 0 {
			return fmt.Errorf("repeated or unsorted tuple")
		}
		for _, a := range row {
			if !m["univ"][a] {
				return fmt.Errorf("dangling atom %q", a)
			}
		}
		if r.Owner != "" && !m[r.Owner][row[0]] {
			return fmt.Errorf("wrong owner %q", row[0])
		}
		matches := func(cols []string) bool {
			for j, name := range cols {
				if !m[name][row[j]] {
					return false
				}
			}
			return true
		}
		if !slices.ContainsFunc(r.Types, matches) {
			return fmt.Errorf("tuple %q outside declared types", row)
		}
	}
	return nil
}

// Match only the closed syntax emitted by AlloySkeleton. Handwritten fields
// may use arbitrary Alloy expressions whose multiplicity is absent from XML.
var generatedSig = regexp.MustCompile(`(?m)^sig (\w+)(?: extends (\w+))? \{([^}]*)\}`)
var generatedField = regexp.MustCompile(`^([\w]+): (one|lone|some|set) (\w+)$`)

func (w *Witness) validate(skeleton []byte) error {
	m, err := w.members()
	if err != nil {
		return err
	}
	fields := map[[2]string]Relation{}
	for _, r := range w.Relations {
		k := [2]string{r.Owner, r.Name}
		if _, ok := fields[k]; ok {
			return fmt.Errorf("duplicate relation %s.%s", r.Owner, r.Name)
		}
		if err := r.validate(m); err != nil {
			return fmt.Errorf("%s.%s: %w", r.Owner, r.Name, err)
		}
		fields[k] = r
	}
	module, _, _ := strings.Cut(string(skeleton), "\n")
	prefix := strings.TrimPrefix(module, "module ") + "/"
	for _, s := range generatedSig.FindAllStringSubmatch(string(skeleton), -1) {
		owner := prefix + s[1]
		if m[owner] == nil {
			return fmt.Errorf("missing generated signature %s: open the generated module without an alias", owner)
		}
		for _, line := range strings.Split(s[3], ",") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			f := generatedField.FindStringSubmatch(strings.TrimSpace(line))
			if f == nil {
				return fmt.Errorf("%s: unsupported generated field %q", owner, strings.TrimSpace(line))
			}
			r, ok := fields[[2]string{owner, f[1]}]
			if !ok {
				return fmt.Errorf("%s.%s: missing generated field", owner, f[1])
			}
			if len(r.Types) != 1 || !slices.Equal(r.Types[0], []string{owner, prefix + f[3]}) {
				return fmt.Errorf("%s.%s: wrong generated field types", owner, f[1])
			}
			counts := map[string]int{}
			for _, row := range r.Tuples {
				counts[row[0]]++
			}
			for _, a := range slices.Sorted(maps.Keys(m[owner])) {
				if !cardinality(f[2], counts[a]) {
					return fmt.Errorf("%s.%s: expected %s target for %s, got %d", owner, f[1], f[2], a, counts[a])
				}
			}
		}
	}
	return nil
}
