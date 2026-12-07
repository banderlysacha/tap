package gameplay

import (
	c "main/common"
	"encoding/json"
	"sort"
	"log/slog"
)

type questReply struct {
	QuestID     string `json:"quest_id"`
	Description string `json:"description"`
	Reward      string `json:"reward"`
	Status      string `json:"status"`
}

func (w *World) Quest(p *c.Player, input string) {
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

	ids := make([]string, 0, len(w.Game.Quests))
	for id := range w.Game.Quests {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		q := w.Game.Quests[id]
		if q.Owned != npc.ID || p.Quests[id] != "" {
			continue
		}
		p.Quests[id] = "active"
		b, _ := json.Marshal(questReply{id, q.Description, q.Reward, "active"})
		p.Reply("OK " + string(b))
		return
	}
	p.ReplyErr(406, "NO_QUEST_AVAILABLE")
}

type questsReply struct {
	QuestID  string `json:"quest_id"`
	Status   string `json:"status"`
	Progress string `json:"progress,omitempty"`
}

func (w *World) objectiveMet(p *c.Player, q c.Quest) bool {
	switch q.Objective.Quest_type {
	case "have_item":
		it, ok := w.Items[q.Objective.Target]
		return ok && it.Owner == p.Name
	case "defeat_npc":
		npc, ok := w.NPCs[q.Objective.Target]
		return ok && npc.Room == ""
	}
	return false
}

func (w *World) Quests(p *c.Player, _ string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target != "" {
		p.ReplyErr(410, "IN_COMBAT")
		return
	}
	ids := make([]string, 0, len(p.Quests))
	for id := range p.Quests {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	res := []questsReply{}
	for _, id := range ids {
		r := questsReply{QuestID: id, Status: p.Quests[id]}
		if r.Status == "active" {
			if w.objectiveMet(p, w.Game.Quests[id]) {
				r.Progress = "1/1"
			} else {
				r.Progress = "0/1"
			}
		}
		res = append(res, r)
	}
	b, _ := json.Marshal(res)
	p.Reply("OK " + string(b))
}

func (w *World) completeQuest(p *c.Player, id string, q c.Quest) {
	if q.Objective.Quest_type == "have_item" {
		if it, ok := w.Items[q.Objective.Target]; ok {
			it.Owner, it.Room = "", it.Home
		}
	}
	given := false
	if it, ok := w.Items[q.Reward]; ok && it.Owner == "" && it.Room == "" {
		it.Owner = p.Name
		given = true
	}
	p.Quests[id] = "completed"
	slog.Info("quest completed", "player", p.Name, "quest", id, "reward", q.Reward, "given", given)

	b, _ := json.Marshal(questReply{id, q.Description, q.Reward, "completed"})
	p.Reply("OK " + string(b))
}

func (w *World) Complete(p *c.Player, input string) {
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

	ids := make([]string, 0, len(w.Game.Quests))
	for id := range w.Game.Quests {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		q := w.Game.Quests[id]
		if q.Owned != npc.ID || p.Quests[id] != "active"{
			continue
		}
		if !w.objectiveMet(p, q) {
			p.ReplyErr(407, "OBJECTIVE_NOT_MET")
			return
		}
		w.completeQuest(p, id, q)
		return
	}
	p.ReplyErr(406, "NO_QUEST_AVAILABLE")
}