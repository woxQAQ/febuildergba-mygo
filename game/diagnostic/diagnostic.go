// Package diagnostic reports where an image and the resources this build
// declares for it disagree. It reads results the other domains already produce —
// the record tables they interpreted and the reference graph they declare — and
// groups the disagreements by code; it does not re-scan bytes on its own.
//
// A finding is not a failure: nothing here refuses an edit. The pinned editor
// gathers the same class of answers in one place so an operator can tell a
// vanilla quirk from damage, and this package keeps that separation. What a
// finding means to a reader, and what to do about it, stay with the interface.
package diagnostic

import (
	"slices"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/game/event"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/references"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/gba"
	"github.com/woxQAQ/febuildergba-mygo/romwrite"
)

// Code names one kind of disagreement. Codes are stable: the interface maps them
// to text and callers group by them.
type Code string

const (
	// UnreadableTable marks a record table whose pointer does not lead to a
	// table this build can interpret.
	UnreadableTable Code = "diagnostic.unreadable_table"
	// UnsetRoot marks a resource whose root pointer is zero, so nothing declares
	// where its payload starts.
	UnsetRoot Code = "diagnostic.unset_root"
	// NotAPointer marks a declared pointer position whose word is neither a code
	// pointer nor zero. It is a note rather than damage: a domain that declares a
	// position as a pointer and a word that is not one disagree, and which side is
	// wrong has to be read in that domain.
	NotAPointer Code = "diagnostic.not_a_pointer"
	// UnknownTarget marks a declared pointer whose target no declared resource
	// covers, so the extent behind it is unknown.
	UnknownTarget Code = "diagnostic.unknown_target"
	// SiteOutsideImage marks a declared pointer position the image does not hold.
	SiteOutsideImage Code = "diagnostic.site_outside_image"
	// TextOutOfRange marks a text reference no text ID in the table can satisfy.
	TextOutOfRange Code = "diagnostic.text_out_of_range"
	// ScriptPointer marks a script operand that names a resource through a word
	// that is not a code pointer into the image.
	ScriptPointer Code = "diagnostic.script_pointer"
	// ImagePayload marks a declared image payload that is not all there: a
	// compressed stream that does not decode to the size its geometry needs, or a
	// plain sheet the image does not hold.
	ImagePayload Code = "diagnostic.image_payload"
)

// Severity orders findings. Only Error claims the image contradicts a declaration
// the editor relies on; a Note is an answer an operator may accept.
type Severity uint8

const (
	// Error marks a declaration the image does not support.
	Error Severity = iota
	// Warning marks a declaration that probably lost its referent.
	Warning
	// Note marks a gap in the declared coverage rather than damage.
	Note
)

// Finding is one disagreement, placed in the image and in the resource model.
type Finding struct {
	Code     Code
	Severity Severity
	// Owner is the resource the finding concerns; Record is its ID, and -1 when
	// the finding concerns the resource as a whole.
	Owner  romwrite.Owner
	Record int
	// Field names the record field the finding concerns, empty when the finding
	// is about the resource.
	Field string
	// Where is the address to look at; Region is the bytes concerned, and Target
	// the offset a pointer resolves to.
	Where  int
	Region romwrite.Range
	Target int
	// Value and Limit carry the numbers a code reports, such as a text ID and the
	// table's count. Both are -1 when the code has none.
	Value int64
	Limit int64
}

// Input is everything a scan reads. The caller supplies the results of its own
// interpretation, so a scan never disagrees with what the editors show.
type Input struct {
	Data   []byte
	Graph  *references.Graph
	Tables []records.Table
	// Texts is the text table the open image resolves to. Count 0 means the
	// table was not found, and the text check is skipped rather than reporting
	// every reference.
	Texts text.Table
	// Scripts are the operands the event index reached. An empty list means the
	// script graph was not read, not that scripts name nothing.
	Scripts []event.ScriptOperand
	// Conditions are the confirmed condition-list entries and what they name.
	Conditions []Condition
	// Images are the compressed payloads a domain declares, with the size their
	// geometry requires.
	Images []Image
}

// Condition is one confirmed condition-list entry.
type Condition struct {
	Owner romwrite.Owner
	// Address is the entry, and Texts the text IDs it names.
	Address int
	Texts   []uint16
}

// Image is one compressed payload, named by the byte count its geometry needs.
// The size is the domain's claim about the payload, so a stream that decodes to
// less is a disagreement rather than a guess.
type Image struct {
	Owner romwrite.Owner
	At    int
	Size  int
	// Compressed marks a GBA 0x10 stream; a plain sheet is read as tiles.
	Compressed bool
}

