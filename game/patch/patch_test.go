package patch_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

func TestParseDefinition(t *testing.T) {
	content := strings.Join([]string{
		"# comment",
		"// comment",
		"; comment",
		"",
		"NAME=plain name",
		"NAME.en=english name // trailing comment",
		"NAME.zh=中文名称 // {U} version marker clip",
		"NAME.zh=last wins",
		"TYPE=EA",
		"AUTHOR=someone",
		"INFO=multi\\r\\nline",
		"IF:0x200=0x01 0x02",
		"PATCHED_IF:0x08000204=$FF 0xFE",
		"CONFLICT_IF:0x208=0x00 0x00",
		"URL=https://example.com/keep // real",
	}, "\n")
	def, err := patch.Parse("/dir", "/dir/PATCH_x.txt", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if def.Get("NAME") != "plain name" {
		t.Fatal("base name lost", def.Get("NAME"))
	}
	if def.Get("NAME.zh") != "last wins" {
		t.Fatal("duplicate key did not keep the last value")
	}
	if def.Get("NAME.en") != "english name" {
		t.Fatal("trailing comment was not clipped")
	}
	if def.Get("NAME.zh") != "last wins" {
		t.Fatal("language variant lost", def.Get("NAME.zh"))
	}
	if def.Get("URL") != "https://example.com/keep // real" {
		t.Fatal("comment clipper ate a URL: ", def.Get("URL"))
	}
	if def.Type() != "EA" {
		t.Fatal("type lost")
	}
	if len(def.Conditions) != 3 {
		t.Fatal("conditions lost", len(def.Conditions))
	}
	if def.Conditions[0].Kind != patch.ConditionIf ||
		def.Conditions[1].Kind != patch.ConditionPatched ||
		def.Conditions[2].Kind != patch.ConditionConflict {
		t.Fatal("condition kinds or order changed", def.Conditions)
	}
	if def.Conditions[1].Address != "0x08000204" ||
		len(def.Conditions[1].Bytes) != 2 ||
		def.Conditions[1].Bytes[0] != 0xFF {
		t.Fatal("condition address or hex bytes", def.Conditions[1])
	}
}

func TestParseRejectsMissingType(t *testing.T) {
	_, err := patch.Parse("/dir", "/dir/PATCH_x.txt", []byte("NAME=x\n"))
	if !errors.Is(err, patch.ErrDefinition) {
		t.Fatal(err)
	}
}

func romImage() []byte {
	data := make([]byte, 0x1000)
	for i := range data {
		data[i] = 0xFF
	}
	data[0x200], data[0x201] = 0x01, 0x02
	data[0x204], data[0x205] = 0xAA, 0xBB
	copy(data[0x300:], []byte{0xDE, 0xAD, 0xBE, 0xEF})
	return data
}

func evaluate(t *testing.T, data []byte, lines ...string) patch.Evaluation {
	t.Helper()
	def, err := patch.Parse(
		"/dir",
		"/dir/PATCH_x.txt",
		[]byte(strings.Join(append([]string{"TYPE=BIN"}, lines...), "\n")),
	)
	if err != nil {
		t.Fatal(err)
	}
	return patch.Evaluate(data, def)
}

func TestEvaluateConditions(t *testing.T) {
	data := romImage()
	for _, tc := range []struct {
		name  string
		lines []string
		want  patch.Status
	}{
		{"installed", []string{"PATCHED_IF:0x200=0x01 0x02"}, patch.StatusInstalled},
		{"installed-gba-address", []string{"PATCHED_IF:0x08000204=0xAA 0xBB"}, patch.StatusInstalled},
		{"ready", []string{"PATCHED_IF:0x200=0x01 0x03"}, patch.StatusReady},
		{"prerequisite-ok", []string{"IF:0x200=0x01 0x02", "PATCHED_IF:0x200=0x00"}, patch.StatusReady},
		{"prerequisite-missing", []string{"IF:0x200=0x02", "PATCHED_IF:0x200=0x01 0x02"}, patch.StatusMissing},
		{"ifnot-violated", []string{"IFNOT:0x200=0x01 0x02"}, patch.StatusMissing},
		{"ifnot-ok", []string{"IFNOT:0x200=0x00", "PATCHED_IF:0x200=0x02"}, patch.StatusReady},
		{"patched-ifnot-requires-match", []string{"PATCHED_IFNOT:0x200=0x01 0x03", "PATCHED_IF:0x200=0x01 0x02"}, patch.StatusMissing},
		{"patched-ifnot-match", []string{"PATCHED_IFNOT:0x200=0x01 0x02", "PATCHED_IF:0x200=0x01 0x02"}, patch.StatusInstalled},
		{"conflict", []string{"CONFLICT_IF:0x200=0x01 0x02", "PATCHED_IF:0x200=0x01 0x02"}, patch.StatusConflict},
		{"no-detection", []string{"IF:0x200=0x01 0x02"}, patch.StatusUnknown},
		{"no-conditions", []string{"AUTHOR=x"}, patch.StatusUnknown},
		{"unsupported-address", []string{"IF:$FREEAREA=0x01"}, patch.StatusMissing},
		{"unsupported-detection", []string{"PATCHED_IF:$FREEAREA=0x01"}, patch.StatusUnknown},
		{"bad-patched-address", []string{"PATCHED_IF:0x99999999=0x01"}, patch.StatusReady},
		{"bad-if-address", []string{"PATCHED_IF:0x200=0x00", "IF:0x99999999=0x01"}, patch.StatusMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluate(t, data, tc.lines...)
			if got.Status != tc.want {
				t.Fatalf(
					"status %v, want %v (%v)",
					got.Status,
					tc.want,
					got.Detail,
				)
			}
		})
	}
}

