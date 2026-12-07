package gameplay

import (
	"encoding/json"
	c "main/common"
	"math/rand/v2"
	"sort"
)


func (w *World) npcsInRoom(roomID string) []*NPCInstance {
	var res []*NPCInstance
	if roomID == "" {
		return res
	}
	for _, npc := range w.NPCs {
		if npc.Room == roomID {
			res = append(res, npc)
		}
	}
	sort.Slice(res, func(a, b int) bool {
		return res[a].ID < res[b].ID
	})
	return res
}

func resolveNpc(input string, candidates []*NPCInstance) (*NPCInstance, bool) {
	q := normalize(input)
	if q == "" {
		return nil, false
	}
	for _, npc := range candidates {
		if normalize(npc.ID) == q {
			return npc, true
		}
	}
	for _, npc := range candidates {
		if normalize(npc.Def.Name) == q {
			return npc, true
		}
	}
	return nil, false
}

func (w *World) questStatus(p *c.Player, id string) string {
	switch p.Quests[id] {
	case "completed":
		return "completed"
	case "active":
		if w.objectiveMet(p, w.Game.Quests[id]) {
			return "ready"
		}
		return "active"
	}
	return "none"
}

func (w *World) Talk(p *c.Player, input string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	npc, ok := resolveNpc(input, w.npcsInRoom(p.Room))
	if !ok {
		p.ReplyErr(404, "NPC_NOT_FOUND")
		return
	}
	length := len(npc.Def.Dialogue)
	if length == 0 {
		p.Reply("OK no dialogue found.")
		return
	}
	lines := npc.Def.Dialogue
	for _, qd := range npc.Def.QuestDialogue {
		if w.questStatus(p, qd.Quest) == qd.Status {
			lines = qd.Lines
			break
		}
	}
	if len(lines) == 0 {
		p.Reply("OK ...")
		return
	}
	p.Reply("OK " + lines[rand.IntN(len(lines))])
}

type statusReply struct {
	HP     int    `json:"hp"`
	MaxHP  int    `json:"max_hp"`
	Status string `json:"status"`
}

func (w *World) Status(p *c.Player, _ string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var status string
	
	if p.Target == "" {
		status = "healthy" 
	} else {
		status = "combat"
	}
	b, _ := json.Marshal(statusReply{p.HP, p.MaxHP, status})
	p.Reply("OK " + string(b))
}