package main

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/memwey/utfkenall/internal/kana"
)

// adminSuffix lists the administrative-unit words KEN_ALL_ROME.CSV writes as
// separate tokens. English convention hyphenates them onto the name:
// "SAPPORO SHI CHUUOU KU" -> "Sapporo-shi Chuuou-ku".
//
// 町 read ちょう is CHOU since the November 2026 edition, which spells out long
// vowels, and CHO before it; both are listed so either edition builds cleanly.
var adminSuffix = map[string]bool{
	"SHI": true, "KU": true, "GUN": true, "CHO": true, "CHOU": true,
	"MACHI": true, "MURA": true, "SON": true,
}

func prettyCity(s string) string {
	var words []string
	for _, tok := range strings.Fields(s) {
		if adminSuffix[strings.ToUpper(tok)] && len(words) > 0 {
			words[len(words)-1] += "-" + strings.ToLower(tok)
			continue
		}
		words = append(words, kana.Capitalize(tok))
	}
	return strings.Join(words, " ")
}

func prettyTown(s string) string { return kana.Titlecase(s) }

// townKey identifies a town across the two datasets. The town component is the
// cleaned name, so the differing parenthetical annotations in the two files do
// not break the match.
type townKey struct {
	zip  string
	pref string
	city string
	town string
}

// romajiIndex is KEN_ALL_ROME.CSV arranged for lookup.
type romajiIndex struct {
	towns map[townKey]string
	// partial holds the rows whose kanji or romaji reached its column without
	// an annotation, so either may have been cut short. They are only used
	// once the town's reading confirms them; see partialRomaji.
	partial map[placeKey][]partialTown
	// byZip holds the distinct town spellings ROME lists for a zip code, used
	// for the looser second-tier match.
	byZip  map[string][]string
	cities map[[2]string]string
	// zipCities holds the distinct prefecture and city pairs ROME files each
	// zip code under.
	zipCities map[string][][2]string
	// prefectures keeps the exact spelling from KEN_ALL_ROME.CSV. The public
	// Name.Romaji uses conventional English instead, but the source value must
	// remain available to callers that need fidelity to Japan Post's file.
	prefectures map[string]string
}

func newRomajiIndex(rows []romeRow) (*romajiIndex, error) {
	ix := &romajiIndex{
		towns:       make(map[townKey]string, len(rows)),
		partial:     make(map[placeKey][]partialTown),
		byZip:       make(map[string][]string, len(rows)),
		cities:      make(map[[2]string]string, 2000),
		zipCities:   make(map[string][][2]string, len(rows)),
		prefectures: make(map[string]string, 47),
	}
	for _, r := range rows {
		if previous, ok := ix.prefectures[r.Pref]; ok && previous != r.PrefRomaji {
			return nil, fmt.Errorf("prefecture %q has conflicting romaji %q and %q", r.Pref, previous, r.PrefRomaji)
		}
		ix.prefectures[r.Pref] = r.PrefRomaji
		// Every row repeats the city in full, so even a row whose town half is
		// a fragment spells it. The column can still cut a long one short;
		// completeCity deals with that once the reading is at hand.
		ix.cities[[2]string{r.Pref, r.City}] = r.CityRomaji
		if pc := [2]string{r.Pref, r.City}; !slices.Contains(ix.zipCities[r.Zip], pc) {
			ix.zipCities[r.Zip] = append(ix.zipCities[r.Zip], pc)
		}

		if closesFirst(r.Town, '（', '）') || closesFirst(r.TownRomaji, '(', ')') {
			// The rest of a record split across rows, which names no town by
			// itself: 「階層不明）」, KAISOUFUMEI) continues 「桜丘町　渋谷サクラ
			// ステージＳＨＩＢ」. Short enough to pass for a whole name, it would
			// otherwise become the only spelling ROME has for its zip code.
			continue
		}

		romaji, romajiWhole := stripRomeNote(r.TownRomaji)
		town, townWhole := stripRomeNoteKanji(r.Town, r.townWidth())
		if romaji == "" {
			continue
		}
		if !townWhole || !romajiWhole {
			// Spelling out long vowels made far more names reach the romaji
			// column: some whole, like the 35 characters of 「角館町　表町下丁」,
			// KAKUNODATEMACHI OMOTEMACHISHIMOCHOU, and some not. These are kept
			// aside rather than thrown away.
			pk := placeKey{zip: r.Zip, pref: r.Pref, city: r.City}
			ix.partial[pk] = append(ix.partial[pk], partialTown{
				kanji: town, kanjiWhole: townWhole,
				romaji: romaji, romajiWhole: romajiWhole,
			})
			continue
		}

		key := townKey{zip: r.Zip, pref: r.Pref, city: r.City, town: town}
		if _, dup := ix.towns[key]; !dup {
			ix.towns[key] = romaji
		}
		if !slices.Contains(ix.byZip[r.Zip], romaji) {
			ix.byZip[r.Zip] = append(ix.byZip[r.Zip], romaji)
		}
	}
	return ix, nil
}

