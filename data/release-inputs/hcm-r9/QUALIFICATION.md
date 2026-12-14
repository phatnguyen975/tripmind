# hcm-r9 Qualification Record

This record identifies the checked release `hcm-r9` for FEAT-006-T13. It was prepared on 2026-12-14 from source commit `15ec41f`. The spot-check below is **complete**, and the maintainer confirmed the record on 2026-12-14.

Shared image publication and database activation are **not done** and remain separately authorized.

## Release

150 places and 602 priced options: 101 `covers_visit`, 47 `add_on` and 454 `unresolved`. 41 holiday overrides. `hcm-r9` adds no option to `hcm-r1`.

**Content digest without images:** `3ae595063faf4a641c534979484efa4c085f0ec4539534e1c0bff0fb22cbec40` (from `TestHCMR9Publication`). A `seed` with images produces a different digest. Record that value at shared publication.

| File | SHA-256 |
| --- | --- |
| `data/checked-data/hcm-r9/places.json` | `2ea215bb8519b2310f181822de7e9f96ea373f28f9c5661b10819ac49c114673` |
| `data/checked-data/hcm-r9/menu_items.json` | `39614f40b9ee016cd1ba3cf79878c4f6db7780c322bb644f7c0c4f0db355a26c` |
| `data/checked-data/hcm-r9/travel_time_matrix.json` | `df1dfff7f53da6fa9fdf2a518a5eed720b3634f3ce1d2bf484d15bfa5024f42b` |
| `data/release-inputs/hcm-r9/price-evidence.json` | `3221a9a302ca679b3239cdb979d484c6af51a378662382dc54cee9a5b8f9cc03` |
| `data/release-inputs/hcm-r9/holiday-hours.json` | `a2f8d084b478447abfad8e80475f968a8821d6c654f7c8fbc4f466542987bed3` |

## Calendars

| Version | SHA-256 of the input file |
| --- | --- |
| VN-2026-r1 | `82d4c3fefa18ec7db94f097cb3c3bd95aa8332a58855e13e9b727c4ea2c8decb` |
| VN-2027-r1 | `17e3707909e5a3ad81b1afd25b6b2cd5e2ebbece0f019af73e1974257af0d4ae` |

## Representative Trips

Counts are eligible places with an opening period overlapping the window, measured through the Agent tool gateway by `TestHCMR9CandidateCoverage`. The release has 77 eligible places.

| Case | Dates | Window | Participants | Eligible places open |
| --- | --- | --- | --- | --- |
| One-day individual | 2027-03-10 | 08:00-21:00 | 1 | 77 |
| Three-day individual | 2027-03-12 to 2027-03-14 | 08:00-21:00 | 1 | 76, 76, 75 by day; 77 in total |
| Group | 2027-03-20 | 08:00-21:00 | 2 | 76 |
| Public holiday: New Year's Day | 2027-01-01 | 08:00-21:00 | 1 | 76 |
| Public holiday: Tết, a Tuesday | 2027-02-09 | 08:00-21:00 | 1 | 75 |
| Late window | 2027-03-12 | 23:00-24:00 | 1 | 12 |
| Night window | 2027-03-12 | 02:00-04:00 | 1 | 8 |

- Every case starts at p004. Eligibility does not depend on participants.
- On each holiday, 70 places return exactly their weekly hours. p048 opens at 08:30 on 2027-01-01 from its verified holiday hours and stays closed on 2027-02-09 by its weekly hours.
- All 77 counted places have an option in `get_menu` that establishes their mandatory cost. 68 places with only `unresolved` options are excluded.
- `hcm-r9` holds no verified holiday closure. Fixture data covers that case in `TestAgentEvidenceToolsStayOnThePinnedEvidence`.

### No Shortfall Case

