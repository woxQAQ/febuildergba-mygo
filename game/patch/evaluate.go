package patch

import (
	"bytes"
	"errors"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// Status is the evaluated install state of one definition against the ROM.
type Status int

const (
	// StatusUnknown reports that no detection condition exists or its address
	// expression is unsupported, so installation cannot be detected.
	StatusUnknown Status = iota
	// StatusReady reports all conditions pass and the patch is not installed.
	StatusReady
	// StatusInstalled reports a PATCHED_IF match.
	StatusInstalled
	// StatusConflict reports a CONFLICT_IF match.
	StatusConflict
	// StatusMissing reports an unsatisfied IF/IFNOT/PATCHED_IFNOT condition.
	StatusMissing
)

// Evaluation is the install state plus the deciding condition for diagnosis.
type Evaluation struct {
	Status Status
	Detail string
	Err    error
}

// ConditionResult is one condition's individual outcome for display.
type ConditionResult struct {
	Condition Condition
	Resolved  int
	Matched   bool
	Err       error
}

// EvaluateConditions resolves and matches every condition independently.
func (c Catalog) EvaluateConditions(
	data []byte,
	d *Definition,
) []ConditionResult {
	results := make([]ConditionResult, len(d.Conditions))
	for i, condition := range d.Conditions {
		result := ConditionResult{
			Condition: condition,
			Err:       condition.Err,
		}
		if result.Err != nil {
			results[i] = result
			continue
		}
		address, err := c.resolve(data, d, condition.Address)
		result.Resolved = address
		result.Err = err
		if err == nil {
			result.Matched = address >= minConditionAddress &&
				gba.Within(data, address, len(condition.Bytes)) &&
				bytes.Equal(
					data[address:address+len(condition.Bytes)],
					condition.Bytes,
				)
		}
		results[i] = result
	}
	return results
}

// DetectionKey identifies a resolved install-detection target: the address
// the expected bytes start at and the bytes themselves.
type DetectionKey struct {
	Address int
	Bytes   string
}

// DetectionIndex indexes every definition's install-detection conditions by
// their resolved target. A definition whose prerequisite fails can name the
// definitions whose installation would satisfy it.
func (c Catalog) DetectionIndex(data []byte) map[DetectionKey][]int {
	index := make(map[DetectionKey][]int)
	for i, definition := range c.Definitions {
		for _, condition := range definition.Conditions {
			if condition.Kind != ConditionPatched || condition.Err != nil {
				continue
			}
			address, err := c.resolve(data, definition, condition.Address)
			if err != nil {
				continue
			}
			key := DetectionKey{
				Address: address,
				Bytes:   string(condition.Bytes),
			}
			index[key] = append(index[key], i)
		}
	}
	return index
}

// Evaluate checks the definition's conditions in file order. Unlike the
// legacy order-dependent short-circuit, installed state wins first, then
// conflicts, then prerequisites; detection-absent definitions stay unknown.
func (c Catalog) Evaluate(data []byte, d *Definition) Evaluation {
	if len(d.Conditions) == 0 {
		return Evaluation{
			Status: StatusUnknown,
		}
	}
	detect := false
	for _, condition := range d.Conditions {
		if condition.Err != nil {
			return Evaluation{
				Status: StatusUnknown,
				Detail: condition.Key,
				Err:    condition.Err,
			}
		}
		address, err := c.resolve(data, d, condition.Address)
		if err != nil {
			// An unusable prerequisite address reports missing. Detection and
			// conflict expressions are skipped; an absent search anchor is a
			// plain non-match while an unsupported expression leaves detection
			// unknown.
			switch condition.Kind {
			case ConditionIf, ConditionPatchedIfNot:
				return Evaluation{
					Status: StatusMissing,
					Detail: condition.Key,
					Err:    err,
				}
			case ConditionPatched:
				if errors.Is(err, ErrNotFound) {
					detect = true
				}
			}
			continue
		}
		if condition.Kind == ConditionPatched {
			detect = true
		}
		match := address >= minConditionAddress &&
			gba.Within(data, address, len(condition.Bytes)) &&
			bytes.Equal(
				data[address:address+len(condition.Bytes)],
				condition.Bytes,
			)
		switch condition.Kind {
		case ConditionIf, ConditionPatchedIfNot:
			if !match {
				return Evaluation{
					Status: StatusMissing,
					Detail: condition.Key,
				}
			}
		case ConditionIfNot:
			if match {
				return Evaluation{
					Status: StatusMissing,
					Detail: condition.Key,
				}
			}
		case ConditionConflict:
			if match {
				return Evaluation{
					Status: StatusConflict,
					Detail: condition.Key,
				}
			}
		case ConditionPatched:
			if match {
				return Evaluation{
					Status: StatusInstalled,
					Detail: condition.Key,
				}
			}
		}
	}
	if !detect {
		return Evaluation{
			Status: StatusUnknown,
		}
	}
	return Evaluation{
		Status: StatusReady,
	}
}

// The legacy condition set reads ROM bytes below 0x200 only through search
// macros; plain addresses below the header are rejected.
const minConditionAddress = 0x200

// resolve evaluates a legacy address expression against the ROM: plain hex or
// decimal offsets (GBA addresses convert to file offsets), `$0x` pointer
// dereferences, `$GREP`/`$FGREP`/`$XGREP` byte searches and `$P32` reads.
// FREEAREA and other write-time macros are unsupported here.
func (c Catalog) resolve(
	data []byte,
	d *Definition,
	expr string,
) (int, error) {
	return c.resolveFrom(data, d, expr, 0x100)
}

// resolveFrom resolves an expression that searches the image, starting the search
// at the given offset. A record table's terminator is searched from the table's
// own start, as the pinned loader does, so an earlier match cannot shorten it.
func (c Catalog) resolveFrom(
	data []byte,
	d *Definition,
	expr string,
	start int,
) (result int, err error) {
	defer func() {
		err = fault.Wrap(
			err,
			"game.resolve_patch_address",
			fault.Context{
				Field: expr,
			},
		)
	}()
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return 0, ErrAddress
	}
	if expr[0] != '$' {
		return plainAddress(expr)
	}
	body := expr[1:]
	if body != "" && (body[0] == '0' || body[0] == '1' ||
		body[0] >= '2' && body[0] <= '9') {
		// `$0x123` reads the pointer stored at that offset.
		site, err := plainAddress(body)
		if err != nil {
			return 0, err
		}
		if !gba.Within(data, site, 4) {
			return 0, ErrNotFound
		}
		target, ok := gba.Pointer(data, site)
		if !ok {
			return 0, ErrNotFound
		}
		return target, nil
	}
	if address, ok, err := c.grepAddress(
		data,
		d,
		body,
		start,
	); ok ||
		err != nil {
		return address, err
	}
	if rest, found := strings.CutPrefix(body, "P32+4 "); found {
		return readPointer(data, rest, 4)
	}
	if rest, found := strings.CutPrefix(body, "P32 "); found {
		return readPointer(data, rest, 0)
	}
	return 0, ErrAddress
}