// placeKey is a zip code within a city, the scope in which a row that may be
// cut short is matched to a town.
type placeKey struct{ zip, pref, city string }

// partialTown is a ROME row that reached a column limit before any annotation
// began, so its town's kanji, its romaji or both may be only the start of the
// name.
type partialTown struct {
	kanji       string // the whole name if kanjiWhole, else possibly its start
	kanjiWhole  bool
	romaji      string // the whole spelling if romajiWhole, else possibly its start
	romajiWhole bool
}

// partialRomaji finds the town among the rows that may have been cut short. A
// row matches by name, or by the start of one if its kanji was cut, and its
// spelling must then account for the town's reading: see confirmRomaji. It
// fails if two rows give different answers.
func (ix *romajiIndex) partialRomaji(row kenRow, city string, town cleanedTown) (string, romajiTier, bool) {
	found, tier := "", tierNone
	for _, p := range ix.partial[placeKey{zip: row.Zip, pref: row.Pref, city: city}] {
		if p.kanjiWhole && p.kanji != town.Kanji {
			continue
		}
		// row.Town is the source column, annotation included, so a cut that
		// fell inside the annotation still lines up.
		if !p.kanjiWhole && (p.kanji == "" || !strings.HasPrefix(row.Town, p.kanji)) {
			continue
		}
		v, t, ok := confirmRomaji(p.romaji, p.romajiWhole, town.Kana)
		if !ok {
			continue
		}
		if found != "" && found != v {
			return "", tierNone, false
		}
		found, tier = v, t
	}
	return found, tier, found != ""
}

// confirmRomaji checks a spelling that may have been cut short against the
// town's reading. One that spells the whole reading is whole. One that spells
// only its start lost the rest to the column — MARUNOUCHI
// MARUNOUCHIPAAKUBIRUDEING for 丸の内丸の内パークビルディング — and is completed
// from the reading. Japan Post's word breaks are not in the kana, so only the
// letters are compared, and a completed tail has none.
//
// Japan Post writes most short ジョ as JOU where the reading has JO. A cut
// spelling that ends in JO, or is completed across one, may be missing that U,
// so it is refused rather than guessed at.
func confirmRomaji(v string, whole bool, reading string) (string, romajiTier, bool) {
	if v == "" || reading == "" {
		return "", tierNone, false
	}
	spelled := kana.PostalRomaji(reading)
	have, want := letters(v), letters(spelled)
	switch {
	case have == want:
		if !whole && strings.HasSuffix(have, "JO") {
			return "", tierNone, false
		}
		return v, tierConfirmed, true
	case !whole && have != "" && strings.HasPrefix(want, have):
		if shortJO.MatchString(want[max(0, len(have)-2):]) {
			return "", tierNone, false
		}
		return v + after(spelled, len(have), v), tierCompleted, true
	}
	return "", tierNone, false
}

