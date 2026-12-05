# utfkenall

[![CI](https://github.com/memwey/utfkenall/actions/workflows/ci.yml/badge.svg)](https://github.com/memwey/utfkenall/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/memwey/utfkenall.svg)](https://pkg.go.dev/github.com/memwey/utfkenall)
[![Apache License](https://img.shields.io/badge/license-Apache-blue.svg)](LICENSE)

Japanese postal codes to place names, offline.

Japan Post's zip code database ships inside the package, so a lookup needs no
network, no data files next to your binary, and no setup. Every place name
comes in three writings: kanji, katakana, and romaji.

```go
import "github.com/memwey/utfkenall"

addr, err := utfkenall.Lookup("100-0001")

addr.Prefecture // {東京都  トウキョウト  Tokyo}
addr.City       // {千代田区 チヨダク     Chiyoda-ku}
addr.Town       // {千代田  チヨダ       Chiyoda}

addr.String()   // 東京都千代田区千代田
addr.English()  // Chiyoda, Chiyoda-ku, Tokyo
addr.JISCode    // 13101
```

```sh
go get github.com/memwey/utfkenall
```

Requires Go 1.24. The library itself has **no dependencies** — only the
standard library.

## API

| | |
|---|---|
| `Lookup(code) (Address, error)` | the address for a zip code |
| `LookupAll(code) ([]Address, error)` | every address under it — a few thousand codes cover more than one town |
| `Prefectures() []Name` | all 47, in JIS X0401 order |
| `PublishedPrefectureRomaji(kanji) (string, bool)` | Japan Post's original prefecture spelling |
| `All() iter.Seq[Address]` | every address, ordered by code |
| `Len() int` | how many there are |
| `DataUpdated() (addresses, romaji time.Time)` | when Japan Post last published each source |
| `Load() error` | decode the database now instead of on first use |
| `Transliterate(kana) string` | the other romaji spelling — see below |

Codes may be written any of the ways people write them — `1000001`,
`100-0001`, `〒100-0001`, `１００−０００１` — as long as they hold seven digits.
Anything else is `ErrInvalidCode`; a well-formed code this database has no
address for is `ErrNotFound`.

### Organisation codes are not here

Japan Post issues a second kind of code to organisations that receive enough
mail to warrant one — 事業所個別郵便番号, about 22,000 of them, published as the
separate `jigyosyo.zip` dataset. `100-8111` is the Imperial Household Agency and
`163-8001` is the Tokyo Metropolitan Government; neither resolves here. Only the
124,531 住所の郵便番号 that name a place are included.

### `Town` is sometimes empty, and `Note` says why

Japan Post uses the town column for two things that are not town names. Some
codes cover a municipality as a whole, and get prose where the name would go —
「以下に掲載がない場合」, 「○○市の次に番地がくる場合」, 「○○村一円」. Others carry a
parenthesised annotation: 大通西（１〜１９丁目）.

Both move out of `Town` so that names compare and display cleanly, and both
land in `Note`. `Town` tells you which is which:

| | `Town` | `Note` |
|---|---|---|
| 大通西（１〜１９丁目） | `大通西` | `１〜１９丁目` |
| 以下に掲載がない場合 | *empty* | `以下に掲載がない場合` |
| 千代田 | `千代田` | *empty* |

Ranges are **not** expanded into one record per 丁目. That would invent zip code
entries Japan Post never published; if you want them, `Note` has what you need.

### Nothing is discarded

Uninformative annotations are kept too — 「その他」, 「地階・階層不明」 — because a
caller can ignore a note far more easily than it can recover one. `RawTown`
puts the source columns back together:

```go
a, _ := utfkenall.Lookup("060-0042")
a.Town.Kanji   // 大通西
a.Note.Kanji   // １〜１９丁目
a.RawTown()    // 大通西（１〜１９丁目）, オオドオリニシ（１−１９チョウメ）
```

This is not an approximate reconstruction: the pieces are stored as they were
read, and the generator asserts the round trip on all 124,531 records of every
build. Keeping the annotations and their readings costs about 30 KiB.

### Two romaji spellings

`Name.Romaji` is Japan Post's own spelling. Since their November 2026 edition it
writes out every vowel the katakana has, where English leaves long vowels
unmarked: 中央区 is `Chuuou-ku`, not `Chuo-ku`, and 大阪市 is `Oosaka-shi`. That
reads 丸の内, *maru-no-uchi*, correctly as `Marunouchi`, which earlier editions
mangled into `Marunochi`. Prefectures keep the old spelling — see [Data](#data).

`Transliterate` spells the same katakana in Hepburn. Both write out the vowels
the katakana writes; they part ways over a few consonants, over loanword
digraphs, and over the long-vowel mark ー, which Hepburn repeats and Japan Post
writes as `u` after an o:

| | `Name.Romaji` | `Transliterate(Name.Kana)` |
|---|---|---|
| 丸の内 マルノウチ | `Marunouchi` | `Marunouchi` |
| 新町 シンマチ | `Shinmachi` | `Shimmachi` |
| 八丁 ハッチョウ | `Hacchou` | `Hatchou` |
| ルークシュポール | `Ruukushupouru` | `Ruukushupooru` |

They agree exactly on 70.9% of town names. Most of the rest differ only in
where Japan Post breaks words, which the katakana does not record; 4.6% are
spelled differently.

**Display `Name.Romaji`. Index `Transliterate` as well to match romaji typed in
Hepburn:**

```go
for a := range utfkenall.All() {
    index(a, a.Town.Romaji, utfkenall.Transliterate(a.Town.Kana))
}
```

Neither matches English spelling, which leaves long vowels out. Katakana does
not record whether トウ is one long vowel or two syllables — 東京 is *tō-kyō*,
丸の内 is *maru-no-uchi* — and neither does any published dataset, so a search
for `chuo` finds `Chuuou` only if long vowels are folded out of both sides.

Nothing extra is stored for this: the katakana is already in the record, so the
second spelling is computed on demand and the data file is unchanged.

## Data

| Source | What it gives | Encoding | Published |
|---|---|---|---|
| [`utf_ken_all.zip`](https://www.post.japanpost.jp/zipcode/dl/utf-zip.html) | addresses and readings | UTF-8, one record per line | monthly |
| [`KEN_ALL_ROME.zip`](https://www.post.japanpost.jp/zipcode/dl/roman-zip.html) | romaji | Shift-JIS | occasionally |

Romaji is Japan Post's own spelling, quirks included — see
[Two romaji spellings](#two-romaji-spellings). Their November 2026 edition
changed convention for cities and towns: long vowels are written out
(`OODOORINISHI`, formerly `ODORINISHI`), ー after an o is `U`, ン stays `N`
before b, m and p, ッチ is `CCH`, and a small vowel is read on its own (ディ is
`DEI`). Updating to it
changed the spelling of 48.4% of towns and 41% of cities in this package. One
quirk it brought: a short ジョ is sometimes written `JOU`, so 本所 ホンジョ is
`Honjou`. Under the old convention the Digital Agency's
[Address Base Registry](https://dataset.address-br.digital.go.jp/) agreed with
Japan Post on 99.93% of the 81,278 towns where both publish a spelling.

The embedded database stores Japan Post's prefecture spelling unchanged. The
new convention did not reach prefectures, which are still `TOKYO TO` and the
archaic `GUMMA KEN`; at read time `Prefecture.Romaji` derives the conventional
English form from them (`Tokyo`, `Gunma`), so 京都府京都市北区 reads
`Kyouto-shi Kita-ku, Kyoto`. Call `addr.PublishedPrefectureRomaji()` or
`PublishedPrefectureRomaji("東京都")` to read the source value directly.

The romaji file has fixed-width columns, and a name too long for one is cut
short. When the part that survives spells the start of the katakana reading,
the rest is completed from the reading; that recovers 811 towns and 6 cities in
the current edition. The completed part follows the transliterator, so it can
lack a word break Japan Post would have written.

The romaji file is also revised far less often than the addresses, so it lacks
the newest codes. Those, and the few cut names whose remains do not match the
reading, are transliterated from katakana instead, following Japan Post's
current rules, and marked with `Address.RomajiEstimated`. In the current
edition that is **0.02%** of named towns; the transliterator matches the sound
of 99.96% of the spellings Japan Post has published, so the estimates are close
but not authoritative.

`DataUpdated` reports both publication dates at runtime.

## Cost

Measured on an Apple M1 with the July 2026 edition, 124,513 records:

| | |
|---|---|
| embedded database | 1.67 MiB |
| added to a stripped binary | 2.3 MiB |
| `Lookup` | 90 ns, 2 allocations |
| `Transliterate` | 300 ns, 4 allocations |
| first lookup, or `Load()` | 44 ms |
| resident afterwards | 7.2 MiB |

The database is a front-coded, columnar payload inside one DEFLATE stream,
decoded on first use. String IDs are delta encoded and the mostly-empty note
columns are sparse. Every name is a slice of one shared string after loading,
so reading a record allocates nothing beyond the two formatted codes — the 47
prefecture display names are derived once at load rather than per address.

## Updating the database

```sh
go generate ./...
```

That runs `tools/gendata`, which downloads both datasets from Japan Post, joins
them, and rewrites `data/kenall.bin`. It prints what it did:

```
  124531 records across 1892 cities
  1909 records have no town name (Japan Post placeholders)
  romaji of 122622 named towns:
    121386  98.99%  official, exact match
       346  0.28%   official, column full, confirmed by the reading
       811  0.66%   official, cut short, completed from the reading
        54  0.04%   official, matched via the zip code alone
        25  0.02%   transliterated from kana
  ! KEN_ALL_ROME.CSV names a city differently, matched by zip code: 福岡県糟屋郡須恵町 is 糟屋郡須惠町 there
  ! KEN_ALL_ROME.CSV cut a city short, completed from the reading: 福島県東白川郡矢祭町 HIGASHISHIRAKAWA GUN YAMATSURI MACH -> HIGASHISHIRAKAWA GUN YAMATSURI MACHI
  ...
  transliterator vs 121386 official spellings: 73.85% identical, 99.96% same sounds
```

`tools/gendata` is a separate module so that its Shift-JIS decoding dependency
stays out of every program that imports the library. `-cache <dir>` keeps the
downloads for a second run, `-v` lists where the transliterator and Japan Post
disagree.

The manually triggered `update-data` workflow rebuilds the database and opens
a pull request when the data has moved.

## Credits

A rewrite of [oirik/gokenall](https://github.com/oirik/gokenall), which parsed
the Shift-JIS `ken_all.csv` into normalised CSV. Japan Post has since published
a UTF-8, one-record-per-line edition, and this package trades the CSV pipeline
for an embedded database and a lookup API.

## License

[Apache 2.0](LICENSE). The postal data is published by Japan Post; see their
[terms of use](https://www.post.japanpost.jp/zipcode/download.html).
