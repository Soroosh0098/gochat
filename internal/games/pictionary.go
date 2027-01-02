package games

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Original bilingual prompts, no imported/trademarked card packs. Same concept
// may be guessed in either language; normalized aliases accept common spellings.
type picturePrompt struct {
	EN, FA, Category string
	Aliases          []string
}

var picturePrompts = []picturePrompt{
	{"Tree", "درخت", "nature", nil}, {"Sun", "خورشید", "nature", []string{"آفتاب"}}, {"Moon", "ماه", "nature", nil},
	{"Mountain", "کوه", "nature", nil}, {"Waterfall", "آبشار", "nature", nil}, {"Cloud", "ابر", "nature", nil},
	{"Butterfly", "پروانه", "animal", nil}, {"Elephant", "فیل", "animal", nil}, {"Snail", "حلزون", "animal", nil},
	{"Giraffe", "زرافه", "animal", nil}, {"Turtle", "لاک پشت", "animal", []string{"لاکپشت"}}, {"Owl", "جغد", "animal", nil},
	{"Bicycle", "دوچرخه", "object", nil}, {"Umbrella", "چتر", "object", nil}, {"Key", "کلید", "object", nil},
	{"Clock", "ساعت", "object", nil}, {"Backpack", "کوله پشتی", "object", []string{"کولهپشتی", "کوله"}}, {"Ladder", "نردبان", "object", nil},
	{"Hot air balloon", "بالن", "transport", []string{"balloon", "بالون"}}, {"Sailboat", "قایق بادبانی", "transport", []string{"boat", "قایق"}},
	{"Train", "قطار", "transport", nil}, {"Helicopter", "بالگرد", "transport", []string{"هلیکوپتر"}}, {"Rocket", "موشک فضایی", "transport", []string{"rocket ship", "موشک"}},
	{"Watermelon", "هندوانه", "food", nil}, {"Banana", "موز", "food", nil}, {"Carrot", "هویج", "food", nil},
	{"Pineapple", "آناناس", "food", nil}, {"Ice cream", "بستنی", "food", []string{"icecream"}}, {"Birthday cake", "کیک تولد", "food", []string{"cake", "کیک"}},
	{"Bridge", "پل", "place", nil}, {"Lighthouse", "فانوس دریایی", "place", nil}, {"Tent", "چادر", "place", nil},
	{"Castle", "قلعه", "place", nil}, {"Guitar", "گیتار", "object", nil}, {"Scissors", "قیچی", "object", nil},
	{"Kite", "بادبادک", "object", nil}, {"Teapot", "قوری", "object", nil}, {"Snowman", "آدم برفی", "nature", []string{"آدمبرفی"}},
	{"Rainbow", "رنگین کمان", "nature", []string{"رنگینکمان"}}, {"Octopus", "اختاپوس", "animal", []string{"هشت پا", "هشتپا"}},
	{"Cactus", "کاکتوس", "nature", nil}, {"Camera", "دوربین", "object", []string{"دوربین عکاسی"}}, {"Pencil", "مداد", "object", nil},
}

type pictureStroke struct {
	Color  string   `json:"color"`
	Width  int      `json:"width"`
	Points [][2]int `json:"points"`
}
type pictureGuess struct {
	Seat int    `json:"seat"`
	Text string `json:"text"`
}
type pictureResult struct {
	Round   int  `json:"round"`
	Drawer  int  `json:"drawer"`
	Guesser int  `json:"guesser"`
	Passed  bool `json:"passed"`
}
type pictureAnswer struct {
	EN string `json:"en"`
	FA string `json:"fa"`
}
type pictureState struct {
	Phase            string          `json:"phase"`
	Round            int             `json:"round"`
	TotalRounds      int             `json:"totalRounds"`
	Drawer           int             `json:"drawer"`
	Score            []int           `json:"score"`
	Deck             []int           `json:"deck"`
	Prompt           int             `json:"prompt"`
	Strokes          []pictureStroke `json:"strokes"`
	Guesses          []pictureGuess  `json:"guesses"`
	Attempts         []int           `json:"attempts"`
	Deadline         int64           `json:"deadline"`
	LastResultPublic *pictureResult  `json:"lastResultPublic,omitempty"`
}
type pictureView struct {
	Turn             int             `json:"turn"`
	Phase            string          `json:"phase"`
	Round            int             `json:"round"`
	TotalRounds      int             `json:"totalRounds"`
	Drawer           int             `json:"drawer"`
	Score            []int           `json:"score"`
	Strokes          []pictureStroke `json:"strokes"`
	Guesses          []pictureGuess  `json:"guesses"`
	Deadline         int64           `json:"deadline"`
	ServerNow        int64           `json:"serverNow"`
	Word             *pictureAnswer  `json:"word,omitempty"`
	LastAnswer       *pictureAnswer  `json:"lastAnswer,omitempty"`
	WordLength       []int           `json:"wordLength"`
	Category         string          `json:"category"`
	LastResultPublic *pictureResult  `json:"lastResultPublic,omitempty"`
	Legal            []Action        `json:"legal"`
}

