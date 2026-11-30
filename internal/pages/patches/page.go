// Package patches owns the read-only patch catalog browsing and status page.
package patches

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/input"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
	"github.com/woxQAQ/febuildergba-mygo/rom"
)

// Page browses the bundled patch catalog of the session's game version and
// evaluates install status against the current document. Loading runs through
// the owning window's actions; the page keeps the last loaded version and
// document revision as its staleness key.
type Page struct {
	state   *editor.State
	actions Actions

	key        patchKey
	loading    bool
	generation int
	catalog    patch.Catalog
	evals      []patch.Evaluation
	index      map[patch.DetectionKey][]int
	err        error
	query      string
	selected   int
	list       ui.ListState
	sidebar    components.Sidebar
	installs   map[int]*installState
}

type installState struct {
	kind        string
	draft       *patch.AddrDraft
	switchDraft *patch.SwitchDraft
	preset      string
	plan        *patch.InstallPlan
	err         error
	input       string
	// picture is the slot's current picture and imported the one an operator
	// chose; request identifies the import whose result still applies.
	picture  *ui.Bitmap
	imported *ui.Bitmap
	request  *imageRequest
	// structDraft edits one record of a STRUCT definition's table, inputs holds
	// the text each field shows, and page is the first record the list shows.
	structDraft *patch.StructDraft
	record      string
	inputs      []string
	page        int
	expand      string
	// thumbs caches the pictures fields point at, so the section decodes each one
	// once per value.
	thumbs map[string]*ui.Bitmap
}

// imageRequest identifies one picture import by the definition it targets.
type imageRequest struct {
	definition *patch.Definition
}

type patchKey struct {
	version  string
	revision uint64
}

// Actions are the window operations the page needs: loading the catalog, importing
// a picture, and naming the unmodified image an installer restores bytes from.
type Actions struct {
	Load            func(done func(patch.Catalog, []patch.Evaluation, map[patch.DetectionKey][]int, error))
	ImportPNG       func(done func([]byte, error))
	ChooseReference func(done func(error))
	// ExportPatchData writes a definition's record data to a file the operator names,
	// and ImportPatchData reads one back.
	ExportPatchData func(name string, content []byte)
	ImportPatchData func(done func([]byte, error))
}

func New(state *editor.State, actions Actions) *Page {
	return &Page{
		state:   state,
		actions: actions,
	}
}

func (p *Page) Reset() {
	p.key = patchKey{}
	p.loading = false
	p.generation++
	p.catalog = patch.Catalog{}
	p.evals = nil
	p.err = nil
	p.selected = 0
	p.list = ui.ListState{}
	p.installs = nil
}

func (p *Page) currentKey() patchKey {
	session := p.state.Session
	if session == nil {
		return patchKey{}
	}
	return patchKey{
		session.Version(),
		session.Document.State().Revision,
	}
}

// refresh triggers a guarded reload when the version or document changed; at
// most one load is in flight and stale results are discarded.
func (p *Page) refresh() {
	if p.actions.Load == nil || p.state.Session == nil {
		return
	}
	key := p.currentKey()
	if key == p.key || p.loading {
		return
	}
	p.loading = true
	p.generation++
	want, generation := key, p.generation
	p.actions.Load(
		func(catalog patch.Catalog, evals []patch.Evaluation, index map[patch.DetectionKey][]int, err error) {
			p.loading = false
			if generation != p.generation || want != p.currentKey() {
				return
			}
			p.key = want
			p.catalog = catalog
			p.evals = evals
			p.index = index
			p.err = err
			if p.selected >= len(catalog.Definitions) {
				p.selected = 0
			}
		},
	)
}

// text resolves a language map for the current UI language.
func textOf(d *patch.Definition, values map[string]string) string {
	return patch.Text(i18n.Base(i18n.Locale()), values)
}

// infoText converts the literal newline escapes used in INFO/TAG values.
func infoText(d *patch.Definition, values map[string]string) string {
	text := textOf(d, values)
	text = strings.ReplaceAll(text, `\r\n`, "\n")
	return strings.ReplaceAll(text, `\n`, "\n")
}

var (
	statusLabel = map[patch.Status]func() string{
		patch.StatusInstalled: locales.PatchesStatusInstalled,
		patch.StatusConflict:  locales.PatchesStatusConflict,
		patch.StatusMissing:   locales.PatchesStatusMissing,
		patch.StatusReady:     locales.PatchesStatusReady,
		patch.StatusUnknown:   locales.PatchesStatusUnknown,
	}
	conditionLabel = []func() string{
		locales.PatchesConditionIf,
		locales.PatchesConditionIfnot,
		locales.PatchesConditionPatched,
		locales.PatchesConditionPatchedIfnot,
		locales.PatchesConditionConflict,
	}
)

func (p *Page) matches(d *patch.Definition) bool {
	query := strings.ToLower(strings.TrimSpace(p.query))
	if query == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		d.NameText(i18n.Base(i18n.Locale())),
		textOf(d, d.Info),
		d.Author,
		d.Tags,
		textOf(d, d.Hint),
		d.Path,
	}, "\t"))
	return strings.Contains(haystack, query)
}

func (p *Page) evaluation(index int) patch.Evaluation {
	if index < len(p.evals) {
		return p.evals[index]
	}
	return patch.Evaluation{
		Status: patch.StatusUnknown,
	}
}

