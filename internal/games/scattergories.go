package games

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Persian Scattergories: five distinct letters, with seven Persian categories.
// Each submitted answer is immutable; only its own author sees it until the
// round closes. Other players may then dispute semantic/category suitability.
// Letter checks and duplicate scoring are always server authoritative. There
// is no exhaustive dictionary; reviewers decide whether a word fits.
const scatterRounds = 5
const scatterWriteTime = 90 * time.Second
const scatterReviewTime = 45 * time.Second
const scatterScoreTime = 20 * time.Second

var scatterCategories = []string{"name", "surname", "city", "country", "food", "animal", "object"}
var scatterLetters = []string{"ا", "ب", "پ", "ت", "ج", "چ", "ح", "خ", "د", "ر", "ز", "س", "ش", "ص", "ع", "ف", "ق", "ک", "گ", "ل", "م", "ن", "ه", "و", "ی"}

const scatterAlphabet = "اآبپتثجچحخدذرزژسشصضطظعغفقکگلمنوهی"

type scatterState struct {
	Version     int        `json:"version"`
	Letters     []string   `json:"letters"`
	Round       int        `json:"round"`
	Phase       string     `json:"phase"`
	Deadline    int64      `json:"deadline"`
	Answers     [][]string `json:"answers"`
	Submitted   []bool     `json:"submitted"`
	Disputes    [][]int    `json:"disputes"`
	Reviews     []bool     `json:"reviews"`
	Ready       []bool     `json:"ready"`
	Scores      []int      `json:"scores"`
	RoundScores [][]int    `json:"roundScores"`
	Rejections  [][]bool   `json:"rejections"`
}

type scatterView struct {
	Turn        int        `json:"turn"`
	Phase       string     `json:"phase"`
	Round       int        `json:"round"`
	MaxRounds   int        `json:"maxRounds"`
	Letter      string     `json:"letter"`
	Categories  []string   `json:"categories"`
	Deadline    int64      `json:"deadline"`
	ServerNow   int64      `json:"serverNow"`
	Submitted   []bool     `json:"submitted"`
	Reviews     []bool     `json:"reviews"`
	Ready       []bool     `json:"ready"`
	Scores      []int      `json:"scores"`
	Own         []string   `json:"own,omitempty"`
	Answers     [][]string `json:"answers,omitempty"`
	RoundScores [][]int    `json:"roundScores,omitempty"`
	Rejections  [][]bool   `json:"rejections,omitempty"`
	ReviewVotes [][]int    `json:"reviewVotes,omitempty"`
	Legal       []Action   `json:"legal"`
}

// Normalize Arabic keyboard variants, combining marks, spacing and the
// Arabic/Persian zero-width joiners. Display spacing is preserved while the
// comparison key ignores spacing so "علی‌رضا" and "علی رضا" match.
func scatterNormalize(input string) (display, key string, ok bool) {
	if !utf8.ValidString(input) || len(input) > 300 || utf8.RuneCountInString(input) > 45 {
		return "", "", false
	}
	var d, k strings.Builder
	for _, r := range input {
		switch r {
		case 'ي', 'ى':
			r = 'ی'
		case 'ك':
			r = 'ک'
		case 'أ', 'إ', 'ٱ':
			r = 'ا'
		case 'ؤ':
			r = 'و'
		case 'ئ':
			r = 'ی'
		case 'ة', 'ۀ', 'ە':
			r = 'ه'
		case '\u200c', '\u200d', ' ':
			d.WriteRune(' ')
			continue
		case '\u0640':
			continue
		}
		if r >= 0x064B && r <= 0x065F || r == 0x0670 {
			continue
		}
		if unicode.IsSpace(r) && !unicode.IsControl(r) {
			d.WriteRune(' ')
			continue
		}
		if !strings.ContainsRune(scatterAlphabet, r) {
			return "", "", false
		}
		d.WriteRune(r)
		if r == 'آ' {
			r = 'ا'
		}
		k.WriteRune(r)
	}
	return strings.Join(strings.Fields(d.String()), " "), k.String(), true
}