`hcm-r9` has no trip window with fewer than eight eligible open places: p016, p017, p020, p024, p039, p042, p043 and p084 are open 00:00-24:00 every day. The product also decides a shortfall from the whole release, not the trip window. No `hcm-r9` run can therefore end in the AC-005 shortfall outcome. Existing fixture tests cover that outcome, including `TestCheckAgentProposalReportsAShortfallOfEligiblePlaces`. See the amendment of FEAT-006-T11.3-AC-03 in issue #703.

## Replay and Refusal

From `TestHCMR9Publication` in disposable PostgreSQL 18, without images:

- `hcm-r9` became the active release with VN-2026-r1 and VN-2027-r1 active. The stored `hcm-r1` options did not change.
- Replaying identical content changed nothing.
- Changed content under `hcm-r9` was refused at the digest check, before any write.
- An input that fails importer validation was refused at load, before publication.
- Evidence text has no database column. The digest binds it to the release, and `price-evidence.json` keeps it.

## Evidence

Task evidence is recorded in issues #701 (release preparation), #702 (publication) and #703 (coverage).

## Maintainer Spot-Check

For each row, open the cited source and check that it supports the price and the classification. For `unresolved` rows, check that the source does **not** establish free entry. Write `OK` or `MISMATCH` under Verdict, and explain each mismatch.

`hcm-r9` has no new option, so there is none to check.

Verdicts on W1-W18, H1-H3 and R1-R10 come from an agent that read each page's HTML on 2026-12-14, without running scripts. The maintainer accepted the 29 `OK` rows. Those rows and their reasons are as recorded at `ec84e68`.

### Fresh Web Checks: Places

