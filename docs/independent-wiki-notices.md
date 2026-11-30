# Independent Wiki Migration Notices: Criteria and Evidence

BreezeWiki displays compact notices on Fandom wiki pages when an independent wiki exists for the same topic. Because a fork or independent wiki does not automatically achieve parity with its Fandom counterpart—and some independent wikis predate Fandom or coexist alongside active Fandom communities—notice classification and wording must be grounded in verifiable per-wiki evidence rather than blanket claims.

## Evidence-Based Criteria

Article counts alone are insufficient: Fandom wikis can carry inflated counts from vandalism or unmerged stubs, while independent wikis can consolidate stubs into list pages or suffer stalls after an initial fork. Each notice entry is evaluated across five signals:

1. **Reachability and search endpoint**: The configured `home` URL resolves over HTTPS to the current canonical domain, and `Special:Search` resolves cleanly (including language-prefixed paths such as `/wiki/en/Special:Search`).
2. **Coverage parity**: Article counts, total pages, and media counts compared against the primary Fandom wiki, accounting for known structural differences (for example, consolidated list pages or legacy game versions).
3. **Editor activity**: 30-day `activeusers` from MediaWiki `meta=siteinfo&siprop=statistics` on both wikis.
4. **Freshness and edit quality**: Recent non-bot mainspace edits (`list=recentchanges&rcnamespace=0&rctype=edit|new&rcshow=!bot&rclimit=20`), checking timestamps and distinguishing substantive updates from spam or vandalism.
5. **Documented community status**: Official or community migration announcements, fork history, or evidence of independent founding vs. ongoing parallel communities.

## Banner Classifications

- **`default`**: The independent wiki is live and clearly serves as the primary active or superseding community (higher activity/freshness, documented migration or official endorsement, and a stagnant, abandoned, or heavily superseded Fandom counterpart).
- **`parallel`**: Both the independent wiki and the Fandom wiki retain active editing communities, or Fandom holds substantial coverage that the independent wiki lacks, or the independent wiki is stalled/incomplete relative to Fandom. Readers are encouraged to consult both sites.
- **Removal**: Entries that are unreachable with no verified replacement or have empty `wikinames` lists that never match any Fandom wiki.
- **Generic on-wiki notices (`internal/server/generic_notice.go`)**: Wikis that publish `MediaWiki:BreezeWikiRedirect` on their own site (`gallowmere`, `fallout`, `drawntolife`), rendered with neutral alternative-wiki wording.

## Rechecking and Supplying Evidence

Maintainers and wiki communities can recheck live MediaWiki API metrics for any entry (or all entries) using the bundled audit tool:

```sh
go run ./cmd/breezewiki-audit-notices -wiki terraria,astroneer
go run ./cmd/breezewiki-audit-notices -format json -wiki zelda
```

To propose a notice update, open an issue or pull request including:
- The Fandom subdomain(s) and independent wiki canonical URL.
- Live MediaWiki API metrics (articles, 30-day active users, and recent non-bot mainspace edit dates) or `Special:Statistics` / `Special:RecentChanges` observations if the API is behind bot protection.
- Source URLs documenting any migration, rename, domain move, or coverage disparity, along with the verification date.

## Audit Summary (2026-12-01)

All 90 bundled entries in `internal/render/notices.json` and 3 dynamic entries in `internal/server/generic_notice.go` were audited on 2026-12-01 using live MediaWiki API queries, HTTP reachability checks, and community documentation.

### Reclassified to `parallel` (31 entries; 2 existing `parallel` entries retained)

