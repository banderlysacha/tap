package gameplay

import (
	c "main/common"
	"encoding/json"
	"sort"
)

func (w *World) Move(p *c.Player, input string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	old := p.Room
	dir := normalize(input)
	r, ok := w.Game.Rooms[p.Room].Exits[dir]
	if !ok || dir == "" {
		p.ReplyErr(301, "NO_EXIT")
		return
	}
	p.Room = r
	p.Reply("OK room=" + r)
	
	players := w.playersInRoom(old)
	if  len(players) == 0 {
		for _, npc := range w.NPCs {
			if npc.Home == old && npc.ID != "npc.final_boss"{
				npc.Room = old
				npc.HP = npc.MaxHP
			}
		}
	}
	for _, o := range w.Players {
		if o == p {
			continue
		}
		switch o.Room {
		case old:
			o.Event("EVT ROOM PRESENCE LEAVE " + p.Name)
		case r:
			o.Event("EVT ROOM PRESENCE ENTER " + p.Name)
		}
	}
}

func (w *World) playersInRoom(roomID string) []string {
	var res []string

	if roomID == "" {
		return res
	}
	for _, player := range w.Players {
		if player.Room == roomID {
			res = append(res, player.Name)
		}
	}
	sort.Slice(res, func(a, b int) bool {
		return res[a] < res[b]
	})
	return res
}

type roomReply struct {
	Id				string `json:"id"`
	Name			string `json:"name"`
	Description 	string `json:"description"`
	Exits			map[string]string `json:"exits"`
}

type lookReply struct {
	RoomReply		*roomReply`json:"room"`
	Players			[]string `json:"players"` 
	Items			[]string `json:"items"` 
	Npcs			[]string `json:"npcs"`
}

func (w *World) Look(p *c.Player, _ string) {
	
	w.mu.Lock()
	defer w.mu.Unlock()
	
	players := w.playersInRoom(p.Room) 
	
	it := []string{}
	for _, i := range w.itemsInRoom(p.Room) {
		it = append(it, i.ID)
	}
	npc := []string{}
	for _, i := range w.npcsInRoom(p.Room) {
		npc = append(npc, i.ID)
	}
	room := w.Game.Rooms[p.Room]
    a := lookReply{
        RoomReply: &roomReply{
            Id:          p.Room,
            Name:        room.Name,
            Description: room.Description,
            Exits:       room.Exits,
        },
        Players: players,
        Items:   it,
        Npcs:    npc,
    }

	b, _ := json.Marshal(a)

	p.Reply("OK " + string(b))
}
