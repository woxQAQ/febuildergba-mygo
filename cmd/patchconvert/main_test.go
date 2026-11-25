package main

import (
	"testing"
)

func TestConvertDefinition(t *testing.T) {
	legacy := `# comment
// comment
NAME=原型 // trailing
NAME.en=english name
NAME.zh=中文名称
TYPE=EA
AUTHOR=alice
TAG=#ENGINE
INFO=详情 // {U} clipped
INFO.zh=中文说明
IF:0x200=0x01 0x02
PATCHED_IF:$FGREP4 code.dmp=0xDE 0xAD
CONFLICT_IF:0x208=0x00
`
	def, err := convert("FE8U/dir", "FE8U/dir/PATCH_x.txt", []byte(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if def.Type != "EA" || def.Author != "alice" || def.Tags != "#ENGINE" {
		t.Fatal("plain fields lost", def)
	}
	if def.Name["ja"] != "原型" || def.Name["en"] != "english name" ||
		def.Name["zh"] != "中文名称" {
		t.Fatal("name languages lost", def.Name)
	}
	if def.Info["ja"] != "详情" || def.Info["zh"] != "中文说明" {
		t.Fatal("info clip or language lost", def.Info)
	}
	if len(def.Conditions) != 3 {
		t.Fatal("conditions lost", def.Conditions)
	}
	if def.Conditions[0].Kind != "if" ||
		def.Conditions[1].Kind != "installedIf" ||
		def.Conditions[2].Kind != "conflictIf" {
		t.Fatal("condition kinds changed", def.Conditions)
	}
	if def.Conditions[1].Address != "$FGREP4 code.dmp" ||
		def.Conditions[1].Bytes != "0xDE 0xAD" {
		t.Fatal("condition content changed", def.Conditions[1])
	}
}

func TestConvertRequiresType(t *testing.T) {
	if _, err := convert(
		"FE8U",
		"FE8U/PATCH_x.txt",
		[]byte("NAME=x\n"),
	); err == nil {
		t.Fatal("typeless definition converted")
	}
}

func TestSanitizeFGrep(t *testing.T) {
	got := sanitizeFGrep("$FGREP4 In Sorrow's/code.dmp")
	if got != "$FGREP4 In Sorrows/code.dmp" {
		t.Fatal(got)
	}
	if got := sanitizeFGrep("$GREP4 0x01 0x02"); got != "$GREP4 0x01 0x02" {
		t.Fatal(got)
	}
	if got := sanitizeFGrep("0x400"); got != "0x400" {
		t.Fatal(got)
	}
}
