// Package patches owns the read-only patch catalog browsing and status page.
package patches

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/components/binding"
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

	key           patchKey
	loading       bool
	generation    int
	catalog       patch.Catalog
	evals         []patch.Evaluation
	index         map[patch.DetectionKey][]int
	err           error
	query         string
	statusFilters []string
	selected      int
	list          binding.Cursor
	sort          ui.SortOrder
	tableLayout   ui.TableLayout
	sidebar       components.Sidebar
	installs      map[installKey]*installState
	detailsFor    int
	detailsOpen   bool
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
	p.index = nil
	p.evals = nil
	p.err = nil
	p.selected = 0
	p.statusFilters = nil
	p.detailsFor = -1
	p.detailsOpen = false
	p.list = binding.Cursor{}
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
				p.statusFilters = nil
				p.selected = idx
				p.list.ScrollTo(idx, style.Center)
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
			if generation != p.generation {
				return
			}
			p.loading = false
			if want != p.currentKey() {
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
	if len(p.statusFilters) > 0 {
		status := p.evaluation(index).Status
		matched := false
		for _, selected := range p.statusFilters {
			switch selected {
			case locales.PatchesFilterInstalled():
				matched = matched || status == patch.StatusInstalled
			case locales.PatchesFilterReady():
				matched = matched || status == patch.StatusReady
			case locales.PatchesFilterAttention():
				matched = matched || status == patch.StatusMissing || status == patch.StatusConflict
			}
		}
		if !matched {
			return false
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

func (p *Page) statusColor(status patch.Status) style.Color {
	switch status {
	case patch.StatusInstalled:
		return style.Palette.Success
	case patch.StatusConflict, patch.StatusMissing:
		return style.Palette.Warning
	}
	return style.Palette.TextMuted
}

func (p *Page) View() {
	if p.state.Session == nil {
		return
	}
	p.refresh()
	p.sidebar.Render(p.state, components.SidebarWide, func() {
		ui.Column().Key("patch-browser").
			Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Padding(12), style.Gap(8)).
			Children(func() {
				components.TextDraft(
					p.state,
					binding.Text(&p.query, ui.SearchField).
						Placeholder(locales.PatchesSearch()).Key("search").
						Label(locales.PatchesSearch()).
						Style(style.NoShrink(true)).Disabled(p.state.Busy),
				)
				filterOptions := []string{
					locales.PatchesFilterInstalled(),
					locales.PatchesFilterReady(),
					locales.PatchesFilterAttention(),
				}
				// Drop stale localized labels if the UI locale changed.
				p.statusFilters = slices.DeleteFunc(p.statusFilters, func(v string) bool {
					return !slices.Contains(filterOptions, v)
				})
				binding.MultiSelect(&p.statusFilters, filterOptions).
					Placeholder(locales.PatchesStatusAny()).
					Label(locales.PatchesStatus()).
					Key("status-filter").
					Disabled(p.state.Busy).
					Style(style.NoShrink(true)).
					OnChange(func() {
						p.selected = 0
						p.list = binding.Cursor{}
					})
				if p.loading {
					ui.Row().
						Key("patch-scan-status").
						Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).
						Children(func() {
							ui.Spinner().
								Style(style.Width(13), style.Height(13)).
								Label(locales.PatchesLoading())
							ui.Text(locales.PatchesLoading()).
								Role(ui.RoleStatus).
								Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
						})
				}
				p.navigation()
			})
	}, func() {
		if len(p.catalog.Definitions) == 0 {
			switch {
			case p.err != nil:
				ui.Text(components.ErrorText(p.err)).
					Style(style.Padding(16), style.TextColor(style.Palette.Danger))
			case !p.loading:
				components.EmptyPane(
					locales.PatchesEmpty(p.state.Session.Version()),
				)
			}
			return
		}
		p.detail()
	})
}

func (p *Page) filteredDefinitions() []int {
	var filtered []int
	for index, definition := range p.catalog.Definitions {
		if p.matches(index, definition) {
			filtered = append(filtered, index)
		}
	}
	if p.sort.Column != "" {
		lang := i18n.Base(i18n.Locale())
		slices.SortStableFunc(filtered, func(a, b int) int {
			var d int
			switch p.sort.Column {
			case "status":
				d = cmp.Compare(p.evaluation(a).Status, p.evaluation(b).Status)
				if d == 0 {
					d = strings.Compare(
						strings.ToLower(p.catalog.Definitions[a].NameText(lang)),
						strings.ToLower(p.catalog.Definitions[b].NameText(lang)),
					)
				}
			default:
				d = strings.Compare(
					strings.ToLower(p.catalog.Definitions[a].NameText(lang)),
					strings.ToLower(p.catalog.Definitions[b].NameText(lang)),
				)
			}
			if p.sort.Descending {
				return -d
			}
			return d
		})
	}
	return filtered
}

func (p *Page) navigation() {
	if len(p.catalog.Definitions) == 0 {
		return
	}
	filtered := p.filteredDefinitions()
	if len(filtered) == 0 {
		ui.Text(locales.NoResults()).
			Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
		components.RecordCount(0)
		return
	}
	p.list.Selected = &p.selected
	p.list.Sort = &p.sort
	p.list.Layout = &p.tableLayout
	p.list.Key = func(index int) any {
		return filtered[index]
	}
	columns := []ui.TableColumn{
		{
			ID:       "name",
			Title:    locales.PatchCatalog(),
			Sortable: true,
		},
	}
	if p.sidebar.Width() >= 270 {
		columns = append(
			columns,
			ui.TableColumn{
				ID:       "status",
				Title:    locales.PatchesStatus(),
				Width:    104,
				Sortable: true,
			},
		)
	}
	binding.Table(
		&p.list,
		columns,
		len(filtered),
		func(row, column int) {
			index := filtered[row]
			if column == 0 {
				components.TableCell(
					p.catalog.Definitions[index].NameText(
						i18n.Base(i18n.Locale()),
					),
				)
			} else {
				status := p.evaluation(index).Status
				cell := components.TableCell(statusLabel[status]()).
					Style(style.FontSize(components.FontCaption))
				if row != p.selected {
					cell.Style(style.TextColor(p.statusColor(status)))
				}
			}
		},
	).Key("definitions").
		Style(style.Grow(1), style.MinHeight(0)).
		Label(locales.PatchCatalog()).
		Disabled(p.state.Busy)
	components.RecordCount(len(filtered))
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

func (p *Page) detail() {
	index, ok := p.selectedDefinition()
	if !ok {
		components.EmptyPane(locales.PatchesNoSelection())
		return
	}
	definition := p.catalog.Definitions[index]
	evaluation := p.evaluation(index)

	binding.ScrollView(index).
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(14)).
		Children(func() {
			components.PageHeader(components.PageHeaderOptions{
				Title:        definition.NameText(i18n.Base(i18n.Locale())),
				Status:       statusLabel[evaluation.Status](),
				StatusAccent: p.statusColor(evaluation.Status),
				Help:         infoText(definition, definition.Hint),
			})
			if evaluation.Detail != "" {
				ui.Text(evaluation.Detail).
					Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
			}
			ui.Box().
				Style(style.Columns(style.Tracks(style.FitContent(), style.Fr(1))), style.GapX(12), style.GapY(6)).
				Children(func() {
					fields := []struct {
						label string
						value string
					}{
						{
							locales.PatchesType(),
							patchTypeLabel(definition.Type),
						},
						{locales.PatchesAuthor(), definition.Author},
						{locales.PatchesTags(), definition.Tags},
					}
					for _, field := range fields {
						if strings.TrimSpace(field.value) == "" {
							continue
						}
						ui.Text(field.label).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
						ui.Text(field.value).Selectable()
					}
				})
			if info := infoText(definition, definition.Info); info != "" {
				ui.Text(info).Selectable()
			}
			p.install(index, definition)
			p.uninstall(index, definition)
			if evaluation.Status == patch.StatusMissing ||
				evaluation.Status == patch.StatusConflict {
				p.prerequisites(index, definition)
			}
			needsAttention := evaluation.Status == patch.StatusMissing ||
				evaluation.Status == patch.StatusConflict
			if p.detailsFor != index {
				p.detailsFor = index
				p.detailsOpen = needsAttention
			}
			ui.Collapsible(
				locales.PatchesTechnicalDetails(),
				binding.Disclosure(&p.detailsOpen),
				func() {
					ui.Column().
						Style(style.Gap(8), style.Padding(6, 0, 0, 0)).
						Children(func() {
							p.conditions(definition)
							ui.Text(definition.Path).
								Style(style.Font("monospace"), style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted)).
								Selectable()
						})
				},
			).Key("technical-details")
		})
}