| # | Place | Reviews | Price | Classification | Source | Recorded reason | Verdict | Note |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| W1 | p017 Phố đi bộ Nguyễn Huệ | default visit, p017-m1 | 0 VND | covers_visit | <https://www.vietnamtourism.com/vi/pho-i-bo-nguyen-hue-cam-nang-ay-u-ve-ai-lo-i-bo-sai-gon> | Free entry: the page states "Không có phí vào cửa.". | OK |  |
| W2 | p026 Nhà thờ Tân Định (Giáo xứ Thánh Tâm Chúa Giêsu) | default visit, p026-m1 | 0 VND | covers_visit | <https://www.nomadotravel.app/vi/attractions/tan-dinh-church> | Free entry: the page states "Miễn phí vào cửa". | OK |  |
| W3 | p028 Chùa Giác Lâm | default visit, p028-m1 | 0 VND | covers_visit | <https://vietnamdiscovery.com/ho-chi-minh-city/attractions/giac-lam-pagoda/> | Weak evidence: the page relays two travel guides. Free entry: the page states "No ticket is sold, according to two travel guides (2023 and 2025)". | OK | Weak: the page relays other guides. |
| W4 | p032 Nhà thờ Cha Tam (Nhà thờ Thánh Phanxicô Xaviê) | default visit, p032-m1 | 0 VND | covers_visit | <https://www.nomads-travel-guide.com/places/cha-tam-church> | Free entry: the page states "Entrance fee: Free". | OK |  |
| W5 | p033 Chùa Xá Lợi | default visit, p033-m1 | 0 VND | unresolved | <https://vinwonders.com/vi/wonderpedia/news/chua-xa-loi-sai-gon/> | Listed visit price is zero; free entry is not established. The page gives opening hours and no entry fee statement. | OK |  |
| W6 | p034 Nhà thờ Huyện Sỹ (Nhà thờ Thánh Philipphê) | default visit, p034-m1 | 0 VND | unresolved | <https://airial.travel/attractions/vietnam/huyen-sy-church-oEhlEnUy> | Rejected: the source says entry is only generally free. Listed visit price is zero; free entry is not established. The aggregator only says entry is generally free, from user posts; this does not verify it. | MISMATCH | The page also says "There is no entrance fee for the church grounds." Stays `unresolved`; the reason is corrected. |
| W7 | p036 Thánh đường Hồi giáo Jamia Al-Musulman (Masjid Musulman) | default visit, p036-m1 | 0 VND | unresolved | <https://www.bestpricetravel.com/travel-guide/saigon-central-mosque.html> | Listed visit price is zero; free entry is not established. No entry fee statement, and the page says non-Muslims may not enter the mosque. | OK |  |
| W8 | p041 Công viên Gia Định | default visit, p041-m1 | 0 VND | covers_visit | <https://vinwonders.com/vi/wonderpedia/news/cong-vien-giai-tri-o-tphcm/> | Weak evidence: free entry comes only from a list heading. Free entry: the page states "Heading of completely free parks lists Công viên Gia Định". | OK | Weak. The recorded reason paraphrased the page; it now quotes the heading. |
| W9 | p077 Saigon Square | default visit, p077-m1 | 0 VND | unresolved | <https://vietnamguide.co.kr/en/blog/saigon-square/> | Listed visit price is zero; free entry is not established. The page states a restroom charge only, not an entry fee. | OK |  |
| W10 | p079 Chợ Bến Thành | default visit, p079-m1 | 0 VND | covers_visit | <https://www.vietnamtourism.com/en/ben-thanh-market-the-complete-guide-to-saigon-s-landmark-market> | Free entry: the page states "Entry to Ben Thanh Market is free.". | OK |  |
| W11 | p080 Chợ đêm Bến Thành | default visit, p080-m1 | 0 VND | unresolved | <https://www.vietnamtourism.com/en/ben-thanh-market-the-complete-guide-to-saigon-s-landmark-market> | Listed visit price is zero; free entry is not established. The free-entry statement is about the day market; the night market section gives hours only. | OK | The page's "No entrance fee" line does not say whether it means the day or night market. |
| W12 | p081 Chợ Bình Tây | default visit, p081-m1 | 0 VND | covers_visit | <https://www.nomadotravel.app/en/attractions/binh-tay-market> | Free entry: the page states "Free entry; bring cash in VND for purchases". | OK |  |
| W13 | p082 Chợ Tân Định | default visit, p082-m1 | 0 VND | covers_visit | <https://www.yourvietnamtravel.com/tan-dinh-market> | Free entry: the page states "There is no entrance fee". | OK |  |
| W14 | p083 Chợ An Đông | default visit, p083-m1 | 0 VND | covers_visit | <https://junglebosstours.com/explorer/tourism-blog/an-dong-market-vietnam> | Free entry: the page states "Admission: Free (it's a public market).". | OK |  |
| W15 | p086 Chợ Xóm Chiếu | default visit, p086-m1 | 0 VND | unresolved | <https://mia.vn/cam-nang-du-lich/kham-pha-cho-xom-chieu-13244> | Listed visit price is zero; free entry is not established. The page states parking fees only, not an entry fee. | OK |  |
| W16 | p087 Chợ Dân Sinh | default visit, p087-m1 | 0 VND | covers_visit | <https://forevervacation.com/ho-chi-minh-city/dan-sinh-market> | Free entry: the page states "Entrance Fee: Free". | OK |  |
| W17 | p088 Chợ Hòa Bình | default visit, p088-m1 | 0 VND | unresolved | <https://mia.vn/cam-nang-du-lich/cho-hoa-binh-quan-5-19254> | Listed visit price is zero; free entry is not established. The page gives no entry fee statement. | OK |  |
| W18 | p089 Chợ Bàn Cờ | default visit, p089-m1 | 0 VND | unresolved | <https://mia.vn/cam-nang-du-lich/cho-ban-co-secondhand-18037> | Listed visit price is zero; free entry is not established. The page gives opening hours and no entry fee statement. | OK |  |

### Fresh Web Checks: Holiday Hours