func scatterValidAnswer(answer, letter string) (string, bool) {
	_, key, ok := scatterNormalize(answer)
	return key, ok && utf8.RuneCountInString(key) >= 2 && strings.HasPrefix(key, letter)
}

func scatterAll(xs []bool) bool {
	for _, ok := range xs {
		if !ok {
			return false
		}
	}
	return true
}
func scatterDeadline(now int64, duration time.Duration) int64 { return now + duration.Milliseconds() }
func scatterResetRound(s *scatterState, now int64) {
	n := len(s.Scores)
	s.Phase = "write"
	s.Deadline = scatterDeadline(now, scatterWriteTime)
	s.Answers = make([][]string, n)
	s.Submitted = make([]bool, n)
	s.Disputes = make([][]int, n)
	s.Reviews = make([]bool, n)
	s.Ready = make([]bool, n)
	s.RoundScores = nil
	s.Rejections = nil
	for i := range s.Answers {
		s.Answers[i] = make([]string, len(scatterCategories))
	}
}
func newScattergories(n int) (Result, error) {
	if n < 2 || n > 8 {
		return Result{}, ErrMove
	}
	letters := append([]string(nil), scatterLetters...)
	shuffle(letters)
	s := scatterState{Version: 1, Letters: letters[:scatterRounds], Round: 1, Scores: make([]int, n)}
	scatterResetRound(&s, time.Now().UnixMilli())
	return scatterResult(s, nil)
}
func scatterResult(s scatterState, w []int) (Result, error) {
	raw, err := json.Marshal(s)
	return Result{State: raw, Winners: w}, err
}
func scatterDecode(raw []byte) (scatterState, error) {
	var s scatterState
	if len(raw) > 100000 || json.Unmarshal(raw, &s) != nil {
		return s, ErrMove
	}
	n := len(s.Scores)
	if s.Version != 1 || n < 2 || n > 8 || s.Round < 1 || s.Round > scatterRounds || len(s.Letters) != scatterRounds || s.Deadline < 0 ||
		len(s.Answers) != n || len(s.Submitted) != n || len(s.Disputes) != n || len(s.Reviews) != n || len(s.Ready) != n {
		return s, ErrMove
	}
	letters := map[string]bool{}
	for _, letter := range s.Letters {
		valid := false
		for _, l := range scatterLetters {
			if l == letter {
				valid = true
				break
			}
		}
		if !valid || letters[letter] {
			return s, ErrMove
		}
		letters[letter] = true
	}
	switch s.Phase {
	case "write", "review", "score", "finished":
	default:
		return s, ErrMove
	}
	if s.Phase == "finished" && s.Round != scatterRounds {
		return s, ErrMove
	}
	if s.Phase == "score" || s.Phase == "finished" {
		if len(s.RoundScores) != n || len(s.Rejections) != n {
			return s, ErrMove
		}
	} else if len(s.RoundScores) != 0 || len(s.Rejections) != 0 {
		return s, ErrMove
	}
	for i, answers := range s.Answers {
		if len(answers) != len(scatterCategories) || s.Scores[i] < 0 || s.Scores[i] > scatterRounds*len(scatterCategories)*10 {
			return s, ErrMove
		}
		for _, answer := range answers {
			if _, _, ok := scatterNormalize(answer); !ok {
				return s, ErrMove
			}
		}
		if s.Phase == "score" || s.Phase == "finished" {
			if len(s.RoundScores[i]) != len(scatterCategories) || len(s.Rejections[i]) != len(scatterCategories) {
				return s, ErrMove
			}
		}
		seen := map[int]bool{}
		for _, idx := range s.Disputes[i] {
			if idx < 0 || idx >= n*len(scatterCategories) || idx/len(scatterCategories) == i || seen[idx] {
				return s, ErrMove
			}
			seen[idx] = true
		}
	}
	return s, nil
}

