package records

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

const (
	classAbilitiesTab = iota
	classTerrainTab
)

const (
	profileReferenceMinWidth   float32 = 144
	profileReferenceBasisWidth float32 = 156
	profileReferenceMaxWidth   float32 = 240
)

type (
	choiceDraft struct {
		text        string
		label       string
		value       int64
		initialized bool
	}
	profileState struct {
		estimate    bool
		source      bool
		portrait    ui.Element
		targetInput ui.Element
		target      string
		choices     map[string]*choiceDraft
		terrain     terrainState
	}
)

func (a *form) profileFor(kind records.Kind, id int) *profileState {
	if a.profiles == nil {
		a.profiles = make(map[fieldKey]*profileState)
	}
	key := fieldKey{
		Kind:   kind,
		Record: id,
	}
	entry := a.profiles[key]
	if entry == nil {
		target := "20"
		if kind == records.Classes {
			target = "19"
		}
		entry = &profileState{
			target:  target,
			choices: make(map[string]*choiceDraft),
		}
		a.profiles[key] = entry
	}
	return entry
}

func profileField(table *records.Table, id string) (records.Field, bool) {
	for _, field := range table.Fields {
		if field.ID == id {
			return field, true
		}
	}
	return records.Field{}, false
}

func (a *form) profile(
	kind records.Kind,
	row records.Row,
	table *records.Table,
) {
	entry := a.profileFor(kind, row.ID)
	preview := a.previewFor(kind, row.ID)
	ui.Column().Key(fmt.Sprintf("profile/%s/%d", kind, row.ID)).
		Style(style.Width(style.Fill), style.Height(style.Fill)).
		Children(func() {
			binding.ScrollView("profile").
				Style(style.Grow(1), style.Padding(16), style.Gap(16)).
				Children(func() {
					a.profileIdentity(kind, row)
					if preview != nil && preview.err != nil {
						ui.Text(components.ErrorText(preview.err)).
							Style(style.TextColor(style.Palette.Danger))
					}
					if kind == records.Classes {
						a.classSection = min(
							max(0, a.classSection),
							classTerrainTab,
						)
						binding.Tabs(&a.classSection, locales.RecordAbilities(),
							locales.TerrainEditor(),
						).Key("class-section").
							Label(locales.RecordSections())
						if a.classSection == classTerrainTab {
							a.profileTerrain(row, entry)
							return
						}
						a.profileAbilities(kind, row, table, entry)
						a.profileTraits(kind, row)
						return
					}
					a.profileAbilities(kind, row, table, entry)
					a.profileTraits(kind, row)
					a.profileRelated(row)
				})
		})
	a.choosePortrait()
	a.chooseRecordText()
}

func (a *form) classSectionLabel() string {
	if a.classSection == classTerrainTab {
		return locales.TerrainEditor()
	}
	return locales.RecordAbilities()
}

func (a *form) profileIdentity(
	kind records.Kind,
	row records.Row,
) {
	table := a.state.Session.Records.Table(kind)
	entry := a.profileFor(kind, row.ID)
	preview := a.previewFor(kind, row.ID)
	available := components.ContentWidth(a.state, a.sidebar, 32)
	wide := available >= 880

	basicInfo := func() {
		col := ui.Column().Key("basic-info").
			Style(style.MinWidth(0), style.MaxWidth(style.Percent(
				100)), style.Gap(8))
		if wide {
			col.Style(style.Basis(320)).
				Style(style.Grow(4)).
				Style(style.MinWidth(260)).
				Style(style.MaxWidth(460))
		} else {
			col.Style(style.Basis(280)).Style(style.Grow(1))
		}
		col.Children(func() {
			a.nameEditor(kind, row)
			a.descriptions(kind, row, table, 76)
		})
	}

	fieldsPane := func() {
		col := ui.Column().Key("fields").
			Style(style.MinWidth(0), style.MaxWidth(style.Percent(
				100)), style.Gap(12))
		if wide {
			col.Style(style.Basis(420)).Style(style.Grow(5))
		} else {
			col.Style(style.Width(style.Percent(100)))
		}
		col.Children(func() {
			a.profilePrimaryFields(kind, row, table, entry)
			a.profileSecondaryFields(kind, row, table, preview)
		})
	}

	ui.Column().Key("identity").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(14), style.Padding(0, 0, 14, 0), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			if wide {
				ui.Row().Key("identity-wide").
					Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(16), style.Align(style.Start)).
					Children(func() {
						a.profilePortrait(kind, row, entry, preview)
						basicInfo()
						fieldsPane()
					})
				return
			}
			ui.Row().Key("identity-top").
				Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(14), style.Align(style.Start)).
				Children(func() {
					a.profilePortrait(kind, row, entry, preview)
					basicInfo()
				})
			fieldsPane()
		})
}