| # | Place | Hours | Dates | Source | Verdict | Note |
| --- | --- | --- | --- | --- | --- | --- |
| H1 | p004 Bảo tàng Thành phố Hồ Chí Minh | 08:00-17:00 | 14: 2027-01-01, 2027-02-05, 2027-02-06, 2027-02-07, 2027-02-08, 2027-02-09, 2027-02-10, 2027-04-16, 2027-04-30, 2027-05-01, 2027-05-03, 2027-09-02, 2027-09-03, 2027-11-24 | <https://hcmc-museum.edu.vn/> | OK |  |
| H2 | p013 Dinh Độc Lập | 07:00-18:00 | 14: 2027-01-01, 2027-02-05, 2027-02-06, 2027-02-07, 2027-02-08, 2027-02-09, 2027-02-10, 2027-04-16, 2027-04-30, 2027-05-01, 2027-05-03, 2027-09-02, 2027-09-03, 2027-11-24 | <https://dinhdoclap.gov.vn/> | OK |  |
| H3 | p048 Công viên nước Đầm Sen | 08:30-18:00 | 13: 2027-01-01, 2027-02-05, 2027-02-06, 2027-02-07, 2027-02-08, 2027-02-10, 2027-04-16, 2027-04-30, 2027-05-01, 2027-05-03, 2027-09-02, 2027-09-03, 2027-11-24 | <https://damsenwaterpark.com.vn/gia-ve-khach-le-dam-sen-nuoc-2026/> | OK | A 2026 price page applied to 2027. |

### Ten Random Covering Reviews

Drawn at `ec84e68` from the then 97 `covers_visit` reviews that cite `menu_items.json`, with Python's `random.Random(20261214).sample(sorted(item_ids), 10)`. Open the place's price source and compare it with the option.

| # | Place | Option | Price | Classification | Place price source | Recorded reason | Verdict | Note |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| R1 | p011 Bảo tàng Tranh 3D Artinus | p011-m3 Vé người lớn cuối tuần/lễ | 200,000 VND | covers_visit | <https://news.tuoitre.vn/unexpected-and-engaging-lesser-known-museums-worth-a-visit-in-ho-chi-minh-city-103260415162217683.htm> | Adult admission or session at its own published price; it covers the visit when chosen. | OK |  |
| R2 | p047 Công viên Văn hóa Đầm Sen | p047-m3 Vé trọn gói (trên 1m4, cổng chính; gồm trò chơi, Thủy cung, xe điện) | 300,000 VND | covers_visit | <https://damsenpark.vn> | Adult admission or session at its own published price; it covers the visit when chosen. | OK |  |
| R3 | p050 Công viên Grand Park (VinWonders Grand Park) | p050-m2 Vé Hòn Đảo Nhiệt Đới – người lớn, cuối tuần/lễ | 250,000 VND | covers_visit | <https://vinwonders.com/vi/wonderpedia/news/cong-vien-grand-park-tphcm/> | Adult admission or session at its own published price; it covers the visit when chosen. | OK |  |
| R4 | p010 Bảo tàng Lực lượng Vũ trang miền Đông Nam Bộ | p010-m1 Vé vào cửa khách Việt Nam (miễn phí) | 0 VND | covers_visit | <https://mia.vn/cam-nang-du-lich/bao-tang-luc-luong-vu-trang-mien-dong-nam-bo-18234> | Free entry to the place. | OK |  |
| R5 | p005 Bảo tàng Phụ nữ Nam Bộ | p005-m1 Vé vào cửa (miễn phí) | 0 VND | covers_visit | <https://vinwonders.com/en/wonderpedia/news/southern-women-museum-saigon/> <https://tuoitre.vn/tphcm-mien-ve-tham-quan-bao-tang-cho-hoc-sinh-sinh-vien-tu-1-10-10026092923520327.htm> | Free entry to the place. | OK |  |
| R6 | p037 Thảo Cầm Viên Sài Gòn | p037-m1 Vé người lớn (cao từ 1,3m) | 60,000 VND | covers_visit | <https://saigonzoo.vn/ve-tham-quan> <https://mia.vn/cam-nang-du-lich/thao-cam-vien-sai-gon-12439> | Adult admission at the listed visit price. | OK |  |
| R7 | p022 Saigon Skydeck (Tháp Bitexco) | p022-m1 Vé người lớn | 240,000 VND | covers_visit | <https://www.vietnamtourism.com/vi/thap-bitexco-va-saigon-skydeck-lich-su-tam-nhin-ve-va-danh> <https://vietnamtourism.com/vi/pho-i-bo-nguyen-hue-cam-nang-ay-u-ve-ai-lo-i-bo-sai-gon> | Adult admission at the listed visit price. | OK |  |
| R8 | p074 Vạn Hạnh Mall | p074-m1 Vào cửa trung tâm thương mại | 0 VND | covers_visit | <https://mia.vn/cam-nang-du-lich/van-hanh-mall-12557> <https://viettelstore.vn/tin-tuc/rap-cgv-hcm> | Free entry to the place. | MISMATCH | Neither source states free entry. Now `unresolved`. |
| R9 | p011 Bảo tàng Tranh 3D Artinus | p011-m1 Vé người lớn ngày thường | 150,000 VND | covers_visit | <https://news.tuoitre.vn/unexpected-and-engaging-lesser-known-museums-worth-a-visit-in-ho-chi-minh-city-103260415162217683.htm> | Adult admission at the listed visit price. | OK |  |
| R10 | p047 Công viên Văn hóa Đầm Sen | p047-m1 Vé tham quan trong ngày (cao trên 1m4, mua tại cổng chính) | 160,000 VND | covers_visit | <https://damsenpark.vn> | Adult admission at the listed visit price. | OK |  |