func scatterOpenReview(s *scatterState, now int64) {
	s.Phase = "review"
	s.Deadline = scatterDeadline(now, scatterReviewTime)
	// Missing submissions stay blank; Submitted remains false to identify skips.
}

func scatterScore(s *scatterState, now int64) []int {
	n, c := len(s.Scores), len(scatterCategories)
	letter := s.Letters[s.Round-1]
	s.Rejections = make([][]bool, n)
	s.RoundScores = make([][]int, n)
	votes := make([]int, n*c)
	for _, list := range s.Disputes {
		for _, idx := range list {
			votes[idx]++
		}
	}
	norm := make([][]string, n)
	counts := make([]map[string]int, c)
	for j := range counts {
		counts[j] = map[string]int{}
	}
	// A strict majority of all other players can reject a semantic mismatch.
	// With two players, a dispute is shown but cannot unilaterally erase a word.
	threshold := (n-1)/2 + 1
	if n == 2 {
		threshold = 2
	}
	for i := range s.Answers {
		s.Rejections[i] = make([]bool, c)
		s.RoundScores[i] = make([]int, c)
		norm[i] = make([]string, c)
		for j, answer := range s.Answers[i] {
			key, valid := scatterValidAnswer(answer, letter)
			if votes[i*c+j] >= threshold {
				s.Rejections[i][j] = true
			}
			if valid && !s.Rejections[i][j] {
				norm[i][j] = key
				counts[j][key]++
			}
		}
	}
	for i := range s.Answers {
		for j, key := range norm[i] {
			if key == "" {
				continue
			}
			pts := 10
			if counts[j][key] > 1 {
				pts = 5
			}
			s.RoundScores[i][j] = pts
			s.Scores[i] += pts
		}
	}
	if s.Round == scatterRounds {
		s.Phase = "finished"
		s.Deadline = 0
		return roundWinners(s.Scores)
	}
	s.Phase = "score"
	s.Deadline = scatterDeadline(now, scatterScoreTime)
	return nil
}

// Highest total wins; equal top totals are an explicit draw.
func roundWinners(scores []int) []int {
	best := scores[0]
	w := []int{0}
	for i := 1; i < len(scores); i++ {
		if scores[i] > best {
			best = scores[i]
			w = []int{i}
		} else if scores[i] == best {
			w = append(w, i)
		}
	}
	if len(w) > 1 {
		return []int{}
	}
	return w
}

