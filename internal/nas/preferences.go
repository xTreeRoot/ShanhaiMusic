package nas

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"mygo-music/internal/pluginprefs"
)

// Source names and order reuse the desktop document/store, separate from code
// and credentials. Removing or upgrading code never deletes these choices.
func (u *user) loadPreferences() error {
	u.pluginPrefs = pluginprefs.NewStore(filepath.Join(u.dir, "plugin-preferences"), pluginprefs.Legacy{})
	doc, err := u.pluginPrefs.Load()
	if err == nil {
		u.preferences = doc
	}
	return err
}

// Caller holds u.mu, so names/order and the installed set are one snapshot.
func (u *user) pluginOrder() []string {
	ids := make([]string, 0, len(u.plugins))
	for id := range u.plugins {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	positions := map[string]int{}
	if u.preferences.Order != nil {
		for i, id := range u.preferences.Order.Value {
			positions[id] = i
		}
	}
	slices.SortStableFunc(ids, func(a, b string) int {
		left, ok := positions[a]
		if !ok {
			left = len(positions)
		}
		right, ok := positions[b]
		if !ok {
			right = len(positions)
		}
		return left - right
	})
	return ids
}

func (u *user) editPluginPreference(operation, id, name, target string) error {
	if u.plugins[id] == nil {
		return errors.New("plugin not found")
	}
	doc, err := u.pluginPrefs.Update(func(doc pluginprefs.Document, writer string) (pluginprefs.Document, error) {
		if operation == "name" {
			return doc.WithName(id, strings.TrimSpace(name), writer)
		}
		ids := u.pluginOrder()
		from, to := slices.Index(ids, id), slices.Index(ids, target)
		if to < 0 || from < 0 {
			return doc, errors.New("plugin order target not found")
		}
		if from == to {
			return doc, nil
		}
		ids = slices.Insert(slices.Delete(ids, from, from+1), to, id)
		// Preserve references to removed plugins, as the desktop does.
		previous := []string{}
		if doc.Order != nil {
			previous = doc.Order.Value
		}
		next := []string{}
		at := 0
		for _, old := range previous {
			if slices.Contains(ids, old) {
				next = append(next, ids[at])
				at++
			} else {
				next = append(next, old)
			}
		}
		next = append(next, ids[at:]...)
		return doc.WithOrder(next, writer)
	})
	if err == nil {
		u.preferences = doc
	}
	return err
}
