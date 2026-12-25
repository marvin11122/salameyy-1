package dialog

import (
	"testing"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/stretchr/testify/require"
)

func newTestModelItem(providerID, modelID, name string) *ModelItem {
	return NewModelItem(nil, catwalk.Provider{ID: catwalk.InferenceProvider(providerID), Name: providerID}, catwalk.Model{ID: modelID, Name: name}, ModelTypeLarge, false)
}

func TestModelsListVisibleItemsCompactLimit(t *testing.T) {
	t.Parallel()

	group := ModelGroup{
		ProviderID: "nvidia",
		Title:      "NVIDIA",
		Items: []*ModelItem{
			newTestModelItem("nvidia", "a", "A"),
			newTestModelItem("nvidia", "b", "B"),
			newTestModelItem("nvidia", "c", "C"),
			newTestModelItem("nvidia", "d", "D"),
			newTestModelItem("nvidia", "e", "E"),
		},
	}

	list := NewModelsList(nil, group)
	list.SetCompactLimit(3)

	items := list.VisibleItems()
	require.Len(t, items, 4)

	header, ok := items[0].(*ModelGroup)
	require.True(t, ok)
	require.Equal(t, 2, header.HiddenCount)
}

func TestModelsListRespectsGroupPreviewLimit(t *testing.T) {
	t.Parallel()

	group := ModelGroup{
		ProviderID:   "llamacpp",
		Title:        "llama.cpp",
		PreviewLimit: 2,
		Items: []*ModelItem{
			newTestModelItem("llamacpp", "one", "One"),
			newTestModelItem("llamacpp", "two", "Two"),
			newTestModelItem("llamacpp", "three", "Three"),
		},
	}

	list := NewModelsList(nil, group)
	list.SetCompactLimit(4)
	items := list.VisibleItems()
	require.Len(t, items, 3)

	header, ok := items[0].(*ModelGroup)
	require.True(t, ok)
	require.Equal(t, 1, header.HiddenCount)
}

func TestModelsListVisibleItemsExpandsOnFilter(t *testing.T) {
	t.Parallel()

	group := ModelGroup{
		ProviderID: "nvidia",
		Title:      "NVIDIA",
		Items: []*ModelItem{
			newTestModelItem("nvidia", "alpha", "Alpha"),
			newTestModelItem("nvidia", "omega", "Omega"),
			newTestModelItem("nvidia", "zeta", "Zeta"),
			newTestModelItem("nvidia", "theta", "Theta"),
		},
	}

	list := NewModelsList(nil, group)
	list.SetCompactLimit(2)
	list.SetFilter("theta")

	items := list.VisibleItems()
	require.Len(t, items, 2)

	header, ok := items[0].(*ModelGroup)
	require.True(t, ok)
	require.Zero(t, header.HiddenCount)

	model, ok := items[1].(*ModelItem)
	require.True(t, ok)
	require.Equal(t, "theta", model.model.ID)
}

func TestModelsListSetSelectedItemUsesVisibleIndexes(t *testing.T) {
	t.Parallel()

	first := newTestModelItem("nvidia", "alpha", "Alpha")
	second := newTestModelItem("nvidia", "beta", "Beta")
	group := ModelGroup{
		ProviderID: "nvidia",
		Title:      "NVIDIA",
		Items:      []*ModelItem{first, second},
	}

	list := NewModelsList(nil, group)
	list.SetSelectedItem(second.ID())

	selected, ok := list.SelectedItem().(*ModelItem)
	require.True(t, ok)
	require.Equal(t, second.ID(), selected.ID())
}
