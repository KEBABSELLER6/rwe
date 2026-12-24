# Changelog

## [1.2.1](https://github.com/KEBABSELLER6/rwe/compare/v1.2.0...v1.2.1) (2026-12-24)


### Bug Fixes

* **deps:** update module github.com/zalando/go-keyring to v0.2.9 ([#141](https://github.com/KEBABSELLER6/rwe/issues/141)) ([1215cfa](https://github.com/KEBABSELLER6/rwe/commit/1215cfa92c70deb56826d6086f7092cb7ee3eb83))

## [1.2.0](https://github.com/KEBABSELLER6/rwe/compare/v1.1.0...v1.2.0) (2026-12-13)


### Features

* **demo:** generate a static demo site from the real UI templates ([#134](https://github.com/KEBABSELLER6/rwe/issues/134)) ([1fda810](https://github.com/KEBABSELLER6/rwe/commit/1fda810ab878174391c13d9e50356c821e73e42d))
* **demo:** play a scripted timeline of queued, running and finished jobs ([#137](https://github.com/KEBABSELLER6/rwe/issues/137)) ([0b13da9](https://github.com/KEBABSELLER6/rwe/commit/0b13da9fb1a974af9ac97a4971bc2659eb026fc8))
* **demo:** replay logs and filter the jobs list on the static site ([#136](https://github.com/KEBABSELLER6/rwe/issues/136)) ([5e26ec6](https://github.com/KEBABSELLER6/rwe/commit/5e26ec6366668267248f787b575b8eae0b8bba9d))
* serve a job's log as plain text ([#128](https://github.com/KEBABSELLER6/rwe/issues/128)) ([6ebcd47](https://github.com/KEBABSELLER6/rwe/commit/6ebcd4798edb93f0186a53a5616830ab82ca4fb5))
* stream job changes at GET /jobs/events ([#131](https://github.com/KEBABSELLER6/rwe/issues/131)) ([c1b04b5](https://github.com/KEBABSELLER6/rwe/commit/c1b04b57b3ade13396f54fa5b19ff1348a55b7ed))
* **ui:** add a toolbar to the job log ([#126](https://github.com/KEBABSELLER6/rwe/issues/126)) ([697efb3](https://github.com/KEBABSELLER6/rwe/commit/697efb3596d5d54d0f01fbe63e055b2b966c7961))
* **ui:** draw job phases as a bar ([#125](https://github.com/KEBABSELLER6/rwe/issues/125)) ([2b71bb5](https://github.com/KEBABSELLER6/rwe/commit/2b71bb58db396ad01df9ac1f0f68c78829adc7c7))
* **ui:** lay out the job page like a CI run ([#124](https://github.com/KEBABSELLER6/rwe/issues/124)) ([dd4ce77](https://github.com/KEBABSELLER6/rwe/commit/dd4ce7740152960de448818f1ed0aaaa04c64b02))
* **ui:** reload a queued job's page when it starts ([#133](https://github.com/KEBABSELLER6/rwe/issues/133)) ([5e63008](https://github.com/KEBABSELLER6/rwe/commit/5e63008f2f08effaa5d05a8fac91519f57f738a4))
* **ui:** restyle the header and jobs list ([#122](https://github.com/KEBABSELLER6/rwe/issues/122)) ([15f4634](https://github.com/KEBABSELLER6/rwe/commit/15f4634e4ea5f8bb0e4ed3c17dcefd9212a69919))
* **ui:** show job counts on the status filters ([#129](https://github.com/KEBABSELLER6/rwe/issues/129)) ([6b60bff](https://github.com/KEBABSELLER6/rwe/commit/6b60bffd9b281f5fd735aa167176116e392eee2f))
* **ui:** show worker usage in the header ([#130](https://github.com/KEBABSELLER6/rwe/issues/130)) ([c7cc2df](https://github.com/KEBABSELLER6/rwe/commit/c7cc2df74de4bc1b669ba2ae09c2440032e77444))
* **ui:** update the jobs list live ([#132](https://github.com/KEBABSELLER6/rwe/issues/132)) ([3488676](https://github.com/KEBABSELLER6/rwe/commit/3488676522c3e9c97f8e68921bc213b4287b193c))


### Bug Fixes

* **demo:** live relative times and a real artifacts download ([#138](https://github.com/KEBABSELLER6/rwe/issues/138)) ([44de54d](https://github.com/KEBABSELLER6/rwe/commit/44de54d53337a7ca3aba44a8868793368601c4fb))
* **ui:** clamp long job titles, colour failed exit codes, fit narrow screens ([#127](https://github.com/KEBABSELLER6/rwe/issues/127)) ([bc08e8c](https://github.com/KEBABSELLER6/rwe/commit/bc08e8cd4b757d6a5aa1306a54b956896f46a758))

## [1.1.0](https://github.com/KEBABSELLER6/rwe/compare/v1.0.0...v1.1.0) (2026-12-12)


### Features

* delete finished jobs after RWE_JOB_RETENTION ([#113](https://github.com/KEBABSELLER6/rwe/issues/113)) ([2d08dd1](https://github.com/KEBABSELLER6/rwe/commit/2d08dd1e0911f5da9a71302d06b2368cc8e3c072))
* list jobs with workspace, status and limit filters ([#110](https://github.com/KEBABSELLER6/rwe/issues/110)) ([fff5728](https://github.com/KEBABSELLER6/rwe/commit/fff5728655b947f4ec22350c5d420aac55e18a5b))
* log in to the UI with a token and a session cookie ([#118](https://github.com/KEBABSELLER6/rwe/issues/118)) ([9e46578](https://github.com/KEBABSELLER6/rwe/commit/9e4657827354a9afd69f61de50b56d7d1edac657))
* log in to the UI with OIDC (authorization code + PKCE) ([#119](https://github.com/KEBABSELLER6/rwe/issues/119)) ([15f1227](https://github.com/KEBABSELLER6/rwe/commit/15f122772e72031b5292923f61fb48a48004e07b))
* serve a job page at /ui/jobs/{id} ([#116](https://github.com/KEBABSELLER6/rwe/issues/116)) ([9a782dd](https://github.com/KEBABSELLER6/rwe/commit/9a782dd2924c2b6ad731bb126b9ec88bb3232491))
* serve a jobs list page at /ui/ ([#115](https://github.com/KEBABSELLER6/rwe/issues/115)) ([52e1bd6](https://github.com/KEBABSELLER6/rwe/commit/52e1bd657eed59c796f761b0a90848807d871cb9))
* serve GET /jobs ([#112](https://github.com/KEBABSELLER6/rwe/issues/112)) ([946d995](https://github.com/KEBABSELLER6/rwe/commit/946d995ba560c115897f52a09a49b9015f6ace7e))
* stop timed-out and cancelled jobs gracefully ([#114](https://github.com/KEBABSELLER6/rwe/issues/114)) ([5f26bf4](https://github.com/KEBABSELLER6/rwe/commit/5f26bf43a1e598761ea2964981a3b38c7724ab5b))
* stream job logs live on the job page ([#117](https://github.com/KEBABSELLER6/rwe/issues/117)) ([d6c5d2e](https://github.com/KEBABSELLER6/rwe/commit/d6c5d2e3421252bd2447b62ae6d88c1de56f68be))

## [1.0.0](https://github.com/KEBABSELLER6/rwe/compare/v0.12.0...v1.0.0) (2026-12-12)


### Features

* make the per-job cache limit a server setting ([#102](https://github.com/KEBABSELLER6/rwe/issues/102)) ([44d0542](https://github.com/KEBABSELLER6/rwe/commit/44d0542b2a1ab7f6a252e34f72cb7fe7fbc862a6))
* run jobs from different workspaces in parallel ([#104](https://github.com/KEBABSELLER6/rwe/issues/104)) ([e5913ce](https://github.com/KEBABSELLER6/rwe/commit/e5913ce19850c5362b95b37c3561c45b9945e6d4))
* run jobs under a configurable container runtime ([#105](https://github.com/KEBABSELLER6/rwe/issues/105)) ([954e0ed](https://github.com/KEBABSELLER6/rwe/commit/954e0edb47c47e0715730b27e487a3e1b6462366))


### Bug Fixes

* build with Go 1.27.5 for net/http and encoding/json fixes ([#103](https://github.com/KEBABSELLER6/rwe/issues/103)) ([401b28b](https://github.com/KEBABSELLER6/rwe/commit/401b28baed48c5147fc68744429becced3e0dd1f))
* **deps:** update module github.com/coreos/go-oidc/v3 to v3.22.0 ([#99](https://github.com/KEBABSELLER6/rwe/issues/99)) ([2d8c952](https://github.com/KEBABSELLER6/rwe/commit/2d8c952cb22908010412ffaf8e6323cb207f42ee))
* never prune a shared cache a running job uses ([#108](https://github.com/KEBABSELLER6/rwe/issues/108)) ([4bd81b7](https://github.com/KEBABSELLER6/rwe/commit/4bd81b7086defdeb95d8db368725a188a8c238e7))
* remove the job container before collecting artifacts ([#107](https://github.com/KEBABSELLER6/rwe/issues/107)) ([d19ee10](https://github.com/KEBABSELLER6/rwe/commit/d19ee1071cc2adf9f724bc414ca9323c5240b79a))


### Documentation

* note that parallel jobs share shared caches ([#109](https://github.com/KEBABSELLER6/rwe/issues/109)) ([ff1e6a3](https://github.com/KEBABSELLER6/rwe/commit/ff1e6a39a2e560acb3a3a6b579d3cd52e5f94619))

## [0.12.0](https://github.com/KEBABSELLER6/rwe/compare/v0.11.0...v0.12.0) (2026-12-03)


### Features

* dir argument for the MCP run tool ([#97](https://github.com/KEBABSELLER6/rwe/issues/97)) ([313e82f](https://github.com/KEBABSELLER6/rwe/commit/313e82f67d83e17c7d400c81b0eae862575181f6))
* run a job in a workspace subdirectory ([#96](https://github.com/KEBABSELLER6/rwe/issues/96)) ([5b878d3](https://github.com/KEBABSELLER6/rwe/commit/5b878d360f6759f103a602a56bb11802010bb282))


### Bug Fixes

* count container removal in the cleanup phase ([#93](https://github.com/KEBABSELLER6/rwe/issues/93)) ([af35eec](https://github.com/KEBABSELLER6/rwe/commit/af35eeccd03dcc9074f3d69b7fc8c709c1c2e99e))

## [0.11.0](https://github.com/KEBABSELLER6/rwe/compare/v0.10.0...v0.11.0) (2026-12-03)


### Features

* opt-in engine socket for jobs (RWE_ENGINE_SOCKET) ([#85](https://github.com/KEBABSELLER6/rwe/issues/85)) ([0894a3b](https://github.com/KEBABSELLER6/rwe/commit/0894a3b6d44b20b2badc96bdf94547598011bdf8))


### Bug Fixes

* make build the default make target ([#90](https://github.com/KEBABSELLER6/rwe/issues/90)) ([35f7399](https://github.com/KEBABSELLER6/rwe/commit/35f739937560fe9fdc8e8df28c91431745fca2c2))

## [0.10.0](https://github.com/KEBABSELLER6/rwe/compare/v0.9.0...v0.10.0) (2026-12-01)


### Features

* remember OIDC group checks for a minute ([#80](https://github.com/KEBABSELLER6/rwe/issues/80)) ([18f3513](https://github.com/KEBABSELLER6/rwe/commit/18f351343a7ec7a0b6529f80bd002de60096228a))


### Bug Fixes

* accept only OIDC access tokens issued to rwe ([#75](https://github.com/KEBABSELLER6/rwe/issues/75)) ([1146b30](https://github.com/KEBABSELLER6/rwe/commit/1146b3014b3240e6e921e3bd9f5ee5e538380090))
* answer 503 when the OIDC provider fails and 403 for odd groups ([#79](https://github.com/KEBABSELLER6/rwe/issues/79)) ([9eba32e](https://github.com/KEBABSELLER6/rwe/commit/9eba32e1bbce4da3ee8b977d2098a41860050a8d))
* check requeued jobs against the server's current limits ([#83](https://github.com/KEBABSELLER6/rwe/issues/83)) ([0a29a08](https://github.com/KEBABSELLER6/rwe/commit/0a29a08d5e57da6e7dadbd154a3bc8e341510186))
* fail at once with the login hint when the token can't be had ([#78](https://github.com/KEBABSELLER6/rwe/issues/78)) ([ca75c04](https://github.com/KEBABSELLER6/rwe/commit/ca75c04106a21cfb6b0a4d3db9e52ccbfb434399))
* keep runs.jsonl readable when runs finish together ([#82](https://github.com/KEBABSELLER6/rwe/issues/82)) ([77c374a](https://github.com/KEBABSELLER6/rwe/commit/77c374afea117921193844da9ea2faeef1703eb0))
* keep server and credentials out of project config files ([#72](https://github.com/KEBABSELLER6/rwe/issues/72)) ([9619eca](https://github.com/KEBABSELLER6/rwe/commit/9619ecabde3e1e3cee1ec5488321bbebe8bb9b0a))
* keep the server token out of usage output ([#74](https://github.com/KEBABSELLER6/rwe/issues/74)) ([766af3e](https://github.com/KEBABSELLER6/rwe/commit/766af3e3b1b1d9867b02ea725f4a14c029ed265e))
* pick up a login another rwe process just refreshed ([#81](https://github.com/KEBABSELLER6/rwe/issues/81)) ([6c4d483](https://github.com/KEBABSELLER6/rwe/commit/6c4d4832835dc4b721f322cd19f034ab330601b7))
* refresh the login after Ctrl-C so the job still gets cancelled ([#77](https://github.com/KEBABSELLER6/rwe/issues/77)) ([1358832](https://github.com/KEBABSELLER6/rwe/commit/13588321b716573323ba42b05c14891dfb376f79))
* run podman jobs as container root even when the image sets USER ([#76](https://github.com/KEBABSELLER6/rwe/issues/76)) ([b418327](https://github.com/KEBABSELLER6/rwe/commit/b4183275792e730913170425f7b87b39e7f7f968))
* small follow-ups from the code review ([#84](https://github.com/KEBABSELLER6/rwe/issues/84)) ([50f5ae9](https://github.com/KEBABSELLER6/rwe/commit/50f5ae96b39e8a6b7f41da1f1e55bde7e1e9a43d))

## [0.9.0](https://github.com/KEBABSELLER6/rwe/compare/v0.8.0...v0.9.0) (2026-11-30)


### Features

* accept OIDC access tokens next to the static token ([#68](https://github.com/KEBABSELLER6/rwe/issues/68)) ([b8c55ae](https://github.com/KEBABSELLER6/rwe/commit/b8c55ae71ff5a9fcf387df14a85a561bfa50aeb7))
* choose the container engine with RWE_ENGINE ([#62](https://github.com/KEBABSELLER6/rwe/issues/62)) ([6f31efd](https://github.com/KEBABSELLER6/rwe/commit/6f31efd2b40c8d3d0544e41ad331824d769ad15d))
* run jobs under rootless podman ([#64](https://github.com/KEBABSELLER6/rwe/issues/64)) ([acf3979](https://github.com/KEBABSELLER6/rwe/commit/acf39794dad7a2242930702403faba2e21b3fa59))
* rwe login and logout with the OIDC device flow ([#69](https://github.com/KEBABSELLER6/rwe/issues/69)) ([18fc231](https://github.com/KEBABSELLER6/rwe/commit/18fc2318941952f45373d234d8b0f4fce032700f))
* send the stored OIDC token from rwe run and rwe mcp ([#70](https://github.com/KEBABSELLER6/rwe/issues/70)) ([30f1d51](https://github.com/KEBABSELLER6/rwe/commit/30f1d51556f23b7576607fe232d2aa7fed42700e))

## [0.8.0](https://github.com/KEBABSELLER6/rwe/compare/v0.7.0...v0.8.0) (2026-11-29)


### Features

* optional static token auth ([#60](https://github.com/KEBABSELLER6/rwe/issues/60)) ([62a68cb](https://github.com/KEBABSELLER6/rwe/commit/62a68cbb399d01b70f7c6608e767dbf6d0693d37))
* run a job without network with --network none ([#57](https://github.com/KEBABSELLER6/rwe/issues/57)) ([a17b589](https://github.com/KEBABSELLER6/rwe/commit/a17b589e74e271fecd59721fed4388aedf5668d2))
* warn about symlinks the client skips ([#59](https://github.com/KEBABSELLER6/rwe/issues/59)) ([b8ac1e9](https://github.com/KEBABSELLER6/rwe/commit/b8ac1e9f7e3c44621c820a74bf34c03e2cd92e6a))

## [0.7.0](https://github.com/KEBABSELLER6/rwe/compare/v0.6.0...v0.7.0) (2026-11-28)


### Features

* client reconnects when the log stream drops ([#52](https://github.com/KEBABSELLER6/rwe/issues/52)) ([0523d8a](https://github.com/KEBABSELLER6/rwe/commit/0523d8a7b1bda5db09309bd40c817d9166a316c0))
* install the client with go install ([#54](https://github.com/KEBABSELLER6/rwe/issues/54)) ([c150728](https://github.com/KEBABSELLER6/rwe/commit/c15072806d06c00fba37443b2ca631828a72d3d0))
* MCP stats tool for recent runs ([#49](https://github.com/KEBABSELLER6/rwe/issues/49)) ([ed14d3c](https://github.com/KEBABSELLER6/rwe/commit/ed14d3c8e934765f1952b1cc40f136aa1ba6e733))
* record each run in .rwe/runs.jsonl ([#47](https://github.com/KEBABSELLER6/rwe/issues/47)) ([a7c3b01](https://github.com/KEBABSELLER6/rwe/commit/a7c3b0116b6bcc62f5784b38ef7353011ba6c960))
* release with GoReleaser and publish a Homebrew cask ([#55](https://github.com/KEBABSELLER6/rwe/issues/55)) ([243cff4](https://github.com/KEBABSELLER6/rwe/commit/243cff49569028623f52b418c49c4cfb4af365f6))
* requeue queued jobs after a server restart ([#51](https://github.com/KEBABSELLER6/rwe/issues/51)) ([966146d](https://github.com/KEBABSELLER6/rwe/commit/966146d2b7e83cec8509c8d688cbf7eb9fcc637b))
* rwe stats shows recent runs ([#48](https://github.com/KEBABSELLER6/rwe/issues/48)) ([01126c6](https://github.com/KEBABSELLER6/rwe/commit/01126c61012cd38c6c66418d22d1b4f0db144b42))
* store job phase timings in job.json ([#45](https://github.com/KEBABSELLER6/rwe/issues/45)) ([834ecb7](https://github.com/KEBABSELLER6/rwe/commit/834ecb72bbea282c5f35bf5b28a0bf0a68fad997))

## [0.6.0](https://github.com/KEBABSELLER6/rwe/compare/v0.5.0...v0.6.0) (2026-11-28)


### Features

* log per-phase job timings ([39c2194](https://github.com/KEBABSELLER6/rwe/commit/39c21945c4526c5b06739cf2e31ef5e7cfa8f23b))
* log per-phase job timings ([2ad4fe8](https://github.com/KEBABSELLER6/rwe/commit/2ad4fe8a122b263923ba5a380ca6f9bc42b9b0a7))

## [0.5.0](https://github.com/KEBABSELLER6/rwe/compare/v0.4.0...v0.5.0) (2026-11-28)


### Features

* macOS client binaries and install docs ([6a1be28](https://github.com/KEBABSELLER6/rwe/commit/6a1be28d93c6a20d53559a1241c738059ef0e851))
* macOS client binaries in releases ([45cd3c7](https://github.com/KEBABSELLER6/rwe/commit/45cd3c751e57edd1ad803284cff562abda77fdb7))

## [0.4.0](https://github.com/KEBABSELLER6/rwe/compare/v0.3.0...v0.4.0) (2026-11-28)


### Features

* artifact retention and size limit ([4763a77](https://github.com/KEBABSELLER6/rwe/commit/4763a7709a061bfbbdae6efc5cdba9c093253adf))
* artifact retention and size limit ([2f38324](https://github.com/KEBABSELLER6/rwe/commit/2f383249efd2a6aac47382b892dcdb999c537324))
* bring artifacts back to the client ([065402c](https://github.com/KEBABSELLER6/rwe/commit/065402c65343fb54d4d705a857180bd120a71315))
* bring artifacts back to the client ([b03374b](https://github.com/KEBABSELLER6/rwe/commit/b03374b4238da0ca8a8b8cf5ca473fe83a4f9c72))
* cache cleanup ([387fca8](https://github.com/KEBABSELLER6/rwe/commit/387fca8c627549914e0ed30ba8c9130862410584))
* cache cleanup ([0cc2d2a](https://github.com/KEBABSELLER6/rwe/commit/0cc2d2a584cb58ad364d9fe5ed1be34b6934b369))
* collect job artifacts ([3edd4da](https://github.com/KEBABSELLER6/rwe/commit/3edd4da29cdee81912cffe619bd976537fa729fb))
* collect job artifacts ([83e5e1d](https://github.com/KEBABSELLER6/rwe/commit/83e5e1da97c14a1c3232030f89571a34cfacca84))
* download job artifacts as tar.gz ([dd40086](https://github.com/KEBABSELLER6/rwe/commit/dd4008646c1d4add921660a3dddb5b5273691c8c))
* download job artifacts as tar.gz ([5cc6dec](https://github.com/KEBABSELLER6/rwe/commit/5cc6decc11eb100875cea8924200268d5d20f5a9))
* glob patterns for artifacts ([7910dec](https://github.com/KEBABSELLER6/rwe/commit/7910decfde85aafb3d834a33a20b2703bd812b7d))
* glob patterns for artifacts ([86d5795](https://github.com/KEBABSELLER6/rwe/commit/86d5795206b4f8aef32c8005e90d43d37e1ef603))
* workspace cleanup ([006ef6b](https://github.com/KEBABSELLER6/rwe/commit/006ef6b1313b7cb9147d161e901f925da91fc904))
* workspace cleanup ([339a4a7](https://github.com/KEBABSELLER6/rwe/commit/339a4a772cc0d448b6ff3ddfd996bccf545e4363))


### Bug Fixes

* cover 125,126,127 docker exit codes with inspect for real exit code ([c32692f](https://github.com/KEBABSELLER6/rwe/commit/c32692f7099fd93cb6f286f0805d32ed15128df7))
* keep file modification times ([1d3078c](https://github.com/KEBABSELLER6/rwe/commit/1d3078c13b62d7e95cdab538ca3285039c7ce7de))
* map docker exit to real exit code ([78d7fc2](https://github.com/KEBABSELLER6/rwe/commit/78d7fc2515381c2c54cfcab0358f85ed64ad9292))
* map docker exit to real exit code ([c643b7e](https://github.com/KEBABSELLER6/rwe/commit/c643b7e8f032e1e2b47ac2dde650f1b5cb5c9b99))
* remove stale containers after a restart ([22e3242](https://github.com/KEBABSELLER6/rwe/commit/22e32429f2e1c8231d4eec86da1d0000fd118e35))
* remove stale containers after a restart ([5262eb0](https://github.com/KEBABSELLER6/rwe/commit/5262eb0e6ad946f604e1edc74eb7cabeb8a73913))

## [0.3.0](https://github.com/KEBABSELLER6/rwe/compare/v0.2.0...v0.3.0) (2026-11-27)


### Features

* cache directories kept between jobs ([91adb41](https://github.com/KEBABSELLER6/rwe/commit/91adb4177ee3b23e449b920eb435b3d322af264e))
* cache directories kept between jobs ([a24eaa3](https://github.com/KEBABSELLER6/rwe/commit/a24eaa30660dc9024a1d399c84468ffa183c9487))
* cancel jobs with DELETE /jobs/{id} ([8db4da4](https://github.com/KEBABSELLER6/rwe/commit/8db4da45d9cbb15dd2838ccaca6279b360a4b044))
* cleanup job log ([1d687fd](https://github.com/KEBABSELLER6/rwe/commit/1d687fd03e07cf7a44df36cdad02971d62b83315))
* cleanup job log ([87e1bc6](https://github.com/KEBABSELLER6/rwe/commit/87e1bc6de3cd416430c6b47ee79324307b63f3cd))
* enable file mode on sync ([7797374](https://github.com/KEBABSELLER6/rwe/commit/77973746538eea54a95dfb73e86dfb0db21cbd16))
* enable file mode on sync ([0e869bd](https://github.com/KEBABSELLER6/rwe/commit/0e869bdd1558291d2a267393cb743f241013c53d))
* enforce workspace size limit on sync ([3071fce](https://github.com/KEBABSELLER6/rwe/commit/3071fce9e3ca0cab5962a40ecbfc10900c69f163))
* enforce workspace size limit on sync ([b1d2cd1](https://github.com/KEBABSELLER6/rwe/commit/b1d2cd16421cd56fd74f33dba4b1371aaf282cf1))
* persist jobs with json files ([15e536b](https://github.com/KEBABSELLER6/rwe/commit/15e536bc678d7522f719761b6ae70e4230409788))
* persist jobs with json files ([c2509d7](https://github.com/KEBABSELLER6/rwe/commit/c2509d7c25bcf19c4590993ea91bb1b2e3ce53b7))


### Bug Fixes

* cap long log lines at 64kib ([e81acac](https://github.com/KEBABSELLER6/rwe/commit/e81acacf99c58c11f7ee41738b1f3fb1106451bb))
* cap long log lines at 64kib ([4f66a39](https://github.com/KEBABSELLER6/rwe/commit/4f66a3993293199c37bd8cd53921d522fcc1e5cc))
* global memory limit ([63be544](https://github.com/KEBABSELLER6/rwe/commit/63be5449d2727bff2e943f37b447aa6adb5ca05e))
* global memory limit ([1ccda3b](https://github.com/KEBABSELLER6/rwe/commit/1ccda3b9e190647594c30230725f7d98a53c549c))
* job locking ro dir for cleanup ([52e6fe0](https://github.com/KEBABSELLER6/rwe/commit/52e6fe03df66bfc8b9cab1111aa3ad76919de928))
* job locking ro dir for cleanup ([d221ff3](https://github.com/KEBABSELLER6/rwe/commit/d221ff3185fb86d630f1aaaf4589da73e16ecf80))
* raise upload body cap to the workspace size limit ([1b59bcc](https://github.com/KEBABSELLER6/rwe/commit/1b59bccaf0569465ab385d8dafe5d17518d4bd43))

## [0.2.0](https://github.com/KEBABSELLER6/rwe/compare/v0.1.0...v0.2.0) (2026-11-27)


### Features

* add config for workspace and cli ([45c2de4](https://github.com/KEBABSELLER6/rwe/commit/45c2de40699aadc8dd351f9a9323ef9120906f24))
* add server.env config file ([0d295a5](https://github.com/KEBABSELLER6/rwe/commit/0d295a5aff931f31f819ef8149ed27e5548a50b0))
* blob upload ([7003f1b](https://github.com/KEBABSELLER6/rwe/commit/7003f1bec94d707f23e31945bf307fd3469554e3))
* docker runner + scripts ([be10b36](https://github.com/KEBABSELLER6/rwe/commit/be10b36b5457e579bc28a2c8705eb22d7cc559ca))
* job impl ([f99cf92](https://github.com/KEBABSELLER6/rwe/commit/f99cf92b75abcff143aff863c7c7e2c314cace69))
* mcp + cli impl ([85fae4f](https://github.com/KEBABSELLER6/rwe/commit/85fae4fccc1c83f404d1570009168323f4a4a065))
* workspace create handler ([3490f19](https://github.com/KEBABSELLER6/rwe/commit/3490f19060ff0bf02f62d31ab74cf7c18fdf1207))
* workspace sync ([ae0f4ae](https://github.com/KEBABSELLER6/rwe/commit/ae0f4aedfafa93e2d03cd69c5876c208f33d3746))


### Bug Fixes

* crvw findings ([db97d3c](https://github.com/KEBABSELLER6/rwe/commit/db97d3c6a53e2ec59b53f38c7652882d0fc63923))
