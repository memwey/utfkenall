package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/memwey/utfkenall/internal/binfmt"
	"github.com/memwey/utfkenall/internal/kana"
)

type buildStats struct {
	Rows        int
	EmptyTown   int
	Cities      int
	RomajiExact int
	// RomajiConfirmed and RomajiCompleted count towns whose ROME row reached a
	// column limit: the first spelled the whole reading, the second only its
	// start and was completed from it.
	RomajiConfirmed int
	RomajiCompleted int
	RomajiByZip     int
	RomajiEstimate  int
	CityEstimate    int
	// CityRenamed lists the cities KEN_ALL_ROME.CSV writes differently and
	// that were matched through their zip codes instead.
	CityRenamed []string
	// CityCompleted lists the city spellings the column cut short.
	CityCompleted []string

	// Every officially spelled town is also run through the fallback,
	// [kana.PostalRomaji], so each build reports how well it would have done
	// on names where the right answer is known.
	FallbackChecked int
	// FallbackAgreed counts exact agreement. FallbackSounded ignores spaces and
	// hyphens, which is the fairer number: Japan Post breaks words where the
	// kanji has a space (「宮の森　一条」 -> "MIYANOMORI 1-JOU") and nothing in the
	// kana column records that.
	FallbackAgreed   int
	FallbackSounded  int
	FallbackMismatch []string
}

func (s buildStats) named() int { return s.Rows - s.EmptyTown }

// fallbackSamples bounds the mismatch examples kept for -v output.
const fallbackSamples = 20

// build turns the two parsed datasets into the structure the encoder writes.
func build(ken []kenRow, rome []romeRow, kenDate, romeDate time.Time) (*binfmt.Dataset, buildStats, error) {
	ix, err := newRomajiIndex(rome)
	if err != nil {
		return nil, buildStats{Rows: len(ken)}, err
	}
	d := &binfmt.Dataset{KenAllUpdated: kenDate, RomeUpdated: romeDate}
	st := buildStats{Rows: len(ken)}

	// Prefectures, indexed by JIS X0401 code minus one.
	var seenPref [binfmt.PrefectureCount]bool
	for _, row := range ken {
		code, err := prefCode(row.JIS)
		if err != nil {
			return nil, st, err
		}
		if seenPref[code] {
			continue
		}
		published, ok := ix.prefecture(row.Pref)
		if !ok {
			return nil, st, fmt.Errorf("no published romaji for prefecture %q", row.Pref)
		}
		d.Prefectures[code] = binfmt.Name{Kanji: row.Pref, Kana: row.PrefKana, Romaji: published}
		seenPref[code] = true
	}
	for i, ok := range seenPref {
		if !ok {
			return nil, st, fmt.Errorf("prefecture code %02d is missing from the data", i+1)
		}
	}

	// The name KEN_ALL_ROME.CSV files each city under, which is not always the
	// one utf_ken_all.csv uses.
	zipsOf := make(map[string][]string)
	for _, row := range ken {
		zipsOf[row.JIS] = append(zipsOf[row.JIS], row.Zip)
	}
	romeCity := make(map[string]string)

	// Cities, in JIS code order so the index is stable across regenerations.
	cityIndex := make(map[string]uint16)
	for _, row := range ken {
		if _, ok := cityIndex[row.JIS]; ok {
			continue
		}
		romeCity[row.JIS] = row.City
		if name, ok := ix.cityName(row.Pref, row.City, row.CityKana, zipsOf[row.JIS]); ok && name != row.City {
			romeCity[row.JIS] = name
			st.CityRenamed = append(st.CityRenamed, fmt.Sprintf("%s%s is %s there", row.Pref, row.City, name))
		}
		code, err := prefCode(row.JIS)
		if err != nil {
			return nil, st, err
		}
		jis, err := strconv.ParseUint(row.JIS, 10, 32)
		if err != nil {
			return nil, st, fmt.Errorf("city code %q: %w", row.JIS, err)
		}
		romaji, ok := ix.city(row.Pref, romeCity[row.JIS])
		switch {
		case !ok:
			romaji = kana.PostalRomaji(row.CityKana)
			st.CityEstimate++
		default:
			if whole, cut := completeCity(romaji, row.CityKana); cut {
				st.CityCompleted = append(st.CityCompleted, fmt.Sprintf("%s%s %s -> %s", row.Pref, row.City, romaji, whole))
				romaji = whole
			}
		}
		cityIndex[row.JIS] = uint16(len(d.Cities))
		d.Cities = append(d.Cities, binfmt.City{
			Name: binfmt.Name{Kanji: row.City, Kana: row.CityKana, Romaji: prettyCity(romaji)},
			JIS:  uint32(jis),
			Pref: uint8(code),
		})
	}
	slices.SortStableFunc(d.Cities, func(a, b binfmt.City) int { return int(a.JIS) - int(b.JIS) })
	for i, c := range d.Cities {
		cityIndex[fmt.Sprintf("%05d", c.JIS)] = uint16(i)
	}
	st.Cities = len(d.Cities)

	// A zip code whose town Japan Post renders only one way can borrow that
	// spelling even when the exact key does not match, which happens when the
	// two files disagree about how a name is punctuated.
	kenTowns := make(map[string]map[string]bool, len(ken))
	for _, row := range ken {
		t := cleanTown(row.Town, row.TownKana).Kanji
		if t == "" {
			continue
		}
		if kenTowns[row.Zip] == nil {
			kenTowns[row.Zip] = make(map[string]bool, 1)
		}
		kenTowns[row.Zip][t] = true
	}

	d.Records = make([]binfmt.Record, 0, len(ken))
	for _, row := range ken {
		zip, err := strconv.ParseUint(row.Zip, 10, 32)
		if err != nil || len(row.Zip) != 7 {
			return nil, st, fmt.Errorf("zip code %q is not 7 digits", row.Zip)
		}
		town := cleanTown(row.Town, row.TownKana)
		// The point of keeping placeholders and annotations rather than
		// dropping them is that the source columns stay recoverable. Check it
		// on every record of every build, not just on the cases in the tests.
		if k, ka := rejoin(town); k != row.Town || ka != row.TownKana {
			return nil, st, fmt.Errorf("zip %s: cleaning is not reversible: %q/%q became %q/%q",
				row.Zip, row.Town, row.TownKana, k, ka)
		}

		rec := binfmt.Record{
			Zip:      uint32(zip),
			City:     cityIndex[row.JIS],
			Note:     town.Note,
			NoteKana: town.NoteKana,
			Town:     binfmt.Name{Kanji: town.Kanji, Kana: town.Kana},
		}
		if town.Kanji == "" {
			st.EmptyTown++
		} else {
			romaji, tier := ix.townRomaji(row, romeCity[row.JIS], town, kenTowns[row.Zip])
			switch tier {
			case tierExact:
				st.RomajiExact++
				st.checkFallback(town.Kana, romaji, town.Kanji)
			// Not scored against the transliterator: agreeing with it is what
			// let these through.
			case tierConfirmed:
				st.RomajiConfirmed++
			case tierCompleted:
				st.RomajiCompleted++
			case tierByZip:
				st.RomajiByZip++
			default:
				romaji = kana.PostalRomaji(town.Kana)
				rec.Flags |= binfmt.FlagRomajiEstimated
				st.RomajiEstimate++
			}
			rec.Town.Romaji = prettyTown(romaji)
		}
		d.Records = append(d.Records, rec)
	}

	slices.SortStableFunc(d.Records, func(a, b binfmt.Record) int { return int(a.Zip) - int(b.Zip) })
	return d, st, nil
}