func (p *Page) statusColor(c *ui.Context, status patch.Status) ui.Color {
	switch status {
	case patch.StatusInstalled:
		return c.Theme().Success
	case patch.StatusConflict, patch.StatusMissing:
		return c.Theme().Warning
	}
	return c.Theme().TextMuted
}

func (p *Page) View(c *ui.Context) {
	if p.state.Session == nil {
		return
	}
	p.refresh()
	p.sidebar.Render(c, 360, func() {
		ui.Column(c.Key("patch-browser")).
			Fill().
			MinHeight(0).
			Padding(12).
			Gap(8).
			Children(func() {
				components.TextDraft(
					p.state,
					ui.SearchField(c.Key("search"), &p.query).
						Label(locales.PatchesSearch()).
						Placeholder(locales.PatchesSearch()).
						Shrink(0).Disabled(p.state.Busy),
				)
				if p.loading {
					ui.Text(c.Key("patch-scan-status"), locales.PatchesLoading()).
						Role(ui.RoleStatus).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
				}
				p.navigation(c)
			})
	}, func() {
		if len(p.catalog.Definitions) == 0 {
			switch {
			case p.err != nil:
				ui.Text(c, components.ErrorText(p.err)).
					Padding(16).
					TextColor(c.Theme().Danger)
			case !p.loading:
				ui.Text(c, locales.PatchesEmpty(p.state.Session.Version())).
					Padding(16).TextColor(c.Theme().TextMuted)
			}
			return
		}
		p.detail(c)
	})
}

func (p *Page) navigation(c *ui.Context) {
	if len(p.catalog.Definitions) == 0 {
		return
	}
	var filtered []int
	for index, definition := range p.catalog.Definitions {
		if p.matches(definition) {
			filtered = append(filtered, index)
		}
	}
	p.list.Selected = &p.selected
	p.list.Key = func(index int) any {
		return filtered[index]
	}
	columns := []ui.TableColumn{{ID: "name", Title: locales.PatchCatalog()}}
	if p.sidebar.Width() >= 270 {
		columns = append(
			columns,
			ui.TableColumn{
				ID:    "status",
				Title: locales.PatchesStatus(),
				Width: 104,
			},
		)
	}
	ui.Table(
		c.Key("definitions"),
		&p.list,
		columns,
		len(filtered),
		func(row, column int) {
			index := filtered[row]
			if column == 0 {
				components.TableCell(
					c,
					p.catalog.Definitions[index].NameText(
						i18n.Base(i18n.Locale()),
					),
				)
			} else {
				components.TableCell(c, statusLabel[p.evaluation(index).Status]()).
					FontSize(components.FontCaption)
			}
		},
	).
		Grow(1).MinHeight(0).
		Label(locales.PatchCatalog()).
		Disabled(p.state.Busy)
}

func (p *Page) detail(c *ui.Context) {
	index, ok := p.selectedDefinition()
	if !ok {
		ui.Text(c, locales.PatchesNoSelection()).Padding(16).
			TextColor(c.Theme().TextMuted)
		return
	}
	definition := p.catalog.Definitions[index]
	evaluation := p.evaluation(index)
	ui.Scroll(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Text(c, definition.NameText(i18n.Base(i18n.Locale()))).
			FontSize(components.FontSectionTitle).
			Bold().Role(ui.RoleHeading).Level(1)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, statusLabel[evaluation.Status]()).
				TextColor(p.statusColor(c, evaluation.Status)).
				Bold()
			if evaluation.Detail != "" {
				ui.Text(c, evaluation.Detail).
					Font("monospace").
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
			}
		})
		ui.Grid(c).
			ColumnTracks(ui.FitContent(), ui.Fr(1)).
			GapX(12).
			GapY(6).
			Children(func() {
				fields := []struct {
					label string
					value string
				}{
					{locales.PatchesType(), definition.Type},
					{locales.PatchesAuthor(), definition.Author},
					{locales.PatchesTags(), definition.Tags},
				}
				for _, field := range fields {
					ui.Text(c, field.label).TextColor(c.Theme().TextMuted)
					ui.Text(c, field.value).Selectable()
				}
			})
		if info := infoText(definition, definition.Info); info != "" {
			ui.Text(c, info).Selectable()
		}
		if hint := infoText(definition, definition.Hint); hint != "" {
			ui.Text(c, hint).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).
				Selectable()
		}
		p.install(c, index, definition)
		p.uninstall(c, index, definition)
		p.conditions(c, definition)
		if evaluation.Status == patch.StatusMissing ||
			evaluation.Status == patch.StatusConflict {
			p.prerequisites(c, index, definition)
		}
		ui.Text(c, definition.Path).
			Font("monospace").
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted).
			Selectable()
	})
}

// install dispatches the definitions this build can write: ADDR value knobs,
// BIN/BINF payload installs and SWITCH presets.
func (p *Page) install(c *ui.Context, index int, definition *patch.Definition) {
	switch definition.Type {
	case "ADDR":
		p.installAddr(c, index, definition)
	case "BIN":
		if definition.Install != nil && len(definition.Install.Operations) > 0 {
			p.reference(c, definition)
			p.installBin(c, index, definition)
		}
	case "SWITCH":
		if definition.Install != nil && len(definition.Install.Options) > 0 {
			p.installSwitch(c, index, definition)
		}
	case "EA":
		if definition.Install != nil && definition.Install.Payload != "" {
			p.installEA(c, index, definition)
		}
	case "IMAGE":
		if definition.Install != nil && definition.Install.Image != nil {
			p.installImage(c, index, definition)
		}
	case "STRUCT":
		if definition.Install != nil && definition.Install.Struct != nil {
			p.installStruct(c, index, definition)
		}
	}
}

