package games

import (
	"encoding/json"
	"time"
)

// Quiz Battle uses a versioned offline question pack. The full answer key and
// future question order remain server-only. All players get the same shuffled
// options and ten points per correct answer; network speed never affects points.
const quizRounds = 10
const quizAnswerTime = 30 * time.Second
const quizRevealTime = 20 * time.Second

type quizText struct {
	En string `json:"en"`
	Fa string `json:"fa"`
}
type quizQuestion struct {
	Category    string
	Prompt      quizText
	Options     [4]quizText
	Answer      int
	Explanation quizText
}

func qt(en, fa string) quizText { return quizText{En: en, Fa: fa} }
func qq(category, en, fa string, options [4]quizText, answer int, explanation quizText) quizQuestion {
	return quizQuestion{category, qt(en, fa), options, answer, explanation}
}

// Pack v1: original wording, stable facts and unambiguous arithmetic; no
// dependence on a third-party question feed or on changing news.
var quizPackV1 = []quizQuestion{
	qq("science", "Which organ pumps blood throughout the human body?", "کدام اندام خون را در سراسر بدن انسان پمپ می‌کند؟", [4]quizText{qt("Lungs", "ریه"), qt("Heart", "قلب"), qt("Stomach", "معده"), qt("Kidneys", "کلیه")}, 1, qt("The heart pumps blood through the circulatory system.", "قلب خون را در دستگاه گردش خون پمپ می‌کند.")),
	qq("math", "What is 12 × 8?", "حاصل ۱۲ × ۸ چیست؟", [4]quizText{qt("86", "۸۶"), qt("92", "۹۲"), qt("96", "۹۶"), qt("108", "۱۰۸")}, 2, qt("12 multiplied by 8 equals 96.", "حاصل ضرب ۱۲ در ۸ برابر ۹۶ است.")),
	qq("geography", "Which ocean lies between Africa and Australia?", "کدام اقیانوس میان آفریقا و استرالیا قرار دارد؟", [4]quizText{qt("Indian", "هند"), qt("Atlantic", "اطلس"), qt("Arctic", "منجمد شمالی"), qt("Southern", "منجمد جنوبی")}, 0, qt("The Indian Ocean separates eastern Africa from western Australia.", "اقیانوس هند میان آفریقای شرقی و استرالیای غربی قرار دارد.")),
	qq("science", "Which gas makes up most of Earth's atmosphere by volume?", "بیشترین حجم جو زمین از کدام گاز تشکیل شده است؟", [4]quizText{qt("Oxygen", "اکسیژن"), qt("Carbon dioxide", "دی‌اکسید کربن"), qt("Helium", "هلیم"), qt("Nitrogen", "نیتروژن")}, 3, qt("Nitrogen accounts for approximately 78% of dry air.", "حدود ۷۸ درصد هوای خشک نیتروژن است.")),
	qq("math", "How many sides does a hexagon have?", "شش‌ضلعی چند ضلع دارد؟", [4]quizText{qt("5", "۵"), qt("6", "۶"), qt("7", "۷"), qt("8", "۸")}, 1, qt("A hexagon is a polygon with six sides.", "شش‌ضلعی دارای شش ضلع است.")),
	qq("iran", "Persepolis is near which Iranian city?", "تخت جمشید نزدیک کدام شهر ایران است؟", [4]quizText{qt("Shiraz", "شیراز"), qt("Tabriz", "تبریز"), qt("Rasht", "رشت"), qt("Yazd", "یزد")}, 0, qt("Persepolis is in Fars Province, near Shiraz and Marvdasht.", "تخت جمشید در استان فارس، نزدیک شیراز و مرودشت است.")),
	qq("science", "At standard atmospheric pressure, at what Celsius temperature does pure water freeze?", "آب خالص در فشار استاندارد جو در چه دمایی بر حسب سلسیوس یخ می‌زند؟", [4]quizText{qt("−10", "۱۰−"), qt("10", "۱۰"), qt("0", "۰"), qt("100", "۱۰۰")}, 2, qt("Pure water freezes at 0°C at standard pressure.", "آب خالص در فشار استاندارد در صفر درجهٔ سلسیوس یخ می‌زند.")),
	qq("math", "A triangle has angles of 45° and 65°. What is its third angle?", "دو زاویهٔ یک مثلث ۴۵ و ۶۵ درجه‌اند. زاویهٔ سوم چند درجه است؟", [4]quizText{qt("60°", "۶۰°"), qt("70°", "۷۰°"), qt("80°", "۸۰°"), qt("90°", "۹۰°")}, 1, qt("The interior angles add to 180°; 180−45−65=70.", "مجموع زوایای داخلی مثلث ۱۸۰ درجه است؛ ۱۸۰−۴۵−۶۵=۷۰.")),
	qq("geography", "Which country shares a land border with both France and Portugal?", "کدام کشور هم با فرانسه و هم با پرتغال مرز زمینی دارد؟", [4]quizText{qt("Italy", "ایتالیا"), qt("Germany", "آلمان"), qt("Spain", "اسپانیا"), qt("Belgium", "بلژیک")}, 2, qt("Spain borders Portugal to its west and France to its northeast.", "اسپانیا در غرب با پرتغال و در شمال‌شرق با فرانسه مرز دارد.")),
	qq("science", "What is the chemical symbol for silver?", "نماد شیمیایی نقره چیست؟", [4]quizText{qt("Au", "Au"), qt("Al", "Al"), qt("Si", "Si"), qt("Ag", "Ag")}, 3, qt("Ag comes from the Latin name argentum.", "نماد Ag از نام لاتین آرژنتوم گرفته شده است.")),
	qq("math", "Which of these numbers is prime?", "کدام‌یک از اعداد زیر اول است؟", [4]quizText{qt("21", "۲۱"), qt("29", "۲۹"), qt("35", "۳۵"), qt("39", "۳۹")}, 1, qt("29 has exactly two positive divisors: 1 and 29.", "عدد ۲۹ فقط دو مقسوم‌علیه مثبت دارد: ۱ و ۲۹.")),
	qq("science", "Which planet is closest to the Sun?", "نزدیک‌ترین سیاره به خورشید کدام است؟", [4]quizText{qt("Mercury", "عطارد"), qt("Venus", "زهره"), qt("Earth", "زمین"), qt("Mars", "مریخ")}, 0, qt("Mercury has the smallest average orbital radius around the Sun.", "عطارد کوچک‌ترین شعاع متوسط مدار را به دور خورشید دارد.")),
	qq("iran", "Which Persian poet is best known for the Shahnameh?", "سرایندهٔ شاهنامه کدام شاعر فارسی‌زبان است؟", [4]quizText{qt("Hafez", "حافظ"), qt("Saadi", "سعدی"), qt("Ferdowsi", "فردوسی"), qt("Rumi", "مولوی")}, 2, qt("Ferdowsi composed the epic Shahnameh.", "فردوسی منظومهٔ حماسی شاهنامه را سرود.")),
	qq("science", "What kind of energy is stored in a stretched spring?", "چه نوع انرژی در فنر کشیده‌شده ذخیره می‌شود؟", [4]quizText{qt("Nuclear", "هسته‌ای"), qt("Elastic potential", "پتانسیل کشسانی"), qt("Light", "نورانی"), qt("Sound", "صوتی")}, 1, qt("A stretched spring stores elastic potential energy.", "فنر کشیده‌شده انرژی پتانسیل کشسانی ذخیره می‌کند.")),
	qq("math", "What is 25% of 240?", "۲۵ درصد ۲۴۰ چند است؟", [4]quizText{qt("40", "۴۰"), qt("50", "۵۰"), qt("60", "۶۰"), qt("80", "۸۰")}, 2, qt("One quarter of 240 is 60.", "یک‌چهارم ۲۴۰ برابر ۶۰ است.")),
	qq("geography", "Which is the largest continent by land area?", "بزرگ‌ترین قاره از نظر مساحت خشکی کدام است؟", [4]quizText{qt("Africa", "آفریقا"), qt("Asia", "آسیا"), qt("Europe", "اروپا"), qt("South America", "آمریکای جنوبی")}, 1, qt("Asia is the largest continent by land area.", "آسیا بزرگ‌ترین قاره از نظر مساحت خشکی است.")),
	qq("general", "How many strings does a standard violin have?", "ویولن استاندارد چند سیم دارد؟", [4]quizText{qt("3", "۳"), qt("4", "۴"), qt("5", "۵"), qt("6", "۶")}, 1, qt("A typical violin has four strings.", "ویولن معمولی چهار سیم دارد.")),
	qq("science", "What is the SI unit of electrical resistance?", "واحد مقاومت الکتریکی در دستگاه SI چیست؟", [4]quizText{qt("Watt", "وات"), qt("Ampere", "آمپر"), qt("Volt", "ولت"), qt("Ohm", "اهم")}, 3, qt("Electrical resistance is measured in ohms (Ω).", "مقاومت الکتریکی بر حسب اهم (Ω) اندازه‌گیری می‌شود.")),
	qq("math", "Which fraction equals 0.75?", "کدام کسر برابر ۰٫۷۵ است؟", [4]quizText{qt("1/4", "۱/۴"), qt("2/3", "۲/۳"), qt("3/4", "۳/۴"), qt("4/5", "۴/۵")}, 2, qt("Three divided by four equals 0.75.", "سه تقسیم بر چهار برابر ۰٫۷۵ است.")),
	qq("iran", "What is the first month of the Solar Hijri calendar?", "نخستین ماه تقویم هجری خورشیدی کدام است؟", [4]quizText{qt("Farvardin", "فروردین"), qt("Ordibehesht", "اردیبهشت"), qt("Esfand", "اسفند"), qt("Mehr", "مهر")}, 0, qt("Farvardin begins the Solar Hijri year.", "فروردین آغاز سال هجری خورشیدی است.")),
	qq("science", "What does a barometer measure?", "فشارسنج (بارومتر) چه چیزی را اندازه می‌گیرد؟", [4]quizText{qt("Humidity", "رطوبت"), qt("Atmospheric pressure", "فشار جو"), qt("Wind speed", "سرعت باد"), qt("Temperature", "دما")}, 1, qt("A barometer measures atmospheric pressure.", "بارومتر فشار جو را اندازه می‌گیرد.")),
	qq("math", "The perimeter of a square is 36 cm. How long is each side?", "محیط مربعی ۳۶ سانتی‌متر است. هر ضلع چند سانتی‌متر طول دارد؟", [4]quizText{qt("6 cm", "۶ سانتی‌متر"), qt("8 cm", "۸ سانتی‌متر"), qt("9 cm", "۹ سانتی‌متر"), qt("12 cm", "۱۲ سانتی‌متر")}, 2, qt("A square has four equal sides; 36÷4=9.", "مربع چهار ضلع مساوی دارد؛ ۳۶÷۴=۹.")),
	qq("geography", "The city of Kyoto is in which country?", "شهر کیوتو در کدام کشور است؟", [4]quizText{qt("China", "چین"), qt("Japan", "ژاپن"), qt("South Korea", "کرهٔ جنوبی"), qt("Thailand", "تایلند")}, 1, qt("Kyoto is a historic city in Japan.", "کیوتو شهری تاریخی در ژاپن است.")),
	qq("science", "Which part of a flowering plant usually absorbs water from soil?", "کدام بخش گیاه گل‌دار معمولاً آب را از خاک جذب می‌کند؟", [4]quizText{qt("Root", "ریشه"), qt("Flower", "گل"), qt("Fruit", "میوه"), qt("Pollen", "گرده")}, 0, qt("Roots absorb water and dissolved minerals from soil.", "ریشه‌ها آب و مواد معدنی محلول را از خاک جذب می‌کنند.")),
	qq("general", "In a standard chess starting position, how many pieces does each player have?", "در وضعیت آغازین شطرنج استاندارد، هر بازیکن چند مهره دارد؟", [4]quizText{qt("12", "۱۲"), qt("14", "۱۴"), qt("16", "۱۶"), qt("18", "۱۸")}, 2, qt("Each player starts with 16 pieces, including eight pawns.", "هر بازیکن با ۱۶ مهره، از جمله هشت پیاده، آغاز می‌کند.")),
	qq("math", "What is the next term in 3, 6, 12, 24 if the same pattern continues?", "اگر الگوی ۳، ۶، ۱۲، ۲۴ ادامه یابد، عدد بعدی چیست؟", [4]quizText{qt("30", "۳۰"), qt("36", "۳۶"), qt("42", "۴۲"), qt("48", "۴۸")}, 3, qt("Each number is twice the previous one.", "هر عدد دو برابر عدد قبلی است.")),
	qq("science", "Which human sense mainly relies on the retina?", "کدام حس انسان عمدتاً به شبکیه وابسته است؟", [4]quizText{qt("Sight", "بینایی"), qt("Hearing", "شنوایی"), qt("Smell", "بویایی"), qt("Taste", "چشایی")}, 0, qt("The retina detects light and supports vision.", "شبکیه نور را تشخیص می‌دهد و در بینایی نقش دارد.")),
	qq("geography", "Which sea is located north of Iran?", "کدام پهنهٔ آبی در شمال ایران قرار دارد؟", [4]quizText{qt("Red Sea", "دریای سرخ"), qt("Caspian Sea", "دریای خزر"), qt("Mediterranean", "مدیترانه"), qt("Black Sea", "دریای سیاه")}, 1, qt("Iran's northern coast borders the Caspian Sea.", "ساحل شمالی ایران در کنار دریای خزر است.")),
	qq("science", "Which metal is liquid at about 20°C and normal pressure?", "کدام فلز در حدود ۲۰ درجهٔ سلسیوس و فشار معمولی مایع است؟", [4]quizText{qt("Iron", "آهن"), qt("Copper", "مس"), qt("Mercury", "جیوه"), qt("Aluminium", "آلومینیوم")}, 2, qt("Mercury melts at approximately −39°C.", "جیوه در حدود ۳۹− درجهٔ سلسیوس ذوب می‌شود.")),
	qq("general", "How many minutes are in two and a half hours?", "دو ساعت و نیم چند دقیقه است؟", [4]quizText{qt("120", "۱۲۰"), qt("135", "۱۳۵"), qt("145", "۱۴۵"), qt("150", "۱۵۰")}, 3, qt("2.5 × 60 = 150 minutes.", "۲٫۵ × ۶۰ برابر ۱۵۰ دقیقه است.")),
}

