package games

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mafia: 6–12 players. Two mafiosi for 6–8, three for 9–12, one
// detective, one doctor and the remaining townspeople. At night, roles
// act privately. Day discussion ends after a majority is ready; living
// players then vote once (or abstain). Tied night/day votes eliminate no
// one. Mafia wins at parity; town wins if all mafia are eliminated.
// There are no timers that reveal who is acting, and no secret in public
// events. After twenty complete days without a winner the match is drawn.
type mafiaInvestigation struct {
	Seat  int  `json:"seat"`
	Mafia bool `json:"mafia"`
	Round int  `json:"round"`
}
type mafiaChat struct {
	Seat int    `json:"seat"`
	Text string `json:"text"`
}
type mafiaEvent struct {
	Phase      string `json:"phase"`
	Round      int    `json:"round"`
	Eliminated int    `json:"eliminated"`
	Tied       bool   `json:"tied"`
	Tally      []int  `json:"tally,omitempty"`
}
type mafiaState struct {
	Roles         []string             `json:"roles"`
	Alive         []bool               `json:"alive"`
	Phase         string               `json:"phase"`
	Round         int                  `json:"round"`
	Night         []int                `json:"night"`
	DayVotes      []int                `json:"dayVotes"`
	Ready         []bool               `json:"ready"`
	Discussion    []mafiaChat          `json:"discussion"`
	Investigation []mafiaInvestigation `json:"investigation"`
	LastEvent     *mafiaEvent          `json:"lastEvent,omitempty"`
	WinningTeam   string               `json:"winningTeam,omitempty"`
}
type mafiaView struct {
	Turn          int                  `json:"turn"`
	Phase         string               `json:"phase"`
	Round         int                  `json:"round"`
	Alive         []bool               `json:"alive"`
	Role          string               `json:"role,omitempty"`
	Teammates     []int                `json:"teammates,omitempty"`
	Investigation []mafiaInvestigation `json:"investigation,omitempty"`
	MyChoice      *int                 `json:"myChoice,omitempty"`
	MyReady       bool                 `json:"myReady,omitempty"`
	ReadyCount    int                  `json:"readyCount"`
	VoteCount     int                  `json:"voteCount"`
	Discussion    []mafiaChat          `json:"discussion"`
	LastEvent     *mafiaEvent          `json:"lastEvent,omitempty"`
	WinningTeam   string               `json:"winningTeam,omitempty"`
	RevealedRoles []string             `json:"revealedRoles,omitempty"`
	Legal         []Action             `json:"legal"`
}

const mafiaUnchosen = -2
const mafiaAbstain = -1