// reference offers the unmodified image a definition restores bytes from. Only
// definitions that name such an operation need one, and the choice is held by the
// session until it changes.
func (p *Page) reference(c *ui.Context, definition *patch.Definition) {
	restores := false
	for _, operation := range definition.Install.Operations {
		if strings.HasPrefix(operation.Key, "UNINSTALL") {
			restores = true
			break
		}
	}
	if !restores {
		return
	}
	_, supplied := p.state.Session.Reference()
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Button(c, locales.PatchesChooseReference()).
			Disabled(p.state.Busy || p.actions.ChooseReference == nil).
			OnClick(func() {
				if p.actions.ChooseReference == nil {
					return
				}
				p.actions.ChooseReference(func(err error) {
					if err != nil {
						p.state.SetErr(err)
					}
				})
			})
		if !supplied {
			ui.Text(c, locales.PatchesReferenceMissing()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
	})
}

// uninstall offers a revert for installs this session applied: the pinned
// uninstaller needs an unmodified ROM, and this build instead remembers the bytes
// it replaced.
func (p *Page) uninstall(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	records := editor.Records(definition)
	if len(records) == 0 {
		return
	}
	st := p.installState(index, "UNINSTALL")
	ui.Column(c.Key("uninstall")).Gap(6).Children(func() {
		ui.Text(c, locales.PatchesUninstall()).Bold()
		for position, record := range records {
			if position >= uninstallListLimit {
				ui.Text(c, locales.PatchesUninstallMore(
					strconv.Itoa(len(records)-uninstallListLimit),
				)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				break
			}
			current := record
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.PatchesUninstallRecord(
					strconv.Itoa(len(current.Moves)),
					strconv.Itoa(current.Size),
				)).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				ui.Button(c, locales.PatchesUninstallPreview()).
					Disabled(p.state.Busy).
					OnClick(func() {
						st.plan, st.err = editor.PlanUninstall(current)
					})
			})
		}
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesUninstallScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.plan = nil
				}
			})
		}
	})
}

// uninstallListLimit bounds how many remembered installs the page lists.
const uninstallListLimit = 4

func (p *Page) installState(index int, kind string) *installState {
	if p.installs == nil {
		p.installs = make(map[int]*installState)
	}
	st := p.installs[index]
	if st == nil || st.kind != kind {
		st = &installState{
			kind: kind,
		}
		p.installs[index] = st
	}
	return st
}

// installAddr edits one ADDR patch's value and applies it atomically.
func (p *Page) installAddr(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	if definition.Install == nil {
		return
	}
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "ADDR")
	if st.draft != nil && !st.draft.Current(editor) && !st.draft.Modified() &&
		st.input == formatInstallValue(st.draft) {
		st.draft, st.plan = nil, nil
	}
	if st.draft == nil && st.err == nil {
		st.draft, st.err = editor.NewAddrDraft(definition)
		if st.draft != nil {
			st.input = formatInstallValue(st.draft)
		}
	}
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		if st.err != nil && st.draft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		draft := st.draft
		current := draft.Current(editor)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			components.TextDraft(
				p.state,
				ui.TextInput(c, &st.input).
					Width(90).
					Height(26).
					Padding(3, 6).
					FontFeatures("tnum").TextAlign(ui.End).
					Label(locales.PatchesInstallValue()).
					Tooltip(locales.PatchesInstallValueHelp()).
					Disabled(p.state.Busy || !current).
					OnChange(func() {
						st.plan = nil
						value, err := input.ParseInteger(st.input)
						if err != nil {
							st.err = err
							return
						}
						st.err = draft.Set(value)
					}),
			)
			if draft.ValueType() != "" {
				ui.Text(c, draft.ValueType()).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
			}
			ui.Textf(c, "×%d B", draft.Size()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanAddrInstall(draft)
				})
		})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if !current && st.plan == nil {
			ui.Text(c, components.ErrorText(rom.ErrStale)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.draft, st.plan, st.input = nil, nil, ""
				}
			})
		}
	})
}

// installBin previews and applies the definition's BIN/BINF payload writes.
// Free-area payloads append to the ROM; fixed targets keep resource protection.
func (p *Page) installBin(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "BIN")
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		ui.Button(c, locales.PatchesPreviewInstall()).
			Disabled(p.state.Busy).
			OnClick(func() {
				st.plan, st.err = editor.PlanBinInstall(definition)
			})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallBinScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.plan = nil
				}
			})
		}
	})
}

// installEA assembles the definition's source and previews the writes it makes.
func (p *Page) installEA(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "EA")
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		ui.Button(c, locales.PatchesPreviewInstall()).
			Disabled(p.state.Busy).
			OnClick(func() {
				st.plan, st.err = editor.PlanEAInstall(definition)
			})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallEaScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.plan = nil
				}
			})
		}
	})
}

