package main

import (
	"strings"
	"testing"
)

func TestPrettyCity(t *testing.T) {
	tests := []struct{ in, want string }{
		{"CHIYODA KU", "Chiyoda-ku"},
		{"SAPPORO SHI CHUUOU KU", "Sapporo-shi Chuuou-ku"},
		{"YAEYAMA GUN YONAGUNI CHOU", "Yaeyama-gun Yonaguni-chou"},
		{"KUWANA GUN KISOSAKI CHOU", "Kuwana-gun Kisosaki-chou"},
		{"NISHITAMA GUN HINOHARA MURA", "Nishitama-gun Hinohara-mura"},
		{"SHIMAJIRI GUN AGUNI SON", "Shimajiri-gun Aguni-son"},
		{"YOKOTE SHI", "Yokote-shi"},
		{"HACHIJOU MACHI", "Hachijou-machi"},
		// Editions before November 2026 dropped long vowels.
		{"SAPPORO SHI CHUO KU", "Sapporo-shi Chuo-ku"},
		{"YAEYAMA GUN YONAGUNI CHO", "Yaeyama-gun Yonaguni-cho"},
	}
	for _, tt := range tests {
		if got := prettyCity(tt.in); got != tt.want {
			t.Errorf("prettyCity(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPrettyTown(t *testing.T) {
	tests := []struct{ in, want string }{
		{"CHIYODA", "Chiyoda"},
		{"ODORINISHI", "Odorinishi"},
		{"MIYANOMORI 1-JO", "Miyanomori 1-jo"},
		{"KITA1-JONISHI", "Kita1-jonishi"},
		{"SHINOROCHO KAMISHINORO", "Shinorocho Kamishinoro"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := prettyTown(tt.in); got != tt.want {
			t.Errorf("prettyTown(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRomajiIndexSkipsTruncatedRecords(t *testing.T) {
	rows := []romeRow{
		{Zip: "1000001", Pref: "東京都", City: "千代田区", Town: "千代田",
			PrefRomaji: "TOKYO TO", CityRomaji: "CHIYODA KU", TownRomaji: "CHIYODA"},
		// A fragment: 17 kanji with no annotation, 35 romaji with no "(".
		{Zip: "0788201", Pref: "北海道", City: "旭川市", Town: "東旭川町東桜岡（３０〜４９９番地",
			PrefRomaji: "HOKKAIDO", CityRomaji: "ASAHIKAWA SHI",
			TownRomaji: "HIGASHIASAHIKAWACHO HIGASHISAKURAOK"},
	}
	ix, err := newRomajiIndex(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := ix.prefecture("東京都"); !ok || got != "TOKYO TO" {
		t.Errorf("published prefecture romaji = %q, %v; want TOKYO TO", got, ok)
	}

	if got := ix.towns[townKey{"1000001", "東京都", "千代田区", "千代田"}]; got != "CHIYODA" {
		t.Errorf("complete record indexed as %q, want CHIYODA", got)
	}
	if _, ok := ix.towns[townKey{"0788201", "北海道", "旭川市", "東旭川町東桜岡"}]; ok {
		t.Error("a truncated romaji spelling was indexed")
	}
	if len(ix.byZip["0788201"]) != 0 {
		t.Errorf("truncated record reached byZip: %q", ix.byZip["0788201"])
	}
	// The city columns are short enough never to be cut, so they are kept even
	// from a record whose town half is a fragment.
	if got, ok := ix.city("北海道", "旭川市"); !ok || got != "ASAHIKAWA SHI" {
		t.Errorf("city romaji = %q, %v; want ASAHIKAWA SHI", got, ok)
	}
}

// KEN_ALL_ROME.CSV continues a long record on the next row. The last row is
// short enough to look whole, but it starts inside the annotation.
func TestRomajiIndexSkipsTheTailOfASplitRecord(t *testing.T) {
	rows := []romeRow{
		{Zip: "1506290", Pref: "東京都", City: "渋谷区", Town: "桜丘町渋谷サクラステージＳＨＩＢ",
			PrefRomaji: "TOKYO TO", CityRomaji: "SHIBUYA KU", TownRomaji: "SAKURAGAOKACHOU SHIBUYASAKURASUTEEJ"},
		{Zip: "1506290", Pref: "東京都", City: "渋谷区", Town: "階層不明）",
			PrefRomaji: "TOKYO TO", CityRomaji: "SHIBUYA KU", TownRomaji: "KAISOUFUMEI)"},
		// A parenthesis that belongs to the name is not a tail.
		{Zip: "4506201", Pref: "愛知県", City: "名古屋市中村区", Town: "名駅ミッドランドスクエア（高層棟",
			PrefRomaji: "AICHI KEN", CityRomaji: "NAGOYA SHI NAKAMURA KU", TownRomaji: "MEIEKI MIDDORANDOSUKUEA(KOUSOUTOU)("},
	}
	ix, err := newRomajiIndex(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := ix.byZip["1506290"]; len(got) != 0 {
		t.Errorf("zip code 1506290 has spellings %q; the only whole-looking row is a tail", got)
	}
	if _, ok := ix.towns[townKey{"1506290", "東京都", "渋谷区", "階層不明）"}]; ok {
		t.Error("the tail of a split record was indexed as a town")
	}
	if got, ok := ix.city("東京都", "渋谷区"); !ok || got != "SHIBUYA KU" {
		t.Errorf("city spelling from the split record = %q, %v; the city columns are whole", got, ok)
	}
	if _, ok := ix.towns[townKey{"4506201", "愛知県", "名古屋市中村区", "名駅ミッドランドスクエア"}]; !ok {
		t.Error("a record that opens its own parenthesis was skipped")
	}
}

func TestRomajiIndexRejectsConflictingPrefectureSpellings(t *testing.T) {
	rows := []romeRow{
		{Pref: "群馬県", PrefRomaji: "GUMMA KEN"},
		{Pref: "群馬県", PrefRomaji: "GUNMA KEN"},
	}
	if _, err := newRomajiIndex(rows); err == nil {
		t.Fatal("newRomajiIndex accepted conflicting source spellings")
	}
}

// A row that reached a column limit may be whole or cut short; only the
// town's reading can tell which, and fill in what was cut.
func TestPartialRowsAreConfirmedByTheReading(t *testing.T) {
	rows := []romeRow{
		// Whole, exactly as wide as the romaji column.
		{Zip: "0140331", Pref: "秋田県", City: "仙北市", Town: "角館町表町下丁",
			TownRomaji: "KAKUNODATEMACHI OMOTEMACHISHIMOCHOU"},
		// Romaji cut inside the name, kanji cut inside the annotation.
		{Zip: "1006901", Pref: "東京都", City: "千代田区", Town: "丸の内丸の内パークビルディング（", TownWidth: 17,
			TownRomaji: "MARUNOUCHI MARUNOUCHIPAAKUBIRUDEING"},
		// Both cut inside the name; the kanji only at its published width.
		{Zip: "5316001", Pref: "大阪府", City: "大阪市北区", Town: "大淀中梅田スカイビルタワーイース", TownWidth: 17,
			TownRomaji: "OOYODONAKA UMEDASUKAIBIRUTAWAAIISUT"},
		// Cut, but not a spelling of this reading: CHO where it reads CHOU.
		{Zip: "0788201", Pref: "北海道", City: "旭川市", Town: "東旭川町東桜岡（３０〜４９９番地",
			TownRomaji: "HIGASHIASAHIKAWACHO HIGASHISAKURAOK"},
	}
	ix, err := newRomajiIndex(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		row  kenRow
		town cleanedTown
		want string
		tier romajiTier
	}{
		{"whole at the limit",
			kenRow{Zip: "0140331", Pref: "秋田県", City: "仙北市", Town: "角館町表町下丁"},
			cleanedTown{Kanji: "角館町表町下丁", Kana: "カクノダテマチオモテマチシモチョウ"},
			"KAKUNODATEMACHI OMOTEMACHISHIMOCHOU", tierConfirmed},
		{"romaji cut short",
			kenRow{Zip: "1006901", Pref: "東京都", City: "千代田区", Town: "丸の内丸の内パークビルディング（１階）"},
			cleanedTown{Kanji: "丸の内丸の内パークビルディング", Kana: "マルノウチマルノウチパークビルディング"},
			"MARUNOUCHI MARUNOUCHIPAAKUBIRUDEINGU", tierCompleted},
		{"kanji and romaji cut short",
			kenRow{Zip: "5316001", Pref: "大阪府", City: "大阪市北区", Town: "大淀中梅田スカイビルタワーイースト（１階）"},
			cleanedTown{Kanji: "大淀中梅田スカイビルタワーイースト", Kana: "オオヨドナカウメダスカイビルタワーイースト"},
			"OOYODONAKA UMEDASUKAIBIRUTAWAAIISUTO", tierCompleted},
		{"a different reading",
			kenRow{Zip: "0788201", Pref: "北海道", City: "旭川市", Town: "東旭川町東桜岡（３０〜４９９番地）"},
			cleanedTown{Kanji: "東旭川町東桜岡", Kana: "ヒガシアサヒカワチョウヒガシサクラオカ"},
			"", tierNone},
	} {
		got, tier := ix.townRomaji(tt.row, tt.row.City, tt.town, nil)
		if got != tt.want || tier != tt.tier {
			t.Errorf("%s: got %q, tier %d; want %q, tier %d", tt.name, got, tier, tt.want, tt.tier)
		}
	}
}

func TestCompletionKeepsTheTransliterationsHyphens(t *testing.T) {
	const reading = "カツラゴザワ７５チワリ、カツラゴザワ７６チワリ"
	for _, cut := range []string{"KATSURAGOZAWA75-CHIWARI.KATSURAGOZAWA76", "KATSURAGOZAWA75-CHIWARI.KATSURAGOZAWA76-"} {
		got, tier, ok := confirmRomaji(cut, false, reading)
		if want := "KATSURAGOZAWA75-CHIWARI.KATSURAGOZAWA76-CHIWARI"; !ok || tier != tierCompleted || got != want {
			t.Errorf("confirmRomaji(%q) = %q, %d, %v; want %q", cut, got, tier, ok, want)
		}
	}
}

// Japan Post writes most short ジョ as JOU, which the reading cannot predict, so
// a cut that falls where that U would be is refused.
func TestConfirmRomajiRefusesACutAtShortJO(t *testing.T) {
	a33 := strings.Repeat("A", 33)
	reading := strings.Repeat("ア", 33) + "ジョ"
	if got, _, ok := confirmRomaji(a33+"JO", false, reading); ok {
		t.Errorf("accepted %q, which may be JOU cut short", got)
	}
	if got, _, ok := confirmRomaji(a33+"J", false, reading); ok {
		t.Errorf("completed %q across a short JO", got)
	}
	// A whole spelling has nothing missing.
	if got, _, ok := confirmRomaji("HONJO", true, "ホンジョ"); !ok || got != "HONJO" {
		t.Errorf("whole HONJO: got %q, %v", got, ok)
	}
	// A long ジョウ is JOU either way.
	if got, _, ok := confirmRomaji(strings.Repeat("A", 32)+"JO", false, strings.Repeat("ア", 32)+"ジョウ"); !ok || got != strings.Repeat("A", 32)+"JOU" {
		t.Errorf("long JOU: got %q, %v", got, ok)
	}
}

// The six cities the November 2026 edition cut short, as published.
func TestCompleteCity(t *testing.T) {
	for _, tt := range []struct{ in, reading, want string }{
		{"MINAMIMATSUURA GUN SHINKAMIGOTOU CH", "ミナミマツウラグンシンカミゴトウチョウ", "MINAMIMATSUURA GUN SHINKAMIGOTOU CHOU"},
		{"HIGASHISONOGI GUN HIGASHISONOGI CHO", "ヒガシソノギグンヒガシソノギチョウ", "HIGASHISONOGI GUN HIGASHISONOGI CHOU"},
		{"HIGASHISHIRAKAWA GUN YAMATSURI MACH", "ヒガシシラカワグンヤマツリマチ", "HIGASHISHIRAKAWA GUN YAMATSURI MACHI"},
		{"MINAMITSURU GUN FUJIKAWAGUCHIKO MAC", "ミナミツルグンフジカワグチコマチ", "MINAMITSURU GUN FUJIKAWAGUCHIKO MACHI"},
		{"MINAMIKAWACHI GUN CHIHAYAAKASAKA MU", "ミナミカワチグンチハヤアカサカムラ", "MINAMIKAWACHI GUN CHIHAYAAKASAKA MURA"},
		// Cut at the space, which Japan Post then trimmed.
		{"NISHIYATSUSHIRO GUN ICHIKAWAMISATO", "ニシヤツシログンイチカワミサトチョウ", "NISHIYATSUSHIRO GUN ICHIKAWAMISATO CHOU"},
	} {
		got, cut := completeCity(tt.in, tt.reading)
		if !cut || got != tt.want {
			t.Errorf("completeCity(%q) = %q, %v; want %q", tt.in, got, cut, tt.want)
		}
		// The unit is a word of its own again, so it hyphenates.
		pretty := strings.Fields(prettyCity(got))
		if last := pretty[len(pretty)-1]; !strings.Contains(last, "-") {
			t.Errorf("prettyCity(%q) ends in %q, not a hyphenated unit", got, last)
		}
	}
	for _, tt := range []struct{ in, reading string }{
		// Whole, at the limit.
		{"HIGASHIMURAYAMA GUN YAMANOBE MACHI", "ヒガシムラヤマグンヤマノベマチ"},
		// Short enough not to have been cut.
		{"CHIYODA KU", "チヨダク"},
		// At the limit, but not the start of this reading.
		{"MINAMIMATSUURA GUN SHINKAMIGOTOU CH", "ヒガシソノギグンヒガシソノギチョウ"},
	} {
		if got, cut := completeCity(tt.in, tt.reading); cut || got != tt.in {
			t.Errorf("completeCity(%q) = %q, %v; want it unchanged", tt.in, got, cut)
		}
	}
}

func TestCityNameFollowsZipCodesWhenTheFilesDisagree(t *testing.T) {
	rows := []romeRow{
		// One zip code shared by two towns tells us nothing.
		{Zip: "8112100", Pref: "福岡県", City: "糟屋郡宇美町", CityRomaji: "KASUYA GUN UMI MACHI"},
		{Zip: "8112100", Pref: "福岡県", City: "糟屋郡須惠町", CityRomaji: "KASUYA GUN SUE MACHI"},
		{Zip: "8112112", Pref: "福岡県", City: "糟屋郡須惠町", CityRomaji: "KASUYA GUN SUE MACHI"},
		{Zip: "8112113", Pref: "福岡県", City: "糟屋郡須惠町", CityRomaji: "KASUYA GUN SUE MACHI"},
		{Zip: "8112101", Pref: "福岡県", City: "糟屋郡宇美町", CityRomaji: "KASUYA GUN UMI MACHI"},
	}
	ix, err := newRomajiIndex(rows)
	if err != nil {
		t.Fatal(err)
	}
	const sue = "カスヤグンスエマチ"

	if got, ok := ix.cityName("福岡県", "糟屋郡宇美町", "カスヤグンウミマチ", nil); !ok || got != "糟屋郡宇美町" {
		t.Errorf("a name both files share: got %q, %v", got, ok)
	}
	if got, ok := ix.cityName("福岡県", "糟屋郡須恵町", sue, []string{"8112100", "8112112", "8112113"}); !ok || got != "糟屋郡須惠町" {
		t.Errorf("須恵町 resolved to %q, %v; want 糟屋郡須惠町", got, ok)
	}
	if got, ok := ix.cityName("福岡県", "糟屋郡須恵町", sue, []string{"8112100"}); ok {
		t.Errorf("resolved through a zip code two cities share: %q", got)
	}
	if got, ok := ix.cityName("福岡県", "糟屋郡須恵町", sue, []string{"8112101", "8112112"}); ok {
		t.Errorf("resolved although the zip codes disagree: %q", got)
	}
	if got, ok := ix.cityName("佐賀県", "糟屋郡須恵町", sue, []string{"8112112"}); ok {
		t.Errorf("resolved into another prefecture: %q", got)
	}
	// A city formed by a merger that ROME, a step behind, still files under
	// one of the towns it absorbed.
	if got, ok := ix.cityName("福岡県", "糟屋郡新しい町", "カスヤグンアタラシイマチ", []string{"8112112"}); ok {
		t.Errorf("took the name of the town it replaced: %q", got)
	}
}
