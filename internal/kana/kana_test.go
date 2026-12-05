package kana

import "testing"

func TestPostalRomaji(t *testing.T) {
	tests := []struct {
		name string
		kana string
		want string
	}{
		{"plain", "チヨダ", "CHIYODA"},
		{"sokuon doubles the consonant", "サッポロ", "SAPPORO"},
		{"sokuon before ch doubles the c", "ハッチョウ", "HACCHOU"},
		{"sokuon before shi", "ミッシリ", "MISSHIRI"},
		{"long o written oo is kept", "オオドオリニシ", "OODOORINISHI"},
		{"long o written ou is kept", "ホッカイドウ", "HOKKAIDOU"},
		{"long u is kept", "チュウオウ", "CHUUOU"},
		{"long vowel mark repeats the vowel", "ターミナル", "TAAMINARU"},
		{"long vowel mark after o is u", "ジョータワー", "JOUTAWAA"},
		{"nothing to repeat before the mark", "ーカイチ", "KAICHI"},
		{"ai is not a long vowel", "アイノサト", "AINOSATO"},
		{"ii", "ニイガタ", "NIIGATA"},
		{"ei", "ケイセイ", "KEISEI"},
		{"n before b stays n", "オンベツ", "ONBETSU"},
		{"n before m stays n", "シンマチ", "SHINMACHI"},
		{"n before p stays n", "サンポ", "SANPO"},
		{"n before a vowel takes no apostrophe", "サンエイ", "SANEI"},
		{"small vowel after a consonant is its own mora", "ビルディング", "BIRUDEINGU"},
		{"small e after ji", "ジェイエイ", "JIEIEI"},
		{"small e after u", "スウェーデン", "SUUEEDEN"},
		{"small i after fu", "オフィス", "OFUISU"},
		{"vu reads as bu", "ヴィソン", "BUISON"},
		{"yoon still combines", "キョウトシシモギョウク", "KYOUTOSHISHIMOGYOUKU"},
		{"digits are separated from the mora after them", "キタ１ジョウニシ", "KITA1-JOUNISHI"},
		{"multi-digit numbers", "シノロ１０ジョウ", "SHINORO10-JOU"},
		{"digits at the end need no separator", "チョウメ２", "CHOUME2"},
		{"full-width letters are separated like digits", "シティＡトウ", "SHITEIA-TOU"},
		{"full-width letters at the end", "タワーＸ", "TAWAAX"},
		{"ji and zu", "フジミヅカ", "FUJIMIZUKA"},
		{"wo reads as o", "ヲノゾク", "ONOZOKU"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PostalRomaji(tt.kana); got != tt.want {
				t.Errorf("PostalRomaji(%q) = %q, want %q", tt.kana, got, tt.want)
			}
		})
	}
}

// Romaji is Hepburn. Like PostalRomaji it keeps every vowel; these are where
// the two part ways, plus the cases they share.
func TestRomaji(t *testing.T) {
	tests := []struct {
		name string
		kana string
		want string
	}{
		{"maru-no-uchi", "マルノウチ", "MARUNOUCHI"},
		{"to-kyo", "トウキョウ", "TOUKYOU"},
		{"oo stays", "オオドオリニシ", "OODOORINISHI"},
		{"uu stays", "チュウオウ", "CHUUOU"},
		{"long vowel mark repeats the vowel", "ヨーカイチ", "YOOKAICHI"},
		{"long vowel mark after o repeats the o", "ジョータワー", "JOOTAWAA"},
		{"nothing to repeat before the mark", "ーカイチ", "KAICHI"},
		{"sokuon is unaffected", "サッポロ", "SAPPORO"},
		{"sokuon before ch becomes t", "ハッチョウ", "HATCHOU"},
		{"n assimilates before a labial", "グンマ", "GUMMA"},
		{"loanword digraphs combine", "ビルディング", "BIRUDINGU"},
		{"vu stays vu", "ヴィソン", "VISON"},
		{"full-width letters are dropped", "タワーＸ", "TAWAA"},
		{"digits are unaffected", "キタ１ジョウニシ", "KITA1-JOUNISHI"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Romaji(tt.kana); got != tt.want {
				t.Errorf("Romaji(%q) = %q, want %q", tt.kana, got, tt.want)
			}
		})
	}
}

