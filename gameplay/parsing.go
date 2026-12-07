package gameplay


import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

func (g *Game) Validate() error {
	if _, ok := g.Rooms["room.start"]; !ok {
		return errors.New("room 'start' is missing")
	}

	for id, room := range g.Rooms {
		exits := room.Exits
		for dir, target := range exits {
			if target == "" {
				continue
			}
			if _, ok := g.Rooms[target]; !ok {
				return fmt.Errorf("room %q: exit %s to %q doesn't exist", id, dir, target)
			}
		}
		for _, itemID := range room.List_item {
			if _, ok := g.Items[itemID]; !ok {
				return fmt.Errorf("room %q: item %q unknown", id, itemID)
			}
		}
		for _, npcID := range room.Spawns.NPC_type {
			if _, ok := g.NPCs[npcID]; !ok {
				return fmt.Errorf("room %q: NPC %q unknown", id, npcID)
			}
		}

		for qid, q := range g.Quests {
			if _, ok := g.NPCs[q.Owned]; !ok {
				return fmt.Errorf("quest %q: owner %q unknown", qid, q.Owned)
			}
			switch q.Objective.Quest_type {
			case "defeat_npc":
				if _, ok := g.NPCs[q.Objective.Target]; !ok {
					return fmt.Errorf("quest %q: NPC target %q unknown", qid, q.Objective.Target)
				}
			case "have_item":
				if _, ok := g.Items[q.Objective.Target]; !ok {
					return fmt.Errorf("quest %q: item target %q unknown", qid, q.Objective.Target)
				}
			default:
				return fmt.Errorf("quest %q: type %q unknown", qid, q.Objective.Quest_type)
			}
		}
		for id, n := range g.NPCs {
			if n.Hostile && n.Stats.Hp <= 0 {
				return fmt.Errorf("NPC hostile %q without HP", id)
			}
		}
		for id, r := range g.Rooms {
			if r.Name == "" {
				return fmt.Errorf("room %q without name", id)
			}
		}
	}
	return nil
}

func LoadGame(path string) (*Game, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s: %w", path, err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var game Game
	if err := dec.Decode(&game); err != nil {
		var syn *json.SyntaxError
		var typ *json.UnmarshalTypeError
		switch {
		case errors.As(err, &syn):
			return nil, fmt.Errorf("invalid JSON at octet %d: %w", syn.Offset, err)
		case errors.As(err, &typ):
			return nil, fmt.Errorf("wrong type for %q (wanted %s, received %s)", typ.Field, typ.Type, typ.Value)
		}
		return nil, fmt.Errorf("decode from %s: %w", path, err)
	}

	if err := game.Validate(); err != nil {
		return nil, fmt.Errorf("invalid datas: %w", err)
	}
	return &game, nil
}
