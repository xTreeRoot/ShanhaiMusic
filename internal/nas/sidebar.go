package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"

	"mygo-music/internal/music"
)

// Mirror desktop sidebar_order.go: local preference only, scoped to source,
// account and mine/saved section. No external playlist is edited by sorting.
func sidebarOrderKey(src music.Source, mine bool) (string, error) {
	account := ""
	if src.Can("account") {
		a, err := src.Account()
		if err != nil {
			return "", err
		}
		if a != nil {
			account = a.ID
		}
	}
	hash := sha256.Sum256([]byte(src.Info().ID + "\x00" + account + "\x00" + strconv.FormatBool(mine)))
	return hex.EncodeToString(hash[:]), nil
}

func orderedSidebar(lists []music.Playlist, order []string) []music.Playlist {
	positions := map[string]int{}
	for i, id := range order {
		positions[id] = i
	}
	rank := func(id string) int {
		if p, ok := positions[id]; ok {
			return p
		}
		return len(order)
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(a, b music.Playlist) int { return rank(a.ID) - rank(b.ID) })
	return out
}

func (u *user) sidebarPlaylists(src music.Source) ([]music.Playlist, error) {
	lists, err := src.Playlists()
	if err != nil {
		return nil, err
	}
	result := []music.Playlist{}
	for _, mine := range []bool{true, false} {
		key, err := sidebarOrderKey(src, mine)
		if err != nil {
			return nil, err
		}
		group := []music.Playlist{}
		for _, list := range lists {
			if list.Mine == mine {
				group = append(group, list)
			}
		}
		u.stateMu.Lock()
		order := slices.Clone(u.state.PlaylistOrders[key])
		u.stateMu.Unlock()
		result = append(result, orderedSidebar(group, order)...)
	}
	return result, nil
}

func (u *user) moveSidebar(src music.Source, context, id, target string) error {
	if context == "" || !u.catalogMatches(src.Info().ID, context) {
		return errCatalogChanged
	}
	lists, err := u.sidebarPlaylists(src)
	if err != nil {
		return err
	}
	from := slices.IndexFunc(lists, func(list music.Playlist) bool { return list.ID == id })
	to := slices.IndexFunc(lists, func(list music.Playlist) bool { return list.ID == target })
	if from < 0 || to < 0 || lists[from].Mine != lists[to].Mine {
		return errors.New("invalid sidebar playlist target")
	}
	if from == to {
		return nil
	}
	key, err := sidebarOrderKey(src, lists[from].Mine)
	if err != nil {
		return err
	}
	group := []string{}
	for _, list := range lists {
		if list.Mine == lists[from].Mine {
			group = append(group, list.ID)
		}
	}
	from, to = slices.Index(group, id), slices.Index(group, target)
	group = slices.Insert(slices.Delete(group, from, from+1), to, id)
	if len(group) > 10000 {
		return errors.New("too many sidebar playlists")
	}
	return u.change(func(state *State) error {
		if !catalogMatches(state, src.Info().ID, context) {
			return errCatalogChanged
		}
		if state.PlaylistOrders == nil {
			state.PlaylistOrders = map[string][]string{}
		}
		state.PlaylistOrders[key] = group
		return nil
	})
}