func TestEvaluateSearchExpressions(t *testing.T) {
	data := romImage()
	// $GREP4 scans from 0x100 at aligned steps.
	got := evaluate(
		t,
		data,
		"PATCHED_IF:$GREP4 0xDE 0xAD 0xBE 0xEF=0xDE 0xAD 0xBE 0xEF",
	)
	if got.Status != patch.StatusInstalled {
		t.Fatalf("grep: %v %v", got.Status, got.Err)
	}
	// A non-aligned pattern start does not match.
	got = evaluate(t, data, "PATCHED_IF:$GREP4 0xAD 0xBE=0xDE")
	if got.Status != patch.StatusReady {
		t.Fatalf("unaligned grep matched: %v", got.Status)
	}
	// $XGREP4 skips X-prefixed tokens.
	got = evaluate(
		t,
		data,
		"PATCHED_IF:$XGREP4 0xDE XX 0xBE XX=0xDE 0xAD 0xBE 0xEF",
	)
	if got.Status != patch.StatusInstalled {
		t.Fatalf("xgrep: %v %v", got.Status, got.Err)
	}
	// $P32 follows a stored pointer; 0x204 stores 0xBBAA, not a ROM pointer.
	got = evaluate(t, data, "PATCHED_IF:$P32 0x204=0x01")
	if got.Status != patch.StatusReady {
		t.Fatalf("p32: %v", got.Status)
	}
}

func TestEvaluateGrepFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "pattern.dmp"),
		[]byte{0xDE, 0xAD, 0xBE, 0xEF},
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	def, err := patch.Parse(
		dir,
		filepath.Join(dir, "PATCH_x.txt"),
		[]byte(
			"TYPE=BIN\nPATCHED_IF:$FGREP4 pattern.dmp=0xDE 0xAD 0xBE 0xEF\n",
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := patch.Evaluate(
		romImage(),
		def,
	); got.Status != patch.StatusInstalled {
		t.Fatalf("fgrep: %v %v", got.Status, got.Err)
	}
	// Escaping the definition directory fails instead of reading outside.
	def, err = patch.Parse(
		dir,
		filepath.Join(dir, "PATCH_y.txt"),
		[]byte("TYPE=BIN\nIF:$FGREP4 ../../outside.bin=0x01\n"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := patch.Evaluate(
		romImage(),
		def,
	); got.Status != patch.StatusMissing {
		t.Fatalf("escaping fgrep: %v", got.Status)
	}
}

func TestScanCatalog(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("b/PATCH_second.txt", "TYPE=BIN\nNAME=second\n")
	write("a/PATCH_first.txt", "TYPE=EA\nNAME=first\n")
	write("a/other.txt", "TYPE=BIN\nNAME=not a patch file\n")
	write("c/PATCH_broken.txt", "NAME=no type\n")
	catalog, err := patch.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Definitions) != 2 ||
		catalog.Definitions[0].Get("NAME") != "first" ||
		catalog.Definitions[1].Get("NAME") != "second" {
		t.Fatal("scan order or contents", catalog.Definitions)
	}
	if len(catalog.Errors) != 1 {
		t.Fatal("typeless file not reported", catalog.Errors)
	}
	if _, err := patch.Scan(filepath.Join(dir, "missing")); !errors.Is(
		err,
		rom.ErrReadOnly, // placeholder: any fs error is fine, wrapped NotFound
	) && err == nil {
		t.Fatal("missing directory scanned")
	}
}