// installImage shows the picture a definition's slot holds and imports an
// operator's picture into it. The legacy page for these definitions is a picture
// editor, so there is nothing to install until a picture is chosen.
func (p *Page) installImage(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	spec := definition.Install.Image
	st := p.installState(index, "IMAGE")
	if st.picture == nil {
		if picture, err := editor.CurrentImage(definition); err == nil {
			st.picture = ui.NewBitmap(picture)
		} else if st.err == nil {
			st.err = err
		}
	}
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstallPicture()).Bold()
		ui.Textf(c, "%d×%d · %s", spec.Width, spec.Height,
			locales.PatchesInstallPalettes(strconv.Itoa(spec.Palettes))).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		ui.Row(c).Wrap().Gap(12).AlignItems(ui.Start).Children(func() {
			if shown := st.imported; shown != nil {
				ui.Image(c, shown).
					Size(float32(spec.Width)*2, float32(spec.Height)*2).
					Label(locales.ImportedImage())
			} else if st.picture != nil {
				ui.Image(c, st.picture).
					Size(float32(spec.Width)*2, float32(spec.Height)*2).
					Label(locales.PatchesInstallPicture())
			}
			ui.Column(c).Gap(6).Grow(1).Children(func() {
				ui.Button(c, locales.PatchesImportPicture()).
					Disabled(p.state.Busy || p.actions.ImportPNG == nil).
					OnClick(func() {
						p.importPicture(editor, definition, st)
					})
				if st.err != nil {
					ui.Text(c, components.ErrorText(st.err)).
						FontSize(components.FontCaption).
						TextColor(c.Theme().Danger).
						Selectable()
				}
			})
		})
		if st.plan != nil {
			p.installPlan(
				c,
				st.plan,
				locales.PatchesInstallImageScope(),
				func() {
					st.err = p.commitInstall(st.plan)
					if st.err == nil {
						st.plan, st.imported, st.picture = nil, nil, nil
					}
				},
			)
		}
	})
}

// importPicture asks the window for a picture and freezes the plan that writes
// it. The result is applied only to the definition and session it started on.
func (p *Page) importPicture(
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
) {
	if p.state.Busy || p.actions.ImportPNG == nil || p.state.Session == nil {
		return
	}
	session := p.state.Session
	request := &imageRequest{
		definition: definition,
	}
	st.request = request
	p.actions.ImportPNG(func(content []byte, err error) {
		if st.request != request || p.state.Session != session ||
			p.state.Session.PatchInstall != editor {
			return
		}
		st.request = nil
		if err != nil {
			st.err = err
			return
		}
		if len(content) == 0 {
			return
		}
		plan, err := editor.PlanImageInstall(definition, content)
		if err != nil {
			st.plan, st.imported, st.err = nil, nil, err
			return
		}
		st.err, st.plan = nil, plan
		if picture := plan.Picture(); picture != nil {
			st.imported = ui.NewBitmap(picture)
			st.imported.Pixelated()
		}
	})
}

// installStruct edits one record of a STRUCT definition's table. The legacy page
// lists the records and shows their fields; this one opens a record by index and
// edits its fields, writing the changed bytes as one undoable edit.
func (p *Page) installStruct(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "STRUCT")
	table := st.structTable(editor, definition)
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstallStruct()).Bold()
		if st.err != nil && st.structDraft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
			return
		}
		if table == nil || st.structDraft == nil {
			ui.Text(c, components.ErrorText(rom.ErrStale)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		draft := st.structDraft
		definitionDefinition := definition
		current := draft.Current(editor)
		p.structList(c, editor, definition, st, table)
		p.structExpand(c, editor, definition, st, table)
		p.structData(c, editor, definition, st)
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &st.record).
				Width(70).
				Height(26).
				Padding(3, 6).
				FontFeatures("tnum").TextAlign(ui.End).
				Label(locales.PatchesInstallRecord()).
				Tooltip(locales.PatchesInstallRecordHelp()).
				Disabled(p.state.Busy || !current)
			ui.Button(c, locales.PatchesInstallRecordOpen()).
				Disabled(p.state.Busy || !current).
				OnClick(func() {
					record, err := input.ParseInteger(st.record)
					if err != nil {
						st.err = err
						return
					}
					st.openRecord(editor, definition, int(record))
				})
			ui.Textf(c, "%s 0x%08X · %d×%d B",
				locales.PatchesInstallTable(),
				draft.Address(),
				table.Count,
				table.Size,
			).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		})
		fields := draft.Fields()
		values := draft.Values()
		// Field values that name a record or a text show that name beside them.
		references := links{
			session: p.state.Session,
		}
		for position, field := range fields {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, structFieldLabel(field, position)).
					Width(180).
					FontSize(components.FontCaption)
				if options := p.comboOptions(definitionDefinition,
					field.Kind); len(options) > 0 {
					p.structCombo(c, st, draft, position, options, current)
					ui.Textf(c, "%d B", field.Width).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
					return
				}
				ui.TextInput(c, &st.inputs[position]).
					Width(90).
					Height(26).
					Padding(3, 6).
					FontFeatures("tnum").TextAlign(ui.End).
					Label(structFieldLabel(field, position)).
					Disabled(p.state.Busy || !current).
					OnChange(func() {
						st.plan = nil
						value, err := input.ParseInteger(st.inputs[position])
						if err != nil {
							st.err = err
							return
						}
						// The draft refuses a value wider than the field.
						converted := uint32(
							value,
						) // #nosec G115 -- width checked by Set.
						if err = draft.Set(position, converted); err != nil {
							st.err = err
							return
						}
						st.err = nil
					})
				ui.Textf(c, "%d B", field.Width).
					FontSize(components.FontCaption).
					TextColor(c.Theme().TextMuted)
				if name, ok := references.Label(field.Kind,
					values[position]); ok && name != "" {
					ui.Text(c, name).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted).
						Selectable()
				}
				if thumb := st.thumbnail(references, field.Kind,
					values[position]); thumb != nil {
					ui.Image(c, thumb).
						Size(24, 24).
						Label(structFieldLabel(field, position))
				}
			})
			_ = values
		}
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger).
				Selectable()
		}
		ui.Row(c).Wrap().Gap(8).Children(func() {
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanStructWrite(draft)
				})
		})
		if st.plan != nil {
			p.installPlan(
				c,
				st.plan,
				locales.PatchesInstallStructScope(),
				func() {
					st.err = p.commitInstall(st.plan)
					if st.err == nil {
						record := st.record
						st.reset()
						st.openRecord(editor, definition, atoiOrZero(record))
					}
				},
			)
		}
	})
}