func moveScattergories(raw []byte, seat int, a Action) (Result, error) {
	s, err := scatterDecode(raw)
	if err != nil || seat < 0 || seat >= len(s.Scores) || s.Phase == "finished" || a.From != 0 || a.To != 0 || a.Suit != "" {
		return Result{}, ErrMove
	}
	now := time.Now().UnixMilli()
	expired := now >= s.Deadline
	var winners []int
	switch s.Phase {
	case "write":
		switch a.Kind {
		case "submit":
			if expired || s.Submitted[seat] || len(a.Card) > 4000 {
				return Result{}, ErrMove
			}
			var fields []json.RawMessage
			if json.Unmarshal([]byte(a.Card), &fields) != nil || len(fields) != len(scatterCategories) {
				return Result{}, ErrMove
			}
			answers := make([]string, len(fields))
			for i, field := range fields {
				var answer string
				if len(field) == 0 || field[0] != '"' || json.Unmarshal(field, &answer) != nil {
					return Result{}, ErrMove
				}
				display, _, ok := scatterNormalize(answer)
				if !ok {
					return Result{}, ErrMove
				}
				answers[i] = display
			}
			s.Answers[seat] = answers
			s.Submitted[seat] = true
			if scatterAll(s.Submitted) {
				scatterOpenReview(&s, now)
			}
		case "reveal":
			if !expired || a.Card != "" {
				return Result{}, ErrMove
			}
			scatterOpenReview(&s, now)
		default:
			return Result{}, ErrMove
		}
	case "review":
		switch a.Kind {
		case "review":
			if expired || s.Reviews[seat] || len(a.Card) > 1000 {
				return Result{}, ErrMove
			}
			var fields []json.RawMessage
			if json.Unmarshal([]byte(a.Card), &fields) != nil || fields == nil || len(fields) > len(s.Scores)*len(scatterCategories) {
				return Result{}, ErrMove
			}
			disputes := make([]int, len(fields))
			for i, field := range fields {
				if string(field) == "null" || json.Unmarshal(field, &disputes[i]) != nil {
					return Result{}, ErrMove
				}
			}
			seen := map[int]bool{}
			c := len(scatterCategories)
			for _, idx := range disputes {
				if idx < 0 || idx >= len(s.Scores)*c || idx/c == seat || seen[idx] {
					return Result{}, ErrMove
				}
				if _, valid := scatterValidAnswer(s.Answers[idx/c][idx%c], s.Letters[s.Round-1]); !valid {
					return Result{}, ErrMove
				}
				seen[idx] = true
			}
			s.Disputes[seat] = disputes
			s.Reviews[seat] = true
			if scatterAll(s.Reviews) {
				winners = scatterScore(&s, now)
			}
		case "finalize":
			if !expired || a.Card != "" {
				return Result{}, ErrMove
			}
			winners = scatterScore(&s, now)
		default:
			return Result{}, ErrMove
		}
	case "score":
		if a.Card != "" {
			return Result{}, ErrMove
		}
		switch a.Kind {
		case "next":
			if s.Ready[seat] || expired {
				return Result{}, ErrMove
			}
			s.Ready[seat] = true
			if scatterAll(s.Ready) {
				s.Round++
				scatterResetRound(&s, now)
			}
		case "advance":
			if !expired {
				return Result{}, ErrMove
			}
			s.Round++
			scatterResetRound(&s, now)
		default:
			return Result{}, ErrMove
		}
	default:
		return Result{}, ErrMove
	}
	return scatterResult(s, winners)
}

func viewScattergories(raw []byte, seat int) (any, error) {
	s, err := scatterDecode(raw)
	if err != nil || seat < -1 || seat >= len(s.Scores) {
		return nil, ErrMove
	}
	now := time.Now().UnixMilli()
	expired := now >= s.Deadline
	v := scatterView{Turn: -1, Phase: s.Phase, Round: s.Round, MaxRounds: scatterRounds, Letter: s.Letters[s.Round-1], Categories: append([]string(nil), scatterCategories...), Deadline: s.Deadline, ServerNow: now, Submitted: s.Submitted, Reviews: s.Reviews, Ready: s.Ready, Scores: s.Scores, Legal: []Action{}}
	if s.Phase != "write" {
		v.Answers = s.Answers
	}
	if s.Phase == "score" || s.Phase == "finished" {
		v.RoundScores = s.RoundScores
		v.Rejections = s.Rejections
		v.ReviewVotes = make([][]int, len(s.Scores))
		for i := range v.ReviewVotes {
			v.ReviewVotes[i] = make([]int, len(scatterCategories))
		}
		for _, list := range s.Disputes {
			for _, idx := range list {
				v.ReviewVotes[idx/len(scatterCategories)][idx%len(scatterCategories)]++
			}
		}
	}
	if seat >= 0 {
		if s.Phase == "write" && s.Submitted[seat] {
			v.Own = s.Answers[seat]
		}
		var kind string
		switch s.Phase {
		case "write":
			if expired {
				kind = "reveal"
			} else if !s.Submitted[seat] {
				kind = "submit"
			}
		case "review":
			if expired {
				kind = "finalize"
			} else if !s.Reviews[seat] {
				kind = "review"
			}
		case "score":
			if expired {
				kind = "advance"
			} else if !s.Ready[seat] {
				kind = "next"
			}
		}
		if kind != "" {
			v.Legal = append(v.Legal, Action{Kind: kind})
		}
	}
	return v, nil
}