// plainAddress parses legacy atoi0x values and converts GBA ROM addresses to
// file offsets. The legacy parser reads the longest numeric prefix and ignores
// what follows, so a value that still carries a comment or a second address
// resolves the way it does for the pinned loaders.
func plainAddress(expr string) (int, error) {
	base := 10
	text := expr
	if rest, found := strings.CutPrefix(expr, "0x"); found {
		base, text = 16, rest
	} else if rest, found := strings.CutPrefix(expr, "0X"); found {
		base, text = 16, rest
	}
	digits := 0
	for digits < len(text) && hexDigit(text[digits], base) {
		digits++
	}
	if digits == 0 {
		return 0, fault.New(
			ErrAddress,
			"game.parse_patch_address",
			fault.Context{
				Field: expr,
			},
			nil,
		)
	}
	value, err := strconv.ParseUint(text[:digits], base, 32)
	if err != nil {
		return 0, fault.New(
			ErrAddress,
			"game.parse_patch_address",
			fault.Context{
				Field: expr,
			},
			err,
		)
	}
	return toOffset(int(value)), nil
}

// hexDigit reports whether the character is a digit in the given base.
func hexDigit(char byte, base int) bool {
	switch {
	case char >= '0' && char <= '9':
		return true
	case base == 16 && char >= 'a' && char <= 'f':
		return true
	case base == 16 && char >= 'A' && char <= 'F':
		return true
	}
	return false
}

// toOffset converts a GBA ROM address to a file offset, following the legacy
// U.toOffset rule; values 0 and 1 stay unchanged.
func toOffset(value int) int {
	if value <= 1 {
		return value
	}
	if value >= 0x08000000 && value < 0x0A000000 {
		return value - 0x08000000
	}
	return value
}

// grepPattern matches `$GREP4`, `$FGREP4 file`, `$XGREP4` and both suffixes:
// `+n` shifts past the anchor bytes, and the END/ENDA forms always read from
// the position after them, requiring a pointer there for END.
var grepPattern = regexp.MustCompile(
	`^(F|X)?GREP([0-9]+)(ENDA|END)?\+?([0-9]*) (.*)$`,
)