type quizState struct {
	Version      int     `json:"version"`
	QuestionIDs  []int   `json:"questionIds"`
	OptionOrders [][]int `json:"optionOrders"`
	Round        int     `json:"round"`
	Phase        string  `json:"phase"`
	Deadline     int64   `json:"deadline"`
	Choices      []int   `json:"choices"`
	Ready        []bool  `json:"ready"`
	Scores       []int   `json:"scores"`
	RoundScores  []int   `json:"roundScores"`
}
type quizView struct {
	Turn        int        `json:"turn"`
	Phase       string     `json:"phase"`
	Round       int        `json:"round"`
	MaxRounds   int        `json:"maxRounds"`
	Deadline    int64      `json:"deadline"`
	ServerNow   int64      `json:"serverNow"`
	Category    string     `json:"category"`
	Question    quizText   `json:"question"`
	Options     []quizText `json:"options"`
	Submitted   []bool     `json:"submitted"`
	Ready       []bool     `json:"ready"`
	Scores      []int      `json:"scores"`
	OwnChoice   *int       `json:"ownChoice,omitempty"`
	Chosen      []int      `json:"chosen,omitempty"`
	Correct     *int       `json:"correct,omitempty"`
	Explanation *quizText  `json:"explanation,omitempty"`
	RoundScores []int      `json:"roundScores,omitempty"`
	Legal       []Action   `json:"legal"`
}