// structRecordPage is how many records the list shows at a time.
const structRecordPage = 16

// structList shows the records around the one being edited. The legacy page keeps
// a scrolling list named through LISTNAME; this one pages through indices and names
// each record by the value of its first field.
func (p *Page) structList(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
	table *patch.StructTable,
) {
	snapshot := p.state.Session.Document.Snapshot().Data
	from := min(st.page, table.Count-1)
	to := min(from+structRecordPage, table.Count)
	ui.Text(c, locales.PatchesInstallRecords(strconv.Itoa(from),
		strconv.Itoa(to), strconv.Itoa(table.Count))).
		FontSize(components.FontCaption).
		TextColor(c.Theme().TextMuted)
	ui.Row(c).Wrap().Gap(4).Children(func() {
		for index := from; index < to; index++ {
			record := index
			name := fmt.Sprintf("#%d %s", index,
				p.structRecordName(snapshot, definition, table, index))
			if record == st.structDraft.Index() {
				ui.PrimaryButton(c, name).
					Disabled(p.state.Busy).
					OnClick(func() {
						st.record = strconv.Itoa(record)
						st.openRecord(editor, definition, record)
					})
				continue
			}
			ui.Button(c, name).Disabled(p.state.Busy).OnClick(func() {
				st.record = strconv.Itoa(record)
				st.openRecord(editor, definition, record)
			})
		}
		if to < table.Count {
			ui.Button(c, locales.PatchesInstallRecordsMore()).
				Disabled(p.state.Busy).
				OnClick(func() {
					st.page = to
				})
		}
	})
}

// structData exchanges a definition's records as the data file the patch maker ships:
// exporting writes them out, importing writes them back as one undoable edit.
func (p *Page) structData(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
) {
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Button(c, locales.PatchesExportRecords()).
			Disabled(p.state.Busy || p.actions.ExportPatchData == nil).
			OnClick(func() {
				content, err := editor.ExportStruct(definition)
				if err != nil {
					st.err = err
					return
				}
				p.actions.ExportPatchData(
					patch.StructDataName(definition),
					content,
				)
			})
		ui.Button(c, locales.PatchesImportRecords()).
			Disabled(p.state.Busy || p.actions.ImportPatchData == nil).
			OnClick(func() {
				if p.actions.ImportPatchData == nil {
					return
				}
				p.actions.ImportPatchData(func(content []byte, err error) {
					if err != nil {
						st.err = err
						return
					}
					if len(content) == 0 {
						return
					}
					st.plan, st.err = editor.PlanStructImport(
						definition,
						content,
					)
				})
			})
	})
}

// structExpand grows the table past the end of the image and repoints its slot,
// which is what the pinned page's list expansion does. A table given by address
// cannot move, so it cannot grow.
func (p *Page) structExpand(
	c *ui.Context,
	editor *patch.Editor,
	definition *patch.Definition,
	st *installState,
	table *patch.StructTable,
) {
	spec := definition.Install.Struct
	if spec.Pointer == "" {
		return
	}
	if st.expand == "" {
		st.expand = strconv.Itoa(table.Count)
	}
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &st.expand).
			Width(70).
			Height(26).
			Padding(3, 6).
			FontFeatures("tnum").TextAlign(ui.End).
			Label(locales.PatchesInstallExpand()).
			Tooltip(locales.PatchesInstallExpandHelp()).
			Disabled(p.state.Busy)
		ui.Button(c, locales.PatchesInstallExpandRun()).
			Disabled(p.state.Busy).
			OnClick(func() {
				count, err := input.ParseInteger(st.expand)
				if err != nil {
					st.err = err
					return
				}
				st.plan, st.err = editor.PlanStructExpand(
					definition,
					int(count),
				)
			})
	})
}

// structRecordName names a record the way the definition asks: the field LISTNAME
// names, shown as text when it names a text ID, otherwise by the value of the record's
// widest field.
func (p *Page) structRecordName(
	image []byte,
	definition *patch.Definition,
	table *patch.StructTable,
	index int,
) string {
	if field, ok := table.ListField(definition.Install.Struct.ListName); ok {
		if value, found := table.ListValue(image, index, field); found {
			if strings.EqualFold(field.Kind, "TEXT") {
				// A text ID is sixteen bits; a wider value is not one.
				text, err := p.state.Session.Texts.Value(uint16(value & 0xFFFF))
				if err == nil && text.Plain != "" {
					return text.Plain
				}
			}
			return fmt.Sprintf("%0*X", field.Width*2, value)
		}
	}
	return widestFieldName(image, table, index)
}

