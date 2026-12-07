*This activity has been created as part of the 42 curriculum by comoulin, padrover, sboucard.*

# TAP — The Answer Protocol

A shared-world retro text adventure (MUD) written in Go: a TCP server, a CLI client and a GUI client, all speaking the line-based protocol described in **RFC 42TAP**.

## Table of Contents

1. [Description](#description)
2. [Instructions](#instructions)
3. [Architecture](#architecture)
4. [Protocol Implementation](#protocol-implementation)
5. [Combat System](#combat-system)
6. [Quest System](#quest-system)
7. [World Design](#world-design)
8. [Server Logging](#server-logging)
9. [Group Contributions](#group-contributions)
10. [Building and Running](#building-and-running)
11. [Testing](#testing)
12. [Resources](#resources)

---

## Description

TAP is a small multi-user dungeon. Several players connect to the same persistent-feeling world, explore connected rooms, pick up and drop items, talk to NPCs, fight enemies, complete quests and chat with each other in real time.

The goal of the project is to design and implement, in a group:

- a **server** implementing every command and event of RFC 42TAP (`CONNECT`, `LOOK`, `MOVE`, `CHAT`, `TAKE`, `DROP`, `INVENTORY`, `TALK`, `ATTACK`, `STATUS`, `QUEST`, `QUESTS`, `WHO`, `GROUP`, `QUIT`);
- a **CLI client** and a **GUI client** that stay responsive while receiving asynchronous events, and that are interchangeable with the clients of other groups;
- a **static world** (JSON) describing rooms, items, NPCs and quests, validated at load time.

Parts of the gameplay are intentionally left open by the RFC (combat, quests, NPC behaviour). Our choices are described and justified in the dedicated sections below.

### Features

- Multiplayer: rooms, presence events, global / room / group chat, groups with invitations.
- Unique item instances (no duplication), referenced by ID **or** display name, case-insensitive, multi-word names supported.
- NPCs with dialogue (including dialogue that depends on quest progress).
- Turn-based combat with counter-attacks, `DEFEND`, `FLEE`, respawn, and respawning enemies.
- Data-driven quest system with per-player progress and rewards.
- World validation at startup (exits, references, quests, rewards).
- Structured JSON logging, rate limiting and graceful disconnect handling.

---

## Instructions

Requirements: **Go** (version given in `go.mod`) and `make`.

```bash
make install        # download dependencies / build everything
make run-server     # start the server (default port 4242)
make run-client     # start the CLI client
make run-client-gui # start the GUI client
make lint           # go vet + gofmt check
make clean          # remove build artefacts
make help			# give the differents commands
```

See [Building and Running](#building-and-running) for the details of each component and the available options.

---

## Architecture

### Package layout

```
common/     plain data types shared by every layer (Item, NPC, Room, Quest, Player, ...)
gameplay/   the game rules: World state, items, NPCs, combat, quests, world loading/validation
server/     TCP server, command dispatcher, handlers (chat, groups, connection management)
proto/      line parsing / formatting helpers used by the clients
main.go     CLI client
GUI/        GUI client: HTTP <-> TCP bridge (main.go) and web interface (web/index.html)
```

Dependencies go in a single direction: `server → gameplay → common`. `gameplay` knows nothing about sockets or about `Server`; it only talks to a `*common.Player` through its `Reply`, `ReplyErr` and `Event` methods.

### Dispatcher / router

Every connection is handled by `handlePlayer`, which reads one line at a time and calls `dispatch`. The dispatcher:

1. applies the per-connection rate limit,
2. parses the line (`parseline`: UTF-8 check, control-character rejection, alphabetic command name),
3. looks the command up in a **handler table** (asked by RFC :`map[string]Command`, each entry holding the handler and a `NeedLog` flag),
4. refuses commands that need an authenticated player before `CONNECT`,
5. calls the handler.

We chose a table-based dispatcher over inline handling because adding a command is one `Register` call, and authentication and error handling are enforced in a single place. Gameplay commands are plugged in with a small adapter, `game((*gameplay.World).Take)`, which turns a `World` method into a handler without `gameplay` importing `server`.

### Concurrency model

- **One goroutine per connection** reads and dispatches commands.
- **One writer goroutine per connection** (`WriteLoop`) drains a bounded channel (`Out`, 64 lines). `Send` is **non-blocking**: if the queue is full the client is considered too slow and is disconnected, so one stuck client can never freeze the server or delay a broadcast.
- **One global mutex** (`World.mu`) protects the whole game state (players, items, NPCs, quests, combat). Every public `World` method takes it with `Lock` + `defer Unlock`; internal helpers never lock (Go mutexes are not reentrant), so there is no deadlock. We preferred this to per-object locks because a single action (an attack, a quest completion) touches several objects at once, and a single lock rules out lock-ordering bugs. Commands are very short, so contention is negligible at this scale.
- **Per-player mutex** (`Player.Mu`) only protects the fields read from other goroutines (`Name`, `Room`, `Group`, `Invites`), through accessors (`GetRoom`, `SetGroup`, ...). Lock order is always `World.mu` then `Player.Mu`, never the opposite.
- Because `Send` never blocks, it is safe to reply and push events while holding the world lock.
- Items have a **single source of truth**: an `ItemInstance` stores its own location (`Room` or `Owner`). Nothing else duplicates it, so an item cannot exist twice by construction, and two players taking the same item at the same time is resolved by the mutex (exactly one succeeds).
- Enemy respawn does not use a background goroutine: it is evaluated lazily at the start of every command (see [Combat System](#combat-system)), which keeps the code deterministic and easy to test with an injectable clock.

### Disconnect handling

On `QUIT` or a network error the server first **removes the player state** (`World.RemovePlayer`, which also drops the player's items back on the floor of their last room), and only then broadcasts the `LEAVE` events and the updated player count. `RemovePlayer` is idempotent, so a `QUIT` followed by a TCP close is harmless.

### Limits

- Maximum line length: 1024 bytes (`ERR 400 LINE_TOO_LONG`).
- Rate limit: 20 commands per second per connection (`ERR 902 RATE_LIMITED`).
- Player names: 1 to 16 letters, digits or `_`, unique case-insensitively.

---

## Protocol Implementation

The server follows RFC 42TAP. The deviations and design decisions below are the only places where we go beyond or interpret it.

### Additional commands

| Command | Purpose |
|---|---|
| `COMPLETE <npc>` | Turn in an active quest to its quest-giver (see [Quest System](#quest-system)). |
| `DEFEND` | Halve the damage of the next counter-attack. |
| `FLEE` | Leave the current combat. |

The RFC explicitly allows such additions (sections 6.1.1 and 6.1.2). Clients that do not know them keep working: they simply never send them.

### Additional or interpreted error codes

| Code | Message | Used for |
|---|---|---|
| 301 | `NO_EXIT` | Unknown or blocked direction (RFC). |
| 400 | `MALFORMED`, `UNKNOWN_CMD`, `BAD_ARGUMENTS`, `LINE_TOO_LONG` | Invalid input. |
| 403 | `NOT_CONNECTED` | Command sent before `CONNECT`. |
| 407 | `OBJECTIVE_NOT_MET` | `COMPLETE` while the quest objective is not fulfilled. |
| 408 | `NOT_IN_COMBAT` | `FLEE` / `DEFEND` while not in combat. |
| 902 | `RATE_LIMITED` | More than 20 commands in one second. |

### Interpretations of the RFC

- **Item not takeable / in another room** → `ERR 404 ITEM_NOT_FOUND`. The RFC has no dedicated code, and from the player's point of view the item is simply not there.
- **`ATTACK` result**: `OK {"attacker_hp":..,"target_hp":..,"damage":..,"status":..}`. In addition to the RFC value `combat`, `status` can be `victory` (the NPC died) or `dead` (the player was defeated and respawned).
- **`STATUS`**: `status` is `healthy` or `combat`, derived from the player's current target.
- **`QUEST <npc>`** accepts the quest and answers with status `active` (the RFC example shows `available`; there is no accept command, so acceptance is implicit).
- **JSON formatting**: all JSON replies are produced with `encoding/json` (compact, no spaces after `:` and `,`). They are equivalent JSON to the RFC examples. Empty lists are always `[]`, never `null`.
- **`TALK`** answers with the plain-text form `OK <dialogue>` from the RFC (the examples in the subject show a JSON object; we follow the RFC text).
- **Name uniqueness** is case-insensitive: `Alice` and `alice` are the same player (`ERR 201 NAME_IN_USE`).
- **Multi-word arguments**: everything after the command name is passed as one argument, so `TAKE Guard's sword` works.
- **Movement events** (`PRESENCE LEAVE` / `PRESENCE ENTER`) are sent to the *other* players of the old and new rooms only. Respawns also generate them.

---

## Combat System

Combat is **turn-based and driven by player commands**: every action of the player is one round, followed by the reaction of the enemy. No timer thread is involved, so combat is deterministic and fully testable.

### Rules

- Players start with **100 HP** (`MaxHP = 100`).
- Only NPCs flagged `"hostile": true` can be attacked (`ERR 405 NPC_NOT_HOSTILE` otherwise). The target must be in the same room (`ERR 404 NPC_NOT_FOUND`).
- `ATTACK <npc>` opens the combat (the player's `Target` is set) **and** strikes in the same command. Attacking another NPC switches the target.
- **Initiative**: fixed — the player always acts first, then the enemy counter-attacks if it is still alive.

### Damage formulas

```
player_atk = 10 + best "atk" among carried items
player_def = best "def" among carried items

damage(atk, def) = max(1, atk - def / 2)

player hits NPC:  npc.hp    -= damage(player_atk, npc.def)
NPC hits player:  player.hp -= damage(npc.atk, player_def)
```

Equipment is not equipped explicitly: the best weapon and the best armour in the inventory count, which means stats are derived from the single source of truth (item locations) and cannot get out of sync. There are no critical hits.

### Additional commands

- **`DEFEND`**: the next counter-attack is halved (minimum 1 damage). The effect is consumed by that counter-attack.
- **`FLEE`**: ends the combat immediately (always succeeds). `ERR 408 NOT_IN_COMBAT` if the player is not fighting. The enemy keeps the HP it had.
- **`MOVE` during combat** ends the combat (the target is cleared), so a player never stays "in combat" with an enemy that is no longer in the room.

### Death and respawn

- A player reaching 0 HP **respawns in `room.start` with `MaxHP / 2` HP**. Their inventory and quests are kept. The other players of both rooms receive the presence events.
- An enemy reaching 0 HP is removed from its room, and **every player who was targeting it leaves combat**. Their kill is recorded per player (needed by `defeat_npc` quests).
- **Enemy respawn**: a dead hostile NPC reappears in its home room with full HP after **30 seconds, only if no player is in that room**. If someone is there, it waits. Wounded hostile NPCs also regenerate fully when their room is empty, which prevents attack-flee-return exploits. This is evaluated at the beginning of every command, so no background goroutine is needed.

### Logging and broadcast

Each combat round is logged (`INFO`, event `combat`) with player, NPC, damage, remaining HP and status. The result is returned to the attacker, and presence changes (respawn) are broadcast to the rooms concerned.

### Balance

Enemies have different stats (goblin 50 HP, ogre 120 HP, fire elemental 100 HP, final boss 10000 HP). Weapons and armour are available in the world so each enemy can be beaten with appropriate equipment.

---

## Quest System

Quests are **data-driven**: they are described in `map.json` and no quest logic is hard-coded.

```json
"quest.kill_goblin": {
  "description": "Kill the goblin and rescue the villager",
  "owned": "npc.scared_one",
  "objective": { "quest_type": "defeat_npc", "target": "npc.gobelin" },
  "reward": "<item id>"
}
```

### Progression

Quest progress is stored **per player** (`quest id → status`). Definitions are shared and read-only; nothing else is stored.

| State | Meaning |
|---|---|
| *(none)* | The quest is available but not taken. |
| `active` | Taken with `QUEST <npc>`. |
| `completed` | Validated with `COMPLETE <npc>`. |

The progress shown by `QUESTS` (`0/1`, `1/1`) is **derived** from the world at request time instead of being stored, so it cannot become inconsistent.

### Objective types

- **`defeat_npc`**: fulfilled when *this player* has defeated the target NPC (kills are recorded per player, so the quest stays valid even after the enemy respawns).
- **`have_item`**: fulfilled when the player carries the target item.

### Completion and validation

Completion is **manual and explicit**: the player goes back to the quest-giver and sends `COMPLETE <npc>`. The server validates, in this order: the NPC is present, the player has an active quest from that NPC (`ERR 406 NO_QUEST_AVAILABLE`), the objective is met (`ERR 407 OBJECTIVE_NOT_MET`). Everything happens atomically under the world lock.

We chose a dedicated command rather than automatic completion because the player decides when to hand an item in, and `QUEST` stays free of side effects.

### Items handed in

For `have_item` quests, the item is returned to **the room where it originally spawned** (not destroyed). Items are unique instances, so this lets several players do the same quest one after the other.

### Rewards

The reward is the **ID of an item** that exists in the item list but is placed in no room, so it is only obtainable through its quest. Since items are unique, the reward goes to the **first player** who completes the quest. Later players still complete the quest, but the reward is no longer available (the server never takes an item away from another player). Rewards are validated at load time: the item must exist, be unplaced, and not be shared by two quests.

### Quest-aware NPCs

An NPC can say different things depending on the player's progress (`quest_dialogue`: *not started / active / objective met / completed*), so a quest-giver reacts to the player who talks to them and not to the world as a whole. Different players talking to the same NPC can get different answers.

### Quests are individual

Groups are used for chat and invitations only; quest progress and rewards are never shared inside a group.

---

## World Design

The world is loaded from `gameplay/map.json` at startup and **validated** (`LoadGame` → `Validate`): the start room exists, every exit leads to an existing room, every referenced item/NPC exists, quests reference valid NPCs and items, hostile NPCs have HP, rooms have names. Unknown JSON fields are rejected. The server refuses to start on invalid data.

### Layout

```
                      [Bonus room]
                           |
 [Final zone] --- [Broken house] --- [Forest (start)]
      |                                    |
 [Farming zone]                         [Road]
      |                                    |
   [Bridge] ------------------------- [Village] --- (Candy shop)
      |
 [Monkey field]
```

- **10 rooms.** The main **loop** is Forest → Broken House → Final Zone → Farming Zone → Bridge → Village → Road → Forest, so there is no dead-end line.
- **Optional branches**: the bonus room (north of the forest), the candy shop (south of the village) and the monkey field (south of the bridge).
- The starting room is `room.start` (the forest). It is also the respawn point.

### NPC roles

| NPC | Role |
|---|---|
| Scared Villager | Quest-giver (`kill_goblin`); his dialogue changes with quest progress. |
| Xavier (mayor) | Quest-giver (`kill_final_boss`); special dialogue effect. |
| Feeftea Scents (merchant) | Quest-giver (`bring_back_the_coin`), shop owner. |
| Monkeys Baseball Team | Dialogue only (flavour). |
| Sachou (goblin) | Easy enemy, on the road. |
| Coco (ogre), Polo (fire elemental) | Stronger enemies in the farming zone. |
| BOSS | Final enemy, in the final zone. |

### Items

| Item | Effect |
|---|---|
| Broken Sword | Weak weapon (+2 atk), starting room. |
| 'Broken' Sword | Joke item with enormous attack, starting room. |
| Guard's sword | Good weapon (+30 atk), candy shop. |
| Guard's armor | Armour (+20 def), candy shop. |
| Healing potion | Consumable, candy shop. |
| Lost Lucky Penny | Quest item, bridge. |
| Baseball bat | Flavour item, monkey field. |

Quest reward items are defined in `map.json` but placed in no room.

### Data format

JSON, keyed directly by canonical IDs (`room.start`, `item.penny`, `npc.gobelin`, `quest.kill_goblin`), so the protocol IDs and the data IDs are the same string.

---

## Server Logging

Logging uses Go's standard `log/slog` with the **JSON handler**, one JSON object per line, on **standard output**. Each record has a precise timestamp (`time`), a level (`level`: `DEBUG`, `INFO`, `WARN`, `ERROR`), a message (`msg`) and structured attributes.

Example:

```json
{"time":"2026-12-04T10:15:02.314+01:00","level":"INFO","msg":"command","player":"alice","ip":"::1","cmd":"TAKE","args":"Healing potion","valid":true}
{"time":"2026-12-04T10:15:02.314+01:00","level":"INFO","msg":"response","player":"alice","ip":"::1","line":"OK taken=item.potion"}
```

### What is logged

| Event | Level | Message / key attributes |
|---|---|---|
| Connection opened / closed | INFO | `Player Connected`, `Player disconnected` (ip, player, duration in ms) |
| Login | INFO | `player logged in` |
| Every received command | INFO | `command` (player, ip, cmd, args, valid) |
| Every response sent | INFO | `response` (player, ip, line) |
| Every error sent | WARN | `error response` (code, line) |
| Asynchronous events pushed | DEBUG | `event` |
| Combat round | INFO | `combat` (player, npc, damage, npc hp, status) |
| Quest completion and reward | INFO | `quest completed` (player, quest, reward, given) |
| NPC special effects | INFO | `npc effect` |
| Slow client disconnected | WARN | `queue full` |
| Line too long / read errors | WARN / INFO | `Line too long`, `read ended` |
| Rate limit exceeded | WARN | `command error` followed by `ERR 902` |
| Fatal startup problem | ERROR | `server stopped` (reason) |

Item movements, NPC interactions, combat results and quest events are all visible through the command/response records and the dedicated gameplay records above.

### Output and monitoring

Logs go to stdout, so they can be redirected, rotated or piped by the operator:



### Detecting abuse

- **Command flooding**: each connection is limited to 20 commands per second. Excess commands are refused with `ERR 902 RATE_LIMITED` and logged at WARN level with the player and IP; many such lines for one IP reveal a flooding client.
- **Rapid connections**: connection records carry the IP and a timestamp, so repeated connects from one IP are easy to count with `jq`.
- **Slow or stuck clients**: a client whose output queue overflows is disconnected and logged (`queue full`).
- **Malformed input**: invalid lines, oversized lines and unknown commands are answered with `ERR 400` and logged.

Logging stays cheap: structured records are written synchronously but are small, never hold a network write, and the player's socket writes are decoupled from the game logic through the per-connection queue.

---

## Group Contributions

| Member | Responsibilities |
|---|---|
| **comoulin (Corentin)** | **Gameplay**: world loading and validation, world data (rooms, connections, items, NPCs, quests), item and inventory system with unique instances and name/ID resolution, NPCs and dialogue (including quest-aware dialogue), combat (damage, HP, counter-attacks, respawn, `FLEE`, enemy respawn), quest and reward system (`QUEST`, `QUESTS`, `COMPLETE`), movement and presence events, gameplay tests. |
| **padrover (Paul)** | server / network layer: TCP server and socket handling, connection/disconnection management, RFC command parsing and validation, command dispatcher, connected players and sessions, event broadcast (`toAll()`, `toRoom()`, `toGroup()`), chat (`CHAT GLOBAL/ROOM/GROUP`), groups (`GROUP CREATE/INVITE/JOIN/LEAVE`), `CONNECT`, `QUIT`, `WHO`, per-player write queue, rate limiting, structured JSON logging. |
| **sboucard (Sacha)** | **GUI client**: HTTP ↔ TCP bridge in Go (`/connect`, `/cmd`, `/events` Server-Sent Events, `/disconnect`), web interface (`index.html`): connection screen, room view with images, compass, items / NPCs / players, inventory panel with `TAKE` / `DROP`, all action buttons, HP bar, Global / Room / Group chat and log panes, group controls, reply-to-command matching (`pending` queue) and ordered sending, display names loaded from `map.json`, error handling. |

---

## Building and Running

The project is built with **Go modules** and a **Makefile**.

### Targets

| Target | Description |
|---|---|
| `make install` | Fetch dependencies and compile all components. |
| `make run-server` | Run the server. |
| `make run-client` | Run the CLI client. |
| `make run-client-gui` | Run the GUI client. |
| `make lint` | `go vet ./...` and `gofmt -l` check. |
| `make clean` | Remove binaries and build cache of the project. |
| `make help` | Dysplay the differents commands. |

### Server

```bash
cd server
go run . <port>          # e.g. go run . 4242
```

The world file is read from `../gameplay/map.json`, so the server must be started from the `server/` directory (the Makefile target does this). The server prints its logs as JSON on standard output and stops cleanly on `Ctrl+C`.

### CLI client

```bash
go run . -host localhost -port 4242 -name alice
```

`-name` is required. The default host is `localhost` and the default port `4242`. The client waits for the server greeting (`OK hello proto=1`), sends `CONNECT` itself, then reads your input and the server events concurrently, so asynchronous events appear while you type. The CLI is a **user-friendly translator**: you type `take herbs` or `TALK Sachou` and `proto.Translate` converts it to the RFC packet.

### GUI client

The GUI is **web-based** (HTML, CSS and JavaScript in a single `index.html`, no framework). A browser cannot open a raw TCP socket, so the page talks to a small local **HTTP bridge** written in Go (`GUI/main.go`), which relays to the TCP server:

```
browser (index.html)  --HTTP POST-->  bridge (GUI/main.go)  --TCP line-->  TAP server
                      <---- SSE -----                       <---- line ---
```

| Endpoint | Role |
|---|---|
| `GET /` | Serves the files of `GUI/web/` (the page, the room images and `map.json`). |
| `POST /connect` | Opens the TCP connection, waits for `OK hello`, sends `CONNECT <pseudo>` (answers `409` if the name is taken, `400` if invalid, `502` if the server is unreachable). |
| `POST /cmd` | Sends one RFC command line to the server (`401` if not connected, `400` if empty or containing a line break, max 1024 bytes). |
| `GET /events` | Server-Sent Events stream carrying every line sent by the server (replies and `EVT` events), so the interface stays responsive. |
| `POST /disconnect` | Closes the TCP connection. |

#### Running it

```bash
make run-client-gui
# or, by hand (must be started from GUI/ so that the web/ folder is found):
cd GUI
go run . -port 8080 -tapHost localhost -tapPort 4242
```

Then open <http://localhost:8080>, type a name and click **CONNECTION**. One bridge holds **one** player: to play with two GUI players on the same machine, start a second bridge on another port (`go run . -port 8081`) and open <http://localhost:8081>. Use a single browser tab per bridge (all tabs would share the same event stream).

The display names are read from `GUI/web/map.json`, a **symbolic link** to `gameplay/map.json` (`ln -s ../../gameplay/map.json GUI/web/map.json`), so the GUI always uses the same world file as the server.

#### Features

- Connection screen with a clear message for each case (connected, name taken, invalid name, server unreachable); the event stream is opened only after a successful `/connect`, and the room is loaded automatically.
- Room view: image (chosen from the room ID, with a default image), name, description, exits as a compass (extra directions such as `up` are shown under it), items to pick up, players present and NPCs present.
- For each NPC: `TALK`, `ATTACK` and `QUEST` buttons. Dialogue, combat results, status, quests and `WHO` are shown in a single response area.
- Inventory panel (button `INVENTORY`): click an item to `DROP` it.
- Buttons for `LOOK`, `INVENTORY`, `STATUS`, `WHO`, `QUESTS`, `QUIT`; HP bar (`<progress>`) updated from `STATUS`.
- Separate **Global / Room / Group** chat panes (send with the button or the Enter key) and a separate **log** pane for presence and group events.
- Group controls: create, invite, join, leave.
- Counters for players in the room (from `LOOK`) and on the server (from `EVT STATS`).
- Items and NPCs are shown by **display name** (`Broken Sword`, `Sachou`) while the commands always send the **ID** (`TAKE item.bsword`).

#### Design choices

**Matching replies to commands.** `OK` / `ERR` lines do not say which command they answer, and some replies cannot be told apart by their content (`OK` alone, `ERR 404 ...`). The GUI keeps a FIFO queue (`pending`) of the command names it has sent: every `OK` / `ERR` line removes the first entry, which is the command it answers; `EVT` lines never touch the queue. This works because the bridge uses a single TCP connection and the server answers commands in order. `onMessage` then dispatches on the command name (`LOOK` → room view, `INVENTORY` → inventory panel, …) instead of guessing from the payload.

**Keeping the queue in sync.**
- If `/cmd` fails (HTTP error) or the bridge is unreachable, the command never reaches the server, so it is removed from the queue (`pop`).
- Commands are **sent one after the other** (each `fetch` waits for the previous one through a promise chain, `lastSend`). Without this, two fast clicks produce two parallel HTTP requests handled by two goroutines in the bridge, which could reach the server in a different order than the queue.
- On `QUIT` the queue is emptied and the event stream is closed.

**Automatic refresh.**

| After | The GUI sends |
|---|---|
| successful `/connect` | `LOOK` |
| `MOVE`, `TAKE`, `DROP` | `LOOK` and `INVENTORY` |
| `ATTACK` | `STATUS` (to update the HP bar) |
| `EVT ROOM PRESENCE ENTER/LEAVE` | `LOOK` (to update the players present) |

**Interchangeability with other servers.** The RFC and the subject sometimes disagree; the GUI accepts both forms:
- `TALK`: plain text (`OK Welcome!`, RFC) or JSON (`OK {"npc":..,"dialogue":..}`, subject);
- `WHO`: `OK players=3` (RFC) or `OK {"room":[..],"server":3}` (subject).

When `map.json` is missing or the server uses other IDs, the GUI simply shows the IDs. Commands always use IDs, which are unique and contain no spaces (`'Broken' Sword` and `Broken Sword` would be ambiguous).

**Error handling.** HTTP errors (`401`, `409`, `502`…) and bridge failures are shown in the status line; `ERR` replies are shown as `<COMMAND> failed: <code> <message>`; a reply that is not valid JSON is reported to the user and logged in the browser console instead of crashing the page.

**Security.** Everything coming from the server or from other players (chat messages, names, descriptions) is inserted with `textContent`, never `innerHTML`, so a chat message containing HTML cannot inject code into other players' pages. The bridge rejects command lines containing `\r` or `\n`, so one HTTP request cannot smuggle several protocol commands.

**Known limitations.**
- `map.json` is public to anyone who can open the GUI, so a curious player can read the whole world (enemy stats, quest rewards). Acceptable for this project, but a real game would have the server send display names instead.
- The extra server commands `DEFEND`, `FLEE` and `COMPLETE` have no button yet. <!-- TODO: remove this line if the buttons are added -->
- The enemy HP is shown as text after each attack, not as a bar: the RFC reply gives the current HP of the target but not its maximum.

---

## Testing

### Automated tests

```bash
go test ./... -race -timeout 30s
```

`-race` is important: it checks the locking of the shared world. `-timeout` turns a deadlock into a test failure instead of a hang. The gameplay tests build a world from the real `map.json`, create players with a buffered output channel, call the gameplay methods directly and read the replies from that channel, so no network is needed. The tests cover:

- world loading and validation errors;
- item resolution (ID, display name, case, spaces, multi-word names) and `TAKE` / `DROP` / `INVENTORY`, including two players taking the same item at once (exactly one succeeds);
- NPC resolution, `TALK`, dead NPCs, quest-aware dialogue;
- combat: damage formula, counter-attack, kill and respawn, enemy respawn with an injected clock;
- quests: accept, progress, completion, reward uniqueness.

### Testing multiplayer manually

Start the server, then open several terminals:

```bash
# terminal 1
make run-server
# terminals 2 and 3 (CLI client)
go run . -name alice
go run . -name bob
```

Raw protocol access also works with any TCP tool, which is useful to check strict RFC compliance and malformed input:

```bash
nc localhost 4242
CONNECT alice
LOOK
```

Things to check:

1. **Presence and chat**: `alice` and `bob` in the same room see each other's `EVT ROOM PRESENCE ENTER/LEAVE`. `CHAT GLOBAL`, `CHAT ROOM` and `CHAT GROUP` reach the right audience. `WHO` and `EVT STATS players=N` follow connections.
2. **Unique names**: connecting a second `Alice` / `alice` gives `ERR 201 NAME_IN_USE`.
3. **Items**: both players `TAKE` the same item at the same time — only one gets `OK taken=...`, the other `ERR 404 ITEM_NOT_FOUND`. `DROP` makes it available again. Disconnecting a player drops his items in his room.
4. **Disconnects**: closing a client abruptly produces a `LEAVE` event for the others and a lower player count.
5. **Robustness**: empty lines, unknown commands, lines over 1024 bytes and more than 20 commands per second give protocol-compliant `ERR` replies and WARN logs, and never crash the server.

### Testing combat

1. Go to the road (`MOVE south` from the forest) and `ATTACK Sachou` without equipment: check the JSON reply (`attacker_hp`, `target_hp`, `damage`, `status: "combat"`), then `STATUS` shows `combat`.
2. Fetch a weapon and armour (`TAKE` in the forest and the shop) and repeat: the damage rises and the counter-attack falls.
3. `DEFEND` before an attack: the counter-attack is halved. `FLEE` ends the combat (`STATUS` shows `healthy`); `FLEE` outside combat gives `ERR 408`.
4. Kill the goblin: `status: "victory"`, he disappears from `LOOK`. Wait 30 seconds with nobody in the room, walk back in: he is there again with full HP.
5. Let a strong enemy kill you: you reappear in the forest with half of your HP and your inventory.
6. With two players attacking the same enemy, only one delivers the final blow and both leave combat.
7. `ATTACK` on a non-hostile NPC (`ERR 405`) or on an NPC in another room (`ERR 404`).

### Testing quests

1. `QUEST Scared Villager` on the road: `OK {... "status":"active"}`; `QUESTS` lists it with `progress: "0/1"`.
2. `COMPLETE Scared Villager` before killing the goblin: `ERR 407 OBJECTIVE_NOT_MET`.
3. Kill the goblin, `QUESTS` shows `1/1`, `COMPLETE Scared Villager` returns `status: "completed"` and the reward is in `INVENTORY`.
4. A second player completing the same quest still gets `completed`, but the unique reward is not duplicated.
5. `have_item` quest: take the penny on the bridge, `COMPLETE Feeftea Scents` in the shop; the penny goes back to the bridge, so another player can repeat the quest.
6. `QUEST` / `COMPLETE` with no quest available or with the wrong NPC: `ERR 406` / `ERR 404`.
7. The villager's dialogue changes between the *not started*, *active*, *objective met* and *completed* states, and differs between two players in different states.

---

## Resources

### References

- RFC 42TAP — *The Answer Protocol* (the protocol specification provided with the subject).
- RFC 2119 — Key words for use in RFCs: <https://datatracker.ietf.org/doc/html/rfc2119>
- RFC 5234 — ABNF: <https://datatracker.ietf.org/doc/html/rfc5234>
- RFC 793 — Transmission Control Protocol: <https://datatracker.ietf.org/doc/html/rfc793>
- RFC 3629 — UTF-8: <https://datatracker.ietf.org/doc/html/rfc3629>
- Go documentation — `sync` (Mutex): <https://pkg.go.dev/sync>
- Go documentation — `net`: <https://pkg.go.dev/net>
- Go documentation — `log/slog`: <https://pkg.go.dev/log/slog>
- Go documentation — `encoding/json`: <https://pkg.go.dev/encoding/json>
- Effective Go: <https://go.dev/doc/effective_go>
- Go Blog — *Introducing the Go Race Detector*: <https://go.dev/blog/race-detector>
- Go Blog — *Share Memory By Communicating*: <https://go.dev/blog/codelab-share>
- Go documentation — `net/http`: <https://pkg.go.dev/net/http>
- MDN — Server-sent events / `EventSource`: <https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events>
- MDN — Fetch API: <https://developer.mozilla.org/en-US/docs/Web/API/Fetch_API>
- MDN — Using promises: <https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Using_promises>
- MDN — `Node.textContent` (and why it is safer than `innerHTML`): <https://developer.mozilla.org/en-US/docs/Web/API/Node/textContent>
- MDN — CSS grid layout: <https://developer.mozilla.org/en-US/docs/Web/CSS/CSS_grid_layout>
- Background on MUDs (Multi-User Dungeons) and text adventures.