func quizResetRound(s *quizState, now int64) {
	n := len(s.Scores)
	s.Phase = "answer"
	s.Deadline = scatterDeadline(now, quizAnswerTime)
	s.Choices = make([]int, n)
	for i := range s.Choices {
		s.Choices[i] = -1
	}
	s.Ready = make([]bool, n)
	s.RoundScores = nil
}
func newQuiz(n int) (Result, error) {
	if n < 2 || n > 8 {
		return Result{}, ErrMove
	}
	ids := make([]int, len(quizPackV1))
	for i := range ids {
		ids[i] = i
	}
	shuffle(ids)
	s := quizState{Version: 1, QuestionIDs: ids[:quizRounds], OptionOrders: make([][]int, quizRounds), Round: 1, Scores: make([]int, n)}
	for i := range s.OptionOrders {
		order := []int{0, 1, 2, 3}
		shuffle(order)
		s.OptionOrders[i] = order
	}
	quizResetRound(&s, time.Now().UnixMilli())
	return quizResult(s, nil)
}
func quizResult(s quizState, w []int) (Result, error) {
	raw, err := json.Marshal(s)
	return Result{State: raw, Winners: w}, err
}
func quizDecode(raw []byte) (quizState, error) {
	var s quizState
	if len(raw) > 100000 || json.Unmarshal(raw, &s) != nil {
		return s, ErrMove
	}
	n := len(s.Scores)
	if s.Version != 1 || n < 2 || n > 8 || s.Round < 1 || s.Round > quizRounds || len(s.QuestionIDs) != quizRounds || len(s.OptionOrders) != quizRounds || len(s.Choices) != n || len(s.Ready) != n || s.Deadline < 0 {
		return s, ErrMove
	}
	seen := map[int]bool{}
	for i, id := range s.QuestionIDs {
		if id < 0 || id >= len(quizPackV1) || seen[id] || len(s.OptionOrders[i]) != 4 {
			return s, ErrMove
		}
		seen[id] = true
		options := map[int]bool{}
		for _, o := range s.OptionOrders[i] {
			if o < 0 || o > 3 || options[o] {
				return s, ErrMove
			}
			options[o] = true
		}
	}
	switch s.Phase {
	case "answer":
		if len(s.RoundScores) != 0 {
			return s, ErrMove
		}
	case "reveal", "finished":
		if len(s.RoundScores) != n {
			return s, ErrMove
		}
	default:
		return s, ErrMove
	}
	if s.Phase == "finished" && s.Round != quizRounds {
		return s, ErrMove
	}
	for i, choice := range s.Choices {
		if choice < -1 || choice > 3 || s.Scores[i] < 0 || s.Scores[i] > quizRounds*10 {
			return s, ErrMove
		}
	}
	return s, nil
}

