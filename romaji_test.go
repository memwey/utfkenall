package utfkenall_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode"

	"github.com/memwey/utfkenall"
)

func TestTransliterate(t *testing.T) {
	for _, tt := range []struct{ kana, want string }{
		{"マルノウチ", "Marunouchi"},
		{"トウキョウ", "Toukyou"},
		{"チヨダ", "Chiyoda"},
		{"オオドオリニシ", "Oodoorinishi"},
		{"ミヤノモリ１ジョウ", "Miyanomori1-jou"},
		{"", ""},
	} {
		if got := utfkenall.Transliterate(tt.kana); got != tt.want {
			t.Errorf("Transliterate(%q) = %q, want %q", tt.kana, got, tt.want)
		}
	}
}

// Since November 2026 Japan Post spells out long vowels too, so the two agree
// on 丸の内. They still part ways over consonants: Japan Post keeps ン as N
// before a labial, where Hepburn assimilates it.
func TestTransliterateBesideThePublishedSpelling(t *testing.T) {
	for _, tt := range []struct{ code, kanji, published, transliterated string }{
		{"100-0005", "丸の内", "Marunouchi", "Marunouchi"},
		{"012-1102", "新町", "Shinmachi", "Shimmachi"},
	} {
		addr, err := utfkenall.Lookup(tt.code)
		if err != nil {
			t.Fatal(err)
		}
		if addr.Town.Kanji != tt.kanji {
			t.Fatalf("%s: expected %s, got %q", tt.code, tt.kanji, addr.Town.Kanji)
		}
		if addr.Town.Romaji != tt.published {
			t.Errorf("%s: Town.Romaji = %q, want Japan Post's %s", tt.kanji, addr.Town.Romaji, tt.published)
		}
		if got := utfkenall.Transliterate(addr.Town.Kana); got != tt.transliterated {
			t.Errorf("%s: Transliterate(%q) = %q, want %s", tt.kanji, addr.Town.Kana, got, tt.transliterated)
		}
	}
}

// Both conventions spell out every vowel, so they coincide unless a name has
// an ン before b, m or p, a ッチ, a ー after an o, a loanword or a word break
// Japan Post adds — most names have none. If Transliterate ever broke,
// agreement would collapse rather than settle where it does.
func TestTransliterateAgreementWithThePublishedSpelling(t *testing.T) {
	var same, sameSound, total int
	for a := range utfkenall.All() {
		if a.Town.Kana == "" || a.RomajiEstimated {
			continue
		}
		total++
		got := utfkenall.Transliterate(a.Town.Kana)
		if got == a.Town.Romaji {
			same++
		}
		if sound(got) == sound(a.Town.Romaji) {
			sameSound++
		}
		if got == "" {
			t.Fatalf("Transliterate(%q) is empty for %s", a.Town.Kana, a.Town.Kanji)
		}
	}
	exact, sounded := 100*float64(same)/float64(total), 100*float64(sameSound)/float64(total)
	t.Logf("of %d named towns, Transliterate matches Japan Post exactly %.1f%% of the time, in letters %.1f%%",
		total, exact, sounded)
	// 70.9% and 95.4% on the November 2026 edition.
	if exact < 65 {
		t.Errorf("only %.1f%% agree exactly; the two conventions should overlap on most names", exact)
	}
	if sounded < 90 {
		t.Errorf("only %.1f%% agree in letters; past word breaks the two differ over a few consonants alone", sounded)
	}
}

// sound keeps only the letters and digits of s, in lower case, so spellings
// can be compared without Japan Post's word breaks.
func sound(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ExampleTransliterate() {
	addr, err := utfkenall.Lookup("012-1102")
	if err != nil {
		panic(err)
	}
	fmt.Println(addr.Town.Kanji, addr.Town.Kana)
	fmt.Println("published:   ", addr.Town.Romaji)
	fmt.Println("Hepburn:     ", utfkenall.Transliterate(addr.Town.Kana))
	// Output:
	// 新町 シンマチ
	// published:    Shinmachi
	// Hepburn:      Shimmachi
}

func BenchmarkTransliterate(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		utfkenall.Transliterate("オオドオリニシ")
	}
}