// after returns what follows the first n letters and digits of spelled, so a
// completion keeps the transliteration's hyphens: KATSURAGOZAWA76 is followed
// by -CHIWARI. A separator v already ends with is not repeated.
func after(spelled string, n int, v string) string {
	i := 0
	for n > 0 && i < len(spelled) {
		r, size := utf8.DecodeRuneInString(spelled[i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n--
		}
		i += size
	}
	tail := spelled[i:]
	if last, _ := utf8.DecodeLastRuneInString(v); last != utf8.RuneError && !unicode.IsLetter(last) && !unicode.IsDigit(last) {
		tail = strings.TrimLeftFunc(tail, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	return tail
}

// shortJO matches the transliteration of a short ジョ: JO not followed by U.
var shortJO = regexp.MustCompile(`JO([^U]|$)`)

// completeCity restores a city spelling the romaji column cut short. The cut
// falls in the last word, the administrative unit, or just before it:
// MINAMIMATSUURA GUN SHINKAMIGOTOU CH has lost the OU of CHOU, and
// NISHIYATSUSHIRO GUN ICHIKAWAMISATO all of CHOU, the space before it trimmed
// away. The missing letters come from the reading, and only when what survives
// spells the start of it.
func completeCity(v, reading string) (string, bool) {
	if utf8.RuneCountInString(v) < romeRomajiWidth-1 || reading == "" {
		return v, false
	}
	have, want := letters(v), letters(kana.PostalRomaji(reading))
	if have == "" || len(have) >= len(want) || !strings.HasPrefix(want, have) {
		return v, false
	}
	tail := want[len(have):]
	words := strings.Fields(v)
	if adminSuffix[words[len(words)-1]+tail] {
		return v + tail, true
	}
	for _, unit := range adminUnits {
		if strings.HasSuffix(tail, unit) {
			return v + tail[:len(tail)-len(unit)] + " " + unit, true
		}
	}
	return v + tail, true
}

// adminUnits is adminSuffix longest first, so CHOU is tried before CHO.
var adminUnits = func() []string {
	units := slices.Collect(maps.Keys(adminSuffix))
	slices.SortFunc(units, func(a, b string) int { return cmp.Or(len(b)-len(a), strings.Compare(a, b)) })
	return units
}()

// closesFirst reports whether s closes a parenthesis before opening one, which
// only the second and later rows of a split record do.
func closesFirst(s string, open, close rune) bool {
	for _, r := range s {
		switch r {
		case open:
			return false
		case close:
			return true
		}
	}
	return false
}

// cityName returns the name ROME files a city under. It is usually the name
// utf_ken_all.csv uses, but not always: the November 2026 edition writes
// 須恵町 with the variant 惠. A name ROME does not know is looked up through
// the city's zip codes instead, using only those ROME gives to a single city.
//
// The match is accepted only if every such code points at the same city and
// its romaji spells the city's own reading. ROME lags the addresses,
// so after a merger it can still file the codes under a town that no longer
// exists, and that town's name is not this city's.
func (ix *romajiIndex) cityName(pref, city, reading string, zips []string) (string, bool) {
	if _, ok := ix.cities[[2]string{pref, city}]; ok {
		return city, true
	}
	found := ""
	for _, zip := range zips {
		cs := ix.zipCities[zip]
		if len(cs) != 1 || cs[0][0] != pref {
			continue
		}
		if found != "" && found != cs[0][1] {
			return "", false
		}
		found = cs[0][1]
	}
	if found == "" || reading == "" || letters(ix.cities[[2]string{pref, found}]) != letters(kana.PostalRomaji(reading)) {
		return "", false
	}
	return found, true
}

func (ix *romajiIndex) city(pref, city string) (string, bool) {
	v, ok := ix.cities[[2]string{pref, city}]
	return v, ok
}

func (ix *romajiIndex) prefecture(pref string) (string, bool) {
	v, ok := ix.prefectures[pref]
	return v, ok && v != ""
}