| Wiki | Subdomain | Previous | Key Evidence (2026-12-01) | Sources |
| --- | --- | --- | --- | --- |
| Bulbapedia | `pokemon` | `default` | Founded independently in 2004; `pokemon.fandom.com` has 38,942 articles and 166 active users. Removed false-positive `monster` alias. | [Bulbapedia API](https://bulbapedia.bulbagarden.net/w/api.php), [Fandom API](https://pokemon.fandom.com/api.php) |
| Dragon Quest Wiki | `dragonquest` | `default` | Fandom has 17,124 vs. 9,204 articles and 25 vs. 13 active users. Removed stale `NIWA` group (left Dec 2022). | [Indie API](https://dragon-quest.org/w/api.php), [Fandom API](https://dragonquest.fandom.com/api.php) |
| Fire Emblem Wiki | `fireemblem` | `default` | Comparable thriving communities: 16,362 vs. 14,083 articles; 109 vs. 115 active users. | [Indie API](https://fireemblemwiki.org/w/api.php), [Fandom API](https://fireemblem.fandom.com/api.php) |
| F-Zero Wiki | `fzero` | `default` | Moved from `mutecity.org` to `fzero.wiki`; Fandom has 428 vs. 386 articles and 4 vs. 5 active users. | [fzero.wiki API](https://fzero.wiki/w/api.php), [Fandom API](https://fzero.fandom.com/api.php) |
| Icaruspedia | `kidicarus` | `default` | Fandom has 1,134 vs. 724 articles and fresher edits (8 in 30d vs. 0). | [Indie API](https://www.kidicaruswiki.org/w/api.php), [Fandom API](https://kidicarus.fandom.com/api.php) |
| Lylat Wiki | `starfox` | `default` | Fandom has 1,183 vs. 463 articles and 17 vs. 3 active users (20 edits/30d vs. 0). | [Indie API](https://starfoxwiki.info/w/api.php), [Fandom API](https://starfox.fandom.com/api.php) |
| Metroid Wiki | `metroid` | `default` | Never migrated from Wikitroid; Fandom has 7,526 vs. 1,776 articles and 26 vs. 2 active users. | [Indie API](https://www.metroidwiki.org/w/api.php), [Fandom API](https://metroid.fandom.com/api.php) |
| NintendoWiki | `nintendo` | `default` | Moved to `nintendowiki.net`; founded independently; Fandom has 43,732 vs. 2,588 articles and 139 vs. 7 active users. | [Indie API](https://nintendowiki.net/w/api.php), [Fandom API](https://nintendo.fandom.com/api.php) |
| Super Mario Wiki | `mario` | `default` | Founded independently in 2005; Fandom remains active (18,952 articles, 98 active users). | [Indie API](https://www.mariowiki.com/api.php), [Fandom API](https://mario.fandom.com/api.php) |
| Ukikipedia | `mario64` | `default` | Specialized SM64 speedrunning wiki founded independently in 2018 (live behind Cloudflare challenge). | [Zelda Wiki NIWA page](https://zeldawiki.wiki/wiki/Community:Ukikipedia), [Fandom API](https://mario64.fandom.com/api.php) |
| Wars Wiki | `advancewars` | `default` | Evenly matched (622 vs. 598 articles, 4 active users each; Fandom edited more recently). | [Indie API](https://warswiki.org/w/api.php), [Fandom API](https://advancewars.fandom.com/api.php) |
| WikiBound | `earthbound` | `default` | Founded independently; Fandom has 1,812 vs. 1,322 articles and 9 active users. | [Indie API](https://wikibound.info/w/api.php), [Fandom API](https://earthbound.fandom.com/api.php) |
| WiKirby | `kirby` | `default` | Founded independently in 2010; Fandom retains 2,741 articles and 41 active users. | [Indie API](https://wikirby.com/w/api.php), [Fandom API](https://kirby.fandom.com/api.php) |
| Zelda Wiki | `zelda` | `default` | Despite the 2022 fork, Fandom recruited new staff and has 132 active users vs. 117 on `zeldawiki.wiki`. | [Indie API](https://zeldawiki.wiki/w/api.php), [Fandom API](https://zelda.fandom.com/api.php) |
| Chrono Wiki | `chrono` | `default` | Identical low activity (2 active users each; 2,162 vs. 1,792 articles). | [Indie API](https://www.chronowiki.org/w/api.php), [Fandom API](https://chrono.fandom.com/api.php) |
| Square Enix Wiki | `squareenix` | `default` | Stalled since Dec 2025 (112 articles, 1 active user) vs. Fandom's 708 articles and Nov 2026 edits. | [Indie API](https://wiki.seiwanetwork.org/w/api.php), [Fandom API](https://squareenix.fandom.com/api.php) |
| Astroneer Wiki | `astroneer` | `default` | Both wikis actively maintained (524 vs. 510 articles, 6 active users each, substantive Nov 2026 edits). | [Indie API](https://astroneer.wiki.gg/api.php), [Fandom API](https://astroneer.fandom.com/api.php) |
| TARDIS Wiki | `tardis` | `default` | Fandom retains 111,349 articles and 113 active users (vs. 109 on `tardis.wiki`). | [Indie API](https://tardis.wiki/api.php), [Fandom API](https://tardis.fandom.com/api.php) |
| Tom Clancy Wiki | `jackryan` | `default` | Fandom has 4 vs. 2 active users and broader recent contributor activity; no documented migration. | [Indie API](https://tomclancy.wiki.gg/api.php), [Fandom API](https://jackryan.fandom.com/api.php) |
| Sanrio Wiki | `hellokitty` | `default` | Originated on ShoutWiki (1 active user, 1 edit/90d); `hellokitty.fandom.com` has 32 active users and daily edits. | [Indie API](https://sanriowiki.com/w/api.php), [Fandom API](https://hellokitty.fandom.com/api.php) |
| HELLMET Wiki | `hellmet-roblox` | `empty` | Miraheze fork has 148 articles, but Fandom still has 100 articles, 7 active users, and 18 edits/30d. | [HELLMET Wiki](https://hellmet.miraheze.org/wiki/Main_Page), [Fandom API](https://hellmet-roblox.fandom.com/api.php) |
| Aether Project Wiki | `aether` | `empty` | Fandom has 546 vs. 234 articles (legacy Aether I/II/Highlands coverage not yet ported). | [Indie API](https://aether.wiki.gg/api.php), [Fandom API](https://aether.fandom.com/api.php) |
| Official Chivalry Wiki | `chivalry` | `empty` | `chivalry.wiki.gg` has 0 active users (no community edits since May 2026); Fandom had edits in Oct 2026. | [Indie API](https://chivalry.wiki.gg/api.php), [Fandom API](https://chivalry.fandom.com/api.php) |
| Combine OverWiki | `half-life` | `empty` | Parallel projects since 2011–2012; Fandom has 34 active users vs. 16 on Combine OverWiki. | [Indie API](https://combineoverwiki.net/api.php), [Fandom API](https://half-life.fandom.com/api.php) |
| Encyclopedia Exandria | `criticalrole` | `empty` | Fixed name typo (`Encylopedia`). Fandom is larger (5,997 vs. 5,525 articles) and heavily active (39 active users). | [Miraheze](https://criticalrole.miraheze.org/wiki/Main_Page), [Fandom API](https://criticalrole.fandom.com/api.php) |
| Cuphead Wiki | `cuphead` | `empty` | Fandom has 567 vs. 516 articles and 23 vs. 1 active users. | [Indie API](https://cuphead.wiki.gg/api.php), [Fandom API](https://cuphead.fandom.com/api.php) |
| UESP | `elderscrolls` | `empty` | Founded independently in 1995; Fandom remains massive and active (73,579 articles, 58 active users). | [UESP Statistics](https://en.uesp.net/wiki/Special:Statistics), [Fandom API](https://elderscrolls.fandom.com/api.php) |
| Have a Nice Death Wiki | `have-a-nice-death` | `empty` | Indie wiki is incomplete and stalled (73 articles, 0 active users) vs. Fandom (208 articles, 3 active users). | [Indie API](https://haveanicedeath.wiki.gg/api.php), [Fandom API](https://have-a-nice-death.fandom.com/api.php) |
| Undertale Yellow Wiki | `undertaleyellow` | `empty` | Fixed broken `home` URL typo (`Undetale_Yellow_Wiki`). Fandom has 14 active users vs. 6 on wiki.gg. | [Indie API](https://undertaleyellow.wiki.gg/api.php), [Fandom API](https://undertaleyellow.fandom.com/api.php) |
| Wiki of Loathing | `westofloathing` | `empty` | Primary Fandom `westofloathing` has slightly more recent activity (2 vs. 1 active users; 4 vs. 1 edits/30d). | [Indie API](https://loathing.wiki.gg/api.php), [Fandom API](https://westofloathing.fandom.com/api.php) |
| Official Will You Snail Wiki | `willyousnail` | `empty` | Near-identical coverage (183 vs. 177 articles); latest wiki.gg edits were un-reverted vandalism. | [Indie API](https://willyousnail.wiki.gg/api.php), [Fandom API](https://willyousnail.fandom.com/api.php) |

### Additional Corrections

- **Removed dead entry**: `StrategyWiki` had an empty `wikinames` array (`[]`) and never matched any Fandom wiki.
- **Upgraded 31 verified `empty` entries to `default`**: All remaining entries previously marked `empty` were verified as live, primary migrated or superseding wikis (eliminating the legacy `"You will be redirected to ..."` banner wording).
- **Populated specific per-wiki descriptions across all 89 entries**: Added evidence-backed descriptions for all 49 previously undescribed entries, removed placeholder `group: "empty"` tags, added concrete parallel-community explanations for all 33 `parallel` entries, and updated `parallel` notice rendering in `internal/render/notices.go` to display each entry's description inside the expandable details panel.
- **Fixed URLs, search paths, names, groups, and descriptions**:
  - Updated moved domains: `F-Zero Wiki` (`https://fzero.wiki/wiki/F-Zero_Wiki`), `NintendoWiki` (`https://nintendowiki.net/wiki/Main_Page`), `Afterbeat Wiki` (formerly `Project Arrhythmia Wiki`, `https://afterbeat.wiki.gg/wiki/Afterbeat_Wiki`).
  - Canonicalized `home` URLs for `Golden Sun Universe`, `Pikmin Fanon`, `Wars Wiki`, `WikiBound`, `Hollow Knight Wiki` (`/w/Main_Page`), `Official Stardew Valley Wiki`, and `Undertale Yellow Wiki` (fixing the `Undetale_Yellow_Wiki` typo).
  - Preserved language path prefixes in `externalSearchPage` so `https://raymanpc.com/wiki/en/Main_Page` links to `/wiki/en/Special:Search` instead of 404ing.
  - Added redirected Fandom alias `fiend-folio-afterbirth` to `Official Fiend Folio Wiki`.
  - Fixed typos and copy-paste errors in `Pikmin Fanon`, `Encyclopedia Exandria`, `Official Enter the Gungeon Wiki`, `Aether Project Wiki`, `To The Rescue! Wiki`, `RuneScape Classic Wiki`, `Chrono Wiki`, `Wizardry Wiki`, `Metroid Wiki`, `Rainverse Wiki` (also linked to `Rainverse` group), and `SEIWA`.
- **Generic on-wiki notices (`internal/server/generic_notice.go`)**: Verified `MediaWiki:BreezeWikiRedirect` parses cleanly on all three (`medievil.wiki`, `fallout.wiki`, `drawntolife.wiki`). Because `renderGenericNotice` already uses neutral alternative-wiki phrasing, it accurately accommodates parallel wikis such as `fallout.wiki` (97,155 articles, 65 active users) alongside Nukapedia (`fallout.fandom.com`: 58,223 articles, 142 active users).