// Without an assimilating ン, a ッチ, a loanword digraph or a long vowel mark
// after o, the two conventions cannot differ, which is most of the database.
func TestBothStylesAgreeOnPlainNames(t *testing.T) {
	for _, kana := range []string{"チヨダ", "ヨナグニ", "アサヒガオカ", "サッポロ", "ニイガタ", "アイノサト", "マルノウチ", "トウキョウ", "ターミナル"} {
		if a, b := Romaji(kana), PostalRomaji(kana); a != b {
			t.Errorf("%q: Romaji = %q but PostalRomaji = %q", kana, a, b)
		}
	}
}

// Real names, spelled by Japan Post themselves in the November 2026 edition.
func TestPostalRomajiAgainstOfficialSpellings(t *testing.T) {
	tests := []struct{ kana, official string }{
		{"チヨダ", "CHIYODA"},
		{"ヨナグニ", "YONAGUNI"},
		{"マルノウチ", "MARUNOUCHI"},
		{"アサヒガオカ", "ASAHIGAOKA"},
		{"オオドオリヒガシ", "OODOORIHIGASHI"},
		{"タイユウサガリニシ", "TAIYUUSAGARINISHI"},
		{"ナラヤマフルカワシンマチ", "NARAYAMAFURUKAWASHINMACHI"},
		{"ホドノハッチョウ", "HODONOHACCHOU"},
		{"シロミジョータワー", "SHIROMIJOUTAWAA"},
		{"マルノウチマルノウチビルディング", "MARUNOUCHIMARUNOUCHIBIRUDEINGU"},
		{"シンコウジヴィレッジ", "SHINKOUJIBUIREJJI"},
		{"ハルミオフィスタワーＸ", "HARUMIOFUISUTAWAAX"},
	}
	for _, tt := range tests {
		if got := PostalRomaji(tt.kana); got != tt.official {
			t.Errorf("PostalRomaji(%q) = %q, Japan Post writes %q", tt.kana, got, tt.official)
		}
	}
}

func TestTitlecase(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"CHIYODA", "Chiyoda"},
		{"ODORINISHI", "Odorinishi"},
		{"MIYANOMORI 1-JO", "Miyanomori 1-jo"},
		{"KITA1-JONISHI", "Kita1-jonishi"},
		{"SHINOROCHO KAMISHINORO", "Shinorocho Kamishinoro"},
		{"", ""},
	} {
		if got := Titlecase(tt.in); got != tt.want {
			t.Errorf("Titlecase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCapitalize(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"AINOSATO", "Ainosato"},
		{"1-JO", "1-jo"},
		{"KITA1-JONISHI", "Kita1-jonishi"},
		{"KU", "Ku"},
		{"", ""},
	} {
		if got := Capitalize(tt.in); got != tt.want {
			t.Errorf("Capitalize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPassesThroughUnknownRunes(t *testing.T) {
	// Anything the transliterator cannot read must not corrupt what it can.
	if got := PostalRomaji("チヨダ-ク"); got != "CHIYODA-KU" {
		t.Errorf("PostalRomaji = %q", got)
	}
	if got := PostalRomaji("チヨダ 　ク"); got != "CHIYODA KU" {
		t.Errorf("dropped the wrong space characters: %q", got)
	}
}

func FuzzRomaji(f *testing.F) {
	for _, s := range []string{"チヨダ", "サッポロ", "オオドオリニシ", "キタ１ジョウ", "", "ッ", "ー", "ン", "ーー"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, kana string) {
		// The only contract is that both styles terminate and stay printable.
		for _, got := range []string{Romaji(kana), PostalRomaji(kana)} {
			for _, r := range got {
				if r == '�' {
					t.Fatalf("%q produced a replacement character: %q", kana, got)
				}
			}
		}
	})
}
