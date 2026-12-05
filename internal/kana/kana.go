// Package kana transliterates Japanese katakana into Latin script.
//
// It offers the two conventions this repository needs. Both spell out every
// long vowel; they differ over a handful of consonant and loanword rules:
//
//	kana.Romaji("シンマチ")        // SHIMMACHI — Hepburn
//	kana.PostalRomaji("シンマチ")  // SHINMACHI — Japan Post's KEN_ALL_ROME.CSV
//
// Neither recovers the long vowels that English convention leaves unmarked:
// katakana does not record whether a vowel pair is one long vowel or two
// syllables. 丸の内 is maru-no-uchi and 東京 is tō-kyō, but both come out with
// every vowel written, MARUNOUCHI and TOUKYOU.
//
// Output is upper case, matching the raw Japan Post datasets. Run it through
// [Titlecase] for display.
package kana

import (
	"strings"
	"unicode"
)

// style picks between the two conventions.
type style int

const (
	// hepburn assimilates ン before a labial (GUMMA), writes ッチ as TCH and
	// reads loanword digraphs as one mora (ディ -> DI).
	hepburn style = iota
	// postal is what Japan Post has written since the November 2026 edition:
	// ン is always N, ッチ is CCH, small vowels are vowels of their own
	// (ディ -> DEI, ヴィ -> BUI), and ー after an o-sound is U, as in オウ.
	postal
)

// Romaji spells out every kana in Hepburn: マルノウチ becomes MARUNOUCHI and
// トウキョウ becomes TOUKYOU. Because no vowel is discarded, the result can be
// matched against romaji that a person typed from the reading.
func Romaji(katakana string) string { return convert(katakana, hepburn) }

// PostalRomaji follows the convention Japan Post uses in KEN_ALL_ROME.CSV as of
// the November 2026 edition: every vowel spelled out, ン always N, ッチ as CCH,
// and small vowels read on their own. シンマチ becomes SHINMACHI, ハッチョウ
// becomes HACCHOU, ビルディング becomes BIRUDEINGU.
func PostalRomaji(katakana string) string { return convert(katakana, postal) }

func convert(katakana string, st style) string {
	src := []rune(katakana)
	var b strings.Builder
	b.Grow(len(katakana))

	for i := 0; i < len(src); {
		r := src[i]

		switch {
		case r == 'ー':
			// The long vowel mark carries no vowel of its own, so spelling it
			// out means repeating whatever came before it. Japan Post writes
			// it after an o-sound as U instead, the way オウ is written:
			// ジョー -> JOU, just like ジョウ.
			if s := b.String(); s != "" && isVowel(s[len(s)-1]) {
				v := s[len(s)-1]
				if st == postal && v == 'O' {
					v = 'U'
				}
				b.WriteByte(v)
			}
			i++
			continue

		case r == 'ッ':
			// Small tsu doubles the next consonant. Before CH, Hepburn writes
			// T (ハッチョウ -> HATCHOU) and Japan Post doubles the C (HACCHOU).
			next := ""
			if i+1 < len(src) {
				next, _ = lookup(src[i+1:], st)
			}
			switch {
			case next == "":
				// Trailing or unmappable; nothing to double.
			case st == hepburn && strings.HasPrefix(next, "CH"):
				b.WriteByte('T')
			default:
				b.WriteByte(next[0])
			}
			i++
			continue

		case r >= '０' && r <= '９':
			b.WriteRune(r - '０' + '0')
			// Japan Post separates a number from the mora that follows it:
			// キタ１ジョウ -> KITA1-JOU.
			if i+1 < len(src) && isKana(src[i+1]) {
				b.WriteByte('-')
			}
			i++
			continue

		case r >= '0' && r <= '9':
			b.WriteRune(r)
			if i+1 < len(src) && isKana(src[i+1]) {
				b.WriteByte('-')
			}
			i++
			continue

		case st == postal && r >= 'Ａ' && r <= 'Ｚ':
			// A full-width letter, as in a building's wing, is written as
			// itself and split from the kana after it the way a number is:
			// シティＡトウ -> SHITEIA-TOU.
			b.WriteRune(r - 'Ａ' + 'A')
			if i+1 < len(src) && isKana(src[i+1]) {
				b.WriteByte('-')
			}
			i++
			continue
		}

		out, width := lookup(src[i:], st)
		if out == "" {
			// Anything that is not katakana (punctuation left over from a note,
			// stray ASCII) is passed through if printable and dropped if not.
			if r < 0x80 {
				b.WriteRune(r)
			}
			i++
			continue
		}

		if st == hepburn && out == "N" && i+width < len(src) {
			// ン assimilates before a labial in Hepburn: グンマ -> GUMMA. Japan
			// Post now keeps it N, though their prefecture column still says
			// GUMMA KEN.
			if n, _ := lookup(src[i+width:], st); n != "" && strings.IndexByte("BMP", n[0]) >= 0 {
				out = "M"
			}
		}
		b.WriteString(out)
		i += width
	}

	return b.String()
}