### Correction Web Checks

The spot-check showed that the reason "Free entry to the place." was not always supported by a cited source. On 2026-12-14 the maintainer directed correcting those reviews. Eleven places now cite a page that states free entry. For each row, the check is that the source states free entry for that place. At the maintainer's instruction, an agent read each page's HTML on 2026-12-14, without running scripts, and the maintainer accepted its verdicts. A second source named in a note was read the same way. It is not part of `price-evidence.json`.

| # | Place | Reviews | Source | Recorded reason | Verdict | Note |
| --- | --- | --- | --- | --- | --- | --- |
| N1 | p035 Chùa Bửu Long | default visit, p035-m1 | <https://www.vietnamairlines.com/vn/vi/useful-information/travel-guide/chua-buu-long> | Free entry: the page states "Giá vé: Miễn phí". | OK | The page also says visitors cannot go inside from 11:00 to 14:00, as the release's opening note does. |
| N2 | p067 Saigon Centre – Takashimaya | default visit, p067-m1 | <https://airial.travel/attractions/vietnam/saigon-centre-ho-chi-minh-city-0C8_QMko> | Free entry: the page states "Saigon Centre itself is free". The source is an aggregator page. | OK | Aggregator page. <https://vietnamdiscovery.com/ho-chi-minh-city/shopping/saigon-center-shopping-mall/> states "Entrance fee : no charge". |
| N3 | p068 Vincom Center Đồng Khởi | default visit, p068-m1 | <https://traveltriangle.com/blog/shopping-malls-in-ho-chi-minh/> | Free entry: the page section "3. Vincom Dong Khoi" states "Entry fee: No Entry Fee". | OK | List page, updated 25 September 2024; the line repeats for each mall. |
| N4 | p069 Vincom Center Landmark 81 | default visit, p069-m1 | <https://www.nomadotravel.app/vi/attractions/landmark-81> | Free entry: the page states "Khu thương mại và tầng trệt vào cửa miễn phí". | OK | The statement is about the retail floors; the observation deck is ticketed separately. |
| N5 | p070 Crescent Mall | default visit, p070-m1 | <https://forevervacation.com/ho-chi-minh-city/crescent-mall> | Free entry: the page states "Entrance Fee Free". | OK | The N3 list page also states that Crescent Mall has no entry fee. |
| N6 | p071 SC VivoCity | default visit, p071-m1 | <https://traveltriangle.com/blog/shopping-malls-in-ho-chi-minh/> | Free entry: the page section "4. SC VivoCity" states "Entry fee: No entry fee". | OK | List page, updated 25 September 2024; the line repeats for each mall. |
| N7 | p075 Vincom Mega Mall Thảo Điền | default visit, p075-m1 | <https://traveltriangle.com/blog/shopping-malls-in-ho-chi-minh/> | Free entry: the page section "5. Vincom Mega Mall Thao Dien" states "Entry fee: No entry fee". The section misstates the district. | OK | List page, updated 25 September 2024. Its description says District 12; its directions say District 2. |
| N8 | p084 Chợ hoa Hồ Thị Kỷ | default visit, p084-m1 | <https://www.yourvietnamtravel.com/ho-thi-ky-flower-market> | Free entry: the page states "Entrance to Ho Thi Ky Flower Market is free". | OK |  |
| N9 | p085 Chợ Bà Chiểu | default visit, p085-m1 | <https://jackfruitadventure.com/ba-chieu-market-in-saigon/> | Free entry: the page states "There is no entrance fee. You can freely walk in and explore". | OK |  |
| N10 | p099 Phố ẩm thực Vĩnh Khánh | default visit, p099-m1 | <https://airial.travel/attractions/vietnam/vinh-khanh-seafood-street-T6_NAYqk> | Free entry: the page states "There are no entrance fees to walk around and explore". The source is an aggregator page. | OK | Aggregator page. <https://viet-go.com/en/attractions/vinh-khanh-street> states "The entire area is open for free entry". |
| N11 | p108 Hẻm ẩm thực Hồ Thị Kỷ | default visit, p108-m1 | <https://airial.travel/attractions/vietnam/ho-thi-ky-food-street-QUW2Ld-x> | Free entry: the page states "there is no entrance fee to access Ho Thi Ky Food Street". The source is an aggregator page. | OK | Aggregator page. <https://gtrip.vn/vietnam-tours/attractions/ho-thi-ky-food-street> states "Entrance fee: Free (but you will pay a park fee)". |

