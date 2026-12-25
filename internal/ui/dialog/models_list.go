package dialog

import (
	"sort"
	"strings"

	"github.com/sahilm/fuzzy"
	"github.com/salamey/salamey/internal/ui/list"
	"github.com/salamey/salamey/internal/ui/styles"
)

// ModelsList is a list specifically for model items and groups.
type ModelsList struct {
	*list.List
	groups               []ModelGroup
	query                string
	compactLimit         int
	t                    *styles.Styles
	flatItems            []*ModelItem
	searchCorpus         []string
	groupIndexByItemID   map[string]int
	visible              []list.Item
	visibleIndexByItemID map[string]int
	dirty                bool
}

// NewModelsList creates a new list suitable for model items and groups.
func NewModelsList(sty *styles.Styles, groups ...ModelGroup) *ModelsList {
	f := &ModelsList{
		List:                 list.NewList(),
		groups:               groups,
		compactLimit:         4,
		t:                    sty,
		groupIndexByItemID:   make(map[string]int),
		visibleIndexByItemID: make(map[string]int),
		dirty:                true,
	}
	f.RegisterRenderCallback(list.FocusedRenderCallback(f.List))
	f.SetGroups(groups...)
	return f
}

func (f *ModelsList) SetCompactLimit(limit int) {
	f.compactLimit = max(0, limit)
	f.dirty = true
}

// Len returns the number of model items across all groups.
func (f *ModelsList) Len() int {
	n := 0
	for _, g := range f.groups {
		n += len(g.Items)
	}
	return n
}

// SetGroups sets the model groups and updates the list items.
func (f *ModelsList) SetGroups(groups ...ModelGroup) {
	f.groups = groups
	f.flatItems = f.flatItems[:0]
	f.searchCorpus = f.searchCorpus[:0]
	f.groupIndexByItemID = make(map[string]int, len(groups)*4)
	for groupIndex, g := range f.groups {
		for _, item := range g.Items {
			f.flatItems = append(f.flatItems, item)
			f.searchCorpus = append(f.searchCorpus, strings.ToLower(item.Filter()))
			f.groupIndexByItemID[item.ID()] = groupIndex
		}
	}
	f.dirty = true
	f.syncVisible()
}

// SetFilter sets the filter query and updates the list items.
func (f *ModelsList) SetFilter(q string) {
	f.query = q
	f.dirty = true
	f.syncVisible()
}

// SetSelected sets the selected item index. It overrides the base method to
// skip non-model items.
func (f *ModelsList) SetSelected(index int) {
	f.syncVisible()
	if index < 0 || index >= len(f.visible) {
		f.List.SetSelected(index)
		return
	}

	f.List.SetSelected(index)
	for {
		selectedItem := f.SelectedItem()
		if _, ok := selectedItem.(*ModelItem); ok {
			return
		}
		f.List.SetSelected(index + 1)
		index++
		if index >= len(f.visible) {
			return
		}
	}
}

// SetSelectedItem sets the selected item in the list by item ID.
func (f *ModelsList) SetSelectedItem(itemID string) {
	f.syncVisible()
	if itemID == "" {
		f.SelectFirst()
		return
	}
	if index, ok := f.visibleIndexByItemID[itemID]; ok {
		f.SetSelected(index)
		return
	}
	f.SelectFirst()
}

func (f *ModelsList) syncVisible() {
	if !f.dirty {
		return
	}
	f.visible = f.computeVisibleItems()
	f.visibleIndexByItemID = make(map[string]int, len(f.flatItems))
	for idx, item := range f.visible {
		if modelItem, ok := item.(*ModelItem); ok {
			f.visibleIndexByItemID[modelItem.ID()] = idx
		}
	}
	f.dirty = false
	f.SetItems(f.visible...)
}

// SelectNext selects the next model item, skipping any non-focusable items
// like group headers and spacers.
func (f *ModelsList) SelectNext() (v bool) {
	v = f.List.SelectNext()
	for v {
		selectedItem := f.SelectedItem()
		if _, ok := selectedItem.(*ModelItem); ok {
			return v
		}
		v = f.List.SelectNext()
	}
	return v
}

