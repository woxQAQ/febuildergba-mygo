package ea_test

import (
	"bytes"
	"fmt"
	"strings"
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
		fsys[path] = &fstest.MapFile{
			Data: []byte(text),
		}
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
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
BYTE 0x01 0x02,0x03
SHORT $1234
WORD 0x08000000+4
ALIGN 4
Pool: POIN Pool
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 4 {
		t.Fatalf("writes: %+v", writes)
	}
	// Aligning moves the cursor only, so the three skipped bytes are not part of
	// the payload and the pointer lands on the next multiple of four.
	if writes[3].Offset != 0x100C {
		t.Fatalf("pointer offset: %X", writes[3].Offset)
	}
	var joinedBytes []byte
	for _, write := range writes {
		joinedBytes = append(joinedBytes, write.Data...)
	}
	want := []byte{
		0x01,
		0x02,
		0x03, // BYTE
		0x34,
		0x12, // SHORT
		0x04,
		0x00,
		0x00,
		0x08, // WORD
		0x0C,
		0x10,
		0x00,
		0x08, // POIN of the label at 0x100C
	}
	if !bytes.Equal(joinedBytes, want) {
		t.Fatalf("bytes: %X", joinedBytes)
	}
	if program.Symbols["Pool"] != 0x100C {
		t.Fatalf("symbols: %v", program.Symbols)
	}
	if program.Extent != 0x1010 {
		t.Fatalf("extent: %X", program.Extent)
	}
}

func TestAssemblePushPopRestoresOrigin(t *testing.T) {
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x2000
BYTE 0xAA
PUSH
ORG 0x3000
BYTE 0xBB
POP
BYTE 0xCC
`,
	}, "payload.event", ea.Options{})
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
	program, err := assemble(t, map[string]string{
		"payload.event": `
#define TABLE 0x5000
#define entry(arg) "SHORT arg; POIN (arg|0x1)"
#define twice(size) "BYTE 0x11; entry(TABLE+size)"
ORG TABLE
twice(2)
TWICE(4)
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x11,
		0x02,
		0x50,
		0x03,
		0x50,
		0x00,
		0x08,
		0x11,
		0x04,
		0x50,
		0x05,
		0x50,
		0x00,
		0x08,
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
	defined, err := assemble(t, map[string]string{
		"payload.event": source,
	},
		"payload.event", ea.Options{
			FreeArea: 0x6000,
		})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(defined); !bytes.Equal(got, []byte{
		0x02,
	}) ||
		defined.Writes[0].Offset != 0x6000 {
		t.Fatalf("defined: %+v", defined)
	}
	undefined, err := assemble(t, map[string]string{
		"payload.event": source,
	},
		"payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(undefined); !bytes.Equal(got, []byte{
		0x03,
	}) ||
		undefined.Writes[0].Offset != 0x4000 {
		t.Fatalf("undefined: %+v", undefined)
	}
	extra, err := assemble(
		t,
		map[string]string{
			"payload.event": source,
		},
		"payload.event",
		ea.Options{
			FreeArea: 0x6000,
			Defines: map[string]string{
				"EXTRA": "1",
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(extra); !bytes.Equal(got, []byte{
		0x01,
	}) {
		t.Fatalf("extra: %+v", extra)
	}
}

func TestAssembleIncludes(t *testing.T) {
	fsys := fstest.MapFS{
		"pack/install.event": &fstest.MapFile{
			Data: []byte(`
#include "part/table.event"
Row: BYTE 0xFF
`),
		},
		"pack/part/table.event": &fstest.MapFile{
			Data: []byte(`
#define base 0x7000
ORG base
POIN tail
tail:
BYTE 0xEE
`),
		},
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
		[]byte{
			0x04,
			0x70,
			0x00,
			0x08,
			0xEE,
			0xFF,
		},
	) {
		t.Fatalf("bytes: %X", got)
	}
	if program.Symbols["Row"] != 0x7005 {
		t.Fatalf("symbols: %v", program.Symbols)
	}
}

func TestAssembleIncbinResolvesCaseInsensitively(t *testing.T) {
	fsys := fstest.MapFS{
		"pack/install.event": &fstest.MapFile{
			Data: []byte(`
ORG 0x8000
#incbin "sub/Blob.bin"
BYTE 0xFF
`),
		},
		"pack/sub/blob.bin": &fstest.MapFile{
			Data: []byte{
				1,
				2,
				3,
			},
		},
	}
	program, err := ea.Assemble(fsys, "", "pack/install.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := joined(program); !bytes.Equal(got, []byte{
		1,
		2,
		3,
		0xFF,
	}) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleReportsMissingInclude(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"pack/install.event": `
#include "nowhere/missing.event"
`,
	}, "pack/install.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrMissing {
		t.Fatalf("missing include: %v", err)
	}
	// The extension library is not in the tree; this package stands in for it,
	// so an include naming it is already satisfied.
	if _, err := assemble(t, map[string]string{
		"pack/install.event": `
#include "Extensions/Hack Installation.txt"
#include "EAstdlib.event"
ORG 0x1000
BYTE 0x01
`,
	}, "pack/install.event", ea.Options{}); err != nil {
		t.Fatalf("library include: %v", err)
	}
}