func quizCorrect(s quizState) int {
	answer := quizPackV1[s.QuestionIDs[s.Round-1]].Answer
	for i, j := range s.OptionOrders[s.Round-1] {
		if j == answer {
			return i
		}
	}
	return -1
}
func quizScore(s *quizState, now int64) []int {
	correct := quizCorrect(*s)
	s.RoundScores = make([]int, len(s.Scores))
	for i, choice := range s.Choices {
		if choice == correct {
			s.RoundScores[i] = 10
			s.Scores[i] += 10
		}
	}
	if s.Round == quizRounds {
		s.Phase = "finished"
		s.Deadline = 0
		return roundWinners(s.Scores)
	}
	s.Phase = "reveal"
	s.Deadline = scatterDeadline(now, quizRevealTime)
	return nil
}
func quizAllAnswered(choices []int) bool {
	for _, c := range choices {
		if c < 0 {
			return false
		}
	}
	return true
}

func moveQuiz(raw []byte, seat int, a Action) (Result, error) {
	s, err := quizDecode(raw)
	if err != nil || seat < 0 || seat >= len(s.Scores) || s.Phase == "finished" || a.From != 0 || a.Suit != "" || a.Card != "" {
		return Result{}, ErrMove
	}
	now := time.Now().UnixMilli()
	expired := now >= s.Deadline
	var winners []int
	switch s.Phase {
	case "answer":
		switch a.Kind {
		case "answer":
			if expired || s.Choices[seat] != -1 || a.To < 0 || a.To > 3 {
				return Result{}, ErrMove
			}
			s.Choices[seat] = a.To
			if quizAllAnswered(s.Choices) {
				winners = quizScore(&s, now)
			}
		case "reveal":
			if !expired || a.To != 0 {
				return Result{}, ErrMove
			}
			winners = quizScore(&s, now)
		default:
			return Result{}, ErrMove
		}
	case "reveal":
		if a.To != 0 {
			return Result{}, ErrMove
		}
		switch a.Kind {
		case "next":
			if expired || s.Ready[seat] {
				return Result{}, ErrMove
			}
			s.Ready[seat] = true
			if scatterAll(s.Ready) {
				s.Round++
				quizResetRound(&s, now)
			}
		case "advance":
			if !expired {
				return Result{}, ErrMove
			}
			s.Round++
			quizResetRound(&s, now)
		default:
			return Result{}, ErrMove
		}
	default:
		return Result{}, ErrMove
	}
	return quizResult(s, winners)
}