// widestFieldName names a record by its widest field.
func widestFieldName(
	image []byte,
	table *patch.StructTable,
	index int,
) string {
	values, err := table.Values(image, index)
	if err != nil || len(values) == 0 {
		return "?"
	}
	widest := 0
	for position, field := range table.Fields {
		if field.Width > table.Fields[widest].Width {
			widest = position
		}
	}
	return fmt.Sprintf("%0*X", table.Fields[widest].Width*2, values[widest])
}

// comboOptions reads the resource a field's kind names, if it names one.
func (p *Page) comboOptions(
	definition *patch.Definition,
	kind string,
) []patch.ComboOption {
	if !strings.HasPrefix(strings.TrimSpace(kind), "$COMBO") {
		return nil
	}
	catalog := patch.Catalog{
		FS: patch.Bundled(),
	}
	options, err := catalog.ComboOptions(definition, kind)
	if err != nil {
		return nil
	}
	return options
}

// structCombo shows a field whose kind names a resource as a choice among its
// entries, which is what the pinned page's COMBO control does. The field's input holds
// the chosen label, and the value follows from the resource.
func (p *Page) structCombo(
	c *ui.Context,
	st *installState,
	draft *patch.StructDraft,
	position int,
	options []patch.ComboOption,
	current bool,
) {
	labels := make([]string, 0, len(options))
	byLabel := make(map[string]uint32, len(options))
	value := draft.Values()[position]
	for _, option := range options {
		labels = append(labels, option.Label)
		byLabel[option.Label] = option.Value
		if option.Value == value {
			st.inputs[position] = option.Label
		}
	}
	ui.Select(c, &st.inputs[position], labels).
		Width(220).
		Label(structFieldLabel(draft.Fields()[position], position)).
		Disabled(p.state.Busy || !current).
		OnChange(func() {
			chosen, ok := byLabel[st.inputs[position]]
			if !ok {
				return
			}
			st.plan = nil
			if err := draft.Set(position, chosen); err != nil {
				st.err = err
				return
			}
			st.err = nil
		})
}

// thumbnail returns the picture a field names, decoding it once per value. The
// section renders every frame, so a picture that is already known is reused.
func (st *installState) thumbnail(
	references links,
	kind string,
	value uint32,
) *ui.Bitmap {
	key := strings.ToUpper(
		strings.TrimSpace(kind),
	) + ":" + strconv.FormatUint(
		uint64(value),
		16,
	)
	if thumb, seen := st.thumbs[key]; seen {
		return thumb
	}
	thumb := references.Thumbnail(kind, value)
	if st.thumbs == nil {
		st.thumbs = make(map[string]*ui.Bitmap)
	}
	st.thumbs[key] = thumb
	return thumb
}

// structTable resolves the definition's table once per draft, so the section can
// report the geometry before a record is opened.
func (st *installState) structTable(
	editor *patch.Editor,
	definition *patch.Definition,
) *patch.StructTable {
	if st.structDraft == nil {
		if st.record == "" {
			st.record = "0"
		}
		st.openRecord(editor, definition, atoiOrZero(st.record))
	}
	if st.structDraft == nil {
		return nil
	}
	return st.structDraft.Table()
}

// openRecord replaces the draft with the record at the given index.
func (st *installState) openRecord(
	editor *patch.Editor,
	definition *patch.Definition,
	index int,
) {
	draft, err := editor.NewStructDraft(definition, index)
	if err != nil {
		st.structDraft, st.plan, st.err = nil, nil, err
		return
	}
	st.structDraft, st.plan, st.err = draft, nil, nil
	st.inputs = make([]string, len(draft.Values()))
	for position, value := range draft.Values() {
		st.inputs[position] = fmt.Sprintf("%X", value)
	}
}

// reset clears the section's draft state.
func (st *installState) reset() {
	st.structDraft, st.plan, st.err, st.inputs = nil, nil, nil, nil
}

// structFieldLabel names a field: the operator's language first, the definition's
// own name second, and the type and offset when the definition carries neither.
func structFieldLabel(field patch.StructField, position int) string {
	locale := i18n.Locale()
	for _, candidate := range []string{
		locale,
		"en",
		"ja",
		"zh",
	} {
		if label := field.Labels[candidate]; label != "" {
			return label
		}
	}
	if strings.HasPrefix(locale, "zh") {
		if label := field.Labels["zh"]; label != "" {
			return label
		}
	}
	return fmt.Sprintf("%s%d", field.Type, field.Offset)
}

// atoiOrZero parses an input value, falling back to the first record.
func atoiOrZero(text string) int {
	value, err := input.ParseInteger(text)
	if err != nil {
		return 0
	}
	return int(value)
}

