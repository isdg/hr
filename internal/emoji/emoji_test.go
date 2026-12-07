package emoji

import "testing"

func TestStrip(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"Hello 🔥 world", "Hello world"},
		{"🔥 Title", "Title"},
		{"Title 🔥", "Title"},
		{"🔥🔥 Два 🚀 🚀 огня", "Два огня"},
		{"word🔥word", "word word"},
		{"(addressing 60 👍).", "(addressing 60)."},
		{"Hi 🔥, there", "Hi, there"},
		{"© 2024 Acme™ ↔ ❤", "© 2024 Acme™ ↔ ❤"},
		{"↔\uFE0F arrows ❤\uFE0F", "arrows"},
		{"1\uFE0F\u20E3 Первое #\uFE0F\u20E3 2", "1 Первое # 2"},
		{"🇷🇺 Россия", "Россия"},
		{"👨\u200D💻 dev ❤\uFE0F\u200D🔥 love", "dev love"},
		{"👍🏽 ok ☝🏻 one", "ok one"},
		{"🏴\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F x",
			"x"},
		{"a\uFE0Fb", "ab"},
		{"✅ да ✔\uFE0F ok ✔ ❌ нет ✖\uFE0F", "да ok нет"},
		{"✓ OpenAI купила Astral.", "OpenAI купила Astral."},
		{"Шпаргалка ✓", "Шпаргалка"},
		{"a ✗ b ✘ c", "a b c"},
		{"🎃\uFE0F\uFE0F\uFE0F\uFE0F **Розыгрыш**", "**Розыгрыш**"},
		{"क्\u200Dष", "क्\u200Dष"},
		{"no emoji at all", "no emoji at all"},
	} {
		if got := Strip(tt.in); got != tt.want {
			t.Errorf("Strip(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestStripMarkdown(t *testing.T) {
	for _, tt := range []struct{ name, in, want string }{
		{"bold emoji", "**🔥** **MWS Cloud** added",
			"**MWS Cloud** added"},
		{"emoji in bold", "**🔥 Важно** сегодня", "**Важно** сегодня"},
		{"emoji image", "more ![🙂](https://s.w.org/1f642.png) text",
			"more text"},
		{"emoji link", "see [👉](https://hf.co/blog) now",
			"see <https://hf.co/blog> now"},
		{"relative emoji link", "a [🔗](/s/x) b", "a b"},
		{"link text", "[🔥 News](https://x.y)", "[News](https://x.y)"},
		{"destination", "[a](https://x.y/🔥)", "[a](https://x.y/🔥)"},
		{"autolink", "<https://x.y/🔥>", "<https://x.y/🔥>"},
		{"code span", "say `hi 😊` 😊", "say `hi 😊`"},
		{"fenced", "🔥 a\n\n```\nprint(\"😊\")\n```\n",
			"a\n\n```\nprint(\"😊\")\n```\n"},
		{"indented", "text\n\n    x = \"😊\"\n", "text\n\n    x = \"😊\"\n"},
		{"inline html", `<img alt="😊"> <b>😊 hi</b>`, `<img alt="😊"> <b>hi</b>`},
		{"end tag", "<i>hi 😊</i>", "<i>hi</i>"},
		{"html block", "<div>\n😊\n</div>\n\n😊 x\n", "<div>\n😊\n</div>\n\nx\n"},
		{"list item", "- a\n- 🔥\n- b\n", "- a\n- b\n"},
		{"emoji line", "Text\n🔥🔥\nMore\n", "Text\nMore\n"},
		{"heading", "# 🚀 Запуск\n\nТекст 🚀\n", "# Запуск\n\nТекст\n"},
		{"quote", "> 🔥 цитата\n", "> цитата\n"},
		{"escape", `\*🔥\*`, `\*\*`},
		{"plain", "*just* [text](u) `code`", "*just* [text](u) `code`"},
		{"table", "| a | ✅ | ❌ |\n", "| a | ✓ | ✗ |\n"},
		{"mark link", "[✅](https://x.y)", "[✓](https://x.y)"},
		{"text marks", "done ✓ or ✗\n", "done ✓ or ✗\n"},
		{"heading marks", "# ✓ Итог ✅\n\n✅ да\n", "# Итог\n\n✓ да\n"},
		{"setext marks", "Итог ✓\n===\n", "Итог\n===\n"},
	} {
		got := string(StripMarkdown([]byte(tt.in)))
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
		if again := string(StripMarkdown([]byte(got))); again != got {
			t.Errorf("%s: not idempotent: %q -> %q", tt.name, got, again)
		}
	}
}