func TestAssembleReportsUnsupportedStatement(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
ASMC 0x08001000|1
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrUnsupported {
		t.Fatalf("unsupported statement: %v", err)
	}
}

func TestAssembleRejectsUnknownSymbol(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
POIN later
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("unknown symbol: %v", err)
	}
}

func TestAssembleRejectsOriginFromLaterLabel(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG target
target:
BYTE 0x00
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("forward ORG: %v", err)
	}
}

func TestAssembleAnswersCurrentOffset(t *testing.T) {
	// The assembler's own symbol reports the address of the statement being
	// written, so a table can describe its own layout.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x9000
WORD CURRENTOFFSET
BYTE 0xFF
WORD CURRENTOFFSET
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x00,
		0x90,
		0x00,
		0x00, // the offset 0x9000, without a pointer base
		0xFF,
		0x05,
		0x90,
		0x00,
		0x00, // the offset 0x9005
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
	program, err := assemble(t, map[string]string{
		"payload.event": source,
	},
		"payload.event", ea.Options{
			Origin:      0x1100000,
			ProgramArea: 0x1200000,
		})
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
	_, err := assemble(t, map[string]string{
		"payload.event": `
#ifdef OTHER_VERSION
ERROR This patch is for another version
#endif
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatalf("skipped ERROR: %v", err)
	}
	_, err = assemble(t, map[string]string{
		"payload.event": `
ERROR This patch is for another version
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("ERROR statement: %v", err)
	}
}

func TestAssembleAcceptsAddressOrigins(t *testing.T) {
	// The wrapper defines table macros as addresses, so ORG accepts both that
	// spelling and a plain offset.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG (TextTable+(4*0x10))
POIN target
ORG 0x2000
target:
BYTE 0xEE
`,
	}, "payload.event", ea.Options{
		Defines: map[string]string{
			"TextTable": "0x0810F000",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 2 || writes[0].Offset != 0x10F040 ||
		writes[1].Offset != 0x2000 {
		t.Fatalf("writes: %+v", writes)
	}
	want := []byte{
		0x00,
		0x20,
		0x00,
		0x08,
	}
	if !bytes.Equal(writes[0].Data, want) {
		t.Fatalf("pointer: %X", writes[0].Data)
	}
}

func TestAssembleKeepsSpacedExpressionsTogether(t *testing.T) {
	// Spaces belong to an expression; only commas and a value the parser cannot
	// continue start another one, which is how the tree writes its macros.
	program, err := assemble(t, map[string]string{
		"payload.event": `
#define base 0x1000
ORG base + 4
target: BYTE 0x01
POIN target + 1
BYTE 0x02 0x03
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if program.Writes[0].Offset != 0x1004 {
		t.Fatalf("origin: %+v", program.Writes[0])
	}
	want := []byte{
		0x01, // BYTE
		0x05,
		0x10,
		0x00,
		0x08, // POIN of the label one past 0x1004, plus one
		0x02,
		0x03, // BYTE list
	}
	if got := joined(program); !bytes.Equal(got, want) {
		t.Fatalf("bytes: %X", got)
	}
}

func TestAssembleMacrosActFromTheirLineDown(t *testing.T) {
	// A #define only reaches the statements below it, as the pinned
	// preprocessor reads them in order.
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG later
#define later 0x1000
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("macro used above its definition: %v", err)
	}
}

