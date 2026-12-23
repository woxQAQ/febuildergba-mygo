package records

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/edit"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

type profileMatrix struct {
	stats  []string
	groups []string
	fields map[string]records.Field
}

func profileStats(table *records.Table) profileMatrix {
	result := profileMatrix{
		fields: make(map[string]records.Field),
	}
	present := make(map[string]bool)
	for _, group := range []string{
		records.GroupBase,
		records.GroupMaximum,
		records.GroupGrowth,
		records.GroupPromotion,
	} {
		found := false
		for _, field := range table.Fields {
			prefix, stat, ok := strings.Cut(field.ID, ".")
			if !ok || prefix != group || field.Group != group {
				continue
			}
			result.fields[field.ID] = field
			present[stat] = true
			found = true
		}
		if found {
			result.groups = append(result.groups, group)
		}
	}
	if table.Kind == records.Units {
		present[records.StatMovement] = true
	}
	for _, stat := range []string{
		records.StatHP,
		records.StatPower,
		records.StatMagic,
		records.StatSkill,
		records.StatSpeed,
		records.StatDefense,
		records.StatResistance,
		records.StatLuck,
		records.StatConstitution,
		records.StatMovement,
	} {
		if present[stat] {
			result.stats = append(result.stats, stat)
			delete(present, stat)
		}
	}
	for _, field := range table.Fields {
		_, stat, ok := strings.Cut(field.ID, ".")
		if ok && present[stat] {
			result.stats = append(result.stats, stat)
			delete(present, stat)
		}
	}
	return result
}

func (a *form) profileAbilities(
	kind records.Kind,
	row records.Row,
	table *records.Table,
	entry *profileState,
) {
	matrix := profileStats(table)
	target, parseErr := strconv.Atoi(entry.target)
	reference, referenceErr := a.state.Session.Records.ReferenceAbilities(
		kind,
		row.ID,
		target,
		entry.estimate,
	)
	if entry.estimate && parseErr != nil {
		referenceErr = edit.ErrValue
	}
	available := max(
		float32(300),
		components.ContentWidth(a.state, a.sidebar, 32),
	)
	ui.Column().Key("profile-abilities").Style(style.Gap(6)).Children(func() {
		ui.Row().
			Style(style.Wrap(true), style.Gap(12), style.Align(style.Center)).
			Children(func() {
				ui.Text(locales.Abilities()).
					Style(style.FontWeight(style.Bold), style.Grow(1))
				if kind == records.Units {
					binding.Checkbox(&entry.source, locales.RecordClassSource()).
						Style(style.FontSize(components.FontCaption))
				}
				binding.Checkbox(&entry.estimate, locales.RecordEstimate()).
					Style(style.FontSize(components.FontCaption)).
					Tooltip(locales.RecordEstimateHelp())
				if entry.estimate {
					a.profileTarget(kind, entry, referenceErr)
				}
			})
		if referenceErr != nil && (kind == records.Units || entry.estimate) {
			ui.Text(locales.RecordReferenceUnavailable()+": "+components.ErrorText(referenceErr)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		}
		tracks := []style.Track{style.Fixed(92)}
		for range matrix.stats {
			tracks = append(tracks, style.Fr(1))
		}
		components.FluidMatrix(
			available,
			92+float32(len(matrix.stats))*54,
			0,
			tracks,
			func() {
				ui.Text(locales.RecordAbilityRow()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				for _, stat := range matrix.stats {
					ui.Text(locales.Label(stat)).
						Style(style.FontSize(components.FontCaption), style.TextAlign(style.End), style.Padding(0, 6, 0, 6))
				}
				for _, group := range matrix.groups {
					label := locales.Label("matrix_" + group)
					if group == records.GroupBase &&
						kind == records.Units {
						label = locales.PersonalBase()
					}
					ui.Text(label)
					for _, stat := range matrix.stats {
						field, exists := matrix.fields[group+"."+stat]
						if !exists {
							profileMissing()
							continue
						}
						value, err := a.state.Session.Records.Value(
							kind,
							row.ID,
							field.ID,
						)
						if err != nil {
							components.InlineError(err)
							continue
						}
						a.numberField(kind, row, field, value)
					}
				}
				if kind == records.Units && entry.source {
					a.profileReferenceRow(
						matrix,
						locales.RecordClassBase(),
						reference.ClassBase,
						false,
					)
				}
				if kind == records.Units || entry.estimate {
					label := locales.RecordInitialReference()
					if entry.estimate {
						label = locales.RecordEstimate()
					}
					values := reference.Values
					if referenceErr != nil {
						values = nil
					}
					a.profileReferenceRow(
						matrix,
						label,
						values,
						entry.estimate,
					)
				}
			},
		)
		a.profileWeapons(kind, row, table, available)
	})
}

func (a *form) profileTarget(
	kind records.Kind,
	entry *profileState,
	err error,
) {
	label := locales.RecordTargetLevel()
	lo, hi := int64(1), int64(20)
	if kind == records.Classes {
		label = locales.RecordGrowthCount()
		lo, hi = 0, 19
	}
	parsed, parseErr := strconv.ParseInt(strings.TrimSpace(entry.target), 10, 64)
	stepVal := lo
	if parseErr == nil {
		stepVal = min(max(parsed, lo), hi)
	}
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Text(label).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		input := components.TextDraft(
			a.state,
			binding.Text(&entry.target, ui.TextInput).
				Style(style.Width(48), style.Height(26), style.Padding(3, 6), style.TextAlign(style.End), style.FontFeatures("tnum")).
				Label(label).Ref(&entry.targetInput).
				Disabled(a.state.Busy),
		)
		if err != nil {
			input.Error(locales.RecordEstimateRange())
		}
		binding.StepperInt(&stepVal, lo, hi, 1).
			Style(style.Height(26)).
			Label(label).
			Disabled(a.state.Busy).
			OnChange(func() {
				entry.target = strconv.FormatInt(stepVal, 10)
			})
	})
}

func (a *form) profileReferenceRow(
	matrix profileMatrix,
	label string,
	values []records.AbilityValue,
	decimal bool,
) {
	ui.Text(label).Tooltip(locales.RecordEstimateHelp())
	for _, stat := range matrix.stats {
		found := false
		for _, value := range values {
			if value.Stat != stat {
				continue
			}
			text := strconv.FormatInt(value.Hundredths/100, 10)
			if decimal && value.Hundredths%100 != 0 {
				text = strings.TrimRight(strings.TrimRight(strconv.FormatFloat(
					float64(value.Hundredths)/100,
					'f',
					2,
					64,
				), "0"), ".")
			}
			ui.Text(text).
				Style(style.FontFeatures("tnum"), style.TextAlign(style.End), style.Padding(0, 6, 0, 6), style.Height(26))
			found = true
			break
		}
		if !found {
			profileMissing()
		}
	}
}

func profileMissing() {
	ui.Text("—").
		Style(style.TextAlign(style.End), style.Padding(0, 6, 0, 6), style.TextColor(style.Palette.TextMuted), style.Height(26))
}