// SelectPrev selects the previous model item, skipping any non-focusable items
// like group headers and spacers.
func (f *ModelsList) SelectPrev() (v bool) {
	v = f.List.SelectPrev()
	for v {
		selectedItem := f.SelectedItem()
		if _, ok := selectedItem.(*ModelItem); ok {
			return v
		}
		v = f.List.SelectPrev()
	}
	return v
}

// SelectFirst selects the first model item in the list.
func (f *ModelsList) SelectFirst() (v bool) {
	v = f.List.SelectFirst()
	for v {
		selectedItem := f.SelectedItem()
		_, ok := selectedItem.(*ModelItem)
		if ok {
			return v
		}
		v = f.List.SelectNext()
	}
	return v
}

// SelectLast selects the last model item in the list.
func (f *ModelsList) SelectLast() (v bool) {
	v = f.List.SelectLast()
	for v {
		selectedItem := f.SelectedItem()
		if _, ok := selectedItem.(*ModelItem); ok {
			return v
		}
		v = f.List.SelectPrev()
	}
	return v
}

// IsSelectedFirst checks if the selected item is the first model item.
func (f *ModelsList) IsSelectedFirst() bool {
	originalIndex := f.Selected()
	f.SelectFirst()
	isFirst := f.Selected() == originalIndex
	f.List.SetSelected(originalIndex)
	return isFirst
}

// IsSelectedLast checks if the selected item is the last model item.
func (f *ModelsList) IsSelectedLast() bool {
	originalIndex := f.Selected()
	f.SelectLast()
	isLast := f.Selected() == originalIndex
	f.List.SetSelected(originalIndex)
	return isLast
}

// VisibleItems returns the visible items after filtering.
func (f *ModelsList) VisibleItems() []list.Item {
	f.syncVisible()
	return f.visible
}

func (f *ModelsList) computeVisibleItems() []list.Item {
	query := strings.ToLower(strings.TrimSpace(f.query))
	if query == "" {
		items := []list.Item{}
		for _, g := range f.groups {
			group := g
			visibleItems := group.Items
			limit := group.PreviewLimit
			if limit == 0 && group.ProviderID != "recent" {
				limit = f.compactLimit
			}
			if limit > 0 && len(visibleItems) > limit {
				group.HiddenCount = len(visibleItems) - limit
				visibleItems = visibleItems[:limit]
			} else {
				group.HiddenCount = 0
			}
			items = append(items, &group)
			for _, item := range visibleItems {
				item.SetMatch(fuzzy.Match{})
				items = append(items, item)
			}
		}
		return items
	}

	for _, item := range f.flatItems {
		item.SetMatch(fuzzy.Match{})
	}

	matches := fuzzy.Find(query, f.searchCorpus)
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].Score > matches[j].Score
	})

	groupMatches := make(map[int][]*ModelItem, len(f.groups))
	groupMatchMeta := make(map[string]fuzzy.Match, len(matches))
	for _, match := range matches {
		if match.Index < 0 || match.Index >= len(f.flatItems) {
			continue
		}
		item := f.flatItems[match.Index]
		groupIndex, ok := f.groupIndexByItemID[item.ID()]
		if !ok {
			continue
		}
		item.SetMatch(match)
		groupMatches[groupIndex] = append(groupMatches[groupIndex], item)
		groupMatchMeta[item.ID()] = match
	}

	items := []list.Item{}
	for groupIndex, g := range f.groups {
		matchedItems := groupMatches[groupIndex]
		if len(matchedItems) == 0 {
			continue
		}
		group := g
		group.HiddenCount = 0
		items = append(items, &group)
		for _, item := range matchedItems {
			item.SetMatch(groupMatchMeta[item.ID()])
			items = append(items, item)
		}
	}

	return items
}

// Render renders the filterable list.
func (f *ModelsList) Render() string {
	f.syncVisible()
	return f.List.Render()
}

type modelGroups []ModelGroup

func (m modelGroups) Len() int {
	n := 0
	for _, g := range m {
		n += len(g.Items)
	}
	return n
}

func (m modelGroups) String(i int) string {
	count := 0
	for _, g := range m {
		if i < count+len(g.Items) {
			return g.Items[i-count].Filter()
		}
		count += len(g.Items)
	}
	return ""
}