// installSwitch picks one SWITCH preset and previews its fixed writes.
func (p *Page) installSwitch(
	c *ui.Context,
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	st := p.installState(index, "SWITCH")
	if st.switchDraft != nil && !st.switchDraft.Current(editor) &&
		!st.switchDraft.Modified() {
		st.switchDraft, st.plan, st.preset = nil, nil, ""
	}
	if st.switchDraft == nil && st.err == nil {
		st.switchDraft, st.err = editor.NewSwitchDraft(definition)
		if st.switchDraft != nil {
			options := st.switchDraft.Options()
			captions := switchCaptions(options, i18n.Base(i18n.Locale()))
			st.preset = captions[st.switchDraft.Selected()]
		}
	}
	ui.Column(c.Key("install")).Gap(8).Children(func() {
		ui.Text(c, locales.PatchesInstall()).Bold()
		if st.err != nil && st.switchDraft == nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
			return
		}
		draft := st.switchDraft
		current := draft.Current(editor)
		options := draft.Options()
		captions := switchCaptions(options, i18n.Base(i18n.Locale()))
		// The selection is bound as a caption, so a language change or a rebuilt
		// draft has to resolve it again instead of keeping the old text.
		if !slices.Contains(captions, st.preset) {
			st.preset = captions[draft.Selected()]
		}
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Select(c.Key("preset"), &st.preset, captions).
				Width(230).
				Label(locales.PatchesInstallPreset()).
				Tooltip(locales.PatchesInstallPresetHelp()).
				Disabled(p.state.Busy || !current).
				OnChange(func() {
					st.plan = nil
					st.err = draft.Set(slices.Index(captions, st.preset))
				})
			ui.Button(c, locales.PatchesPreviewInstall()).
				Disabled(p.state.Busy || !current || !draft.Modified()).
				OnClick(func() {
					st.plan, st.err = editor.PlanSwitchInstall(draft)
				})
		})
		if st.err != nil {
			ui.Text(c, components.ErrorText(st.err)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if !current && st.plan == nil {
			ui.Text(c, components.ErrorText(rom.ErrStale)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
		}
		if st.plan != nil {
			p.installPlan(c, st.plan, locales.PatchesInstallScope(), func() {
				st.err = p.commitInstall(st.plan)
				if st.err == nil {
					st.switchDraft, st.plan, st.preset = nil, nil, ""
				}
			})
		}
	})
}

// switchCaptions resolves each preset's label, disambiguating identical labels
// by their keyword so a selection maps back to one preset.
func switchCaptions(options []patch.Option, lang string) []string {
	counts := make(map[string]int, len(options))
	for _, option := range options {
		counts[option.LabelText(lang)]++
	}
	captions := make([]string, len(options))
	for index, option := range options {
		caption := option.LabelText(lang)
		if counts[caption] > 1 {
			caption += " (" + option.Keyword + ")"
		}
		captions[index] = caption
	}
	return captions
}

// installPlan renders one frozen preview and applies it as one document edit.
func (p *Page) installPlan(
	c *ui.Context,
	plan *patch.InstallPlan,
	scope string,
	apply func(),
) {
	current := plan.Current(p.state.Session.PatchInstall)
	if !current {
		ui.Text(c, components.ErrorText(rom.ErrStale)).
			FontSize(components.FontCaption).
			TextColor(c.Theme().Danger)
	}
	ui.Column(c.Key("moves")).Gap(4).Children(func() {
		shown := plan.Moves()
		for _, move := range shown {
			ui.Text(c, installMoveText(move)).
				Font("monospace").
				FontSize(components.FontCaption).
				Selectable()
		}
		if total := plan.MoveCount(); total > len(shown) {
			ui.Text(c, locales.PatchesInstallMovesTruncated(
				strconv.Itoa(len(shown)),
				strconv.Itoa(total),
			)).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted)
		}
		conflicts := plan.Conflicts()
		if len(conflicts) > 0 {
			ui.Text(c, locales.PatchesInstallConflicts()).
				FontSize(components.FontCaption).
				TextColor(c.Theme().Danger)
			for _, conflict := range conflicts {
				ui.Text(c, installConflictText(conflict)).
					Font("monospace").
					FontSize(components.FontCaption).
					Selectable()
			}
		}
		ui.Text(c, scope).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		label := locales.PatchesApplyInstall()
		if len(conflicts) > 0 {
			label = locales.PatchesInstallAuthorize()
		}
		ui.Button(c, label).
			Disabled(p.state.Busy || !current).
			OnClick(apply)
	})
}

// commitInstall applies a frozen plan. The user accepted the confirmed resources
// the preview listed, so a plan with conflicts uses the authorized path.
func (p *Page) commitInstall(plan *patch.InstallPlan) error {
	editor := p.state.Session.PatchInstall
	if p.state.Busy || !plan.Current(editor) {
		return rom.ErrStale
	}
	apply := editor.ApplyInstall
	if len(plan.Conflicts()) > 0 {
		apply = editor.ApplyAuthorizedInstall
	}
	return p.state.Edit(func() error {
		return apply(plan)
	})
}

// installConflictText names one write that replaces confirmed data.
func installConflictText(conflict patch.Conflict) string {
	resource := conflict.Resource
	if resource == "" {
		resource = locales.PatchesInstallConfirmedData()
	}
	return locales.PatchesInstallConflict(
		strconv.Itoa(conflict.Operation),
		resource,
		fmt.Sprintf("0x%08X", conflict.Range.Start),
		strconv.Itoa(conflict.Range.End-conflict.Range.Start),
	)
}

// installMoveText keeps large payloads readable in the preview: short writes
// show the byte diff, longer and appended payloads show only size and target.
func installMoveText(move patch.InstallMove) string {
	switch {
	case move.Appended:
		return fmt.Sprintf(
			"0x%08X: %s %d B",
			move.Address,
			locales.PatchesInstallAppend(),
			move.Size,
		)
	case move.Size > 8:
		return fmt.Sprintf(
			"0x%08X: %s %d B",
			move.Address,
			locales.PatchesInstallOverwrite(),
			move.Size,
		)
	default:
		return fmt.Sprintf(
			"0x%08X: % X → % X",
			move.Address,
			move.Before,
			move.After,
		)
	}
}

