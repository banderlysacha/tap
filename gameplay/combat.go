package gameplay

import (
	c "main/common"
	"log/slog"
	"encoding/json"
)

func damage(atk, def int) int {
	return max(1, atk-def/2)
}

func (w *World) playerAtk(p *c.Player) int {
	best := 0
	for _, it := range w.itemsOwnedBy(p.Name) {
		best = max(best, it.Def.Stats.Atk)
	}
	return p.Atk + best
}

func (w *World) playerDef(p *c.Player) int {
	best := 0
	for _, it := range w.itemsOwnedBy(p.Name) {
		best = max(best, it.Def.Stats.Def)
	}
	return best
}

func (w *World) kill(npc *NPCInstance) {
	npc.HP, npc.Room = 0, ""
	for _, o := range w.Players {
		if o.Target == npc.ID {
			o.Target = ""
		}
	}
}

type attackReply struct {
	AttackerHP int    `json:"attacker_hp"`
	TargetHP   int    `json:"target_hp"`
	Damage     int    `json:"damage"`
	Status     string `json:"status"`
}

func (w *World) Attack(p *c.Player, target string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	npc, ok := resolveNpc(target, w.npcsInRoom(p.Room))
	if !ok {
		p.ReplyErr(404, "NPC_NOT_FOUND")
		return
	}
	if !npc.Def.Hostile {
		p.ReplyErr(405, "NPC_NOT_HOSTILE")
		return
	}
	p.Target = npc.ID

	dmg := damage(w.playerAtk(p), npc.Def.Stats.Def)
	npc.HP -= dmg
	status := "combat"

	if npc.HP <= 0 {
		w.kill(npc)
		status = "victory"
	} else {
		counter := damage(npc.Def.Stats.Atk, w.playerDef(p))
		p.HP -= counter
		if p.HP <= 0 {
			w.respawn(p)
			status = "dead"
		}
	}
	slog.Info("combat", "player", p.Name, "npc", npc.ID, "damage", dmg, "npc_hp", max(npc.HP, 0), "status", status)
	
	if status == "dead"{
		b, _ := json.Marshal(attackReply{0, max(npc.HP, 0), dmg, status})
		p.Reply("OK " + string(b))
		return
	}
	b, _ := json.Marshal(attackReply{p.HP, max(npc.HP, 0), dmg, status})
	p.Reply("OK " + string(b))
}

func (w *World) respawn(p *c.Player) {
	p.HP = p.MaxHP / 2
	p.Target = ""
	w.relocate(p, "room.start")
}

func (w *World) Flee(p *c.Player, _ string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if p.Target == "" {
		p.ReplyErr(408, "NOT_IN_COMBAT")
		return
	}
	p.Target = ""
	p.Reply("OK target=''")
}

func (w *World) relocate(p *c.Player, dest string) {
	old, name := p.Room, p.Name
	if old == dest {
		return
	}
	p.SetRoom(dest)
	for _, o := range w.Players {
		if o == p {
			continue
		}
		switch o.Room {
		case old:
			o.Event("EVT ROOM PRESENCE LEAVE " + name)
		case dest:
			o.Event("EVT ROOM PRESENCE ENTER " + name)
		}
	}
}