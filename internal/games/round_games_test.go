package games

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func scatterMoveOK(t *testing.T, raw []byte, seat int, a Action) Result {
	t.Helper()
	r, e := moveScattergories(raw, seat, a)
	if e != nil {
		t.Fatalf("scatter move %v, seat %d: %v", a, seat, e)
	}
	return r
}
func scatterViewOK(t *testing.T, raw []byte, seat int) scatterView {
	t.Helper()
	v, e := viewScattergories(raw, seat)
	if e != nil {
		t.Fatal(e)
	}
	return v.(scatterView)
}
func scatterAnswerAction(t *testing.T, answers []string) Action {
	t.Helper()
	b, e := json.Marshal(answers)
	if e != nil {
		t.Fatal(e)
	}
	return Action{Kind: "submit", Card: string(b)}
}
func scatterFixed(t *testing.T, n int) Result {
	t.Helper()
	r, e := newScattergories(n)
	if e != nil {
		t.Fatal(e)
	}
	s, e := scatterDecode(r.State)
	if e != nil {
		t.Fatal(e)
	}
	s.Letters = []string{"ا", "ب", "پ", "ت", "ج"}
	r, e = scatterResult(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestScattergoriesNormalizationPrivacyAndScoring(t *testing.T) {
	for _, input := range []string{"علي رضا", "علی‌رضا", "عَلِی رضا", "علی رضا", "علی‍رضا"} {
		_, key, ok := scatterNormalize(input)
		if !ok || key != "علیرضا" {
			t.Errorf("normalize %q: %q, %t", input, key, ok)
		}
	}
	if _, key, ok := scatterNormalize("اكبري"); !ok || key != "اکبری" {
		t.Fatal("Arabic variants")
	}
	if _, key, ok := scatterNormalize("آش"); !ok || key != "اش" {
		t.Fatal("Alef")
	}
	for _, bad := range []string{"english", "a", "123", "الف👋", "الف\u202e", "الف\n", "الف!", "الف\x00", strings.Repeat("ب", 46)} {
		if _, _, ok := scatterNormalize(bad); ok {
			t.Errorf("accepted invalid answer %q", bad)
		}
	}
	r := scatterFixed(t, 3)
	if _, e := moveScattergories(r.State, 0, Action{Kind: "reveal"}); e == nil {
		t.Fatal("early reveal accepted")
	}
	if _, e := moveScattergories(r.State, -1, Action{Kind: "submit", Card: "[]"}); e == nil {
		t.Fatal("spectator move accepted")
	}
	if _, e := moveScattergories(r.State, 0, Action{Kind: "submit", Card: "[1,2,3,4,5,6,7]"}); e == nil {
		t.Fatal("invalid payload accepted")
	}
	r = scatterMoveOK(t, r.State, 0, scatterAnswerAction(t, []string{"احمد", "اکبری", "اصفهان", "ایران", "آش", "اسب", "آینه"}))
	v := scatterViewOK(t, r.State, 0)
	if v.Phase != "write" || v.Own[0] != "احمد" || len(v.Answers) != 0 || len(v.RoundScores) != 0 {
		t.Fatal(v)
	}
	for _, seat := range []int{1, 2, -1} {
		v = scatterViewOK(t, r.State, seat)
		if len(v.Answers) != 0 || len(v.Own) != 0 || !v.Submitted[0] {
			t.Fatal("unrevealed answer leaked", v)
		}
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "احمد") {
			t.Fatal("JSON leaks private answer")
		}
	}
	if _, e := moveScattergories(r.State, 0, scatterAnswerAction(t, make([]string, 7))); e == nil {
		t.Fatal("double submit")
	}
	r = scatterMoveOK(t, r.State, 1, scatterAnswerAction(t, []string{"احمد", "اكبري", "اصفهان", "افغانستان", "اش", "اسب", "آینه"}))
	r = scatterMoveOK(t, r.State, 2, scatterAnswerAction(t, []string{"امیر", "احمدی", "اراک", "ایران", "املت", "آهو", "ابزار"}))
	v = scatterViewOK(t, r.State, -1)
	if v.Phase != "review" || len(v.Answers) != 3 || v.Answers[0][0] != "احمد" || len(v.RoundScores) != 0 {
		t.Fatal("review phase", v)
	}
	if _, e := moveScattergories(r.State, 0, Action{Kind: "review", Card: "[6]"}); e == nil {
		t.Fatal("self dispute accepted")
	}
	if _, e := moveScattergories(r.State, 1, Action{Kind: "review", Card: "[6,6]"}); e == nil {
		t.Fatal("duplicate vote accepted")
	}
	r = scatterMoveOK(t, r.State, 0, Action{Kind: "review", Card: "[]"})
	r = scatterMoveOK(t, r.State, 1, Action{Kind: "review", Card: "[6]"})
	r = scatterMoveOK(t, r.State, 2, Action{Kind: "review", Card: "[6]"})
	v = scatterViewOK(t, r.State, -1)
	if v.Phase != "score" || v.RoundScores[0][0] != 5 || v.RoundScores[0][1] != 5 || v.RoundScores[0][4] != 5 || v.RoundScores[0][6] != 0 || !v.Rejections[0][6] || v.RoundScores[1][6] != 10 || v.RoundScores[2][0] != 10 || v.RoundScores[2][3] != 5 {
		t.Fatal("wrong scoring", v)
	}
	if v.Scores[0] != 30 || v.Scores[1] != 45 || v.Scores[2] != 65 {
		t.Fatal("wrong totals", v.Scores)
	}
	if _, e := moveScattergories(r.State, 0, Action{Kind: "advance"}); e == nil {
		t.Fatal("early advance")
	}
	for i := range 3 {
		r = scatterMoveOK(t, r.State, i, Action{Kind: "next"})
	}
	v = scatterViewOK(t, r.State, -1)
	if v.Round != 2 || v.Phase != "write" || len(v.Answers) != 0 || v.Scores[2] != 65 {
		t.Fatal("next round", v)
	}
}

func TestScattergoriesTimeoutTwoPlayerAndFinish(t *testing.T) {
	r := scatterFixed(t, 2)
	r = scatterMoveOK(t, r.State, 0, scatterAnswerAction(t, []string{"احمد", "", "", "", "", "", ""}))
	s, _ := scatterDecode(r.State)
	s.Deadline = time.Now().UnixMilli() - 1
	r, _ = scatterResult(s, nil)
	if _, e := moveScattergories(r.State, 1, scatterAnswerAction(t, make([]string, 7))); e == nil {
		t.Fatal("late submission")
	}
	r = scatterMoveOK(t, r.State, 1, Action{Kind: "reveal"})
	v := scatterViewOK(t, r.State, -1)
	if v.Submitted[1] || v.Answers[1][0] != "" {
		t.Fatal(v)
	}
	r = scatterMoveOK(t, r.State, 1, Action{Kind: "review", Card: "[0]"})
	s, _ = scatterDecode(r.State)
	s.Deadline = time.Now().UnixMilli() - 1
	r, _ = scatterResult(s, nil)
	r = scatterMoveOK(t, r.State, 0, Action{Kind: "finalize"})
	v = scatterViewOK(t, r.State, -1)
	if v.Scores[0] != 10 || v.Rejections[0][0] {
		t.Fatal("single dispute unfairly erased word", v)
	}
	for round := 2; round <= scatterRounds; round++ {
		s, _ = scatterDecode(r.State)
		s.Deadline = time.Now().UnixMilli() - 1
		r, _ = scatterResult(s, nil)
		r = scatterMoveOK(t, r.State, 1, Action{Kind: "advance"})
		for i := range 2 {
			r = scatterMoveOK(t, r.State, i, scatterAnswerAction(t, make([]string, 7)))
		}
		for i := range 2 {
			r = scatterMoveOK(t, r.State, i, Action{Kind: "review", Card: "[]"})
		}
	}
	v = scatterViewOK(t, r.State, -1)
	if v.Phase != "finished" || len(r.Winners) != 1 || r.Winners[0] != 0 || v.Scores[0] != 10 || len(v.Legal) != 0 {
		t.Fatal("final", v, r.Winners)
	}
	if _, e := moveScattergories(r.State, 0, Action{Kind: "next"}); e == nil {
		t.Fatal("post-finish move")
	}
}

func quizMoveOK(t *testing.T, raw []byte, seat int, a Action) Result {
	t.Helper()
	r, e := moveQuiz(raw, seat, a)
	if e != nil {
		t.Fatalf("quiz move %v, seat %d: %v", a, seat, e)
	}
	return r
}
func quizViewOK(t *testing.T, raw []byte, seat int) quizView {
	t.Helper()
	v, e := viewQuiz(raw, seat)
	if e != nil {
		t.Fatal(e)
	}
	return v.(quizView)
}

func TestQuizPrivacyAndCompleteEightPlayerMatch(t *testing.T) {
	r, e := newQuiz(8)
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range quizPackV1 {
		if q.Answer < 0 || q.Answer > 3 || q.Prompt.En == "" || q.Prompt.Fa == "" || q.Explanation.En == "" || q.Explanation.Fa == "" {
			t.Fatal("malformed question")
		}
		en, fa := map[string]bool{}, map[string]bool{}
		for _, o := range q.Options {
			if o.En == "" || o.Fa == "" || en[o.En] || fa[o.Fa] {
				t.Fatal("duplicate option", q)
			}
			en[o.En] = true
			fa[o.Fa] = true
		}
	}
	for round := 1; round <= quizRounds; round++ {
		s, _ := quizDecode(r.State)
		correct := quizCorrect(s)
		v := quizViewOK(t, r.State, -1)
		if v.Phase != "answer" || v.Round != round || v.Correct != nil || len(v.Chosen) != 0 || v.Explanation != nil || len(v.Legal) != 0 {
			t.Fatal("unrevealed answer", v)
		}
		if _, e := moveQuiz(r.State, 0, Action{Kind: "answer", To: 4}); e == nil {
			t.Fatal("invalid choice")
		}
		if _, e := moveQuiz(r.State, 0, Action{Kind: "reveal"}); e == nil {
			t.Fatal("early reveal")
		}
		r = quizMoveOK(t, r.State, 0, Action{Kind: "answer", To: correct})
		v = quizViewOK(t, r.State, 0)
		if v.OwnChoice == nil || *v.OwnChoice != correct || v.Correct != nil {
			t.Fatal("own selection", v)
		}
		for _, seat := range []int{1, 2, 7, -1} {
			v = quizViewOK(t, r.State, seat)
			j, _ := json.Marshal(v)
			if v.OwnChoice != nil || v.Correct != nil || len(v.Chosen) != 0 || !v.Submitted[0] || strings.Contains(string(j), "\"correct\"") {
				t.Fatal("answer leak", string(j))
			}
		}
		if _, e := moveQuiz(r.State, 0, Action{Kind: "answer", To: (correct + 1) % 4}); e == nil {
			t.Fatal("double answer")
		}
		for i := 1; i < 8; i++ {
			r = quizMoveOK(t, r.State, i, Action{Kind: "answer", To: (correct + 1) % 4})
		}
		v = quizViewOK(t, r.State, -1)
		if v.Correct == nil || *v.Correct != correct || v.Explanation == nil || len(v.Chosen) != 8 || v.Scores[0] != 10*round || v.RoundScores[0] != 10 || v.RoundScores[7] != 0 {
			t.Fatal("result", v)
		}
		if round < quizRounds {
			if r.Winners != nil || v.Phase != "reveal" {
				t.Fatal("ended early")
			}
			for i := range 8 {
				r = quizMoveOK(t, r.State, i, Action{Kind: "next"})
			}
		} else if v.Phase != "finished" || len(r.Winners) != 1 || r.Winners[0] != 0 {
			t.Fatal("bad final", r.Winners, v)
		}
	}
}
func TestQuizTimeoutAndDraw(t *testing.T) {
	r, e := newQuiz(2)
	if e != nil {
		t.Fatal(e)
	}
	for round := 1; round <= quizRounds; round++ {
		s, _ := quizDecode(r.State)
		s.Deadline = time.Now().UnixMilli() - 1
		r, _ = quizResult(s, nil)
		if _, e := moveQuiz(r.State, 0, Action{Kind: "answer", To: 0}); e == nil {
			t.Fatal("late answer")
		}
		r = quizMoveOK(t, r.State, 0, Action{Kind: "reveal"})
		v := quizViewOK(t, r.State, -1)
		if v.Scores[0] != 0 || v.Chosen[0] != -1 || v.Chosen[1] != -1 {
			t.Fatal(v)
		}
		if round < quizRounds {
			s, _ = quizDecode(r.State)
			s.Deadline = time.Now().UnixMilli() - 1
			r, _ = quizResult(s, nil)
			r = quizMoveOK(t, r.State, 0, Action{Kind: "advance"})
		}
	}
	if r.Winners == nil || len(r.Winners) != 0 {
		t.Fatal("tie not draw", r.Winners)
	}
}
