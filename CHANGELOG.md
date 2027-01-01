# Changelog

## [2.2.0](https://github.com/koenvanzuijlen/plank/compare/v2.1.1...v2.2.0) (2027-01-01)


### Features

* **game:** shelve a playthrough and resume it ([#130](https://github.com/koenvanzuijlen/plank/issues/130)) ([a130f07](https://github.com/koenvanzuijlen/plank/commit/a130f075aefbb2633a807783bba5874dac4be512))
* open confirms and edit forms in dialogs ([#140](https://github.com/koenvanzuijlen/plank/issues/140)) ([e968ecb](https://github.com/koenvanzuijlen/plank/commit/e968ecbf333889f68a7046b2ef461c3848540020))
* search by title on the library, wishlist and list pages ([#132](https://github.com/koenvanzuijlen/plank/issues/132)) ([4143801](https://github.com/koenvanzuijlen/plank/commit/4143801e8aac5a354dca57334a4dab5e19009514))
* show the sort date on list pages and sort a list by title ([#133](https://github.com/koenvanzuijlen/plank/issues/133)) ([ceceb0a](https://github.com/koenvanzuijlen/plank/commit/ceceb0a57b260bac11cc0a02912c92709b7f6115))
* sort the library and lists by rating ([#134](https://github.com/koenvanzuijlen/plank/issues/134)) ([66f3edf](https://github.com/koenvanzuijlen/plank/commit/66f3edfbae78d8fac5cfa89cd8e7302fd4e3e07d))


### Bug Fixes

* load the new styles and scripts after an update ([#137](https://github.com/koenvanzuijlen/plank/issues/137)) ([398a38a](https://github.com/koenvanzuijlen/plank/commit/398a38a7b14d11c4a42935bc7c6a9e4bf03d9ade))

## [2.1.1](https://github.com/koenvanzuijlen/plank/compare/v2.1.0...v2.1.1) (2026-12-28)


### Bug Fixes

* **account:** read the sign-in and setup fields only from the form ([#111](https://github.com/koenvanzuijlen/plank/issues/111)) ([84ebd58](https://github.com/koenvanzuijlen/plank/commit/84ebd5833d7824b7929982ca0ea761606b9b411d))
* **admin:** refuse a refresh schedule that never occurs ([#122](https://github.com/koenvanzuijlen/plank/issues/122)) ([2b6bd5f](https://github.com/koenvanzuijlen/plank/commit/2b6bd5ff782fd4755ebafa3920b1fcd02c26545d))
* **dlc:** show the page of a DLC without its base game ([#112](https://github.com/koenvanzuijlen/plank/issues/112)) ([8002943](https://github.com/koenvanzuijlen/plank/commit/80029435a1decf802f521f4d273f62fa4d118006))
* **search:** escape a backslash in the search text ([#109](https://github.com/koenvanzuijlen/plank/issues/109)) ([ca5f4dc](https://github.com/koenvanzuijlen/plank/commit/ca5f4dc76dfb3ec78889bb24463eb3a2eeec2ea2))
* **stats:** connect the timeline arrows to their bars ([#129](https://github.com/koenvanzuijlen/plank/issues/129)) ([a568aeb](https://github.com/koenvanzuijlen/plank/commit/a568aeb2f2daac10bb0e2ed8d0f270e389df3780))

## [2.1.0](https://github.com/koenvanzuijlen/plank/compare/v2.0.1...v2.1.0) (2026-12-22)


### Features

* fit every page to a phone width ([#106](https://github.com/koenvanzuijlen/plank/issues/106)) ([049287f](https://github.com/koenvanzuijlen/plank/commit/049287f13db038e45c6cb5568d42b94faca502ae))
* **stats:** add the year-in-review page with the key numbers ([#95](https://github.com/koenvanzuijlen/plank/issues/95)) ([faa0e62](https://github.com/koenvanzuijlen/plank/commit/faa0e62d239296c9401134c2e25c55e342edc8ba))
* **stats:** show the completions per month and the outcomes in the year in review ([#103](https://github.com/koenvanzuijlen/plank/issues/103)) ([d03ec84](https://github.com/koenvanzuijlen/plank/commit/d03ec84d1931b6723c2298c9c8d76d412acaad3f))
* **stats:** show the highest rated games of the year ([#98](https://github.com/koenvanzuijlen/plank/issues/98)) ([0a6de12](https://github.com/koenvanzuijlen/plank/commit/0a6de12a1a9a29655577d50530242c42fc8785aa))
* **stats:** show the platforms and the genres in the year in review ([#104](https://github.com/koenvanzuijlen/plank/issues/104)) ([0cdab07](https://github.com/koenvanzuijlen/plank/commit/0cdab079ddb65bc661c316a88eaf60bc1dd09995))
* **stats:** show the playthroughs completed per year in the year in review ([#97](https://github.com/koenvanzuijlen/plank/issues/97)) ([8985039](https://github.com/koenvanzuijlen/plank/commit/89850398ba1f2b98d37afd487e893b98948f64ba))
* **stats:** show the time to finish in the year in review ([#102](https://github.com/koenvanzuijlen/plank/issues/102)) ([583a131](https://github.com/koenvanzuijlen/plank/commit/583a131242d7701a9fb5f62618562eedd276a363))
* **stats:** show the timeline of the year in the year in review ([#101](https://github.com/koenvanzuijlen/plank/issues/101)) ([e2cd2b7](https://github.com/koenvanzuijlen/plank/commit/e2cd2b705909a6860bd7f2d74264d124c773efda))


### Dependencies

* bump the go-dependencies group across 1 directory with 4 updates ([#100](https://github.com/koenvanzuijlen/plank/issues/100)) ([50f5736](https://github.com/koenvanzuijlen/plank/commit/50f573629e13b324c2fdc2d3801609b5bd6d6792))

## [2.0.1](https://github.com/koenvanzuijlen/plank/compare/v2.0.0...v2.0.1) (2026-12-14)


### Bug Fixes

* leave successful health checks out of the request log ([#94](https://github.com/koenvanzuijlen/plank/issues/94)) ([faf15a2](https://github.com/koenvanzuijlen/plank/commit/faf15a2cc05c78df1092582871c1a4fc42c76285))


### Dependencies

* update Go to 1.27.5 ([#92](https://github.com/koenvanzuijlen/plank/issues/92)) ([740e48b](https://github.com/koenvanzuijlen/plank/commit/740e48b8fdee452ee6433c4aba4e5e628395fac7))

## [2.0.0](https://github.com/koenvanzuijlen/plank/compare/v1.2.0...v2.0.0) (2026-12-10)


### ⚠ BREAKING CHANGES

* rename Outpost to Plank, with a new logo ([#88](https://github.com/koenvanzuijlen/plank/issues/88))

### Features

* **admin:** fetch all genres, themes, game modes and platforms from IGDB ([#86](https://github.com/koenvanzuijlen/plank/issues/86)) ([7a070ae](https://github.com/koenvanzuijlen/plank/commit/7a070aedb112fa4f9c45fc6bdfb001fe0df3776f))
* **admin:** show the background tasks on an admin page ([#81](https://github.com/koenvanzuijlen/plank/issues/81)) ([db05140](https://github.com/koenvanzuijlen/plank/commit/db051401b41be8d26b25c595ddb09027d4334db4))
* **game:** delete unused games from the catalog before each refresh ([#79](https://github.com/koenvanzuijlen/plank/issues/79)) ([bfed18e](https://github.com/koenvanzuijlen/plank/commit/bfed18e95980b32bcbeef2092b4d3554fa31789e))
* **game:** refresh the game data from IGDB on a schedule ([#75](https://github.com/koenvanzuijlen/plank/issues/75)) ([688ba70](https://github.com/koenvanzuijlen/plank/commit/688ba70f2cac13ee9e8f692af2ce6093f26b7055))
* **game:** show the genres of a game on the game page ([#83](https://github.com/koenvanzuijlen/plank/issues/83)) ([1c964a9](https://github.com/koenvanzuijlen/plank/commit/1c964a965d41f1916eb24e24365b6d445df72161))
* **game:** show the release date of each platform on the game page ([#85](https://github.com/koenvanzuijlen/plank/issues/85)) ([51176c4](https://github.com/koenvanzuijlen/plank/commit/51176c4e3ff224a7a750acb17626c917845ca51f))
* **game:** show the themes, game modes, companies, series and franchises of a game ([#84](https://github.com/koenvanzuijlen/plank/issues/84)) ([be20afc](https://github.com/koenvanzuijlen/plank/commit/be20afcdd7d25e75353609ed1e32c492e1ce11f8))
* **library:** filter the library and the wishlist by genre ([#87](https://github.com/koenvanzuijlen/plank/issues/87)) ([dd1a547](https://github.com/koenvanzuijlen/plank/commit/dd1a547d48cd280004d97d804e07f67a10ffa75e))
* rename Outpost to Plank, with a new logo ([#88](https://github.com/koenvanzuijlen/plank/issues/88)) ([128c1cc](https://github.com/koenvanzuijlen/plank/commit/128c1cca26c38ecd5bac60ec2b518195e7cfdc44))


### Dependencies

* bump the go-dependencies group across 1 directory with 3 updates ([#89](https://github.com/koenvanzuijlen/plank/issues/89)) ([9a44d18](https://github.com/koenvanzuijlen/plank/commit/9a44d186e41481b4673a3a175d698fbab785410b))

## [1.2.0](https://github.com/koenvanzuijlen/outpost/compare/v1.1.0...v1.2.0) (2026-11-30)


### Features

* add a dark theme and a theme setting in the preferences ([#62](https://github.com/koenvanzuijlen/outpost/issues/62)) ([c61e62c](https://github.com/koenvanzuijlen/outpost/commit/c61e62c21dcd593874686b0c0de3f1bf3b36bc29))
* **library:** add the status uninterested ([#61](https://github.com/koenvanzuijlen/outpost/issues/61)) ([2aa6c4a](https://github.com/koenvanzuijlen/outpost/commit/2aa6c4acaa073e11f2c6ad053bc6e48cf1818203))
* **library:** change the status of several games at once ([#59](https://github.com/koenvanzuijlen/outpost/issues/59)) ([634e993](https://github.com/koenvanzuijlen/outpost/commit/634e9936c7c6802fd41f39b51d50d60bc99718de))
* **lists:** add a game to a list from the search results ([#69](https://github.com/koenvanzuijlen/outpost/issues/69)) ([69c0d0d](https://github.com/koenvanzuijlen/outpost/commit/69c0d0dee2e94666bf4503530bab9515356f5936))
* **lists:** add several library games to a list ([#67](https://github.com/koenvanzuijlen/outpost/issues/67)) ([d54a9be](https://github.com/koenvanzuijlen/outpost/commit/d54a9be7fb2b5b9e53f551ba2c88d57e3ee2421d))
* **lists:** add the lists to the JSON export ([#70](https://github.com/koenvanzuijlen/outpost/issues/70)) ([3fc3f0b](https://github.com/koenvanzuijlen/outpost/commit/3fc3f0bd12dd808d46756391c5ef85730a15dfc5))
* **lists:** group games in lists ([#66](https://github.com/koenvanzuijlen/outpost/issues/66)) ([f4a67b2](https://github.com/koenvanzuijlen/outpost/commit/f4a67b288955094569f117d29d013ae5c6b35ea8))
* **lists:** remove several games from a list ([#68](https://github.com/koenvanzuijlen/outpost/issues/68)) ([3ab404d](https://github.com/koenvanzuijlen/outpost/commit/3ab404d770b264ac6ddf16d269d23aca60e9e256))
* replace the icon with a tent between pines ([#63](https://github.com/koenvanzuijlen/outpost/issues/63)) ([e40a021](https://github.com/koenvanzuijlen/outpost/commit/e40a0215244f9381a100f26fca156b41e20f15b1))
* **search:** rank the search results by rating count and show them in pages ([#73](https://github.com/koenvanzuijlen/outpost/issues/73)) ([e4efed3](https://github.com/koenvanzuijlen/outpost/commit/e4efed3ea595c15515e00f8f1577f86e26e580db))
* **search:** show compact add buttons and the library state on the search results ([#74](https://github.com/koenvanzuijlen/outpost/issues/74)) ([3f958e6](https://github.com/koenvanzuijlen/outpost/commit/3f958e689347870df2cc400d1875831a5fda31cb))


### Dependencies

* bump the go-dependencies group across 1 directory with 2 updates ([#71](https://github.com/koenvanzuijlen/outpost/issues/71)) ([a04660a](https://github.com/koenvanzuijlen/outpost/commit/a04660a7e0a2bc1948c0eaad5affe10193984bfd))

## [1.1.0](https://github.com/koenvanzuijlen/outpost/compare/v1.0.0...v1.1.0) (2026-11-25)


### Features

* **account:** change the username and password in the settings ([#51](https://github.com/koenvanzuijlen/outpost/issues/51)) ([4c1c957](https://github.com/koenvanzuijlen/outpost/commit/4c1c957863367846effd882e1f051b53fa4f368e))
* **account:** lock sign-in after repeated failed attempts ([#58](https://github.com/koenvanzuijlen/outpost/issues/58)) ([f5351dd](https://github.com/koenvanzuijlen/outpost/commit/f5351ddd30aedaaaa7314d675150b4fdd498cc4e))
* **account:** return to the requested page after sign-in ([#56](https://github.com/koenvanzuijlen/outpost/issues/56)) ([497a6ae](https://github.com/koenvanzuijlen/outpost/commit/497a6ae15d7fbdd66ef997e9db8f6b5fd1805b46))
* **account:** set a time zone per user ([#54](https://github.com/koenvanzuijlen/outpost/issues/54)) ([0e094cf](https://github.com/koenvanzuijlen/outpost/commit/0e094cfcb37d498390598265a53ab2e33dc85c42))
* **account:** sign in with a password ([#48](https://github.com/koenvanzuijlen/outpost/issues/48)) ([77f072f](https://github.com/koenvanzuijlen/outpost/commit/77f072f0d19a7303dfe31deb32e2e136a3531f31))
* **account:** split the settings into tabs ([#55](https://github.com/koenvanzuijlen/outpost/issues/55)) ([9524c34](https://github.com/koenvanzuijlen/outpost/commit/9524c347e363edb1ea4ad7eb5ed93624a31baaaf))
* **admin:** export the data of all users as JSON ([#53](https://github.com/koenvanzuijlen/outpost/issues/53)) ([13ed653](https://github.com/koenvanzuijlen/outpost/commit/13ed653be8c668d9c1d428d83ea9f36caebb795a))
* **admin:** manage users ([#52](https://github.com/koenvanzuijlen/outpost/issues/52)) ([35159fd](https://github.com/koenvanzuijlen/outpost/commit/35159fd938bbc5fd03713ae8d63d7a1ab74f5c2f))
* **export:** download the library and wishlist as JSON ([#46](https://github.com/koenvanzuijlen/outpost/issues/46)) ([6efbf4a](https://github.com/koenvanzuijlen/outpost/commit/6efbf4a705060bb598919de0217bfff39a60cfa1))


### Bug Fixes

* **game:** show when auto-save fails because the session ended ([#57](https://github.com/koenvanzuijlen/outpost/issues/57)) ([f1fee91](https://github.com/koenvanzuijlen/outpost/commit/f1fee914be6cbd0f9fdc1834a9a36b7287723404))


### Dependencies

* bump the go-dependencies group with 2 updates ([#50](https://github.com/koenvanzuijlen/outpost/issues/50)) ([efa5fc0](https://github.com/koenvanzuijlen/outpost/commit/efa5fc06bf1084d632956376495e136f875e0109))

## [1.0.0](https://github.com/koenvanzuijlen/outpost/compare/v0.0.4...v1.0.0) (2026-11-14)


### Features

* add a health check to the Docker image ([#42](https://github.com/koenvanzuijlen/outpost/issues/42)) ([c2ba348](https://github.com/koenvanzuijlen/outpost/commit/c2ba348205c600cff60b1e4052c586174d348a5e))
* add a menu bar and base styles ([#23](https://github.com/koenvanzuijlen/outpost/issues/23)) ([5ced6da](https://github.com/koenvanzuijlen/outpost/commit/5ced6da2945f0ac9ade06a97aed21a7a0e07b416))
* credit IGDB in the footer ([#41](https://github.com/koenvanzuijlen/outpost/issues/41)) ([716d69f](https://github.com/koenvanzuijlen/outpost/commit/716d69fc7708569c2229535aa56e0a9aaf2c97b4))
* **game:** edit a playthrough in place ([#36](https://github.com/koenvanzuijlen/outpost/issues/36)) ([e68e1ca](https://github.com/koenvanzuijlen/outpost/commit/e68e1caa50a4751b899c891721e53f72d6be0076))
* **game:** lay out the game page in sections ([#33](https://github.com/koenvanzuijlen/outpost/issues/33)) ([cb2c160](https://github.com/koenvanzuijlen/outpost/commit/cb2c16089b33701d06604d2e620c171aab897fdc))
* **game:** save status, rating and notes right away ([#34](https://github.com/koenvanzuijlen/outpost/issues/34)) ([f40aef1](https://github.com/koenvanzuijlen/outpost/commit/f40aef1b0a6856597fb5483f497f1a20ea67b901))
* **library:** filter on several statuses and choose the sort direction ([#30](https://github.com/koenvanzuijlen/outpost/issues/30)) ([d117029](https://github.com/koenvanzuijlen/outpost/commit/d11702980b9384a1f4c61845e562f6ffac891e51))
* show errors in the page layout ([#40](https://github.com/koenvanzuijlen/outpost/issues/40)) ([35e7c26](https://github.com/koenvanzuijlen/outpost/commit/35e7c2699796335d94ed1a16ea45ff35af736ad4))
* show game statuses as colored badges ([#28](https://github.com/koenvanzuijlen/outpost/issues/28)) ([dab432b](https://github.com/koenvanzuijlen/outpost/commit/dab432b9b893ab2d10e4176c68b7a0d15cee92ed))
* show games as cards ([#29](https://github.com/koenvanzuijlen/outpost/issues/29)) ([eedd88a](https://github.com/koenvanzuijlen/outpost/commit/eedd88a77d81a426e5e9e41282954dd402519757))
* show ratings as star icons ([#32](https://github.com/koenvanzuijlen/outpost/issues/32)) ([dd5b7b3](https://github.com/koenvanzuijlen/outpost/commit/dd5b7b38a4ed7b116a3550d8250f2cbe320b1073))
* show the version and a source link in a footer ([#37](https://github.com/koenvanzuijlen/outpost/issues/37)) ([dc183ec](https://github.com/koenvanzuijlen/outpost/commit/dc183ec0682e32a9d3f24a256aefeacb3f96a714))
* style the remaining forms and the search results ([#44](https://github.com/koenvanzuijlen/outpost/issues/44)) ([6553b3b](https://github.com/koenvanzuijlen/outpost/commit/6553b3b85b84033cb730c1643d7514b5ebc8b433))


### Dependencies

* bump the go-dependencies group across 1 directory with 2 updates ([#39](https://github.com/koenvanzuijlen/outpost/issues/39)) ([b0da433](https://github.com/koenvanzuijlen/outpost/commit/b0da433c8504d2effb68c07f38df35f48b660127))
* update Go to 1.27.4 for GO-2026-6859 ([#35](https://github.com/koenvanzuijlen/outpost/issues/35)) ([d515e17](https://github.com/koenvanzuijlen/outpost/commit/d515e1722210adf801d1b5cb4b3f4b8e1a2bc161))

## [0.0.4](https://github.com/koenvanzuijlen/outpost/compare/v0.0.3...v0.0.4) (2026-11-04)


### Features

* **search:** show popular games first in search results ([#18](https://github.com/koenvanzuijlen/outpost/issues/18)) ([e7a1228](https://github.com/koenvanzuijlen/outpost/commit/e7a12287155f12a1f781f28790a72f5866c93cd3))


### Bug Fixes

* retry IGDB requests that hit the rate limit ([#16](https://github.com/koenvanzuijlen/outpost/issues/16)) ([2fb53e0](https://github.com/koenvanzuijlen/outpost/commit/2fb53e06d4c7271d526159de342c3990c6c0232b))

## [0.0.3](https://github.com/koenvanzuijlen/outpost/compare/v0.0.2...v0.0.3) (2026-11-02)


### Features

* **game:** add another owned copy from the game page ([#15](https://github.com/koenvanzuijlen/outpost/issues/15)) ([05b717a](https://github.com/koenvanzuijlen/outpost/commit/05b717a0d0e277469eda17b2a75756918244005a))
* **game:** show DLC under each copy ([#13](https://github.com/koenvanzuijlen/outpost/issues/13)) ([7665e62](https://github.com/koenvanzuijlen/outpost/commit/7665e62369f050b8a62352911209211555b898d1))
* **game:** show the game page for games outside the library ([#9](https://github.com/koenvanzuijlen/outpost/issues/9)) ([240518e](https://github.com/koenvanzuijlen/outpost/commit/240518e7a954edd5b8fbb48238233e40c8874096))
* **library:** open the game page after adding a game ([#12](https://github.com/koenvanzuijlen/outpost/issues/12)) ([7a9975a](https://github.com/koenvanzuijlen/outpost/commit/7a9975a491f38fad6a669f87d121c3ad4586738d))
* **wishlist:** add a wishlisted game to the library from its page ([#14](https://github.com/koenvanzuijlen/outpost/issues/14)) ([25ce27a](https://github.com/koenvanzuijlen/outpost/commit/25ce27ae6f8160e040ef203f2a73224fd319fcf1))

## [0.0.2](https://github.com/koenvanzuijlen/outpost/compare/v0.0.1...v0.0.2) (2026-10-29)


### Features

* **home:** show playing games and a random part of the backlog and wishlist ([269319b](https://github.com/koenvanzuijlen/outpost/commit/269319b030f77520700391390eb82c836c729f67))
* **library:** add a library page with a status filter and sort options ([269319b](https://github.com/koenvanzuijlen/outpost/commit/269319b030f77520700391390eb82c836c729f67))
* **wishlist:** add a wishlist page ([269319b](https://github.com/koenvanzuijlen/outpost/commit/269319b030f77520700391390eb82c836c729f67))


### Bug Fixes

* **ci:** close quote in PR title error ([7ca6544](https://github.com/koenvanzuijlen/outpost/commit/7ca6544ef9d8dff942d72f3715da37731dbc7103))


### Dependencies

* bump the go-dependencies group with 2 updates ([#6](https://github.com/koenvanzuijlen/outpost/issues/6)) ([50b5709](https://github.com/koenvanzuijlen/outpost/commit/50b57099ab23c8485c5aae854491e11c3edc6b95))

## 0.0.1 (2026-10-28)


### Features

* **server:** block cross-origin form posts ([716edb4](https://github.com/koenvanzuijlen/outpost/commit/716edb4da8a2d3817639505b1513fd45c3910066))
