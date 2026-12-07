package records

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/text"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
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
		portrait    ui.Handle
		targetInput ui.Handle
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
	c *ui.Context,
	kind records.Kind,
	row records.Row,
	table *records.Table,
) {
	entry := a.profileFor(kind, row.ID)
	preview := a.previewFor(kind, row.ID)
	ui.Column(c.Key(fmt.Sprintf("profile/%s/%d", kind, row.ID))).
		Fill().
		Children(func() {
			ui.Scroll(c.Key("profile")).
				Grow(1).
				Padding(16).
				Gap(16).
				Children(func() {
					a.profileIdentity(c, kind, row)
					if preview != nil && preview.err != nil {
						ui.Text(c, components.ErrorText(preview.err)).
							TextColor(c.Theme().Danger)
					}
					if kind == records.Classes {
						a.classSection = min(max(0, a.classSection), classTerrainTab)
						ui.Tabs(
							c.Key("class-section"),
							&a.classSection,
							locales.RecordAbilities(),
							locales.TerrainEditor(),
						).Label(locales.RecordSections())
						if a.classSection == classTerrainTab {
							a.profileTerrain(c, row, entry)
							return
						}
						a.profileAbilities(c, kind, row, table, entry)
						a.profileTraits(c, kind, row)
						return
					}
					a.profileAbilities(c, kind, row, table, entry)
					a.profileTraits(c, kind, row)
					a.profileRelated(c, row)
				})
		})
	a.choosePortrait(c)
	a.chooseRecordText(c)
}

func (a *form) classSectionLabel() string {
	if a.classSection == classTerrainTab {
		return locales.TerrainEditor()
	}
	return locales.RecordAbilities()
}

func (a *form) profileIdentity(
	c *ui.Context,
	kind records.Kind,
	row records.Row,
) {
	table := a.state.Session.Records.Table(kind)
	entry := a.profileFor(kind, row.ID)
	preview := a.previewFor(kind, row.ID)
	available := components.ContentWidth(c, a.state, a.sidebar, 32)
	wide := available >= 880

	basicInfo := func() {
		col := ui.Column(c.Key("basic-info")).
			MinWidth(0).
			MaxWidthPercent(100).
			Gap(8)
		if wide {
			col.Basis(320).Grow(4).MinWidth(260).MaxWidth(460)
		} else {
			col.Basis(280).Grow(1)
		}
		col.Children(func() {
			a.nameEditor(c, kind, row)
			a.descriptions(c, kind, row, table, 76)
		})
	}

	fieldsPane := func() {
		col := ui.Column(c.Key("fields")).
			MinWidth(0).
			MaxWidthPercent(100).
			Gap(12)
		if wide {
			col.Basis(420).Grow(5)
		} else {
			col.WidthPercent(100)
		}
		col.Children(func() {
			a.profilePrimaryFields(c, kind, row, table, entry)
			a.profileSecondaryFields(c, kind, row, table, preview)
		})
	}

	ui.Column(c.Key("identity")).
		WidthPercent(100).
		MinWidth(0).
		Gap(14).
		Padding(0, 0, 14, 0).
		BorderWidth(0, 0, 1, 0).
		BorderColor(c.Theme().Border).
		Children(func() {
			if wide {
				ui.Row(c.Key("identity-wide")).
					WidthPercent(100).
					MinWidth(0).
					Gap(16).
					AlignItems(ui.Start).
					Children(func() {
						a.profilePortrait(c, kind, row, entry, preview)
						basicInfo()
						fieldsPane()
					})
				return
			}
			ui.Row(c.Key("identity-top")).
				WidthPercent(100).
				MinWidth(0).
				Wrap().
				Gap(14).
				AlignItems(ui.Start).
				Children(func() {
					a.profilePortrait(c, kind, row, entry, preview)
					basicInfo()
				})
			fieldsPane()
		})
}