// Report is one scan's findings, ordered by address and then by code.
type Report struct {
	Findings []Finding
}

// Count returns how many findings carry code.
func (r Report) Count(code Code) int {
	count := 0
	for _, finding := range r.Findings {
		if finding.Code == code {
			count++
		}
	}
	return count
}

// Severe returns the findings at or above severity.
func (r Report) Severe(severity Severity) []Finding {
	var found []Finding
	for _, finding := range r.Findings {
		if finding.Severity <= severity {
			found = append(found, finding)
		}
	}
	return found
}

// Inspect runs every check over the supplied interpretation.
func Inspect(input Input) Report {
	var findings []Finding
	findings = append(findings, tableFindings(input.Tables)...)
	findings = append(findings, referenceFindings(input.Graph)...)
	findings = append(findings, textFindings(input)...)
	findings = append(findings, scriptFindings(input)...)
	findings = append(findings, conditionFindings(input)...)
	findings = append(findings, imageFindings(input)...)
	slices.SortFunc(findings, func(a, b Finding) int {
		if a.Where != b.Where {
			return a.Where - b.Where
		}
		if a.Code != b.Code {
			return strings.Compare(string(a.Code), string(b.Code))
		}
		return a.Owner.ID - b.Owner.ID
	})
	// The same instruction is reached through several scopes, so one operand can
	// arrive more than once. The address identifies it in the image, which is what
	// a reader acts on.
	unique := findings[:0]
	for index, finding := range findings {
		if index > 0 {
			previous := findings[index-1]
			if previous.Code == finding.Code &&
				previous.Where == finding.Where &&
				previous.Target == finding.Target &&
				previous.Value == finding.Value {
				continue
			}
		}
		unique = append(unique, finding)
	}
	return Report{
		Findings: unique,
	}
}

// tableFindings reports the tables the image does not support. A table whose
// pointer leads nowhere leaves its whole resource unreadable, which is the one
// class of damage an operator has to see first.
func tableFindings(tables []records.Table) []Finding {
	var findings []Finding
	for _, table := range tables {
		if table.Err == nil {
			continue
		}
		findings = append(findings, Finding{
			Code:     UnreadableTable,
			Severity: Error,
			Owner: romwrite.Owner{
				Resource: string(table.Kind),
				ID:       -1,
			},
			Record: -1,
			Where:  table.Pointer,
			Value:  -1,
			Limit:  -1,
		})
	}
	return findings
}

// referenceFindings translates the graph's problems. Only roots are checked for
// a zero pointer: a cleared pointer inside a record is how the pinned editor
// records an unset optional field, so it is not a finding.
func referenceFindings(graph *references.Graph) []Finding {
	if graph == nil {
		return nil
	}
	var findings []Finding
	for _, problem := range graph.Problems() {
		finding := Finding{
			Code:   NotAPointer,
			Owner:  problem.Site.Owner,
			Record: problem.Site.Owner.ID,
			Where:  problem.Site.Address,
			Target: problem.Target,
			Value:  -1,
			Limit:  -1,
		}
		switch problem.Kind {
		case references.SiteOutsideImage:
			finding.Code = SiteOutsideImage
			finding.Region = problem.Range
			finding.Severity = Error
		case references.UnsetSite:
			if problem.Site.Owner.ID >= 0 {
				continue
			}
			finding.Code = UnsetRoot
			finding.Region = romwrite.Range{
				Start: problem.Site.Address,
				End:   problem.Site.Address + 4,
			}
			finding.Severity = Error
		case references.NotAPointer:
			finding.Region = romwrite.Range{
				Start: problem.Site.Address,
				End:   problem.Site.Address + 4,
			}
			finding.Severity = Note
		case references.UnclaimedTarget:
			finding.Code = UnknownTarget
			finding.Severity = Note
		}
		findings = append(findings, finding)
	}
	return findings
}

// textFindings reports text references the table cannot satisfy. A zero value
// means the field uses no text, which the pinned editor treats as valid.
func textFindings(input Input) []Finding {
	if input.Texts.Count <= 0 {
		return nil
	}
	limit := int64(input.Texts.Count)
	var findings []Finding
	for _, table := range input.Tables {
		if table.Err != nil {
			continue
		}
		for _, field := range table.Fields {
			if field.Text == 0 {
				continue
			}
			for _, row := range table.Rows {
				value := field.Value(input.Data, row.Address)
				if value <= 0 || value < limit {
					continue
				}
				findings = append(findings, Finding{
					Code:     TextOutOfRange,
					Severity: Error,
					Owner: romwrite.Owner{
						Resource: string(table.Kind),
						ID:       row.ID,
					},
					Record: row.ID,
					Field:  field.ID,
					Where:  row.Address + field.Offset,
					Value:  value,
					Limit:  limit,
				})
			}
		}
	}
	return findings
}