func (c Catalog) grepAddress(
	data []byte,
	d *Definition,
	body string,
	start int,
) (int, bool, error) {
	match := grepPattern.FindStringSubmatch(body)
	if match == nil {
		return 0, false, nil
	}
	align, err := strconv.Atoi(match[2])
	if err != nil || align <= 0 {
		return 0, true, ErrAddress
	}
	skip := 0
	if match[4] != "" {
		if skip, err = strconv.Atoi(match[4]); err != nil {
			return 0, true, ErrAddress
		}
	}
	var need []byte
	var mask []bool
	switch match[1] {
	case "F":
		need, err = c.readGrepFile(d, match[5])
		if err != nil {
			return 0, true, err
		}
	case "X":
		need, mask, err = parseMaskedBytes(match[5])
		if err != nil {
			return 0, true, err
		}
	default:
		need, err = parseBytes(match[5])
		if err != nil {
			return 0, true, err
		}
	}
	at := grep(data, need, mask, start, align)
	if at < 0 {
		return 0, true, ErrNotFound
	}
	if match[3] == "" {
		return at + skip, true, nil
	}
	// END/ENDA name the pointer slot that follows the anchor bytes, so the
	// whole sequence moves by the anchor length as well. END additionally
	// requires the slot to hold a pointer; a false match is skipped, as in the
	// legacy GrepEnd recursion.
	offset := len(need) + skip
	requirePointer := match[3] == "END"
	for {
		slot := at + offset
		if slot+4 > len(data) {
			return 0, true, ErrNotFound
		}
		if !requirePointer {
			return slot, true, nil
		}
		if _, ok := gba.Pointer(data, slot); ok {
			return slot, true, nil
		}
		next := grep(data, need, mask, at+align, align)
		if next < 0 {
			return 0, true, ErrNotFound
		}
		at = next
	}
}

// readGrepFile reads the FGREP payload beside the definition. References stay
// inside the version tree; see payloadPath.
func (c Catalog) readGrepFile(d *Definition, name string) ([]byte, error) {
	joined, ok := payloadPath(d.Dir, name)
	if !ok {
		return nil, ErrAddress
	}
	data, err := fs.ReadFile(c.FS, joined)
	if err != nil {
		return nil, fault.Wrap(
			ErrNotFound,
			"game.read_patch_grep",
			fault.Context{
				Path: joined,
			},
		)
	}
	if len(data) == 0 {
		return nil, ErrNotFound
	}
	return data, nil
}

// parseMaskedBytes reads XGREP tokens; tokens prefixed with X are wildcards.
func parseMaskedBytes(value string) ([]byte, []bool, error) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil, nil, ErrAddress
	}
	need := make([]byte, len(fields))
	mask := make([]bool, len(fields))
	for i, field := range fields {
		if strings.HasPrefix(field, "X") {
			need[i], mask[i] = 0xFF, true
			continue
		}
		v, err := parseByte(field)
		if err != nil {
			return nil, nil, err
		}
		need[i] = v
	}
	return need, mask, nil
}

// grep scans for the pattern from start at aligned steps, skipping masked
// positions, and returns the first match or -1.
func grep(data, need []byte, mask []bool, start, align int) int {
	if len(need) == 0 || len(data) < len(need) {
		return -1
	}
	end := len(data) - len(need)
	for at := start; at <= end; at += align {
		match := true
		for i := range need {
			if mask != nil && mask[i] {
				continue
			}
			if data[at+i] != need[i] {
				match = false
				break
			}
		}
		if match {
			return at
		}
	}
	return -1
}

// readPointer returns the ROM pointer stored at an address, following the
// legacy P32/P32+4 rules.
func readPointer(data []byte, expr string, plus int) (int, error) {
	site, err := plainAddress(strings.TrimSpace(expr))
	if err != nil {
		return 0, err
	}
	if !gba.Within(data, site+plus, 4) {
		return 0, ErrNotFound
	}
	target, ok := gba.Pointer(data, site+plus)
	if !ok {
		return 0, ErrNotFound
	}
	return target, nil
}

// parseByte reads one legacy byte token: 0x/$ hex or decimal.
func parseByte(field string) (byte, error) {
	base := 10
	text := field
	if rest, found := strings.CutPrefix(field, "0x"); found {
		base, text = 16, rest
	} else if rest, found := strings.CutPrefix(field, "0X"); found {
		base, text = 16, rest
	} else if rest, found := strings.CutPrefix(field, "$"); found {
		base, text = 16, rest
	}
	value, err := strconv.ParseUint(text, base, 8)
	if err != nil {
		return 0, fault.New(
			ErrDefinition,
			"game.parse_patch_byte",
			fault.Context{
				Field: field,
			},
			err,
		)
	}
	return byte(value), nil
}
