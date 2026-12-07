package gameplay

import (
	c "main/common"
	"sync"
)

type ItemInstance struct {
	ID    string
	Def   *c.Item
	Room  string
	Owner string
	Home string
}


type NPCInstance struct {
	ID   string
	Def  *c.NPC
	Room string
	HP   int
	MaxHP int
	Home string
}

type Game struct {
	Rooms  map[string]c.Room  `json:"world"`
	Items  map[string]c.Item  `json:"items"`
	NPCs   map[string]c.NPC   `json:"npcs"`
	Quests map[string]c.Quest `json:"quests"`
}


type World struct {
	mu      sync.Mutex
	Game    *Game
	Items   map[string]*ItemInstance
	NPCs    map[string]*NPCInstance
	Players map[string]*c.Player
}