func TestAssembleHookMacros(t *testing.T) {
	// The hook macros write the bytes definitions report in their PATCHED_IF
	// entries, with a branch to the routine placed after them.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x0CB8
jumpToHack(New2RN)
jumpToHack_r0(New2RN)
jumpToHack_r1(New2RN)
jumpToHack_r4(New2RN)
callHackNew(New2RN)
ALIGN 4
New2RN:
BYTE 0xFF
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, write := range program.Writes {
		got[write.Offset] = hexBytes(write.Data)
	}
	// Each hook writes its branch and then a pointer, which lands on the label
	// placed after the hooks.
	want := map[int]string{
		0x0CB8: "00 4B 18 47",
		0x0CBC: "E5 0C 00 08",
		0x0CC0: "00 48 87 46",
		0x0CC4: "E5 0C 00 08",
		0x0CC8: "00 49 08 47",
		0x0CCC: "E5 0C 00 08",
		0x0CD0: "00 4C 20 47",
		0x0CD4: "E5 0C 00 08",
		0x0CD8: "01 4B 9E 46 00 F8 01 E0",
		0x0CE0: "E5 0C 00 08",
		0x0CE4: "FF",
	}
	for offset, bytesText := range want {
		if got[offset] != bytesText {
			t.Fatalf("%X: %q want %q", offset, got[offset], bytesText)
		}
	}
}

// hexBytes spells bytes the way a definition writes them.
func hexBytes(data []byte) string {
	parts := make([]string, len(data))
	for index, item := range data {
		parts[index] = fmt.Sprintf("%02X", item)
	}
	return strings.Join(parts, " ")
}

