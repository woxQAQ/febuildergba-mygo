package patch_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
)

func TestParseDefinition(t *testing.T) {
	content := `{
	  "name": {"ja": "原名", "en": "english name", "zh": "中文名称"},
	  "type": "EA",
	  "author": "someone",
	  "tags": "#ENGINE",
	  "info": {"en": "multi\\r\\nline"},
	  "conditions": [
	    {"kind": "if", "address": "0x200", "bytes": "0x01 0x02"},
	    {"kind": "installedIf", "address": "0x08000204", "bytes": "$FF 0xFE"},
	    {"kind": "conflictIf", "address": "0x208", "bytes": "0x00 0x00"}
	  ]
	}`
	def, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(content),
	)
	if err != nil {
		t.Fatal(err)
	}
	if def.NameText("zh") != "中文名称" || def.NameText("en") != "english name" ||
		def.NameText("ja") != "原名" {
		t.Fatal("name languages lost", def.Name)
	}
	if patch.Text("zh", def.Info) != "multi\\r\\nline" ||
		patch.Text("en", def.Info) != "multi\\r\\nline" {
		t.Fatal("info lost")
	}
	if def.Type != "EA" || def.Author != "someone" || def.Tags != "#ENGINE" {
		t.Fatal("plain fields lost")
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

func TestParseNameFallbackAndErrors(t *testing.T) {
	def, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_fallback name.json",
		[]byte(`{"type":"BIN"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	if def.NameText("en") != "fallback name" {
		t.Fatal("file name fallback lost:", def.NameText("en"))
	}
	if _, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(`{"name":{"en":"no type"}}`),
	); !errors.Is(err, patch.ErrDefinition) {
		t.Fatal("typeless definition accepted:", err)
	}
	if _, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(`not json`),
	); !errors.Is(err, patch.ErrDefinition) {
		t.Fatal("broken JSON accepted:", err)
	}
	def, err = patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(
			`{"type":"BIN","conditions":[{"kind":"if","address":"0x200","bytes":"not-a-byte"}]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if def.Conditions[0].Err == nil {
		t.Fatal("bad byte token accepted")
	}
	if got := emptyCatalog.Evaluate(
		romImage(),
		def,
	); got.Status != patch.StatusUnknown {
		t.Fatalf("bad condition evaluated: %v", got.Status)
	}
}

func romImage() []byte {
	data := make([]byte, 0x1000)
	for i := range data {
		data[i] = 0xFF
	}
	data[0x200], data[0x201] = 0x01, 0x02
	data[0x204], data[0x205] = 0xAA, 0xBB
	copy(data[0x300:], []byte{
		0xDE,
		0xAD,
		0xBE,
		0xEF,
	})
	return data
}

var emptyCatalog = patch.Catalog{
	FS: fstest.MapFS{},
}

func evaluate(
	t *testing.T,
	data []byte,
	conditions ...string,
) patch.Evaluation {
	t.Helper()
	def, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(`{"type":"BIN","conditions":[`+join(conditions)+`]}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	return emptyCatalog.Evaluate(data, def)
}

func join(conditions []string) string {
	result := ""
	for i, condition := range conditions {
		if i > 0 {
			result += ","
		}
		result += condition
	}
	return result
}

func TestEvaluateConditions(t *testing.T) {
	data := romImage()
	ifKind := func(address, bytes string) string {
		return `{"kind":"if","address":"` + address + `","bytes":"` + bytes + `"}`
	}
	ifNot := func(address, bytes string) string {
		return `{"kind":"ifNot","address":"` + address + `","bytes":"` + bytes + `"}`
	}
	installed := func(address, bytes string) string {
		return `{"kind":"installedIf","address":"` + address + `","bytes":"` + bytes + `"}`
	}
	installedNot := func(address, bytes string) string {
		return `{"kind":"installedIfNot","address":"` + address + `","bytes":"` + bytes + `"}`
	}
	conflict := func(address, bytes string) string {
		return `{"kind":"conflictIf","address":"` + address + `","bytes":"` + bytes + `"}`
	}
	for _, tc := range []struct {
		name       string
		conditions []string
		want       patch.Status
	}{
		{"installed", []string{
			installed("0x200", "0x01 0x02"),
		}, patch.StatusInstalled},
		{"installed-gba-address", []string{
			installed("0x08000204", "0xAA 0xBB"),
		}, patch.StatusInstalled},
		{"ready", []string{
			installed("0x200", "0x01 0x03"),
		}, patch.StatusReady},
		{"prerequisite-ok", []string{
			ifKind("0x200", "0x01 0x02"),
			installed("0x200", "0x00"),
		}, patch.StatusReady},
		{"prerequisite-missing", []string{
			ifKind("0x200", "0x02"),
			installed("0x200", "0x01 0x02"),
		}, patch.StatusMissing},
		{"ifnot-violated", []string{
			ifNot("0x200", "0x01 0x02"),
		}, patch.StatusMissing},
		{"ifnot-ok", []string{
			ifNot("0x200", "0x00"),
			installed("0x200", "0x02"),
		}, patch.StatusReady},
		{"installed-ifnot-requires-match", []string{
			installedNot("0x200", "0x01 0x03"),
			installed("0x200", "0x01 0x02"),
		}, patch.StatusMissing},
		{"installed-ifnot-match", []string{
			installedNot("0x200", "0x01 0x02"),
			installed("0x200", "0x01 0x02"),
		}, patch.StatusInstalled},
		{"conflict", []string{
			conflict("0x200", "0x01 0x02"),
			installed("0x200", "0x01 0x02"),
		}, patch.StatusConflict},
		{"no-detection", []string{
			ifKind("0x200", "0x01 0x02"),
		}, patch.StatusUnknown},
		{"no-conditions", nil, patch.StatusUnknown},
		{"unsupported-address", []string{
			ifKind("$FREEAREA", "0x01"),
		}, patch.StatusMissing},
		{"unsupported-detection", []string{
			installed("$FREEAREA", "0x01"),
		}, patch.StatusUnknown},
		{"bad-patched-address", []string{
			installed("0x99999999", "0x01"),
		}, patch.StatusReady},
		{"bad-if-address", []string{
			installed("0x200", "0x00"),
			ifKind("0x99999999", "0x01"),
		}, patch.StatusMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := evaluate(t, data, tc.conditions...)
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
		`{"kind":"installedIf","address":"$GREP4 0xDE 0xAD 0xBE 0xEF","bytes":"0xDE 0xAD 0xBE 0xEF"}`,
	)
	if got.Status != patch.StatusInstalled {
		t.Fatalf("grep: %v %v", got.Status, got.Err)
	}
	// A non-aligned pattern start does not match.
	got = evaluate(
		t,
		data,
		`{"kind":"installedIf","address":"$GREP4 0xAD 0xBE","bytes":"0xDE"}`,
	)
	if got.Status != patch.StatusReady {
		t.Fatalf("unaligned grep matched: %v", got.Status)
	}
	// $XGREP4 skips X-prefixed tokens.
	got = evaluate(
		t,
		data,
		`{"kind":"installedIf","address":"$XGREP4 0xDE XX 0xBE XX","bytes":"0xDE 0xAD 0xBE 0xEF"}`,
	)
	if got.Status != patch.StatusInstalled {
		t.Fatalf("xgrep: %v %v", got.Status, got.Err)
	}
	// $P32 follows a stored pointer; 0x204 stores 0xBBAA, not a ROM pointer.
	got = evaluate(
		t,
		data,
		`{"kind":"installedIf","address":"$P32 0x204","bytes":"0x01"}`,
	)
	if got.Status != patch.StatusReady {
		t.Fatalf("p32: %v", got.Status)
	}
}

func TestEvaluateGrepFile(t *testing.T) {
	files := fstest.MapFS{
		"FE8U/dir/pattern.dmp": &fstest.MapFile{
			Data: []byte{
				0xDE,
				0xAD,
				0xBE,
				0xEF,
			},
		},
	}
	catalog := patch.Catalog{
		FS: files,
	}
	def, err := patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_x.json",
		[]byte(
			`{"type":"BIN","conditions":[{"kind":"installedIf","address":"$FGREP4 pattern.dmp","bytes":"0xDE 0xAD 0xBE 0xEF"}]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := catalog.Evaluate(
		romImage(),
		def,
	); got.Status != patch.StatusInstalled {
		t.Fatalf("fgrep: %v %v", got.Status, got.Err)
	}
	// Paths escaping the definition directory fail instead of reading outside.
	def, err = patch.Parse(
		"FE8U/dir",
		"FE8U/dir/PATCH_y.json",
		[]byte(
			`{"type":"BIN","conditions":[{"kind":"if","address":"$FGREP4 ../../outside.bin","bytes":"0x01"}]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := catalog.Evaluate(
		romImage(),
		def,
	); got.Status != patch.StatusMissing {
		t.Fatalf("escaping fgrep: %v", got.Status)
	}
}

func TestScanCatalog(t *testing.T) {
	files := fstest.MapFS{
		"FE8U/b/PATCH_second.json": &fstest.MapFile{
			Data: []byte(`{"type":"BIN","name":{"en":"second"}}`),
		},
		"FE8U/a/PATCH_first.json": &fstest.MapFile{
			Data: []byte(`{"type":"EA","name":{"en":"first"}}`),
		},
		"FE8U/a/other.json": &fstest.MapFile{
			Data: []byte(`{"type":"BIN","name":{"en":"not a patch file"}}`),
		},
		"FE8U/c/PATCH_broken.json": &fstest.MapFile{
			Data: []byte(`{"name":{"en":"no type"}}`),
		},
	}
	catalog, err := patch.Scan(files, "FE8U")
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Definitions) != 2 ||
		catalog.Definitions[0].NameText("en") != "first" ||
		catalog.Definitions[1].NameText("en") != "second" {
		t.Fatal("scan order or contents", catalog.Definitions)
	}
	if len(catalog.Errors) != 1 {
		t.Fatal("typeless file not reported", catalog.Errors)
	}
	if _, err := patch.Scan(files, "FE7U"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("missing version directory scanned:", err)
	}
}

func TestDetectionIndexNamesPrerequisiteCandidates(t *testing.T) {
	data := romImage()
	files := fstest.MapFS{
		"FE8U/base/PATCH_editor.json": &fstest.MapFile{
			Data: []byte(`{
		  "type": "BIN",
		  "name": {"en": "editor"},
		  "conditions": [{"kind":"if","address":"0x200","bytes":"0x01 0x02"}]
		}`),
		},
		"FE8U/base/PATCH_installer.json": &fstest.MapFile{
			Data: []byte(`{
		  "type": "BIN",
		  "name": {"en": "installer"},
		  "conditions": [{"kind":"installedIf","address":"0x200","bytes":"0x01 0x02"}]
		}`),
		},
		"FE8U/other/PATCH_other.json": &fstest.MapFile{
			Data: []byte(`{
		  "type": "BIN",
		  "name": {"en": "other"},
		  "conditions": [{"kind":"installedIf","address":"0x200","bytes":"0x09"}]
		}`),
		},
		"FE8U/other/PATCH_same_target.json": &fstest.MapFile{
			Data: []byte(`{
		  "type": "BIN",
		  "name": {"en": "same target"},
		  "conditions": [{"kind":"installedIf","address":"0x08000200","bytes":"0x01 0x02"}]
		}`),
		},
	}
	catalog, err := patch.Scan(files, "FE8U")
	if err != nil {
		t.Fatal(err)
	}
	index := catalog.DetectionIndex(data)
	if len(index) != 2 {
		t.Fatal("detection targets grouped", index)
	}
	candidates := index[patch.DetectionKey{
		Address: 0x200,
		Bytes:   "\x01\x02",
	}]
	if len(candidates) != 2 {
		t.Fatal("candidates for the prerequisite", candidates)
	}
	for _, i := range candidates {
		name := catalog.Definitions[i].NameText("en")
		if name != "installer" && name != "same target" {
			t.Fatal("unexpected candidate", name)
		}
	}
}
