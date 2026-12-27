package adtext

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	src := Source{Names: []string{"@Fura_putak_n1", "Грузы Узбекистан 🚛", "https://t.me/yuk_markazi"}, Author: "@Ali_logist"}
	cases := []struct{ name, in, want string }{
		{"обычный текст не трогаем", "Ташкент – Самарканд\nЦемент 20 т\n\nТел. 90 123 45 67", "Ташкент – Самарканд\nЦемент 20 т\n\nТел. 90 123 45 67"},
		{"подпись канала", "Toshkent – Buxoro 10 t\n998901234567\n\n@Fura_putak_n1", "Toshkent – Buxoro 10 t\n998901234567"},
		{"ник канала в строке с телефоном", "Tel: +998 90 123-45-67 @fura_putak_n1", "Tel: +998 90 123-45-67"},
		{"ник автора остаётся", "Yuk bor 5 t\nMurojaat: @Ali_logist", "Yuk bor 5 t\nMurojaat: @Ali_logist"},
		{"ссылка на автора – его ник", "Писать https://t.me/Ali_logist.", "Писать @ali_logist"},
		{"зовут в канал", "Груз 5 т\n👉 Подписывайтесь: https://t.me/abc\nБизнинг каналимиз", "Груз 5 т"},
		{"канал без ссылки", "Наш канал: Грузы Узбекистан\nГруз 5 т", "Груз 5 т"},
		{"название канала строкой", "🚛 ГРУЗЫ УЗБЕКИСТАН\nТашкент – Навои", "Ташкент – Навои"},
		{"название без собаки", "Fura putak N1\nТашкент – Навои", "Ташкент – Навои"},
		{"труба канализации – груз", "Канализация трубаси 10 т\nКанальный швеллер 5 т", "Канализация трубаси 10 т\nКанальный швеллер 5 т"},
		{"канал и телефон в одной строке", "Канал сув трубаси, тел 90 123 45 67", "Канал сув трубаси, тел 90 123 45 67"},
		{"разметка ссылки", "Груз 5 т\n[Fura putak](https://t.me/Fura_putak_n1)", "Груз 5 т"},
		{"разметка с телефоном", "[+998901234567](tg://resolve?phone=998901234567) звоните", "+998901234567 звоните"},
		{"телеграм и ссылка", "Груз\nTelegram: t.me/abc_def", "Груз"},
		{"закрытый канал", "Груз\nhttps://t.me/+AbCdEf123 | https://t.me/c/123/45", "Груз"},
		{"почта не ник", "Почта cargo@mail.ru", "Почта cargo@mail.ru"},
		{"ник приклеен к номеру", "Тел 901234567@Fura_putak_n1", "Тел 901234567"},
		{"цена и вес целы", "25 тонн, 1600$, 100% oldindan @chujoy", "25 тонн, 1600$, 100% oldindan"},
		{"только ссылка", "https://t.me/Fura_putak_n1/55", ""},
		{"пусто", "", ""},
		{"переводы строк Windows", "a б\r\n@Fura_putak_n1\r\nв г", "a б\nв г"},
	}
	for _, c := range cases {
		got := Clean(c.in, src)
		if got != c.want {
			t.Errorf("%s:\n  вышло  %q\n  ждали  %q", c.name, got, c.want)
		}
		if again := Clean(got, src); again != got {
			t.Errorf("%s: второй проход изменил текст: %q", c.name, again)
		}
	}
}

func TestAuthor(t *testing.T) {
	ch := []string{"@Fura_putak_n1", "yuk_markazi", "Грузы"}
	for in, want := range map[string]string{"@Ali_logist": "@Ali_logist", "@fura_putak_N1": "", "@Yuk_Markazi": "", "@yuk_bot": "", "@YukBot": "", "": "", "abbott_uz": "abbott_uz"} {
		if got := Author(in, ch); got != want {
			t.Errorf("%q: %q, ждали %q", in, got, want)
		}
	}
}

// На любом тексте: не падаем, след канала не остаётся, телефон не теряется.
func FuzzClean(f *testing.F) {
	f.Add("Груз 5 т @Fura_putak_n1 https://t.me/x 90 123 45 67")
	f.Add("[a](https://t.me/b) \n\n\n @@@ t.me/ www.")
	f.Fuzz(func(t *testing.T, s string) {
		got := Clean(s+"\nТел 901234567\n@Fura_putak_n1", Source{Names: []string{"@Fura_putak_n1"}})
		if !strings.Contains(got, "901234567") {
			t.Fatalf("потеряли телефон: %q", got)
		}
		if strings.Contains(strings.ToLower(got), "@fura_putak_n1") {
			t.Fatalf("виден канал: %q", got)
		}
	})
}