func (a *form) profilePrimaryFields(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	entry *profileState,
) {
	ui.Row().Key("fields-primary").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(10), style.Align(style.Start)).
		Children(func() {
			field := "class_id"
			if kind == records.Classes {
				field = "promotion_id"
			}
			a.profileClass(kind, row, entry, field).
				Style(style.Basis(184), style.Grow(2), style.MinWidth(profileReferenceMinWidth), style.MaxWidth(style.Percent(
					100)))
			if kind == records.Units {
				ui.Column().Key("level").
					Style(style.Width(52), style.NoShrink(true), style.Gap(4)).
					Children(func() {
						ui.Text(locales.Label("level")).
							Style(style.FontSize(components.FontCaption), style.SingleLine(true))
						a.profileNumber(kind, row, "level", 52)
					})
				a.profileEnum(kind, row, "affinity", []string{
					"affinity_none",
					"affinity_fire",
					"affinity_thunder",
					"affinity_wind",
					"affinity_ice",
					"affinity_dark",
					"affinity_light",
					"affinity_anima",
				}).
					Style(style.Basis(92), style.Grow(1), style.MinWidth(84), style.MaxWidth(style.Percent(
						100)))
				return
			}
			a.profileEnum(kind, row, "movement_speed",
				[]string{"record_walk_standard", "record_walk_slow"}).
				Style(style.Basis(104), style.Grow(1), style.MinWidth(96), style.MaxWidth(style.Percent(
					100)))
			if _, exists := profileField(table, "experience"); exists {
				a.profileScalarCell(kind, row, "experience", 56)
			}
		})
}

func (a *form) profileSecondaryFields(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	preview *assetPreview,
) {
	var extra []records.Field
	var identity []records.Field
	for _, field := range table.Fields {
		if field.Group != records.GroupGeneral || field.Group == records.GroupAdvanced ||
			field.Text != text.NoRole || field.Reference != "" ||
			field.ID == "affinity" ||
			field.ID == "movement_speed" ||
			field.ID == "portrait_id" ||
			field.ID == "mini_portrait" ||
			(kind == records.Classes && field.ID == "experience") {
			continue
		}
		if profileSecondaryField(field) {
			identity = append(identity, field)
		} else {
			extra = append(extra, field)
		}
	}
	ui.Row().Key("fields-secondary").
		Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Wrap(true), style.Gap(10), style.Align(style.Start)).
		Children(func() {
			leading := false
			if kind == records.Units {
				a.profileMiniatureSource(kind, row, preview)
				leading = true
			}
			for _, field := range extra {
				a.profileScalarCell(kind, row, field.ID, 56)
				leading = true
			}
			if leading && len(identity) > 0 {
				ui.Box().Key("fields-divider").
					Style(style.Width(1), style.Height(24), style.Margin(18, 2, 0, 2), style.Background(style.Palette.Border), style.NoShrink(true))
			}
			for _, field := range identity {
				a.profileScalarCell(kind, row, field.ID, 52)
			}
		})
}

func (a *form) profileScalarCell(
	kind records.Kind,
	row records.Row,
	id string,
	width float32,
) {
	ui.Column().Key(id).
		Style(style.NoShrink(true), style.MinWidth(0), style.MaxWidth(style.Percent(
			100)), style.Gap(4)).
		Children(func() {
			ui.Text(locales.Label(id)).
				Style(style.FontSize(components.FontCaption), style.SingleLine(true))
			ui.Row().
				Style(style.Gap(6), style.Align(style.Center)).
				Children(func() {
					a.profileNumber(kind, row, id, width)
					if kind == records.Classes && id == "map_sprite" {
						a.thumbnails.Standing(thumbnailSources(a.state), row.ID).
							View(26, locales.Label(id))
					}
				})
		})
}

func (a *form) profileMiniatureSource(
	kind records.Kind,
	row records.Row,
	preview *assetPreview,
) {
	if kind != records.Units {
		return
	}
	ui.Column().Key("mini-reference").
		Style(style.NoShrink(true), style.MinWidth(0), style.MaxWidth(style.Percent(
			100)), style.Gap(4)).
		Children(func() {
			ui.Text(locales.Label("portrait_mini_source")).
				Style(style.FontSize(components.FontCaption), style.SingleLine(true))
			ui.Row().
				Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).
				Children(func() {
					if preview != nil && preview.mini != nil {
						ui.Image(preview.mini).
							Style(style.Width(26), style.Height(26), style.NoShrink(true)).
							Label(locales.Label("portrait_mini"))
					}
					a.profileNumber(kind, row, "mini_portrait", 44)
					if preview == nil || preview.source == nil {
						return
					}
					source := preview.source
					label := locales.Label("portrait_mini_inherit")
					if source.GenericMini != 0 {
						label = fmt.Sprintf(
							"%s %d",
							locales.Label("portrait_mini_generic"),
							source.GenericMini,
						)
					}
					ui.Text(label).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0)).
						Tooltip(label)
					if source.MiniErr != nil {
						ui.Text(components.ErrorText(source.MiniErr)).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger), style.SingleLine(true), style.MinWidth(0)).
							Tooltip(components.ErrorText(source.MiniErr))
					}
				})
		})
}

func (a *form) profileNumber(
	kind records.Kind,
	row records.Row,
	id string,
	width float32,
) {
	table := a.state.Session.Records.Table(kind)
	field, exists := profileField(table, id)
	if !exists {
		return
	}
	value, err := a.state.Session.Records.Value(kind, row.ID, id)
	if err != nil {
		ui.Text(components.ErrorText(err))
		return
	}
	a.numberField(kind, row, field, value).Style(style.Width(width))
}

func profileSecondaryField(field records.Field) bool {
	return field.ID == "id" || field.ID == "sort_order" ||
		field.ID == "visit_group"
}