// install dispatches the definitions this build can write: ADDR value knobs,
// BIN/BINF payload installs and SWITCH presets.
func (p *Page) install(index int, definition *patch.Definition) {
	switch definition.Type {
	case "ADDR":
		p.installAddr(index, definition)
	case "BIN":
		if definition.Install != nil && len(definition.Install.Operations) > 0 {
			p.reference(definition)
			p.installBin(index, definition)
		}
	case "SWITCH":
		if definition.Install != nil && len(definition.Install.Options) > 0 {
			p.installSwitch(index, definition)
		}
	case "EA":
		if definition.Install != nil && definition.Install.Payload != "" {
			p.installEA(index, definition)
		}
	case "IMAGE":
		if definition.Install != nil && definition.Install.Image != nil {
			p.installImage(index, definition)
		}
	case "STRUCT":
		if definition.Install != nil && definition.Install.Struct != nil {
			p.installStruct(index, definition)
		}
	}
}

// reference offers the unmodified image a definition restores bytes from. Only
// definitions that name such an operation need one, and the choice is held by the
// session until it changes.
func (p *Page) reference(definition *patch.Definition) {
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
	ui.Row().
		Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
		Children(func() {
			ui.Button(locales.PatchesChooseReference()).
				Disabled(p.state.Busy || p.actions.ChooseReference == nil).
				OnClick(binding.Action(func() {
					if p.actions.ChooseReference == nil {
						return
					}
					p.actions.ChooseReference(func(err error) {
						if err != nil {
							p.state.SetErr(err)
						}
					})
				}))
			if !supplied {
				ui.Text(locales.PatchesReferenceMissing()).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
			}
		})
}