No checked source states free entry for p072, p073, p074, p076, p078 and p090. Their free-entry options are now `unresolved`, as are the free parking options of p072, p073 and p078, so these six places are excluded.

### Known Limitations

- **p079 during Tết.** The W10 source says Bến Thành Market usually closes for several days around Tết. `hcm-r9` records no holiday hours for it, so the 2027-02-09 case counts it as open. This single travel source is not a verified closure.
- **p048 during Tết.** Its holiday hours come from a 2026 price page. The park opened on a holiday Tuesday in 2026, so its closure on 2027-02-09 is not certain.
- **Free-entry statements not checked by the maintainer.** 24 places keep a review that cites `menu_items.json` with the reason "Free entry to the place.". A text scan on 2026-12-14 found a statement on one of their listed sources. Of these, only p005 and p010 are in the random sample.
- **Weaker statements among those 24.** p016's source states free access to the exterior only, which is what its option covers. p018's statement is a line in another place's guide.
- **Night window.** It holds eight places only while p016, p024 and p043, among the 24, and p084, row N8, stay eligible.

### Known Judgment Calls

- Tickets for foreign visitors stay `unresolved` where a Vietnamese price covers the visit. p010 is free for Vietnamese visitors only, and p023's covering price is the Vietnamese adult price. The maintainer accepted both while preparing the release.
- Weekday, weekend and holiday adult tickets all cover the visit.
- Price ranges, "from" prices and conflicting prices stay `unresolved`.
- p048 has no override for 2027-02-09, a Tuesday it closes every week.

### Result

- **Blockers:** the two mismatches, W6 and R8, are corrected. None other is recorded.
- **Maintainer confirmation:** confirmed on 2026-12-14 (Data Operations maintainer, @AkiraTomori). The verdicts come from agent checks that the maintainer accepted.
