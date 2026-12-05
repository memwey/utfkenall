package utfkenall

import "github.com/memwey/utfkenall/internal/kana"

// Transliterate spells out full-width katakana in Hepburn, one kana at a time:
// マルノウチ becomes "Marunouchi" and トウキョウ becomes "Toukyou".
//
// This is a second opinion on [Name.Romaji], not a replacement for it. Since
// the November 2026 edition Japan Post spells out long vowels as well, so the
// two agree on most names. They differ where Hepburn assimilates ン before b,
// m and p, writes ッチ as tch, reads loanword digraphs as one sound, and
// repeats the vowel before ー where Japan Post writes u after an o:
//
//	                  Name.Romaji     Transliterate(Name.Kana)
//	マルノウチ (丸の内)  Marunouchi      Marunouchi
//	シンマチ (新町)     Shinmachi       Shimmachi
//	ハッチョウ (八丁)   Hacchou         Hatchou
//	ルークシュポール     Ruukushupouru   Ruukushupooru
//
// Use Name.Romaji to display an address, and Transliterate to also match
// romaji somebody typed in Hepburn:
//
//	for a := range utfkenall.All() {
//		index(a, a.Town.Romaji, utfkenall.Transliterate(a.Town.Kana))
//	}
//
// Neither drops long vowels the way English usually does. Katakana does not
// record whether a vowel pair is one long vowel or two syllables — 丸の内 is
// maru-no-uchi, 東京 is tō-kyō — so a search for "chuo" finds Chuuou only if
// long vowels are folded out of both sides.
//
// Input that is not katakana is passed through when it is ASCII and dropped
// otherwise, so digits and hyphens inside a reading survive.
func Transliterate(katakana string) string {
	return kana.Titlecase(kana.Romaji(katakana))
}
