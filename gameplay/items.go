package gameplay

import (
	"encoding/json"
	c "main/common"
	"sort"
	"strings"
)


func normalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func resolveItem(input string, candidates []*ItemInstance) (*ItemInstance, bool) {
	q := normalize(input)
	if q == "" {
		return nil, false
	}
	for _, it := range candidates {
		if normalize(it.ID) == q {
			return it, true
		}
	}
	for _, it := range candidates {
		if normalize(it.Def.Name) == q {
			return it, true
		}
	}
	return nil, false
}

func (w *World) itemsInRoom(roomID string) []*ItemInstance {
	var res []*ItemInstance
	if roomID == "" {
		return res
	}
	for _, item := range w.Items {
		if item.Room == roomID {
			res = append(res, item)
		}
	}
	sort.Slice(res, func(a, b int) bool {
		return res[a].ID < res[b].ID
	})
	return res
}

func (w *World) itemsOwnedBy(player string) []*ItemInstance {
	var res []*ItemInstance
	if player == "" {
		return res
	}
	for _, item := range w.Items {
		if item.Owner == player {
			res = append(res, item)
		}
	}
	sort.Slice(res, func(a, b int) bool {
		return res[a].ID < res[b].ID
	})
	return res
}


func (w *World) Take(p *c.Player, input string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	it, ok := resolveItem(input, w.itemsInRoom(p.Room))
	if !ok || !it.Def.Obtainable {
		p.ReplyErr(404, "ITEM_NOT_FOUND")
		return
	}
	it.Room = ""
	it.Owner = p.Name
	p.Reply("OK taken=" + it.ID)
}

func (w *World) Drop(p *c.Player, input string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	it, ok := resolveItem(input, w.itemsOwnedBy(p.Name))
	if !ok {
		p.ReplyErr(404, "ITEM_NOT_IN_INVENTORY")
		return
	}
	it.Owner = ""
	it.Room = p.Room
	p.Reply("OK dropped=" + it.ID)
}

func (w *World) Inventory(p *c.Player, _ string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	res := []string{}
	for _, i := range w.itemsOwnedBy(p.Name) {
		res = append(res, i.ID)
	}
	b, _ := json.Marshal(res)
	p.Reply("OK " + string(b))
}

