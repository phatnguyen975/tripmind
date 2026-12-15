package evaluation

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Violation is one reason to reject the inputs. It names where the problem is
// and the rule, and never quotes the input.
type Violation struct {
	// File is the base name of the input file.
	File string
	// Line is the line in the requests file, or 0.
	Line int
	// Date is the weather date concerned, or empty.
	Date string
	// Hour is the weather hour concerned, or nil.
	Hour *int
	Rule string
}

// String formats the violation as one diagnostic line.
func (v Violation) String() string {
	var b strings.Builder
	b.WriteString(v.File)
	if v.Line > 0 {
		fmt.Fprintf(&b, " line %d", v.Line)
	}
	if v.Date != "" {
		b.WriteString(" date " + v.Date)
	}
	if v.Hour != nil {
		fmt.Fprintf(&b, " hour %d", *v.Hour)
	}
	b.WriteString(": " + v.Rule)
	if slices.Contains(sharedFiles, v.File) {
		b.WriteString(" (only the shared format is supported: " + strings.Join(sharedFiles, ", ") + ")")
	}
	return b.String()
}

// InputError reports every violation found in the inputs.
type InputError struct {
	Violations []Violation
}

// Error joins the diagnostics, one per line.
func (e *InputError) Error() string {
	lines := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		lines[i] = v.String()
	}
	return strings.Join(lines, "\n")
}

// report collects the violations of one load.
type report struct {
	violations []Violation
}

func (r *report) add(v Violation) {
	v.File = filepath.Base(v.File)
	r.violations = append(r.violations, v)
}

func (r *report) file(path, rule string, args ...any) {
	r.add(Violation{File: path, Rule: fmt.Sprintf(rule, args...)})
}

// record reports a violation of one entry of a list, counted from 1.
func (r *report) record(path string, index int, rule string, args ...any) {
	r.file(path, "record %d: "+rule, append([]any{index + 1}, args...)...)
}
