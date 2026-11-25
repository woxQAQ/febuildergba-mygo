// Package patches owns the read-only patch catalog browsing and status page.
package patches

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/patch"
	"github.com/woxQAQ/febuildergba-mygo/internal/components"
	"github.com/woxQAQ/febuildergba-mygo/internal/editor"
	"github.com/woxQAQ/febuildergba-mygo/internal/locales"
)

// Page browses the legacy-format patch catalog of the session's game version
// and evaluates install status against the current document. The catalog load
// runs through the owning window's actions; the page keeps the last loaded
// directory, version and document revision as its staleness key.
type Page struct {
	state     *editor.State
	directory func() string
	load      func(done func(patch.Catalog, []patch.Evaluation, error))
	choose    func()

	key        patchKey
	loading    bool
	generation int
	catalog    patch.Catalog
	evals      []patch.Evaluation
	err        error
	query      string
	selected   int
	list       ui.ListState
	sidebar    components.Sidebar
}

type patchKey struct {
	dir      string
	version  string
	revision uint64
}

func New(
	state *editor.State,
	directory func() string,
	load func(done func(patch.Catalog, []patch.Evaluation, error)),
	choose func(),
) *Page {
	return &Page{state: state, directory: directory, load: load, choose: choose}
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
}

func (p *Page) currentKey() patchKey {
	session := p.state.Session
	if session == nil {
		return patchKey{}
	}
	return patchKey{
		p.directory(),
		session.Version(),
		session.Document.State().Revision,
	}
}

// refresh triggers a guarded reload when the directory, version or document
// changed; at most one load is in flight and stale results are discarded.
func (p *Page) refresh() {
	if p.load == nil {
		return
	}
	key := p.currentKey()
	if key.dir == "" || key == p.key || p.loading {
		return
	}
	p.loading = true
	p.generation++
	want, generation := key, p.generation
	p.load(func(catalog patch.Catalog, evals []patch.Evaluation, err error) {
		p.loading = false
		if generation != p.generation || want != p.currentKey() {
			return
		}
		p.key = want
		p.catalog = catalog
		p.evals = evals
		p.err = err
		if p.selected >= len(catalog.Definitions) {
			p.selected = 0
		}
	})
}

// text resolves a language-suffixed key: for Chinese prefer .zh, then the
// base key, then .en; for English .en then base.
func textOf(d *patch.Definition, key string) string {
	if i18n.Base(i18n.Locale()) == "zh" {
		if v := d.Get(key + ".zh"); v != "" {
			return v
		}
		if v := d.Get(key); v != "" {
			return v
		}
		return d.Get(key + ".en")
	}
	if v := d.Get(key + ".en"); v != "" {
		return v
	}
	return d.Get(key)
}

// name falls back to the file name without the PATCH_ prefix and extension,
// following the legacy rule.
func nameOf(d *patch.Definition) string {
	if name := textOf(d, "NAME"); name != "" {
		return name
	}
	base := filepath.Base(d.Path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	return strings.TrimPrefix(base, "PATCH_")
}

// infoText converts the literal newline escapes used in INFO/TAG values.
func infoText(d *patch.Definition, key string) string {
	text := textOf(d, key)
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
		nameOf(d),
		textOf(d, "INFO"),
		textOf(d, "AUTHOR"),
		textOf(d, "TAG"),
		textOf(d, "HINT"),
		filepath.Base(d.Path),
	}, "\t"))
	return strings.Contains(haystack, query)
}