func (a *form) profilePrimaryFields(
	c *ui.Context,
	kind records.Kind,
	row records.Row,
	table *records.Table,
	entry *profileState,
) {
	ui.Row(c.Key("fields-primary")).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(10).
		AlignItems(ui.Start).
		Children(func() {
			field := "class_id"
			if kind == records.Classes {
				field = "promotion_id"
			}
			a.profileClass(c, kind, row, entry, field).
				Basis(184).
				Grow(2).
				MinWidth(profileReferenceMinWidth).
				MaxWidth(profileReferenceMaxWidth).
				MaxWidthPercent(100)
			if kind == records.Units {
				ui.Column(c.Key("level")).
					Width(52).
					Shrink(0).
					Gap(4).
					Children(func() {
						ui.Text(c, locales.Label("level")).
							FontSize(components.FontCaption).
							SingleLine()
						a.profileNumber(c, kind, row, "level", 52)
					})
				a.profileEnum(c, kind, row, "affinity", []string{
					"affinity_none",
					"affinity_fire",
					"affinity_thunder",
					"affinity_wind",
					"affinity_ice",
					"affinity_dark",
					"affinity_light",
					"affinity_anima",
				}).
					Basis(92).
					Grow(1).
					MinWidth(84).
					MaxWidth(120).
					MaxWidthPercent(100)
				return
			}
			a.profileEnum(c, kind, row, "movement_speed",
				[]string{"record_walk_standard", "record_walk_slow"}).
				Basis(104).
				Grow(1).
				MinWidth(96).
				MaxWidth(160).
				MaxWidthPercent(100)
			if _, exists := profileField(table, "experience"); exists {
				a.profileScalarCell(c, kind, row, "experience", 56)
			}
		})
}

func (a *form) profileSecondaryFields(
	c *ui.Context,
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
			field.ID == "affinity" || field.ID == "movement_speed" ||
			field.ID == "portrait_id" || field.ID == "mini_portrait" ||
			(kind == records.Classes && field.ID == "experience") {
			continue
		}
		if profileSecondaryField(field) {
			identity = append(identity, field)
		} else {
			extra = append(extra, field)
		}
	}
	ui.Row(c.Key("fields-secondary")).
		WidthPercent(100).
		MinWidth(0).
		Wrap().
		Gap(10).
		AlignItems(ui.Start).
		Children(func() {
			leading := false
			if kind == records.Units {
				a.profileMiniatureSource(c, kind, row, preview)
				leading = true
			}
			for _, field := range extra {
				a.profileScalarCell(c, kind, row, field.ID, 56)
				leading = true
			}
			if leading && len(identity) > 0 {
				ui.Box(c.Key("fields-divider")).
					Width(1).
					Height(24).
					Margin(18, 2, 0, 2).
					Background(c.Theme().Border).
					Shrink(0)
			}
			for _, field := range identity {
				a.profileScalarCell(c, kind, row, field.ID, 52)
			}
		})
}

func (a *form) profileScalarCell(
	c *ui.Context,
	kind records.Kind,
	row records.Row,
	id string,
	width float32,
) {
	ui.Column(c.Key(id)).
		Shrink(0).
		MinWidth(0).
		MaxWidthPercent(100).
		Gap(4).
		Children(func() {
			ui.Text(c, locales.Label(id)).
				FontSize(components.FontCaption).
				SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				a.profileNumber(c, kind, row, id, width)
				if kind == records.Classes && id == "map_sprite" {
					a.thumbnails.Standing(thumbnailSources(a.state), row.ID).
						View(c, 26, locales.Label(id))
				}
			})
		})
}

func (a *form) profileMiniatureSource(
	c *ui.Context,
	kind records.Kind,
	row records.Row,
	preview *assetPreview,
) {
	if kind != records.Units {
		return
	}
	ui.Column(c.Key("mini-reference")).
		Shrink(0).
		MinWidth(0).
		MaxWidthPercent(100).
		Gap(4).
		Children(func() {
			ui.Text(c, locales.Label("portrait_mini_source")).
				FontSize(components.FontCaption).
				SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if preview != nil && preview.mini != nil {
					ui.Image(c, preview.mini).Size(26, 26).Shrink(0).
						Label(locales.Label("portrait_mini"))
				}
				a.profileNumber(c, kind, row, "mini_portrait", 44)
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
				ui.Text(c, label).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted).
					SingleLine().
					MinWidth(0).
					Tooltip(label)
				if source.MiniErr != nil {
					ui.Text(c, components.ErrorText(source.MiniErr)).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger).
						SingleLine().
						MinWidth(0).
						Tooltip(components.ErrorText(source.MiniErr))
				}
			})
		})
}

func (a *form) profileNumber(
	c *ui.Context,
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
		ui.Text(c, components.ErrorText(err))
		return
	}
	a.numberField(c, kind, row, field, value).Width(width)
}

func profileSecondaryField(field records.Field) bool {
	return field.ID == "id" || field.ID == "sort_order" ||
		field.ID == "visit_group"
}