func viewQuiz(raw []byte, seat int) (any, error) {
	s, err := quizDecode(raw)
	if err != nil || seat < -1 || seat >= len(s.Scores) {
		return nil, ErrMove
	}
	now := time.Now().UnixMilli()
	expired := now >= s.Deadline
	q := quizPackV1[s.QuestionIDs[s.Round-1]]
	v := quizView{Turn: -1, Phase: s.Phase, Round: s.Round, MaxRounds: quizRounds, Deadline: s.Deadline, ServerNow: now, Category: q.Category, Question: q.Prompt, Options: make([]quizText, 4), Submitted: make([]bool, len(s.Scores)), Ready: s.Ready, Scores: s.Scores, Legal: []Action{}}
	for i, j := range s.OptionOrders[s.Round-1] {
		v.Options[i] = q.Options[j]
	}
	for i, choice := range s.Choices {
		v.Submitted[i] = choice >= 0
	}
	if s.Phase != "answer" {
		correct := quizCorrect(s)
		v.Correct = &correct
		v.Explanation = &q.Explanation
		v.Chosen = s.Choices
		v.RoundScores = s.RoundScores
	}
	if seat >= 0 {
		switch s.Phase {
		case "answer":
			if s.Choices[seat] >= 0 {
				choice := s.Choices[seat]
				v.OwnChoice = &choice
			}
			if expired {
				v.Legal = append(v.Legal, Action{Kind: "reveal"})
			} else if s.Choices[seat] < 0 {
				for i := 0; i < 4; i++ {
					v.Legal = append(v.Legal, Action{Kind: "answer", To: i})
				}
			}
		case "reveal":
			if expired {
				v.Legal = append(v.Legal, Action{Kind: "advance"})
			} else if !s.Ready[seat] {
				v.Legal = append(v.Legal, Action{Kind: "next"})
			}
		}
	}
	return v, nil
}