func formatInstallValue(draft *patch.AddrDraft) string {
	if draft.Hex() {
		return fmt.Sprintf("0x%0*X", draft.Size()*2, draft.Value())
	}
	return strconv.FormatInt(draft.Value(), 10)
}

func (p *Page) conditions(c *ui.Context, definition *patch.Definition) {
	if len(definition.Conditions) == 0 {
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, locales.PatchesConditions()).Bold()
		data := p.state.Session.Document.Snapshot().Data
		for _, result := range p.catalog.EvaluateConditions(data, definition) {
			condition := result.Condition
			label := conditionLabel[condition.Kind]()
			ui.Row(c.Key(condition.Key)).Wrap().Gap(8).AlignItems(ui.Center).
				Children(func() {
					ui.Text(c, label).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
					ui.Textf(c, "%s = % X", condition.Address, condition.Bytes).
						Font("monospace").
						FontSize(components.FontCaption).
						Selectable()
					switch {
					case result.Err != nil:
						ui.Text(c, components.ErrorText(result.Err)).
							FontSize(components.FontCaption).
							TextColor(c.Theme().Danger)
					case result.Matched:
						ui.Text(c, locales.PatchesConditionMatch()).
							FontSize(components.FontCaption).
							TextColor(c.Theme().Success)
					default:
						ui.Text(c, locales.PatchesConditionMiss()).
							FontSize(components.FontCaption).
							TextColor(c.Theme().TextMuted)
					}
				})
		}
	})
}

// prerequisites lists the definitions whose install detection resolves to a
// failing prerequisite's address and bytes; selecting one opens its details.
func (p *Page) prerequisites(
	c *ui.Context,
	self int,
	definition *patch.Definition,
) {
	if comment := infoText(definition, definition.IfComment); comment != "" {
		ui.Text(c, comment).Selectable()
	}
	data := p.state.Session.Document.Snapshot().Data
	seen := make(map[int]bool)
	var candidates []int
	uncovered := false
	for _, result := range p.catalog.EvaluateConditions(data, definition) {
		if result.Matched || result.Err != nil {
			continue
		}
		switch result.Condition.Kind {
		case patch.ConditionIf,
			patch.ConditionIfNot,
			patch.ConditionPatchedIfNot:
		default:
			continue
		}
		key := patch.DetectionKey{
			Address: result.Resolved,
			Bytes:   string(result.Condition.Bytes),
		}
		hits := p.index[key]
		if len(hits) == 0 {
			uncovered = true
		}
		for _, candidate := range hits {
			if candidate == self || seen[candidate] {
				continue
			}
			seen[candidate] = true
			candidates = append(candidates, candidate)
		}
	}
	if len(candidates) == 0 && !uncovered {
		return
	}
	if len(candidates) > 0 {
		ui.Column(c.Key("candidates")).Gap(4).Children(func() {
			ui.Text(c, locales.PatchesPrerequisites()).Bold()
			for _, candidate := range candidates {
				other := p.catalog.Definitions[candidate]
				evaluation := p.evaluation(candidate)
				ui.Row(c.Key(candidate)).Children(func() {
					components.ReferenceLink(
						c,
						other.NameText(
							i18n.Base(i18n.Locale()),
						)+" — "+statusLabel[evaluation.Status](),
						p.state.Busy,
						func() {
							p.openDefinition(candidate)
						},
					)
				})
			}
		})
	}
	// A failing prerequisite without a detection candidate falls back to the
	// same-directory family, where the legacy tree keeps the related installer,
	// editor and variants.
	if uncovered {
		p.relatedDefinitions(c, self, definition)
	}
}

// relatedDefinitions lists other definitions in the same patch directory,
// shown only when no detection candidate names the missing prerequisite; the
// legacy tree keeps a patch's installer, editor and variants together.
func (p *Page) relatedDefinitions(
	c *ui.Context,
	self int,
	definition *patch.Definition,
) {
	var siblings []int
	for i, other := range p.catalog.Definitions {
		if i != self && other.Dir == definition.Dir {
			siblings = append(siblings, i)
		}
	}
	if len(siblings) == 0 {
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, locales.PatchesRelated()).Bold()
		for _, sibling := range siblings {
			other := p.catalog.Definitions[sibling]
			evaluation := p.evaluation(sibling)
			ui.Row(c.Key(sibling)).Children(func() {
				components.ReferenceLink(
					c,
					other.NameText(
						i18n.Base(i18n.Locale()),
					)+" — "+statusLabel[evaluation.Status](),
					p.state.Busy,
					func() {
						p.openDefinition(sibling)
					},
				)
			})
		}
	})
}

// openDefinition selects a catalog definition, clearing the search filter.
func (p *Page) openDefinition(index int) {
	p.query = ""
	p.selected = index
	p.list.ScrollTo(index, ui.Center)
}

// selectedDefinition maps the filtered selection back to the catalog.
func (p *Page) selectedDefinition() (int, bool) {
	selected := -1
	for index, definition := range p.catalog.Definitions {
		if !p.matches(definition) {
			continue
		}
		selected++
		if selected == p.selected {
			return index, true
		}
	}
	return 0, false
}
