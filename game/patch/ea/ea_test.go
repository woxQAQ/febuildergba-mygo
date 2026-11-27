package ea_test

import (
	"bytes"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/fault"
	"github.com/woxQAQ/febuildergba-mygo/game/patch/ea"
)

// assemble compiles a source placed in a test filesystem and returns the bytes
// each write carries, keyed by offset.
func assemble(
	t *testing.T,
	files map[string]string,
	name string,
	options ea.Options,
) (*ea.Program, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for path, text := range files {
		fsys[path] = &fstest.MapFile{Data: []byte(text)}
	}
	return ea.Assemble(fsys, "", name, options)
}

func joined(program *ea.Program) []byte {
	var out []byte
	for _, write := range program.Writes {
		out = append(out, write.Data...)
	}
	return out
}

func TestAssembleDataDirectives(t *testing.T) {
	program, err := assemble(t, map[string]string{"payload.event": `
ORG 0x1000
BYTE 0x01 0x02,0x03
SHORT $1234
WORD 0x08000000+4
ALIGN 4
Pool: POIN Pool
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x01, 0x02, 0x03, // BYTE
		0x34, 0x12, // SHORT
		0x04, 0x00, 0x00, 0x08, // WORD
		0x00, 0x00, 0x00, // ALIGN 4 padding from 0x1009
		0x0C, 0x10, 0x00, 0x08, // POIN of the label at 0x100C
	}
	if got := joined(program); !bytes.Equal(got, want) {
		t.Fatalf("bytes: %X", got)
	}
	if program.Writes[0].Offset != 0x1000 {
		t.Fatalf("offset: %X", program.Writes[0].Offset)
	}
	if program.Symbols["Pool"] != 0x100C {
		t.Fatalf("symbols: %v", program.Symbols)
	}
	if program.Extent != 0x1010 {
		t.Fatalf("extent: %X", program.Extent)
	}
}

func TestAssemblePushPopRestoresOrigin(t *testing.T) {
	program, err := assemble(t, map[string]string{"payload.event": `
ORG 0x2000
BYTE 0xAA
PUSH
ORG 0x3000
BYTE 0xBB
POP
BYTE 0xCC
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 3 {
		t.Fatalf("writes: %+v", writes)
	}
	if writes[0].Offset != 0x2000 || writes[1].Offset != 0x3000 ||
		writes[2].Offset != 0x2001 || writes[2].Data[0] != 0xCC {
		t.Fatalf("writes: %+v", writes)
	}
}

func TestAssembleMacros(t *testing.T) {
	program, err := assemble(t, map[string]string{"payload.event": `
#define TABLE 0x5000
#define entry(arg) "SHORT arg; POIN (arg|0x1)"
#define twice(size) "BYTE 0x11; entry(TABLE+size)"
ORG TABLE
twice(2)
TWICE(4)
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x11, 0x02, 0x50, 0x03, 0x50, 0x00, 0x08,
		0x11, 0x04, 0x50, 0x05, 0x50, 0x00, 0x08,
	}
	if got := joined(program); !bytes.Equal(got, want) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleConditionals(t *testing.T) {
	source := `
#define fallback 0x4000
#ifdef FreeSpace
ORG FreeSpace
#ifdef EXTRA
BYTE 0x01
#else
BYTE 0x02
#endif
#else
ORG fallback
BYTE 0x03
#endif
`
	defined, err := assemble(t, map[string]string{"payload.event": source},
		"payload.event", ea.Options{FreeArea: 0x6000})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(defined); !bytes.Equal(got, []byte{0x02}) ||
		defined.Writes[0].Offset != 0x6000 {
		t.Fatalf("defined: %+v", defined)
	}
	undefined, err := assemble(t, map[string]string{"payload.event": source},
		"payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(undefined); !bytes.Equal(got, []byte{0x03}) ||
		undefined.Writes[0].Offset != 0x4000 {
		t.Fatalf("undefined: %+v", undefined)
	}
	extra, err := assemble(
		t,
		map[string]string{"payload.event": source},
		"payload.event",
		ea.Options{FreeArea: 0x6000, Defines: map[string]string{"EXTRA": "1"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(extra); !bytes.Equal(got, []byte{0x01}) {
		t.Fatalf("extra: %+v", extra)
	}
}

func TestAssembleIncludes(t *testing.T) {
	fsys := fstest.MapFS{
		"pack/install.event": &fstest.MapFile{Data: []byte(`
#include "part/table.event"
Row: BYTE 0xFF
`)},
		"pack/part/table.event": &fstest.MapFile{Data: []byte(`
#define base 0x7000
ORG base
POIN tail
tail:
BYTE 0xEE
`)},
	}
	program, err := ea.Assemble(fsys, "", "pack/install.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// The include places Row at its own origin, so the two writes stay apart.
	if len(program.Writes) != 3 {
		t.Fatalf("writes: %+v", program.Writes)
	}
	if got := joined(
		program,
	); !bytes.Equal(
		got,
		[]byte{0x04, 0x70, 0x00, 0x08, 0xEE, 0xFF},
	) {
		t.Fatalf("bytes: %X", got)
	}
	if program.Symbols["Row"] != 0x7005 {
		t.Fatalf("symbols: %v", program.Symbols)
	}
}

func TestAssembleIncbinResolvesCaseInsensitively(t *testing.T) {
	fsys := fstest.MapFS{
		"pack/install.event": &fstest.MapFile{Data: []byte(`
ORG 0x8000
#incbin "sub/Blob.bin"
BYTE 0xFF
`)},
		"pack/sub/blob.bin": &fstest.MapFile{Data: []byte{1, 2, 3}},
	}
	program, err := ea.Assemble(fsys, "", "pack/install.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(program); !bytes.Equal(got, []byte{1, 2, 3, 0xFF}) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleReportsMissingInclude(t *testing.T) {
	_, err := assemble(t, map[string]string{"pack/install.event": `
#include "EAstdlib.event"
`}, "pack/install.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrMissing {
		t.Fatalf("missing include: %v", err)
	}
}

func TestAssembleReportsUnsupportedStatement(t *testing.T) {
	_, err := assemble(t, map[string]string{"payload.event": `
ORG 0x1000
ASMC 0x08001000|1
`}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrUnsupported {
		t.Fatalf("unsupported statement: %v", err)
	}
}

func TestAssembleRejectsUnknownSymbol(t *testing.T) {
	_, err := assemble(t, map[string]string{"payload.event": `
ORG 0x1000
POIN later
`}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("unknown symbol: %v", err)
	}
}

func TestAssembleRejectsOriginFromLaterLabel(t *testing.T) {
	_, err := assemble(t, map[string]string{"payload.event": `
ORG target
target:
BYTE 0x00
`}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("forward ORG: %v", err)
	}
}

func TestAssembleAnswersCurrentOffset(t *testing.T) {
	// The assembler's own symbol reports the address of the statement being
	// written, so a table can describe its own layout.
	program, err := assemble(t, map[string]string{"payload.event": `
ORG 0x9000
WORD CURRENTOFFSET
BYTE 0xFF
WORD CURRENTOFFSET
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x00, 0x90, 0x00, 0x00, // the offset 0x9000, without a pointer base
		0xFF,
		0x05, 0x90, 0x00, 0x00, // the offset 0x9005
	}
	if got := joined(program); !bytes.Equal(got, want) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleOriginAndProgramAreaMacros(t *testing.T) {
	// The pinned wrapper sets the origin before including the payload and
	// defines the free-area macros a definition tests for.
	source := `
BYTE 0x01
#ifdef FEBUILDER_EXTRA_ORG
ORG FEBUILDER_EXTRA_ORG
BYTE 0x02
#endif
`
	program, err := assemble(t, map[string]string{"payload.event": source},
		"payload.event", ea.Options{Origin: 0x1100000, ProgramArea: 0x1200000})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 2 || writes[0].Offset != 0x1100000 ||
		writes[1].Offset != 0x1200000 {
		t.Fatalf("writes: %+v", writes)
	}
}

func TestAssembleRejectsErrorStatement(t *testing.T) {
	// ERROR is the assembler's own way of refusing a configuration, so a
	// payload behind a version guard reports it instead of assembling.
	_, err := assemble(t, map[string]string{"payload.event": `
#ifdef OTHER_VERSION
ERROR This patch is for another version
#endif
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatalf("skipped ERROR: %v", err)
	}
	_, err = assemble(t, map[string]string{"payload.event": `
ERROR This patch is for another version
`}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("ERROR statement: %v", err)
	}
}

func TestAssembleAcceptsAddressOrigins(t *testing.T) {
	// The wrapper defines table macros as addresses, so ORG accepts both that
	// spelling and a plain offset.
	program, err := assemble(t, map[string]string{"payload.event": `
ORG (TextTable+(4*0x10))
POIN target
ORG 0x2000
target:
BYTE 0xEE
`}, "payload.event", ea.Options{
		Defines: map[string]string{"TextTable": "0x0810F000"},
	})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 2 || writes[0].Offset != 0x10F040 ||
		writes[1].Offset != 0x2000 {
		t.Fatalf("writes: %+v", writes)
	}
	want := []byte{0x00, 0x20, 0x00, 0x08}
	if !bytes.Equal(writes[0].Data, want) {
		t.Fatalf("pointer: %X", writes[0].Data)
	}
}

func TestAssembleKeepsSpacedExpressionsTogether(t *testing.T) {
	// Spaces belong to an expression; only commas and a value the parser cannot
	// continue start another one, which is how the tree writes its macros.
	program, err := assemble(t, map[string]string{"payload.event": `
#define base 0x1000
ORG base + 4
target: BYTE 0x01
POIN target + 1
BYTE 0x02 0x03
`}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if program.Writes[0].Offset != 0x1004 {
		t.Fatalf("origin: %+v", program.Writes[0])
	}
	want := []byte{
		0x01,                   // BYTE
		0x05, 0x10, 0x00, 0x08, // POIN of the label one past 0x1004, plus one
		0x02, 0x03, // BYTE list
	}
	if got := joined(program); !bytes.Equal(got, want) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleMacrosActFromTheirLineDown(t *testing.T) {
	// A #define only reaches the statements below it, as the pinned
	// preprocessor reads them in order.
	_, err := assemble(t, map[string]string{"payload.event": `
ORG later
#define later 0x1000
`}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("macro used above its definition: %v", err)
	}
}
