package domain

import "testing"

func TestNormalizeWord(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Hello", "hello"},
		{"  Grüße  ", "grüße"},
		{"STRASSE", "strasse"},
		{"  multiple   inner \t spaces ", "multiple inner spaces"},
		{"écoles des Écoles", "écoles des écoles"},
		{"", ""},
	}
	for _, c := range cases {
		if got := NormalizeWord(c.in); got != c.want {
			t.Errorf("NormalizeWord(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDeckValidate(t *testing.T) {
	ok := Deck{Title: "  Базовый ", Language: LangEN}
	if err := ok.Validate(); err != nil {
		t.Errorf("valid deck rejected: %v", err)
	}
	if (Deck{Title: "   ", Language: LangEN}).Validate() == nil {
		t.Error("empty title must fail")
	}
	if (Deck{Title: "ok", Language: "es"}).Validate() == nil {
		t.Error("unsupported language must fail")
	}
	long := Deck{Title: string(make([]rune, MaxTitleLen+1)), Language: LangDE}
	if long.Validate() == nil {
		t.Error("too long title must fail")
	}
}

func TestCardValidate(t *testing.T) {
	ok := Card{
		Word: "Haus", Translation: "дом", Status: StatusNew, Box: 1,
	}
	if err := ok.Validate(); err != nil {
		t.Errorf("valid card rejected: %v", err)
	}
	cases := []Card{
		{Word: " ", Translation: "дом", Status: StatusNew, Box: 1},
		{Word: "Haus", Translation: "  ", Status: StatusNew, Box: 1},
		{Word: "Haus", Translation: "дом", Status: StatusNew, Box: 0},
		{Word: "Haus", Translation: "дом", Status: StatusNew, Box: 6},
		{Word: "Haus", Translation: "дом", Status: "meh", Box: 1},
	}
	for i, c := range cases {
		if err := c.Validate(); err == nil {
			t.Errorf("case %d must fail", i)
		}
	}
}

func TestLanguageParsing(t *testing.T) {
	if l, err := ParseLanguage("fr"); err != nil || l != LangFR {
		t.Errorf("ParseLanguage(fr) = %v, %v", l, err)
	}
	if _, err := ParseLanguage("xx"); err == nil {
		t.Error("unknown language must fail")
	}
	if _, err := ParseLanguage("ru"); err != nil {
		t.Errorf("ru is a valid language: %v", err)
	}
	if LangRU.ValidStudy() {
		t.Error("ru must not be a study language")
	}
}
