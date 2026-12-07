package common

import (
	"net"
	"sync"
	"time"
)
 


type Objective struct {
	Quest_type string `json:"quest_type"`
	Target     string `json:"target"`
}

type Quest struct {
	Description string    `json:"description"`
	Owned       string    `json:"owned"`
	Objective   Objective `json:"objective"`
	Reward      string    `json:"reward"`
}

type Spawns struct {
	NPC_type []string `json:"npc_type"`
}

type Room struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Exits       map[string]string `json:"exits"`
	List_item   []string          `json:"list_items"`
	Spawns      Spawns            `json:"spawns"`
}

type Stats struct {
	Hp  int `json:"hp"`
	Atk int `json:"atk"`
	Def int `json:"def"`
}

type Item struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Stats       Stats  `json:"stats"`
	Obtainable  bool   `json:"obtainable"`
}

type QuestLine struct {
	Quest  string   `json:"quest"`
	Status string   `json:"status"`
	Lines  []string `json:"lines"`
}

type NPC struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Dialogue    []string `json:"dialogue"`
	Hostile     bool     `json:"hostile"`
	Stats       Stats    `json:"stats"`
	QuestDialogue []QuestLine `json:"quest_dialogue"`
}

type Player struct {
	Conn net.Conn
	Ip string

	Recent []time.Time
	Quit bool
	Out chan string
	Done chan struct{}
	Once sync.Once
	Mu 	sync.Mutex
	
	Room string
	Group string
	Invites map[string]bool

	Name 	string
	Target 	string
	HP		int
	MaxHP	int
	Atk		int
	Def		int
	Quests	map[string]string
}




