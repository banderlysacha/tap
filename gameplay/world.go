package gameplay

import (
	c "main/common"
)



func NewWorld(g *Game) *World {
	w := &World{
		Game:    g,
		Items:   make(map[string]*ItemInstance, len(g.Items)),
		NPCs:    make(map[string]*NPCInstance, len(g.NPCs)),
		Players: make(map[string]*c.Player),
	}

	for id := range g.Items {
		def := g.Items[id]
		w.Items[id] = &ItemInstance{ID: id, Def: &def}
	}

	for roomID, room := range g.Rooms {
		for _, itemID := range room.List_item {
			w.Items[itemID].Room = roomID
			w.Items[itemID].Home = roomID
		}
		for _, npcID := range room.Spawns.NPC_type {
			def := g.NPCs[npcID]
			w.NPCs[npcID] = &NPCInstance{
				ID:    npcID,
				Def:   &def,
				Room:  roomID,
				HP:    def.Stats.Hp,
				MaxHP:    def.Stats.Hp,
				Home:  roomID,
			}
		}
	}
	return w
}