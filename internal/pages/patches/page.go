// Package patches owns the read-only patch catalog browsing and status page.
package patches

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// Page browses the bundled patch catalog of the session's game version and
// evaluates install status against the current document. Loading runs through
// the owning window's actions; the page keeps the last loaded version and
// document revision as its staleness key.
type Page struct {
	state   *editor.State
	actions Actions

	key          patchKey
	loading      bool
	generation   int
	catalog      patch.Catalog
	evals        []patch.Evaluation
	index        map[patch.DetectionKey][]int
	err          error
	query        string
	statusFilter int
	filterLabel  string
	selected     int
	list         ui.ListState
	sidebar      components.Sidebar
	installs     map[installKey]*installState
	detailsFor   int
	detailsOpen  bool
}

type installKey struct {
	index int
	kind  string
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
	p.statusFilter = 0
	p.filterLabel = ""
	p.detailsFor = -1
	p.detailsOpen = false
	p.list = ui.ListState{}
	p.installs = nil
}

// NavState reports the selected patch definition for workspace breadcrumbs and
// Back/Forward history.
func (p *Page) NavState() components.NavState {
	if p.selected < 0 || p.selected >= len(p.catalog.Definitions) {
		return components.NavState{}
	}
	def := p.catalog.Definitions[p.selected]
	idx := p.selected
	lang := i18n.Base(i18n.Locale())
	title := def.NameText(lang)
	if title == "" {
		title = def.Path
	}
	return components.NavState{
		Key: "patch/" + def.Path,
		Crumbs: []components.NavCrumb{
			{
				Label: title,
			},
		},
		Restore: func() {
			if idx >= 0 && idx < len(p.catalog.Definitions) {
				p.query = ""
				p.statusFilter = 0
				p.selected = idx
				p.list.ScrollTo(idx, ui.Center)
			}
		},
	}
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

func (p *Page) matches(index int, d *patch.Definition) bool {
	if p.statusFilter != 0 {
		status := p.evaluation(index).Status
		switch p.statusFilter {
		case 1:
			if status != patch.StatusInstalled {
				return false
			}
		case 2:
			if status != patch.StatusReady {
				return false
			}
		case 3:
			if status != patch.StatusMissing && status != patch.StatusConflict {
				return false
			}
		}
	}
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
	p.sidebar.Render(c, p.state, components.SidebarWide, func() {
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
				filterOptions := []string{
					locales.PatchesFilterAll(),
					locales.PatchesFilterInstalled(),
					locales.PatchesFilterReady(),
					locales.PatchesFilterAttention(),
				}
				if p.statusFilter < 0 || p.statusFilter >= len(filterOptions) {
					p.statusFilter = 0
				}
				p.filterLabel = filterOptions[p.statusFilter]
				ui.Select(c.Key("status-filter"), &p.filterLabel, filterOptions).
					Label(locales.PatchesStatus()).
					Disabled(p.state.Busy).
					Shrink(0).
					OnChange(func() {
						for i, opt := range filterOptions {
							if opt == p.filterLabel {
								p.statusFilter = i
								p.selected = 0
								p.list = ui.ListState{}
								break
							}
						}
					})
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
				components.EmptyPane(
					c,
					locales.PatchesEmpty(p.state.Session.Version()),
				)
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
		if p.matches(index, definition) {
			filtered = append(filtered, index)
		}
	}
	if len(filtered) == 0 {
		ui.Text(c, locales.NoResults()).
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted)
		components.RecordCount(c, 0)
		return
	}
	p.list.Selected = &p.selected
	p.list.Key = func(index int) any {
		return filtered[index]
	}
	columns := []ui.TableColumn{
		{
			ID:    "name",
			Title: locales.PatchCatalog(),
		},
	}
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
				status := p.evaluation(index).Status
				cell := components.TableCell(c, statusLabel[status]()).
					FontSize(components.FontCaption)
				if row != p.selected {
					cell.TextColor(p.statusColor(c, status))
				}
			}
		},
	).
		Grow(1).MinHeight(0).
		Label(locales.PatchCatalog()).
		Disabled(p.state.Busy)
	components.RecordCount(c, len(filtered))
}