// uninstall offers a revert for installs this session applied: the pinned
// uninstaller needs an unmodified ROM, and this build instead remembers the bytes
// it replaced.
func (p *Page) uninstall(
	index int,
	definition *patch.Definition,
) {
	editor := p.state.Session.PatchInstall
	records := editor.Records(definition)
	if len(records) == 0 {
		return
	}
	st := p.installState(index, "UNINSTALL")
	ui.Column().Key("uninstall").Style(style.Gap(6)).Children(func() {
		ui.Text(locales.PatchesUninstall()).Style(style.FontWeight(style.Bold))
		for position, record := range records {
			if position >= uninstallListLimit {
				ui.Text(locales.PatchesUninstallMore(
					strconv.Itoa(len(records)-uninstallListLimit),
				)).
					Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
				break
			}
			current := record
			ui.Row().
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.Text(locales.PatchesUninstallRecord(
						strconv.Itoa(len(current.Moves)),
						strconv.Itoa(current.Size),
					)).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					ui.Button(locales.PatchesUninstallPreview()).
						Disabled(p.state.Busy).
						OnClick(binding.Action(func() {
							st.plan, st.err = editor.PlanUninstall(current)
						}))
				})
		}
		if st.err != nil {
			ui.Text(components.ErrorText(st.err)).
				Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger)).
				Selectable()
		}
		if st.plan != nil {
			p.installPlan(st.plan, locales.PatchesUninstallScope(), func() {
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

func (p *Page) conditions(definition *patch.Definition) {
	if len(definition.Conditions) == 0 {
		return
	}
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Text(locales.PatchesConditions()).Style(style.FontWeight(style.Bold))
		data := p.state.Session.Document.Snapshot().Data
		for _, result := range p.catalog.EvaluateConditions(data, definition) {
			condition := result.Condition
			label := conditionLabel[condition.Kind]()
			ui.Row().
				Key(condition.Key).
				Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).
				Children(func() {
					ui.Text(label).
						Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					ui.Textf("%s = % X", condition.Address, condition.Bytes).
						Style(style.Font("monospace"), style.FontSize(components.FontCaption)).
						Selectable()
					switch {
					case result.Err != nil:
						ui.Text(components.ErrorText(result.Err)).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Danger))
					case result.Matched:
						ui.Text(locales.PatchesConditionMatch()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.Success))
					default:
						ui.Text(locales.PatchesConditionMiss()).
							Style(style.FontSize(components.FontCaption), style.TextColor(style.Palette.TextMuted))
					}
				})
		}
	})
}

// prerequisites lists the definitions whose install detection resolves to a
// failing prerequisite's address and bytes; selecting one opens its details.
func (p *Page) prerequisites(
	self int,
	definition *patch.Definition,
) {
	if comment := infoText(definition, definition.IfComment); comment != "" {
		ui.Text(comment).Selectable()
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
		ui.Column().Key("candidates").Style(style.Gap(4)).Children(func() {
			ui.Text(locales.PatchesPrerequisites()).
				Style(style.FontWeight(style.Bold))
			for _, candidate := range candidates {
				other := p.catalog.Definitions[candidate]
				evaluation := p.evaluation(candidate)
				ui.Row().Key(candidate).Children(func() {
					components.ReferenceLink(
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
		p.relatedDefinitions(self, definition)
	}
}

// relatedDefinitions lists other definitions in the same patch directory,
// shown only when no detection candidate names the missing prerequisite; the
// legacy tree keeps a patch's installer, editor and variants together.
func (p *Page) relatedDefinitions(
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
	ui.Column().Style(style.Gap(4)).Children(func() {
		ui.Text(locales.PatchesRelated()).Style(style.FontWeight(style.Bold))
		for _, sibling := range siblings {
			other := p.catalog.Definitions[sibling]
			evaluation := p.evaluation(sibling)
			ui.Row().Key(sibling).Children(func() {
				components.ReferenceLink(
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
	p.statusFilters = nil
	p.sort = ui.SortOrder{}
	p.selected = index
	p.list.ScrollTo(index, style.Center)
}

// selectedDefinition maps the filtered and sorted selection back to the catalog.
func (p *Page) selectedDefinition() (int, bool) {
	filtered := p.filteredDefinitions()
	if p.selected < 0 || p.selected >= len(filtered) {
		return 0, false
	}
	return filtered[p.selected], true
}
