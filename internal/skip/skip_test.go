package skip

import (
	"strings"
	"testing"
)

// The rules the feed vault uses: Russian law makes an ad carry an erid
// token, in its text or its links; some channels tag theirs #реклама.
var ads = []string{
	`(?i)(^|[^\pL\pN_])erid\b\s*[:=]?\s*\w{6,}`,
	`(?i)#реклама`,
}

func TestMatch(t *testing.T) {
	r, err := Compile(ads)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		title, url, body string
		want             int // index into ads, or -1
	}{
		{"Новый курс", "", "Реклама. ПАО «Банк», ИНН 77. erid: 2W5zFHAvuSq", 0},
		{"Ad", "", "Реклама. ООО «X». ERID:LjN8KXyz", 0},
		{"Ad", "", "[Записаться](https://x.ru/?utm=tg&erid=2Vtzqx)", 0},
		{"VPN", "", "18+ #реклама В декабре цены вырастут", 1},
		{"SberID", "", "SberID как ни крути, а используется", -1},
		{"Ads", "", "реклама в ChatGPT уже приносит 3 млрд", -1},
		{"Яндекс", "", "Хоренян Сурен, Яндекс Реклама", -1},
		{"Разговор", "", "Разговор Гордеевой и Альбац:\n\n" +
			"> [YouTube: Альбац](https://youtu.be/x)\n>\n" +
			"> Скидка 45% ERID: LjN8KSuPd Реклама.\n", -1},
		{"Курс", "", "> [In reply to X](https://t.me/x/1)\n\n" +
			"Курс. erid: 2W5zFHAvuSq", 0},
		{"erid: 2W5zFHAvuSq", "", "", 0},
	} {
		got := r.Match(tc.title, tc.url, tc.body)
		want := ""
		if tc.want >= 0 {
			want = ads[tc.want]
		}
		if got != want {
			t.Errorf("Match(%q, %q) = %q, want %q",
				tc.title, tc.body, got, want)
		}
	}
}

func TestCompileErrors(t *testing.T) {
	_, err := Compile([]string{"ok", "(?<!x)y"})
	if err == nil || !strings.Contains(err.Error(), "(?<!x)y") {
		t.Errorf("err = %v, want one naming the bad pattern", err)
	}
}

func TestNoRules(t *testing.T) {
	r, err := Compile(nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Match("erid: 2W5zFHAvuSq", "", "") != "" {
		t.Error("an empty rule set matched")
	}
	var nilRules *Rules
	if nilRules.Match("x", "", "") != "" {
		t.Error("nil rules matched")
	}
}