func patchTypeLabel(kind string) string {
	switch kind {
	case "ADDR":
		return locales.PatchesTypeAddr()
	case "BIN":
		return locales.PatchesTypeBin()
	case "SWITCH":
		return locales.PatchesTypeSwitch()
	case "EA":
		return locales.PatchesTypeEa()
	case "IMAGE":
		return locales.PatchesTypeImage()
	case "STRUCT":
		return locales.PatchesTypeStruct()
	default:
		return kind
	}
}

func (p *Page) detail(c *ui.Context) {
	index, ok := p.selectedDefinition()
	if !ok {
		components.EmptyPane(c, locales.PatchesNoSelection())
		return
	}
	definition := p.catalog.Definitions[index]
	evaluation := p.evaluation(index)
	t := c.Theme()
	available := components.ContentWidth(c, p.state, p.sidebar.Width(), 32)
	ui.Scroll(c.Key(index)).Fill().Padding(16).Children(func() {
		components.FormMeasure(c, available, 0).Gap(14).Children(func() {
			components.PageHeader(c.Key("patch-header"), components.PageHeaderOptions{
				Title:        definition.NameText(i18n.Base(i18n.Locale())),
				Status:       statusLabel[evaluation.Status](),
				StatusAccent: p.statusColor(c, evaluation.Status),
				Help:         infoText(definition, definition.Hint),
			})
			if evaluation.Detail != "" {
				ui.Text(c, evaluation.Detail).
					Font("monospace").
					FontSize(components.FontCaption).
					TextColor(t.TextMuted)
			}
			ui.Grid(c).
				ColumnTracks(ui.FitContent(), ui.Fr(1)).
				GapX(12).
				GapY(6).
				Children(func() {
					fields := []struct {
						label string
						value string
					}{
						{locales.PatchesType(), patchTypeLabel(definition.Type)},
						{locales.PatchesAuthor(), definition.Author},
						{locales.PatchesTags(), definition.Tags},
					}
					for _, field := range fields {
						if strings.TrimSpace(field.value) == "" {
							continue
						}
						ui.Text(c, field.label).
							FontSize(components.FontCaption).
							TextColor(t.TextMuted)
						ui.Text(c, field.value).Selectable()
					}
				})
			if info := infoText(definition, definition.Info); info != "" {
				ui.Text(c, info).Selectable()
			}
			p.install(c, index, definition)
			p.uninstall(c, index, definition)
			if evaluation.Status == patch.StatusMissing ||
				evaluation.Status == patch.StatusConflict {
				p.prerequisites(c, index, definition)
			}
			needsAttention := evaluation.Status == patch.StatusMissing ||
				evaluation.Status == patch.StatusConflict
			if p.detailsFor != index {
				p.detailsFor = index
				p.detailsOpen = needsAttention
			}
			ui.Collapsible(
				c.Key("technical-details"),
				locales.PatchesTechnicalDetails(),
				&p.detailsOpen,
				func() {
					ui.Column(c).Gap(8).Padding(6, 0, 0, 0).Children(func() {
						p.conditions(c, definition)
						ui.Text(c, definition.Path).
							Font("monospace").
							FontSize(components.FontCaption).
							TextColor(t.TextMuted).
							Selectable()
					})
				},
			)
		})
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
			}, func() {
				st.plan = nil
			})
		}
	})
}

// uninstallListLimit bounds how many remembered installs the page lists.
const uninstallListLimit = 4

func (p *Page) installState(index int, kind string) *installState {
	if p.installs == nil {
		p.installs = make(map[installKey]*installState)
	}
	key := installKey{
		index: index,
		kind:  kind,
	}
	st := p.installs[key]
	if st == nil {
		st = &installState{
			kind: kind,
		}
		p.installs[key] = st
	}
	return st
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

// openDefinition selects a catalog definition, clearing the search and status filters.
func (p *Page) openDefinition(index int) {
	p.query = ""
	p.statusFilter = 0
	p.selected = index
	p.list.ScrollTo(index, ui.Center)
}

// selectedDefinition maps the filtered selection back to the catalog.
func (p *Page) selectedDefinition() (int, bool) {
	selected := -1
	for index, definition := range p.catalog.Definitions {
		if !p.matches(index, definition) {
			continue
		}
		selected++
		if selected == p.selected {
			return index, true
		}
	}
	return 0, false
}
