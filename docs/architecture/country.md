# The country of YouTube Music

Settings › Accounts › YouTube Music › Country (`youtubeCountry`, #650)
chooses the country whose content YouTube Music shows, signed in or out.

- **The countries** (`internal/youtube/regions.go`). `youtube.Regions`
  are YouTube's content regions, the 109 codes the YouTube Data API's
  i18nRegions list gives, kept in the app: MixMusic asks that API nothing.
  `RegionOf` reads the region of a locale of the computer's formats.
- **The requests** (`internal/youtube/client.go`). The requests of the
  catalog's client send the country as `gl`, a field of YouTube Music's
  own website that YouTube doesn't document; `Client.SetRegion` changes it
  from the next request on. The searches for what is to play send none
  (`youtube.Here`, #1760): the matcher's, an import's and those for a
  song's video. A search with `gl` leaves out what isn't offered in that
  country, and what plays goes by the country the network is in. They ask
  again with `gl` where YouTube Music isn't: after an empty answer, or
  status 400, its answer to a `gl` it doesn't have, as CN. The charts take it as the form of their own
  menu of countries too (`formData.selectedValues`, `Client.Charts`),
  which the website sends as one is picked: with `gl` alone they stay
  those of the network's country, as Explore's new releases and its moods
  and genres stay whatever is sent. A country without charts gets the
  global ones. The language, `hl`, stays English, whose words the parsers
  read, as the counts of plays (`parsePlays`). The streams' requests
  (`internal/stream`) send no country.
- **A shelf that fails** (`internal/youtube/home.go`). Another country's
  page may hold a shelf unlike those read before: `readShelf` leaves out a
  shelf whose reading panics, and logs it, and the page keeps the others.
- **The app** (`internal/app/country.go`). `applyCountry` sets the
  client's country as the settings apply: theirs, or while it's `""`, the
  region of `mygo.App.Region`'s locale, where YouTube has content of it,
  else the United States. Asking for the region waits for the main thread
  until the app is ready, so `App.Start` sets it again then
  (`followCountry`), and again as the user changes the region.
  `Accounts.YouTubeCountry` tells the windows the country asked for and the
  computer's.
- **The windows** (`settings_youtubecountry.go`). The list is System, named
  with the computer's country, then the countries by their names in the
  language shown, which `locales.CountryName` gives from
  `locales/countries.tsv`: CLDR's names, which `go run ./tools/countrynames`
  writes from `golang.org/x/text/language/display` for each language of
  `locales/` and `locales/more/` (the package itself would add 2 MB to the
  app). A language the file lacks shows the English names. Once the
  country changes, by the setting or the region, the window has Home's
  shelves of YouTube Music and Explore's pages ask again (`followCountry`),
  showing what they held until the answers come.