// Titlecase renders upper-case romaji for display: each space-separated word
// keeps only its first letter capitalised, and a word that starts with a digit
// is left lower case throughout.
//
//	AINOSATO 1-JO -> Ainosato 1-jo
//	KITA1-JONISHI -> Kita1-jonishi
func Titlecase(romaji string) string {
	words := strings.Fields(romaji)
	for i, w := range words {
		words[i] = Capitalize(w)
	}
	return strings.Join(words, " ")
}

// Capitalize lower-cases a single word and upper-cases its first rune, but only
// if that rune is a letter: "AINOSATO" becomes "Ainosato", "1-JO" becomes
// "1-jo", "KITA1-JONISHI" becomes "Kita1-jonishi".
func Capitalize(w string) string {
	rs := []rune(strings.ToLower(w))
	if len(rs) > 0 && unicode.IsLetter(rs[0]) {
		rs[0] = unicode.ToUpper(rs[0])
	}
	return string(rs)
}

func isVowel(b byte) bool { return strings.IndexByte("AIUEO", b) >= 0 }

func isKana(r rune) bool { return r >= 0x30A1 && r <= 0x30FA }

// lookup returns the romaji for the mora starting at src and how many runes it
// consumed, preferring the two-rune digraph when there is one.
//
// Japan Post reads a small vowel as a vowel of its own rather than as part of a
// loanword digraph, so in the postal style only the ャュョ digraphs combine:
// ディ is DEI and ジェ is JIE. ヴ, which they treat as ブ, is BU.
func lookup(src []rune, st style) (romaji string, width int) {
	if len(src) >= 2 && (st == hepburn || !isSmallVowel(src[1])) {
		if v, ok := digraphs[[2]rune{src[0], src[1]}]; ok {
			return v, 2
		}
	}
	if st == postal && src[0] == 'ヴ' {
		return "BU", 1
	}
	if v, ok := monographs[src[0]]; ok {
		return v, 1
	}
	return "", 0
}

func isSmallVowel(r rune) bool { return strings.ContainsRune("ァィゥェォ", r) }