func mafiaBlankChoices(n int) []int {
	v := make([]int, n)
	for i := range v {
		v[i] = mafiaUnchosen
	}
	return v
}
func newMafia(n int) (Result, error) {
	if n < 6 || n > 12 {
		return Result{}, ErrMove
	}
	m := 2
	if n >= 9 {
		m = 3
	}
	roles := []string{"doctor", "detective"}
	for i := 0; i < m; i++ {
		roles = append(roles, "mafia")
	}
	for len(roles) < n {
		roles = append(roles, "town")
	}
	shuffle(roles)
	s := mafiaState{Roles: roles, Alive: make([]bool, n), Phase: "night", Round: 1, Night: mafiaBlankChoices(n), DayVotes: mafiaBlankChoices(n), Ready: make([]bool, n), Discussion: []mafiaChat{}, Investigation: []mafiaInvestigation{}}
	for i := range s.Alive {
		s.Alive[i] = true
	}
	return mafiaResult(s, nil)
}
func mafiaResult(s mafiaState, winners []int) (Result, error) {
	raw, err := json.Marshal(s)
	return Result{State: raw, Winners: winners}, err
}
func mafiaDecode(raw []byte) (mafiaState, error) {
	var s mafiaState
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, ErrMove
	}
	n := len(s.Roles)
	if n < 6 || n > 12 || len(s.Alive) != n || len(s.Night) != n || len(s.DayVotes) != n || len(s.Ready) != n || s.Round < 1 || s.Round > 20 || len(s.Discussion) > 72 || len(s.Investigation) > 20 {
		return s, ErrMove
	}
	switch s.Phase {
	case "night", "discussion", "vote", "finished":
	default:
		return s, ErrMove
	}
	roles := map[string]int{}
	for i, r := range s.Roles {
		switch r {
		case "mafia", "doctor", "detective", "town":
		default:
			return s, ErrMove
		}
		roles[r]++
		if s.Night[i] < mafiaUnchosen || s.Night[i] >= n || s.DayVotes[i] < mafiaUnchosen || s.DayVotes[i] >= n {
			return s, ErrMove
		}
	}
	expected := 2
	if n >= 9 {
		expected = 3
	}
	if roles["mafia"] != expected || roles["doctor"] != 1 || roles["detective"] != 1 {
		return s, ErrMove
	}
	for _, e := range s.Investigation {
		if e.Seat < 0 || e.Seat >= n || e.Round < 1 || e.Round > s.Round {
			return s, ErrMove
		}
	}
	for _, m := range s.Discussion {
		if m.Seat < 0 || m.Seat >= n || !mafiaTextValid(m.Text) {
			return s, ErrMove
		}
	}
	if s.LastEvent != nil && (s.LastEvent.Eliminated < mafiaAbstain || s.LastEvent.Eliminated >= n || len(s.LastEvent.Tally) != 0 && len(s.LastEvent.Tally) != n) {
		return s, ErrMove
	}
	return s, nil
}
func mafiaTextValid(t string) bool {
	if t == "" || len(t) > 560 || !utf8.ValidString(t) || utf8.RuneCountInString(t) > 180 {
		return false
	}
	for _, r := range t {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func mafiaLiving(s mafiaState) int {
	n := 0
	for _, a := range s.Alive {
		if a {
			n++
		}
	}
	return n
}
func mafiaReadyCount(s mafiaState) int {
	n := 0
	for i, a := range s.Alive {
		if a && s.Ready[i] {
			n++
		}
	}
	return n
}
func mafiaVoteCount(s mafiaState) int {
	n := 0
	for i, a := range s.Alive {
		if a && s.DayVotes[i] != mafiaUnchosen {
			n++
		}
	}
	return n
}
func mafiaLegal(s mafiaState, seat int) []Action {
	legal := []Action{}
	if seat < 0 || seat >= len(s.Alive) || !s.Alive[seat] || s.Phase == "finished" {
		return legal
	}
	switch s.Phase {
	case "night":
		if s.Night[seat] != mafiaUnchosen {
			return legal
		}
		switch s.Roles[seat] {
		case "mafia":
			for i, a := range s.Alive {
				if a && s.Roles[i] != "mafia" {
					legal = append(legal, Action{Kind: "night-vote", To: i})
				}
			}
		case "doctor":
			for i, a := range s.Alive {
				if a {
					legal = append(legal, Action{Kind: "protect", To: i})
				}
			}
		case "detective":
			for i, a := range s.Alive {
				if a && i != seat {
					legal = append(legal, Action{Kind: "investigate", To: i})
				}
			}
		}
	case "discussion":
		count := 0
		for _, m := range s.Discussion {
			if m.Seat == seat {
				count++
			}
		}
		if count < 6 && len(s.Discussion) < 72 {
			legal = append(legal, Action{Kind: "say"})
		}
		if !s.Ready[seat] {
			legal = append(legal, Action{Kind: "ready"})
		}
	case "vote":
		if s.DayVotes[seat] != mafiaUnchosen {
			return legal
		}
		for i, a := range s.Alive {
			if a && i != seat {
				legal = append(legal, Action{Kind: "day-vote", To: i})
			}
		}
		legal = append(legal, Action{Kind: "abstain"})
	}
	return legal
}
func mafiaWinner(s *mafiaState) []int {
	m, c := 0, 0
	for i, alive := range s.Alive {
		if alive {
			if s.Roles[i] == "mafia" {
				m++
			} else {
				c++
			}
		}
	}
	team := ""
	switch {
	case m == 0:
		team = "town"
	case m >= c:
		team = "mafia"
	default:
		return nil
	}
	winners := []int{}
	for i, role := range s.Roles {
		if (team == "mafia") == (role == "mafia") {
			winners = append(winners, i)
		}
	}
	s.Phase = "finished"
	s.WinningTeam = team
	return winners
}
func mafiaTarget(votes []int) (int, bool) {
	idx, max := mafiaAbstain, 0
	tie := false
	for i, n := range votes {
		if n > max {
			idx, max, tie = i, n, false
		} else if n == max && n > 0 {
			tie = true
		}
	}
	if tie {
		return mafiaAbstain, true
	}
	return idx, false
}
func mafiaNightComplete(s mafiaState) bool {
	for i, r := range s.Roles {
		if s.Alive[i] && r != "town" && s.Night[i] == mafiaUnchosen {
			return false
		}
	}
	return true
}
func mafiaResolveNight(s *mafiaState) []int {
	votes := make([]int, len(s.Roles))
	protected := mafiaAbstain
	for i, r := range s.Roles {
		if !s.Alive[i] || s.Night[i] < 0 {
			continue
		}
		target := s.Night[i]
		switch r {
		case "mafia":
			votes[target]++
		case "doctor":
			protected = target
		case "detective":
			s.Investigation = append(s.Investigation, mafiaInvestigation{Seat: target, Mafia: s.Roles[target] == "mafia", Round: s.Round})
		}
	}
	eliminated, _ := mafiaTarget(votes)
	if eliminated == protected {
		eliminated = mafiaAbstain
	}
	if eliminated >= 0 {
		s.Alive[eliminated] = false
	}
	// Deliberately never say whether protection, a tie, or another cause
	// prevented a night elimination, and never expose the night tally.
	s.LastEvent = &mafiaEvent{Phase: "night", Round: s.Round, Eliminated: eliminated}
	if winners := mafiaWinner(s); winners != nil {
		return winners
	}
	s.Phase = "discussion"
	s.Ready = make([]bool, len(s.Roles))
	s.Discussion = []mafiaChat{}
	s.DayVotes = mafiaBlankChoices(len(s.Roles))
	return nil
}
func mafiaResolveDay(s *mafiaState) []int {
	tally := make([]int, len(s.Roles))
	for i, target := range s.DayVotes {
		if s.Alive[i] && target >= 0 {
			tally[target]++
		}
	}
	eliminated, tie := mafiaTarget(tally)
	if eliminated >= 0 {
		s.Alive[eliminated] = false
	}
	s.LastEvent = &mafiaEvent{Phase: "vote", Round: s.Round, Eliminated: eliminated, Tied: tie, Tally: tally}
	if winners := mafiaWinner(s); winners != nil {
		return winners
	}
	if s.Round >= 20 {
		s.Phase = "finished"
		s.WinningTeam = "draw"
		return []int{}
	}
	s.Round++
	s.Phase = "night"
	s.Night = mafiaBlankChoices(len(s.Roles))
	s.Discussion = []mafiaChat{}
	s.Ready = make([]bool, len(s.Roles))
	s.DayVotes = mafiaBlankChoices(len(s.Roles))
	return nil
}
func moveMafia(raw []byte, seat int, a Action) (Result, error) {
	s, e := mafiaDecode(raw)
	if e != nil {
		return Result{}, e
	}
	ok := false
	for _, legal := range mafiaLegal(s, seat) {
		if a.Kind == legal.Kind && a.To == legal.To {
			ok = true
			break
		}
	}
	if !ok || a.From != 0 || a.Suit != "" || (a.Kind != "say" && a.Card != "") {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "night-vote", "protect", "investigate":
		s.Night[seat] = a.To
		if mafiaNightComplete(s) {
			winners := mafiaResolveNight(&s)
			return mafiaResult(s, winners)
		}
	case "say":
		text := strings.TrimSpace(a.Card)
		if !mafiaTextValid(text) {
			return Result{}, ErrMove
		}
		s.Discussion = append(s.Discussion, mafiaChat{Seat: seat, Text: text})
	case "ready":
		s.Ready[seat] = true
		if mafiaReadyCount(s) > mafiaLiving(s)/2 {
			s.Phase = "vote"
		}
	case "day-vote":
		s.DayVotes[seat] = a.To
		if mafiaVoteCount(s) == mafiaLiving(s) {
			winners := mafiaResolveDay(&s)
			return mafiaResult(s, winners)
		}
	case "abstain":
		s.DayVotes[seat] = mafiaAbstain
		if mafiaVoteCount(s) == mafiaLiving(s) {
			winners := mafiaResolveDay(&s)
			return mafiaResult(s, winners)
		}
	}
	return mafiaResult(s, nil)
}
func viewMafia(raw []byte, seat int) (any, error) {
	s, e := mafiaDecode(raw)
	if e != nil {
		return nil, e
	}
	v := mafiaView{Turn: -1, Phase: s.Phase, Round: s.Round, Alive: s.Alive, LastEvent: s.LastEvent, WinningTeam: s.WinningTeam, Discussion: s.Discussion, Legal: []Action{}}
	if s.Phase == "discussion" {
		v.ReadyCount = mafiaReadyCount(s)
	}
	if s.Phase == "vote" {
		v.VoteCount = mafiaVoteCount(s)
	}
	if seat < 0 || seat >= len(s.Roles) {
		return v, nil
	}
	v.Role = s.Roles[seat]
	v.Legal = mafiaLegal(s, seat)
	v.MyReady = s.Ready[seat]
	if v.Role == "mafia" {
		for i, r := range s.Roles {
			if r == "mafia" && i != seat {
				v.Teammates = append(v.Teammates, i)
			}
		}
	}
	if v.Role == "detective" {
		v.Investigation = s.Investigation
	}
	var choice int
	if s.Phase == "night" {
		choice = s.Night[seat]
	} else if s.Phase == "vote" {
		choice = s.DayVotes[seat]
	} else {
		choice = mafiaUnchosen
	}
	if choice != mafiaUnchosen {
		v.MyChoice = &choice
	}
	if s.Phase == "finished" {
		v.RevealedRoles = s.Roles
	}
	return v, nil
}