// checkFallback scores the transliterator against a name Japan Post has already
// spelled for us. Nothing depends on the outcome; it is a running measure of
// how much to trust the fallback on the names they have not.
func (s *buildStats) checkFallback(reading, official, kanji string) {
	if reading == "" || official == "" {
		return
	}
	s.FallbackChecked++
	got := kana.PostalRomaji(reading)
	if got == official {
		s.FallbackAgreed++
		s.FallbackSounded++
		return
	}
	if letters(got) == letters(official) {
		s.FallbackSounded++
		return
	}
	if len(s.FallbackMismatch) < fallbackSamples {
		s.FallbackMismatch = append(s.FallbackMismatch,
			fmt.Sprintf("%s (%s): official %s, transliterated %s", kanji, reading, official, got))
	}
}

// letters drops everything that is not a letter or a digit, so two spellings
// can be compared on sound alone.
func letters(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type romajiTier int

const (
	tierNone romajiTier = iota
	tierExact
	tierConfirmed
	tierCompleted
	tierByZip
)

// townRomaji finds the official spelling of a town. city is the name
// KEN_ALL_ROME.CSV files the town's city under.
func (ix *romajiIndex) townRomaji(row kenRow, city string, town cleanedTown, sameZip map[string]bool) (string, romajiTier) {
	key := townKey{zip: row.Zip, pref: row.Pref, city: city, town: town.Kanji}
	if v, ok := ix.towns[key]; ok && v != "" {
		return v, tierExact
	}
	if v, tier, ok := ix.partialRomaji(row, city, town); ok {
		return v, tier
	}
	// Only safe when neither file splits the zip code across several towns;
	// otherwise we would hand one town another town's spelling.
	if len(sameZip) == 1 {
		if v := ix.byZip[row.Zip]; len(v) == 1 {
			return v[0], tierByZip
		}
	}
	return "", tierNone
}

func prefCode(jis string) (uint8, error) {
	if len(jis) != 5 {
		return 0, fmt.Errorf("city code %q is not 5 digits", jis)
	}
	n, err := strconv.Atoi(jis[:2])
	if err != nil || n < 1 || n > binfmt.PrefectureCount {
		return 0, fmt.Errorf("city code %q has no valid prefecture prefix", jis)
	}
	return uint8(n - 1), nil
}