const pictureMaxStrokes = 72
const pictureMaxPoints = 3072
const pictureMaxStrokePoints = 80
const pictureMaxBatch = 4
const pictureRoundSeconds = 120

func pictureColor(c string) bool {
	switch c {
	case "#1f2937", "#dc2626", "#ea580c", "#eab308", "#16a34a", "#0ea5e9", "#1d4ed8", "#9333ea", "#ffffff":
		return true
	}
	return false
}
func pictureStrokeValid(st pictureStroke) bool {
	if !pictureColor(st.Color) || !(st.Width == 3 || st.Width == 7 || st.Width == 14) || len(st.Points) < 1 || len(st.Points) > pictureMaxStrokePoints {
		return false
	}
	for _, p := range st.Points {
		if p[0] < 0 || p[0] > 1000 || p[1] < 0 || p[1] > 1000 {
			return false
		}
	}
	return true
}
func picturePointCount(strokes []pictureStroke) int {
	n := 0
	for _, s := range strokes {
		n += len(s.Points)
	}
	return n
}
func pictureTextValid(t string) bool {
	if !utf8.ValidString(t) || t == "" || len(t) > 300 || utf8.RuneCountInString(t) > 80 {
		return false
	}
	for _, r := range t {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func pictureNormalize(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	return strings.Map(func(r rune) rune {
		switch r {
		case 'ي', 'ى':
			return 'ی'
		case 'ك':
			return 'ک'
		case 'أ', 'إ', 'آ':
			return 'ا'
		case '‌', '‍', 'ـ':
			return -1
		}
		if unicode.IsMark(r) || unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, t)
}
func pictureCorrect(p picturePrompt, t string) bool {
	v := pictureNormalize(t)
	if v == "" {
		return false
	}
	if v == pictureNormalize(p.EN) || v == pictureNormalize(p.FA) {
		return true
	}
	for _, a := range p.Aliases {
		if v == pictureNormalize(a) {
			return true
		}
	}
	return false
}
func pictureResultState(s pictureState, winners []int) (Result, error) {
	raw, e := json.Marshal(s)
	return Result{State: raw, Winners: winners}, e
}
func newPictionary(n int) (Result, error) {
	if n < 3 || n > 10 {
		return Result{}, ErrMove
	}
	deck := make([]int, len(picturePrompts))
	for i := range deck {
		deck[i] = i
	}
	shuffle(deck)
	s := pictureState{Phase: "drawing", Round: 1, TotalRounds: n * 2, Drawer: randomN(n), Score: make([]int, n), Deck: deck[1 : n*2], Prompt: deck[0], Strokes: []pictureStroke{}, Guesses: []pictureGuess{}, Attempts: make([]int, n), Deadline: time.Now().Add(pictureRoundSeconds * time.Second).UnixMilli()}
	return pictureResultState(s, nil)
}
func pictureDecode(raw []byte) (pictureState, error) {
	var s pictureState
	if e := json.Unmarshal(raw, &s); e != nil {
		return s, ErrMove
	}
	n := len(s.Score)
	if n < 3 || n > 10 || len(s.Attempts) != n || s.Drawer < 0 || s.Drawer >= n || s.Round < 1 || s.Round > s.TotalRounds || s.TotalRounds != 2*n || s.Prompt < 0 || s.Prompt >= len(picturePrompts) || len(s.Deck) != s.TotalRounds-s.Round || len(s.Strokes) > pictureMaxStrokes || picturePointCount(s.Strokes) > pictureMaxPoints || len(s.Guesses) > 100 || s.Deadline <= 0 {
		return s, ErrMove
	}
	switch s.Phase {
	case "drawing", "review", "finished":
	default:
		return s, ErrMove
	}
	seen := map[int]bool{s.Prompt: true}
	for _, x := range s.Deck {
		if x < 0 || x >= len(picturePrompts) || seen[x] {
			return s, ErrMove
		}
		seen[x] = true
	}
	for i, x := range s.Attempts {
		if x < 0 || x > 10 || s.Score[i] < 0 || s.Score[i] > 40 {
			return s, ErrMove
		}
	}
	for _, st := range s.Strokes {
		if !pictureStrokeValid(st) {
			return s, ErrMove
		}
	}
	for _, g := range s.Guesses {
		if g.Seat < 0 || g.Seat >= n || g.Seat == s.Drawer || !pictureTextValid(g.Text) || pictureCorrect(picturePrompts[s.Prompt], g.Text) {
			return s, ErrMove
		}
	}
	if s.LastResultPublic != nil && (s.LastResultPublic.Drawer < 0 || s.LastResultPublic.Drawer >= n || s.LastResultPublic.Guesser < -1 || s.LastResultPublic.Guesser >= n || s.LastResultPublic.Round != s.Round) {
		return s, ErrMove
	}
	return s, nil
}
func pictureLegal(s pictureState, seat int, now int64) []Action {
	out := []Action{}
	if seat < 0 || seat >= len(s.Score) || s.Phase == "finished" {
		return out
	}
	if s.Phase == "review" {
		return append(out, Action{Kind: "next"})
	}
	if now >= s.Deadline {
		return append(out, Action{Kind: "skip"})
	}
	if seat == s.Drawer {
		if len(s.Strokes) < pictureMaxStrokes && picturePointCount(s.Strokes) < pictureMaxPoints {
			out = append(out, Action{Kind: "draw"})
		}
		if len(s.Strokes) > 0 {
			out = append(out, Action{Kind: "undo"}, Action{Kind: "clear"})
		}
		return append(out, Action{Kind: "pass"})
	}
	if s.Attempts[seat] < 10 {
		out = append(out, Action{Kind: "guess"})
	}
	return out
}
func pictureFinishRound(s *pictureState, guesser int) []int {
	s.LastResultPublic = &pictureResult{Round: s.Round, Drawer: s.Drawer, Guesser: guesser, Passed: guesser < 0}
	if guesser >= 0 {
		s.Score[guesser] += 2
		s.Score[s.Drawer]++
	}
	if s.Round < s.TotalRounds {
		s.Phase = "review"
		return nil
	}
	s.Phase = "finished"
	max := -1
	winners := []int{}
	for i, n := range s.Score {
		if n > max {
			max = n
			winners = []int{i}
		} else if n == max {
			winners = append(winners, i)
		}
	}
	return winners
}
func movePictionary(raw []byte, seat int, a Action) (Result, error) {
	s, e := pictureDecode(raw)
	if e != nil {
		return Result{}, e
	}
	ok := false
	for _, x := range pictureLegal(s, seat, time.Now().UnixMilli()) {
		if x.Kind == a.Kind {
			ok = true
			break
		}
	}
	if !ok || a.From != 0 || a.To != 0 || a.Suit != "" || (a.Kind != "guess" && a.Kind != "draw" && a.Card != "") {
		return Result{}, ErrMove
	}
	switch a.Kind {
	case "draw":
		if len(a.Card) == 0 || len(a.Card) > 8192 {
			return Result{}, ErrMove
		}
		// Coordinates must be exact two-element arrays; reject short/long
		// coordinate tuples instead of allowing encoding/json to pad/truncate.
		type wireStroke struct {
			Color  string   `json:"color"`
			Width  int      `json:"width"`
			Points [][]*int `json:"points"`
		}
		var batch []wireStroke
		d := json.NewDecoder(bytes.NewBufferString(a.Card))
		d.DisallowUnknownFields()
		if e = d.Decode(&batch); e != nil || len(batch) < 1 || len(batch) > pictureMaxBatch {
			return Result{}, ErrMove
		}
		if e = d.Decode(new(any)); e != io.EOF {
			return Result{}, ErrMove
		}
		fresh := make([]pictureStroke, 0, len(batch))
		for _, w := range batch {
			st := pictureStroke{Color: w.Color, Width: w.Width, Points: make([][2]int, 0, len(w.Points))}
			if len(w.Points) > pictureMaxStrokePoints {
				return Result{}, ErrMove
			}
			for _, p := range w.Points {
				if len(p) != 2 || p[0] == nil || p[1] == nil {
					return Result{}, ErrMove
				}
				st.Points = append(st.Points, [2]int{*p[0], *p[1]})
			}
			if !pictureStrokeValid(st) {
				return Result{}, ErrMove
			}
			fresh = append(fresh, st)
		}
		if len(s.Strokes)+len(fresh) > pictureMaxStrokes || picturePointCount(s.Strokes)+picturePointCount(fresh) > pictureMaxPoints {
			return Result{}, ErrMove
		}
		s.Strokes = append(s.Strokes, fresh...)
	case "undo":
		s.Strokes = s.Strokes[:len(s.Strokes)-1]
	case "clear":
		s.Strokes = []pictureStroke{}
	case "guess":
		t := strings.TrimSpace(a.Card)
		if !pictureTextValid(t) || pictureNormalize(t) == "" {
			return Result{}, ErrMove
		}
		s.Attempts[seat]++
		if pictureCorrect(picturePrompts[s.Prompt], t) {
			winners := pictureFinishRound(&s, seat)
			return pictureResultState(s, winners)
		}
		s.Guesses = append(s.Guesses, pictureGuess{Seat: seat, Text: t})
	case "pass", "skip":
		winners := pictureFinishRound(&s, -1)
		return pictureResultState(s, winners)
	case "next":
		s.Round++
		s.Drawer = (s.Drawer + 1) % len(s.Score)
		s.Prompt = s.Deck[0]
		s.Deck = s.Deck[1:]
		s.Phase = "drawing"
		s.Strokes = []pictureStroke{}
		s.Guesses = []pictureGuess{}
		s.Attempts = make([]int, len(s.Score))
		s.LastResultPublic = nil
		s.Deadline = time.Now().Add(pictureRoundSeconds * time.Second).UnixMilli()
	}
	return pictureResultState(s, nil)
}
func viewPictionary(raw []byte, seat int) (any, error) {
	s, e := pictureDecode(raw)
	if e != nil {
		return nil, e
	}
	p := picturePrompts[s.Prompt]
	v := pictureView{Turn: -1, Phase: s.Phase, Round: s.Round, TotalRounds: s.TotalRounds, Drawer: s.Drawer, Score: s.Score, Strokes: s.Strokes, Guesses: s.Guesses, Deadline: s.Deadline, ServerNow: time.Now().UnixMilli(), Category: p.Category, WordLength: []int{utf8.RuneCountInString(p.EN), utf8.RuneCountInString(p.FA)}, LastResultPublic: s.LastResultPublic, Legal: []Action{}}
	if s.Phase == "drawing" {
		v.Turn = s.Drawer
	}
	if seat < 0 || seat >= len(s.Score) {
		return v, nil
	}
	v.Legal = pictureLegal(s, seat, time.Now().UnixMilli())
	if s.Phase == "drawing" && seat == s.Drawer {
		v.Word = &pictureAnswer{EN: p.EN, FA: p.FA}
	}
	if s.Phase == "review" || s.Phase == "finished" {
		v.LastAnswer = &pictureAnswer{EN: p.EN, FA: p.FA}
	}
	return v, nil
}