func (p *Page) evaluation(index int) patch.Evaluation {
	if index < len(p.evals) {
		return p.evals[index]
	}
	return patch.Evaluation{Status: patch.StatusUnknown}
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
	p.refresh()
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).
			Wrap().
			Gap(8).
			AlignItems(ui.Center).
			Padding(8, 8, 0).
			Children(func() {
				ui.Button(c, locales.PatchesChooseDirectory()).
					Disabled(p.state.Busy || p.choose == nil).
					OnClick(func() {
						if p.choose != nil {
							p.choose()
						}
					})
				ui.Button(c, locales.PatchesRescan()).
					Disabled(p.state.Busy || p.loading || p.directory() == "").
					OnClick(func() { p.key = patchKey{} })
				components.TextDraft(
					p.state,
					ui.SearchField(c.Key("search"), &p.query).
						Width(240).
						Height(26).
						Label(locales.PatchesSearch()).
						Placeholder(locales.PatchesSearch()).
						Disabled(p.state.Busy),
				)
				if p.loading {
					ui.Text(c, locales.PatchesLoading()).
						FontSize(components.FontCaption).
						TextColor(c.Theme().TextMuted)
				}
			})
		if p.directory() == "" {
			ui.Text(c, locales.PatchesNoDirectory()).Padding(16).
				TextColor(c.Theme().TextMuted)
			return
		}
		if p.err != nil && len(p.catalog.Definitions) == 0 {
			ui.Text(c, components.ErrorText(p.err)).Padding(16).
				TextColor(c.Theme().Danger)
			return
		}
		if len(p.catalog.Definitions) == 0 {
			if p.loading {
				return
			}
			ui.Text(c, locales.PatchesEmpty(p.state.Session.Version())).
				Padding(16).
				TextColor(c.Theme().TextMuted)
			return
		}
		p.sidebar.Render(
			c,
			380,
			func() { p.navigation(c) },
			func() { p.detail(c) },
		)
	})
}

func (p *Page) navigation(c *ui.Context) {
	var filtered []int
	for index, definition := range p.catalog.Definitions {
		if p.matches(definition) {
			filtered = append(filtered, index)
		}
	}
	p.list.Selected = &p.selected
	p.list.Key = func(index int) any { return filtered[index] }
	ui.Table(
		c.Key("definitions"),
		&p.list,
		[]ui.TableColumn{{ID: "name", Title: locales.PatchCatalog()}},
		len(filtered),
		func(row, _ int) {
			index := filtered[row]
			definition := p.catalog.Definitions[index]
			evaluation := p.evaluation(index)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, nameOf(definition)).
					SingleLine().
					Width(0).
					Grow(1).
					MinWidth(0)
				ui.Text(c, statusLabel[evaluation.Status]()).
					FontSize(components.FontCaption).
					TextColor(p.statusColor(c, evaluation.Status))
			})
		},
	).
		Label(locales.PatchCatalog()).
		Disabled(p.state.Busy)
}

func (p *Page) detail(c *ui.Context) {
	if p.selected < 0 || p.selected >= p.listLen() {
		ui.Text(c, locales.PatchesNoSelection()).Padding(16).
			TextColor(c.Theme().TextMuted)
		return
	}
	definition := p.catalog.Definitions[p.selectedFiltered()]
	evaluation := p.evaluation(p.selectedFiltered())
	ui.Scroll(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Text(c, nameOf(definition)).
			FontSize(components.FontPanelTitle).
			Bold()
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
		ui.Grid(c).Columns(2).Gap(8).Children(func() {
			fields := []struct{ label, value string }{
				{locales.PatchesType(), definition.Type()},
				{locales.PatchesAuthor(), textOf(definition, "AUTHOR")},
				{locales.PatchesTags(), textOf(definition, "TAG")},
			}
			for _, field := range fields {
				ui.Text(c, field.label).TextColor(c.Theme().TextMuted)
				ui.Text(c, field.value).Selectable()
			}
		})
		if info := infoText(definition, "INFO"); info != "" {
			ui.Text(c, info).Selectable()
		}
		if hint := infoText(definition, "HINT"); hint != "" {
			ui.Text(c, hint).
				FontSize(components.FontCaption).
				TextColor(c.Theme().TextMuted).
				Selectable()
		}
		p.conditions(c, definition)
		ui.Text(c, definition.Path).
			Font("monospace").
			FontSize(components.FontCaption).
			TextColor(c.Theme().TextMuted).
			Selectable()
	})
}

func (p *Page) conditions(c *ui.Context, definition *patch.Definition) {
	if len(definition.Conditions) == 0 {
		return
	}
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, locales.PatchesConditions()).Bold()
		data := p.state.Session.Document.Snapshot().Data
		for _, result := range patch.EvaluateConditions(data, definition) {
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

func (p *Page) listLen() int {
	count := 0
	for _, definition := range p.catalog.Definitions {
		if p.matches(definition) {
			count++
		}
	}
	return count
}

func (p *Page) selectedFiltered() int {
	index := -1
	for i, definition := range p.catalog.Definitions {
		if !p.matches(definition) {
			continue
		}
		index++
		if index == p.selected {
			return i
		}
	}
	return -1
}