// scriptFindings checks the operands the event index reached. A text operand is
// compared with the text table; a pointer operand has to be a code pointer into
// the image, and its target has to be a region some resource declares.
func scriptFindings(input Input) []Finding {
	var findings []Finding
	for _, operand := range input.Scripts {
		owner := romwrite.Owner{
			Resource: string("event.script"),
			ID:       operand.Scope,
		}
		if operand.Target == event.ScriptTextTarget {
			if input.Texts.Count <= 0 ||
				operand.Value < int64(input.Texts.Count) {
				continue
			}
			findings = append(findings, Finding{
				Code:     TextOutOfRange,
				Severity: Error,
				Owner:    owner,
				Record:   -1,
				Field:    operand.Field,
				Where:    operand.Address,
				Value:    operand.Value,
				Limit:    int64(input.Texts.Count),
			})
			continue
		}
		// A value outside the pointer window is an index or a flag for that field
		// in this version, so it names no resource and is not a finding. Only a
		// value that claims to be a pointer and lands outside the image is.
		if !inCartridgeWindow(operand.Value) {
			continue
		}
		target, ok := codePointer(operand.Value, len(input.Data))
		if !ok {
			findings = append(findings, Finding{
				Code:     ScriptPointer,
				Severity: Error,
				Owner:    owner,
				Record:   -1,
				Field:    operand.Field,
				Where:    operand.Address,
				Value:    operand.Value,
				Limit:    -1,
			})
			continue
		}
		if input.Graph == nil || input.Graph.Covers(target) {
			continue
		}
		findings = append(findings, Finding{
			Code:     UnknownTarget,
			Severity: Note,
			Owner:    owner,
			Record:   -1,
			Field:    operand.Field,
			Where:    operand.Address,
			Target:   target,
			Value:    -1,
			Limit:    -1,
		})
	}
	return findings
}

// inCartridgeWindow reports whether a value addresses the cartridge at all.
func inCartridgeWindow(value int64) bool {
	return value >= 0x08000000 && value < 0x0A000000
}

// codePointer converts a script operand to a file offset. Script operands hold
// native GBA addresses, so a value outside that window names no resource.
func codePointer(value int64, size int) (int, bool) {
	if value < 0x08000000 || value >= 0x0A000000 {
		return 0, false
	}
	offset := int(value - 0x08000000)
	if offset < 0 || offset >= size {
		return 0, false
	}
	return offset, true
}

// conditionFindings checks what a condition list entry names. Only text operands
// are checked: a flag operand would need the set of usable flags, which the
// pinned editor takes from configuration data this repository does not carry.
func conditionFindings(input Input) []Finding {
	if input.Texts.Count <= 0 {
		return nil
	}
	limit := int64(input.Texts.Count)
	var findings []Finding
	for _, condition := range input.Conditions {
		for _, id := range condition.Texts {
			value := int64(id)
			if value < limit {
				continue
			}
			findings = append(findings, Finding{
				Code:     TextOutOfRange,
				Severity: Error,
				Owner:    condition.Owner,
				Record:   -1,
				Field:    "condition_text",
				Where:    condition.Address,
				Value:    value,
				Limit:    limit,
			})
		}
	}
	return findings
}

// imageFindings checks the declared image payloads. The size comes from the
// geometry the domain reads, so a payload that cannot supply those bytes cannot be
// shown as declared.
func imageFindings(input Input) []Finding {
	var findings []Finding
	for _, image := range input.Images {
		if image.Size <= 0 || image.At < 0 {
			continue
		}
		available := int64(0)
		if !image.Compressed {
			if gba.Within(input.Data, image.At, image.Size) {
				continue
			}
			available = int64(max(0, len(input.Data)-image.At))
		} else {
			if !gba.Within(input.Data, image.At, 4) {
				continue
			}
			decoded, err := gba.DecompressLZ77(
				input.Data[image.At:],
				image.Size,
			)
			if err == nil && len(decoded) == image.Size {
				continue
			}
			available = int64(len(decoded))
		}
		findings = append(findings, Finding{
			Code:     ImagePayload,
			Severity: Error,
			Owner:    image.Owner,
			Record:   -1,
			Where:    image.At,
			Value:    available,
			Limit:    int64(image.Size),
		})
	}
	return findings
}