func TestAssembleEventCodes(t *testing.T) {
	cases := []struct {
		name     string
		language ea.Language
		source   string
		want     string
	}{
		{
			name:     "FE8 asmc",
			language: ea.LanguageFE8,
			source:   "ASMC routine",
			want:     "40 0D 00 00 04 10 00 08",
		},
		{
			name:     "FE8 asmc twice",
			language: ea.LanguageFE8,
			source:   "ASMC routine, routine",
			want:     "40 0D 00 00 04 10 00 08 40 0D 00 00 04 10 00 08",
		},
		{
			name:     "FE7 asmc",
			language: ea.LanguageFE7,
			source:   "ASMC routine",
			want:     "3E 00 00 00 04 10 00 08",
		},
		{
			name:     "FE6 asmc",
			language: ea.LanguageFE6,
			source:   "ASMC routine",
			want:     "17 00 00 00 04 10 00 08",
		},
		{
			name:     "FE8 enda",
			language: ea.LanguageFE8,
			source:   "ENDA",
			want:     "20 01 00 00",
		},
		{
			name:     "FE8 sval",
			language: ea.LanguageFE8,
			source:   "SVAL 0x3 0x1234",
			want:     "40 05 03 00 34 12 00 00",
		},
		{
			name:     "FE8 stal",
			language: ea.LanguageFE8,
			source:   "STAL 32",
			want:     "20 0E 20 00",
		},
		{
			name:     "FE8 sound",
			language: ea.LanguageFE8,
			source:   "SOUN 0x125",
			want:     "20 16 25 01",
		},
		{
			name:     "FE7 stal",
			language: ea.LanguageFE7,
			source:   "STAL 32",
			want:     "02 00 20 00",
		},
		{
			name:     "FE6 enda",
			language: ea.LanguageFE6,
			source:   "ENDA",
			want:     "06 00 00 00 00 00 00 00",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			program, err := assemble(t, map[string]string{
				"payload.event": `
ORG 0x1000
` + testCase.source + `
ORG 0x1004
routine: BYTE 0xEE
`,
			}, "payload.event", ea.Options{
				Language: testCase.language,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := hexBytes(program.Writes[0].Data); got != testCase.want {
				t.Fatalf("code bytes: %q want %q", got, testCase.want)
			}
		})
	}
}

func TestAssembleEventCodeNeedsAlignedOrigin(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1002
ENDA
`,
	}, "payload.event", ea.Options{
		Language: ea.LanguageFE8,
	})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("unaligned code: %v", err)
	}
}

func TestAssembleRefusesProtectedWrites(t *testing.T) {
	// PROTECT marks bytes the payload must not overwrite, which is how a
	// definition keeps an existing hook intact.
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
PROTECT 0x1000
ORG 0x1002
BYTE 0x01 0x02
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("write over protected bytes: %v", err)
	}
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
PROTECT 0x1000 0x1004
ORG 0x1004
BYTE 0x01
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if program.Writes[0].Offset != 0x1004 {
		t.Fatalf("write after the region: %+v", program.Writes[0])
	}
}

func TestAssembleProtectsOnlyFromItsLineDown(t *testing.T) {
	// A definition writes a hook and then protects the bytes it wrote, so later
	// statements cannot land inside them.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
BYTE 0x01 0x02 0x03 0x04
PROTECT 0x1000 0x1004
BYTE 0x05
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Writes) != 2 || program.Writes[1].Offset != 0x1004 {
		t.Fatalf("writes: %+v", program.Writes)
	}
	_, err = assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
PROTECT 0x1000 0x1004
ORG 0x1002
BYTE 0x05
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("write inside a protected region: %v", err)
	}
}

func TestAssembleLogsInsteadOfWriting(t *testing.T) {
	// MESSAGE prints to the assembler's log and ASSERT refuses a value; neither
	// writes bytes.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
MESSAGE installing from CURRENTOFFSET
ASSERT 1
BYTE 0x01
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Writes) != 1 ||
		!bytes.Equal(program.Writes[0].Data, []byte{
			1,
		}) {
		t.Fatalf("writes: %+v", program.Writes)
	}
	_, err = assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
ASSERT -1
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("failing assertion: %v", err)
	}
}

func TestAssembleBranchLink(t *testing.T) {
	// A Thumb BL is two halfwords relative to the site plus four. The vectors
	// follow the encoding the ARM architecture manual gives, which is what a
	// definition expects when it calls a routine already in the ROM.
	program, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
routine: BYTE 0x70 0x47
ORG 0x2000
BL routine
BL(0x3000)
`,
	}, "payload.event", ea.Options{})
	if err != nil {
		t.Fatal(err)
	}
	writes := program.Writes
	if len(writes) != 3 {
		t.Fatalf("writes: %+v", writes)
	}
	// 0x1000 - (0x2000 + 4) = -0x1004: high 0xF000|(-2 & 0x7FF),
	// low 0xF800|(-0x802 & 0x7FF).
	if got := hexBytes(writes[1].Data); got != "FE F7 FE FF" {
		t.Fatalf("backward branch: %q", got)
	}
	// 0x3000 - (0x2004 + 4) = 0xFF8.
	if got := hexBytes(writes[2].Data); got != "00 F0 FC FF" {
		t.Fatalf("forward branch: %q", got)
	}
}

func TestAssembleBranchLinkRange(t *testing.T) {
	_, err := assemble(t, map[string]string{
		"payload.event": `
ORG 0x1000
BL 0x900000
`,
	}, "payload.event", ea.Options{})
	if code := fault.CodeOf(err); code != ea.ErrSyntax {
		t.Fatalf("distant branch: %v", err)
	}
}