var monographs = map[rune]string{
	'ア': "A", 'イ': "I", 'ウ': "U", 'エ': "E", 'オ': "O",
	'カ': "KA", 'キ': "KI", 'ク': "KU", 'ケ': "KE", 'コ': "KO",
	'サ': "SA", 'シ': "SHI", 'ス': "SU", 'セ': "SE", 'ソ': "SO",
	'タ': "TA", 'チ': "CHI", 'ツ': "TSU", 'テ': "TE", 'ト': "TO",
	'ナ': "NA", 'ニ': "NI", 'ヌ': "NU", 'ネ': "NE", 'ノ': "NO",
	'ハ': "HA", 'ヒ': "HI", 'フ': "FU", 'ヘ': "HE", 'ホ': "HO",
	'マ': "MA", 'ミ': "MI", 'ム': "MU", 'メ': "ME", 'モ': "MO",
	'ヤ': "YA", 'ユ': "YU", 'ヨ': "YO",
	'ラ': "RA", 'リ': "RI", 'ル': "RU", 'レ': "RE", 'ロ': "RO",
	'ワ': "WA", 'ヰ': "I", 'ヱ': "E", 'ヲ': "O", 'ン': "N",
	'ガ': "GA", 'ギ': "GI", 'グ': "GU", 'ゲ': "GE", 'ゴ': "GO",
	'ザ': "ZA", 'ジ': "JI", 'ズ': "ZU", 'ゼ': "ZE", 'ゾ': "ZO",
	'ダ': "DA", 'ヂ': "JI", 'ヅ': "ZU", 'デ': "DE", 'ド': "DO",
	'バ': "BA", 'ビ': "BI", 'ブ': "BU", 'ベ': "BE", 'ボ': "BO",
	'パ': "PA", 'ピ': "PI", 'プ': "PU", 'ペ': "PE", 'ポ': "PO",
	'ヴ': "VU",
	'ャ': "YA", 'ュ': "YU", 'ョ': "YO",
	'ァ': "A", 'ィ': "I", 'ゥ': "U", 'ェ': "E", 'ォ': "O",
}

var digraphs = map[[2]rune]string{
	{'キ', 'ャ'}: "KYA", {'キ', 'ュ'}: "KYU", {'キ', 'ョ'}: "KYO",
	{'シ', 'ャ'}: "SHA", {'シ', 'ュ'}: "SHU", {'シ', 'ョ'}: "SHO", {'シ', 'ェ'}: "SHE",
	{'チ', 'ャ'}: "CHA", {'チ', 'ュ'}: "CHU", {'チ', 'ョ'}: "CHO", {'チ', 'ェ'}: "CHE",
	{'ニ', 'ャ'}: "NYA", {'ニ', 'ュ'}: "NYU", {'ニ', 'ョ'}: "NYO",
	{'ヒ', 'ャ'}: "HYA", {'ヒ', 'ュ'}: "HYU", {'ヒ', 'ョ'}: "HYO",
	{'ミ', 'ャ'}: "MYA", {'ミ', 'ュ'}: "MYU", {'ミ', 'ョ'}: "MYO",
	{'リ', 'ャ'}: "RYA", {'リ', 'ュ'}: "RYU", {'リ', 'ョ'}: "RYO",
	{'ギ', 'ャ'}: "GYA", {'ギ', 'ュ'}: "GYU", {'ギ', 'ョ'}: "GYO",
	{'ジ', 'ャ'}: "JA", {'ジ', 'ュ'}: "JU", {'ジ', 'ョ'}: "JO", {'ジ', 'ェ'}: "JE",
	{'ヂ', 'ャ'}: "JA", {'ヂ', 'ュ'}: "JU", {'ヂ', 'ョ'}: "JO",
	{'ビ', 'ャ'}: "BYA", {'ビ', 'ュ'}: "BYU", {'ビ', 'ョ'}: "BYO",
	{'ピ', 'ャ'}: "PYA", {'ピ', 'ュ'}: "PYU", {'ピ', 'ョ'}: "PYO",
	{'フ', 'ァ'}: "FA", {'フ', 'ィ'}: "FI", {'フ', 'ェ'}: "FE", {'フ', 'ォ'}: "FO",
	{'ウ', 'ィ'}: "WI", {'ウ', 'ェ'}: "WE", {'ウ', 'ォ'}: "WO",
	{'ヴ', 'ァ'}: "VA", {'ヴ', 'ィ'}: "VI", {'ヴ', 'ェ'}: "VE", {'ヴ', 'ォ'}: "VO",
	{'テ', 'ィ'}: "TI", {'デ', 'ィ'}: "DI", {'ト', 'ゥ'}: "TU", {'ド', 'ゥ'}: "DU",
	{'ツ', 'ァ'}: "TSA", {'ツ', 'ィ'}: "TSI", {'ツ', 'ェ'}: "TSE", {'ツ', 'ォ'}: "TSO",
}
