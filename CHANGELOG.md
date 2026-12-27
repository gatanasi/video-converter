# Changelog

## [3.1.2](https://github.com/gatanasi/video-converter/compare/v3.1.1...v3.1.2) (2026-12-27)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#427](https://github.com/gatanasi/video-converter/issues/427)) ([a206a61](https://github.com/gatanasi/video-converter/commit/a206a611ecd796b2d51579940d4e096aef5b0929))
* **deps:** update docker minor updates ([#423](https://github.com/gatanasi/video-converter/issues/423)) ([0f2eda2](https://github.com/gatanasi/video-converter/commit/0f2eda2b3a0217d1caeda37c0894c290fcdd40d7))
* **deps:** update golangci/golangci-lint-action action to v10 ([#426](https://github.com/gatanasi/video-converter/issues/426)) ([fe76be1](https://github.com/gatanasi/video-converter/commit/fe76be1679a4c1e13787266a9824185d8c265e19))
* **deps:** update googleapis/release-please-action action to v5.0.4 ([#424](https://github.com/gatanasi/video-converter/issues/424)) ([1200449](https://github.com/gatanasi/video-converter/commit/120044954c22a50a5ef73c72e37bf5e9840a931a))
* **deps:** update npm non-major devdependencies ([#425](https://github.com/gatanasi/video-converter/issues/425)) ([f1c92e5](https://github.com/gatanasi/video-converter/commit/f1c92e5d5474172e85d3072eb4b6903f3ed9f6c6))

## [3.1.1](https://github.com/gatanasi/video-converter/compare/v3.1.0...v3.1.1) (2026-12-26)


### Bug Fixes

* **backend:** give each conversion job one owner so it can always be aborted ([#419](https://github.com/gatanasi/video-converter/issues/419)) ([86099c6](https://github.com/gatanasi/video-converter/commit/86099c621a68e513ef2ebf94437233f5d3c53688))
* **backend:** limit reverse memory and encoder threads, allow the app's own page in CORS ([#422](https://github.com/gatanasi/video-converter/issues/422)) ([f8131df](https://github.com/gatanasi/video-converter/commit/f8131dfe5c7296baafa862549e05e0d717aa2625))
* **backend:** stop cutting off slow transfers and shut down cleanly ([#417](https://github.com/gatanasi/video-converter/issues/417)) ([dea39f4](https://github.com/gatanasi/video-converter/commit/dea39f4d399ffb48fca1bd89bd05c7fd7e158b08))
* **backend:** stop leaking the Drive API key and returning another job's video ([#416](https://github.com/gatanasi/video-converter/issues/416)) ([0c6d2d5](https://github.com/gatanasi/video-converter/commit/0c6d2d527bd015b035890e9b6a487e2dcc243edf))
* **frontend:** follow conversion states from the server and recover after a lost connection ([#421](https://github.com/gatanasi/video-converter/issues/421)) ([7fa9e1a](https://github.com/gatanasi/video-converter/commit/7fa9e1a0af123ae2706053d38d8f2c499e5b3946))


### Miscellaneous Chores

* **deps:** lock file maintenance ([#413](https://github.com/gatanasi/video-converter/issues/413)) ([ec34b37](https://github.com/gatanasi/video-converter/commit/ec34b37eb3694626161c9eb615cb0ea1b780be07))
* **deps:** lock file maintenance ([#415](https://github.com/gatanasi/video-converter/issues/415)) ([80cd917](https://github.com/gatanasi/video-converter/commit/80cd91730e52c82f064827d225201cfc7cbe7628))

## [3.1.0](https://github.com/gatanasi/video-converter/compare/v3.0.4...v3.1.0) (2026-12-13)


### Features

* **frontend:** redesign the video converter for desktop and mobile ([#407](https://github.com/gatanasi/video-converter/issues/407)) ([ee8585c](https://github.com/gatanasi/video-converter/commit/ee8585c9987f3606b5b5fb5e5a1608cb9d1d1694))


### Bug Fixes

* **conversion:** re-encode non-AAC audio to AAC for MP4/MOV outputs ([#408](https://github.com/gatanasi/video-converter/issues/408)) ([6da35e1](https://github.com/gatanasi/video-converter/commit/6da35e1e58ddd6bfc7b4a79dc723e5eeb120ecb8))


### Miscellaneous Chores

* **deps:** lock file maintenance ([#403](https://github.com/gatanasi/video-converter/issues/403)) ([beb3a40](https://github.com/gatanasi/video-converter/commit/beb3a404bfc928d60014aaa309c8ad72819c05bb))
* **deps:** lock file maintenance ([#412](https://github.com/gatanasi/video-converter/issues/412)) ([c96170f](https://github.com/gatanasi/video-converter/commit/c96170f7ba01c7874556a2298367321a272faa1c))
* **deps:** update actions/setup-node action to v7.2.0 ([#405](https://github.com/gatanasi/video-converter/issues/405)) ([b685f86](https://github.com/gatanasi/video-converter/commit/b685f861b3cbcb47ca06f26ba738a51fff67f93a))
* **deps:** update alpine docker tag to v3.25.0 ([#409](https://github.com/gatanasi/video-converter/issues/409)) ([e621a41](https://github.com/gatanasi/video-converter/commit/e621a41004404c7bb97e43bf1c7b1948ba3c8791))
* **deps:** update dependency jsdom to v31 ([#411](https://github.com/gatanasi/video-converter/issues/411)) ([a184799](https://github.com/gatanasi/video-converter/commit/a184799cc01c2675d71adf7c70758daad77a6780))
* **deps:** update dependency pnpm to v12.27.0 ([#410](https://github.com/gatanasi/video-converter/issues/410)) ([781a838](https://github.com/gatanasi/video-converter/commit/781a838db05edac6a457426a3a83253d3ac2482c))
* **deps:** update npm non-major devdependencies ([#406](https://github.com/gatanasi/video-converter/issues/406)) ([f41eee3](https://github.com/gatanasi/video-converter/commit/f41eee33dd60614aff80634c93156d1324b3bd60))

## [3.0.4](https://github.com/gatanasi/video-converter/compare/v3.0.3...v3.0.4) (2026-12-03)


### Miscellaneous Chores

* add automerge rule for lockFileMaintenance updates without release timestamp ([b339812](https://github.com/gatanasi/video-converter/commit/b339812b8f37ad50d3a4561ffcef721596ea9f31))
* **deps:** lock file maintenance ([#391](https://github.com/gatanasi/video-converter/issues/391)) ([793287e](https://github.com/gatanasi/video-converter/commit/793287eb756f5663b246fd6d549b1ed81356f37a))
* **deps:** lock file maintenance ([#397](https://github.com/gatanasi/video-converter/issues/397)) ([52dbbfc](https://github.com/gatanasi/video-converter/commit/52dbbfccb77b2bdacad0dc6b3d88c6bbffe9c0ee))
* **deps:** lock file maintenance ([#400](https://github.com/gatanasi/video-converter/issues/400)) ([977b5fb](https://github.com/gatanasi/video-converter/commit/977b5fbdf14eb6212413a1166af2a40a33a88632))
* **deps:** update alpine docker tag to v3.24.4 ([#396](https://github.com/gatanasi/video-converter/issues/396)) ([81d8865](https://github.com/gatanasi/video-converter/commit/81d886569db1a97df24d743dec229a86f96b8d54))
* **deps:** update dependency @types/node to v26 ([#384](https://github.com/gatanasi/video-converter/issues/384)) ([7489386](https://github.com/gatanasi/video-converter/commit/748938672b1e2a4fc5fab5479808e7548d901b72))
* **deps:** update dependency pnpm to v12.17.0 ([#390](https://github.com/gatanasi/video-converter/issues/390)) ([f65403d](https://github.com/gatanasi/video-converter/commit/f65403da2c6765bfa430f8369aafeef8ec821ff1))
* **deps:** update github actions ([#402](https://github.com/gatanasi/video-converter/issues/402)) ([c592492](https://github.com/gatanasi/video-converter/commit/c59249274c65b8ade57ff43165530fed688a9aa7))
* **deps:** update golang docker tag to v1.27.3 ([#387](https://github.com/gatanasi/video-converter/issues/387)) ([7fe3cd9](https://github.com/gatanasi/video-converter/commit/7fe3cd9a94decc36b77a86a6864f50b6407e4ac6))
* **deps:** update golang docker tag to v1.27.4 ([#398](https://github.com/gatanasi/video-converter/issues/398)) ([4d24fb4](https://github.com/gatanasi/video-converter/commit/4d24fb4533e61886dc680d326fe0b118f7bea848))
* **deps:** update npm non-major devdependencies ([#388](https://github.com/gatanasi/video-converter/issues/388)) ([0b47981](https://github.com/gatanasi/video-converter/commit/0b479811eb5754e829c346b8147a531a1d3de2b0))
* **deps:** update npm non-major devdependencies ([#392](https://github.com/gatanasi/video-converter/issues/392)) ([85ad58d](https://github.com/gatanasi/video-converter/commit/85ad58decc46f0bd7a12daf730665c45e3046157))
* **deps:** update npm non-major devdependencies ([#399](https://github.com/gatanasi/video-converter/issues/399)) ([3cb8fc2](https://github.com/gatanasi/video-converter/commit/3cb8fc2ce554eeee0f4e1c666f94b8088628ca61))
* **deps:** update npm non-major devdependencies ([#401](https://github.com/gatanasi/video-converter/issues/401)) ([b8042b7](https://github.com/gatanasi/video-converter/commit/b8042b7ab37efcc27bf4ac62de744441611d60c5))
* **deps:** update pnpm/action-setup action to v6.1.1 ([#393](https://github.com/gatanasi/video-converter/issues/393)) ([fd366ac](https://github.com/gatanasi/video-converter/commit/fd366ac3c2a9f81e59ba8c7d120431bc4dc85262))
* **renovate:** add automerge rule for lockFileMaintenance updates ([#394](https://github.com/gatanasi/video-converter/issues/394)) ([b339812](https://github.com/gatanasi/video-converter/commit/b339812b8f37ad50d3a4561ffcef721596ea9f31))

## [3.0.3](https://github.com/gatanasi/video-converter/compare/v3.0.2...v3.0.3) (2026-11-03)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#376](https://github.com/gatanasi/video-converter/issues/376)) ([fe9f096](https://github.com/gatanasi/video-converter/commit/fe9f09656a512b1befed558c5f7c8816f7a9093b))
* **deps:** update actions/setup-node action to v7.1.0 ([#380](https://github.com/gatanasi/video-converter/issues/380)) ([be38000](https://github.com/gatanasi/video-converter/commit/be380002e70f9eb2b3b5319f1e8088c18137ae75))
* **deps:** update alpine docker tag to v3.24.3 ([#385](https://github.com/gatanasi/video-converter/issues/385)) ([2e942a7](https://github.com/gatanasi/video-converter/commit/2e942a7ef3ba51da4ccb20cf03fdbd2a729b9178))
* **deps:** update dependency pnpm to v12.15.0 ([#383](https://github.com/gatanasi/video-converter/issues/383)) ([d762ea9](https://github.com/gatanasi/video-converter/commit/d762ea9d6793adaa99b7bf1370e9cb89d31fcfbc))
* **deps:** update docker/login-action action to v4.7.0 ([#386](https://github.com/gatanasi/video-converter/issues/386)) ([6e50f90](https://github.com/gatanasi/video-converter/commit/6e50f90765d4a5d029e288a0738e4b3ea3427e17))
* **deps:** update golang docker tag to v1.27.2 ([#378](https://github.com/gatanasi/video-converter/issues/378)) ([112caa9](https://github.com/gatanasi/video-converter/commit/112caa978f1009f8fcf67e8aca6a5d2f5854fa1d))
* **deps:** update npm non-major devdependencies ([#373](https://github.com/gatanasi/video-converter/issues/373)) ([956971f](https://github.com/gatanasi/video-converter/commit/956971fab4a40b59f9a45c550eecd720652157bc))
* **deps:** update npm non-major devdependencies ([#375](https://github.com/gatanasi/video-converter/issues/375)) ([efcb365](https://github.com/gatanasi/video-converter/commit/efcb36587945a95a66a5fb7f499b17df36a21bb2))
* **deps:** update npm non-major devdependencies ([#377](https://github.com/gatanasi/video-converter/issues/377)) ([5bab856](https://github.com/gatanasi/video-converter/commit/5bab856d88ad99aef3f1bfa361f7544da743fb98))
* **deps:** update npm non-major devdependencies ([#379](https://github.com/gatanasi/video-converter/issues/379)) ([3e314f4](https://github.com/gatanasi/video-converter/commit/3e314f46ba2d293741d0f490f120d76c904eae61))
* **deps:** update npm non-major devdependencies ([#381](https://github.com/gatanasi/video-converter/issues/381)) ([c376daf](https://github.com/gatanasi/video-converter/commit/c376daf86ce7755209ecb82fca11e6fee9074a9a))
* **deps:** update npm non-major devdependencies ([#382](https://github.com/gatanasi/video-converter/issues/382)) ([da20e67](https://github.com/gatanasi/video-converter/commit/da20e67cdd61632d56148d53d76cfeeb7b75572c))

## [3.0.2](https://github.com/gatanasi/video-converter/compare/v3.0.1...v3.0.2) (2026-10-06)


### Bug Fixes

* **deps:** update module github.com/stretchr/testify to v1.12.1 ([#352](https://github.com/gatanasi/video-converter/issues/352)) ([93c4021](https://github.com/gatanasi/video-converter/commit/93c402117fc8d98957cf9cb7e9e55968e9a40a12))


### Miscellaneous Chores

* **deps:** lock file maintenance ([#355](https://github.com/gatanasi/video-converter/issues/355)) ([9dd4ef3](https://github.com/gatanasi/video-converter/commit/9dd4ef3be310e62f3365b6e9ae6fa08a9da9fbf4))
* **deps:** lock file maintenance ([#360](https://github.com/gatanasi/video-converter/issues/360)) ([751e352](https://github.com/gatanasi/video-converter/commit/751e3527ff294c61ccbcb393294bc9b79f20de87))
* **deps:** lock file maintenance ([#365](https://github.com/gatanasi/video-converter/issues/365)) ([fa79b9e](https://github.com/gatanasi/video-converter/commit/fa79b9eec0ba32c3b9a0e6d3bb3419baecf0d5fb))
* **deps:** lock file maintenance ([#370](https://github.com/gatanasi/video-converter/issues/370)) ([af6a90e](https://github.com/gatanasi/video-converter/commit/af6a90e66a84439c117a4f87363ef1d79e8a74c5))
* **deps:** update alpine docker tag to v3.24.2 ([#366](https://github.com/gatanasi/video-converter/issues/366)) ([9698665](https://github.com/gatanasi/video-converter/commit/96986655679160ec6c2cd327a28842f2573d68a8))
* **deps:** update dependency @types/node to v24.13.4 ([#363](https://github.com/gatanasi/video-converter/issues/363)) ([b8b9af0](https://github.com/gatanasi/video-converter/commit/b8b9af0a6c7d2bfee52c901750dd6dba3816e5cb))
* **deps:** update dependency pnpm to v12 ([#354](https://github.com/gatanasi/video-converter/issues/354)) ([47abb4a](https://github.com/gatanasi/video-converter/commit/47abb4a5fedf1aa1d77e5febc568c83145c142eb))
* **deps:** update dependency pnpm to v12.4.0 ([#361](https://github.com/gatanasi/video-converter/issues/361)) ([7c0471f](https://github.com/gatanasi/video-converter/commit/7c0471f986274659b398e9d4a7f03b7144a92d76))
* **deps:** update dependency vitest to v5 ([#362](https://github.com/gatanasi/video-converter/issues/362)) ([2854522](https://github.com/gatanasi/video-converter/commit/28545226f62b66b4ef37092672c68d8602b3bebd))
* **deps:** update github actions ([#368](https://github.com/gatanasi/video-converter/issues/368)) ([13cf607](https://github.com/gatanasi/video-converter/commit/13cf607bcd99e2d7632ace80e3bf1a5ae3b9870e))
* **deps:** update golang docker tag to v1.27.1 ([#356](https://github.com/gatanasi/video-converter/issues/356)) ([50a148b](https://github.com/gatanasi/video-converter/commit/50a148bb0ddbd09c26314198d9d66a655b0dfb95))
* **deps:** update golang:1.27.1-alpine docker digest to 8a5910f ([#371](https://github.com/gatanasi/video-converter/issues/371)) ([c2ce892](https://github.com/gatanasi/video-converter/commit/c2ce89267851ddf7ae1bbb2afdbc0e4a50c78f4f))
* **deps:** update npm non-major devdependencies ([#351](https://github.com/gatanasi/video-converter/issues/351)) ([f514d54](https://github.com/gatanasi/video-converter/commit/f514d54211a7ddbe0789b05e09aac8cdc7ac8f52))
* **deps:** update npm non-major devdependencies ([#357](https://github.com/gatanasi/video-converter/issues/357)) ([329e863](https://github.com/gatanasi/video-converter/commit/329e8631f4c9ae51663dca52ffd27a67599882df))
* **deps:** update npm non-major devdependencies ([#358](https://github.com/gatanasi/video-converter/issues/358)) ([5f99a1f](https://github.com/gatanasi/video-converter/commit/5f99a1fb9b5f38f9b4abe11cd9759c583033c787))
* **deps:** update npm non-major devdependencies ([#364](https://github.com/gatanasi/video-converter/issues/364)) ([88587f9](https://github.com/gatanasi/video-converter/commit/88587f9d9960ebc9dfd4d11a80b5d71c2d4482d2))
* **deps:** update npm non-major devdependencies ([#367](https://github.com/gatanasi/video-converter/issues/367)) ([96f6f50](https://github.com/gatanasi/video-converter/commit/96f6f50d61505c74cdbecadb7ffe84cb7ca5c2fd))
* **deps:** update npm non-major devdependencies ([#369](https://github.com/gatanasi/video-converter/issues/369)) ([cd55ab0](https://github.com/gatanasi/video-converter/commit/cd55ab05a9486c1c550f043a3551349e4764b5b3))
* **deps:** update npm non-major devdependencies ([#372](https://github.com/gatanasi/video-converter/issues/372)) ([eb43225](https://github.com/gatanasi/video-converter/commit/eb43225655e0e7432d474aea7272c1b30d413021))
* **deps:** update pnpm/action-setup action to v6.1.0 ([#359](https://github.com/gatanasi/video-converter/issues/359)) ([9f0f365](https://github.com/gatanasi/video-converter/commit/9f0f3652ccc610e853abe1f0a15284cfaacdd27a))

## [3.0.1](https://github.com/gatanasi/video-converter/compare/v3.0.0...v3.0.1) (2026-09-04)


### Continuous Integration

* run CI for every PR so required checks always report ([#340](https://github.com/gatanasi/video-converter/issues/340)) ([8e538e9](https://github.com/gatanasi/video-converter/commit/8e538e9aa41c4c3a5e39e3fc2f0b673dc7ce1208))


### Miscellaneous Chores

* **deps:** lock file maintenance ([#324](https://github.com/gatanasi/video-converter/issues/324)) ([050778a](https://github.com/gatanasi/video-converter/commit/050778a3e1b79c55bdda3ca9c7c3d430a2407a3d))
* **deps:** lock file maintenance ([#330](https://github.com/gatanasi/video-converter/issues/330)) ([712f5b3](https://github.com/gatanasi/video-converter/commit/712f5b3ba787aacf4ce21622100207bc6d43bbcb))
* **deps:** lock file maintenance ([#339](https://github.com/gatanasi/video-converter/issues/339)) ([1df825d](https://github.com/gatanasi/video-converter/commit/1df825d3956a32ee92f6db10a1133d39c1f40550))
* **deps:** lock file maintenance ([#343](https://github.com/gatanasi/video-converter/issues/343)) ([4611eec](https://github.com/gatanasi/video-converter/commit/4611eec7215eab8fb79cc7b181d9a0f57a69854c))
* **deps:** lock file maintenance ([#346](https://github.com/gatanasi/video-converter/issues/346)) ([001dde9](https://github.com/gatanasi/video-converter/commit/001dde91db644c86628a9d6ba4d13d2aa57be21d))
* **deps:** update actions/checkout action to v7.0.1 ([#322](https://github.com/gatanasi/video-converter/issues/322)) ([ed4f423](https://github.com/gatanasi/video-converter/commit/ed4f42350faee5835633bde3a8159438ab495c3b))
* **deps:** update dependency jsdom to v30 ([#334](https://github.com/gatanasi/video-converter/issues/334)) ([4ad1f7a](https://github.com/gatanasi/video-converter/commit/4ad1f7a2f003b321b03a7a9673fa3b115137ccc8))
* **deps:** update dependency pnpm to v11 ([#337](https://github.com/gatanasi/video-converter/issues/337)) ([bd75463](https://github.com/gatanasi/video-converter/commit/bd75463695f0c9a49297b7defbdd7d27894a7067))
* **deps:** update dependency pnpm to v11.23.0 ([#349](https://github.com/gatanasi/video-converter/issues/349)) ([162bf56](https://github.com/gatanasi/video-converter/commit/162bf5667a6f386cdc89848011cb5751e81cacbb))
* **deps:** update dependency postcss to v8.5.25 ([#329](https://github.com/gatanasi/video-converter/issues/329)) ([1a753e4](https://github.com/gatanasi/video-converter/commit/1a753e4f208c6b912f6ea350d5ffc66ebe332b29))
* **deps:** update dependency typescript to v7 ([#338](https://github.com/gatanasi/video-converter/issues/338)) ([cfbd4e4](https://github.com/gatanasi/video-converter/commit/cfbd4e4eecb3d3813b902c639056cd451e994899))
* **deps:** update dependency vitest to v4.1.11 ([#347](https://github.com/gatanasi/video-converter/issues/347)) ([4ee71fe](https://github.com/gatanasi/video-converter/commit/4ee71fe6597cd8f23f38ea9c8e30d5cb3582219c))
* **deps:** update docker/login-action action to v4.5.1 ([#326](https://github.com/gatanasi/video-converter/issues/326)) ([47200a6](https://github.com/gatanasi/video-converter/commit/47200a6a4e1a53b47bc122ee5417261a1a34b841))
* **deps:** update docker/login-action action to v4.6.0 ([#332](https://github.com/gatanasi/video-converter/issues/332)) ([0e3c5d0](https://github.com/gatanasi/video-converter/commit/0e3c5d04e80920767c5a8ab4c561ece84d39fc9f))
* **deps:** update docker/setup-buildx-action action to v4.3.0 ([#350](https://github.com/gatanasi/video-converter/issues/350)) ([fd77f6e](https://github.com/gatanasi/video-converter/commit/fd77f6e9404cbebd5f294b2c3652b81c0ea4b223))
* **deps:** update dorny/paths-filter action to v4.0.3 ([#341](https://github.com/gatanasi/video-converter/issues/341)) ([0fdb3e5](https://github.com/gatanasi/video-converter/commit/0fdb3e5800a130d8e914991448b7f303839399c1))
* **deps:** update golang docker tag to v1.26.6 ([#344](https://github.com/gatanasi/video-converter/issues/344)) ([80b9291](https://github.com/gatanasi/video-converter/commit/80b929136f37f5db238d8fd5e61e0178b0fb01e8))
* **deps:** update golang docker tag to v1.27.0 ([#348](https://github.com/gatanasi/video-converter/issues/348)) ([88b2244](https://github.com/gatanasi/video-converter/commit/88b2244715e3f16199a99839fe86fb93ef44e818))
* **deps:** update npm non-major devdependencies ([#323](https://github.com/gatanasi/video-converter/issues/323)) ([10bcd6e](https://github.com/gatanasi/video-converter/commit/10bcd6e7859606a7a8e90906a6e74ae502c74199))
* **deps:** update npm non-major devdependencies ([#336](https://github.com/gatanasi/video-converter/issues/336)) ([7930b54](https://github.com/gatanasi/video-converter/commit/7930b5422d79056c7b2d8211087624dcd3d3b5c5))
* **deps:** update npm non-major devdependencies ([#342](https://github.com/gatanasi/video-converter/issues/342)) ([60198a0](https://github.com/gatanasi/video-converter/commit/60198a0abe0f870172162327f7d20207e69319af))
* **deps:** update npm non-major devdependencies ([#345](https://github.com/gatanasi/video-converter/issues/345)) ([46a06fc](https://github.com/gatanasi/video-converter/commit/46a06fcd94c240737b921ccdbcb322b25da7b5dd))
* **deps:** update pnpm to v11.17.0 ([#327](https://github.com/gatanasi/video-converter/issues/327)) ([38a93d3](https://github.com/gatanasi/video-converter/commit/38a93d3f2b20b34ce5138ac116a1fa5432d48c0b))
* **deps:** update pnpm to v11.19.0 ([#333](https://github.com/gatanasi/video-converter/issues/333)) ([60f6f23](https://github.com/gatanasi/video-converter/commit/60f6f239cb61be420fabda8767469f4bfcd1973e))
* **deps:** update pnpm/action-setup action to v6.0.10 ([#331](https://github.com/gatanasi/video-converter/issues/331)) ([e078edd](https://github.com/gatanasi/video-converter/commit/e078eddb533dff95998d3cb969329ecbc90d53ca))

## [3.0.0](https://github.com/gatanasi/video-converter/compare/v2.5.14...v3.0.0) (2026-07-19)


### ⚠ BREAKING CHANGES

* Redesign frontend UI and add test coverage ([#314](https://github.com/gatanasi/video-converter/issues/314))

### Features

* Redesign frontend UI and add test coverage ([#314](https://github.com/gatanasi/video-converter/issues/314)) ([5b15c47](https://github.com/gatanasi/video-converter/commit/5b15c479325e5e61aff526ca435ce9bc1f0d3be5))


### Miscellaneous Chores

* **deps:** lock file maintenance ([#321](https://github.com/gatanasi/video-converter/issues/321)) ([b17c9d5](https://github.com/gatanasi/video-converter/commit/b17c9d5a00915d7caa2dfc120bc108e5b9ec55f4))
* **deps:** update actions/setup-go action to v7 ([#319](https://github.com/gatanasi/video-converter/issues/319)) ([9c67a33](https://github.com/gatanasi/video-converter/commit/9c67a33ebe3aaa41d752d45f66335dcc9f32b03f))
* **deps:** update actions/setup-node action to v6.5.0 ([#317](https://github.com/gatanasi/video-converter/issues/317)) ([1293779](https://github.com/gatanasi/video-converter/commit/12937790b08a3e0c68bbcd043d5e8902a80adefc))
* **deps:** update actions/setup-node action to v7 ([#320](https://github.com/gatanasi/video-converter/issues/320)) ([41069aa](https://github.com/gatanasi/video-converter/commit/41069aab299d36bb4851fac59c85bb21b6d0b650))
* **deps:** update npm non-major devdependencies ([#316](https://github.com/gatanasi/video-converter/issues/316)) ([bf1da1d](https://github.com/gatanasi/video-converter/commit/bf1da1d29ff479dac2175b10ee704743bc1ad03c))
* **deps:** update pnpm to v11.13.1 ([#318](https://github.com/gatanasi/video-converter/issues/318)) ([126e5aa](https://github.com/gatanasi/video-converter/commit/126e5aa6870b0af54a6bd4744365f35da3c551d0))

## [2.5.14](https://github.com/gatanasi/video-converter/compare/v2.5.13...v2.5.14) (2026-07-12)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#306](https://github.com/gatanasi/video-converter/issues/306)) ([90a9aca](https://github.com/gatanasi/video-converter/commit/90a9acad896a16cdd01b76817a4d3ea790374263))
* **deps:** lock file maintenance ([#308](https://github.com/gatanasi/video-converter/issues/308)) ([9418bf7](https://github.com/gatanasi/video-converter/commit/9418bf785cab1c3be46651a813cf301ab26cd440))
* **deps:** lock file maintenance ([#313](https://github.com/gatanasi/video-converter/issues/313)) ([ea30921](https://github.com/gatanasi/video-converter/commit/ea30921abedeb6ce2924694bf33f31bc105e7a73))
* **deps:** update docker/login-action action to v4.4.0 ([#304](https://github.com/gatanasi/video-converter/issues/304)) ([a4413ff](https://github.com/gatanasi/video-converter/commit/a4413ff2be6c2ec4c45955c025a691874930dd41))
* **deps:** update dorny/paths-filter action to v4.0.2 ([#303](https://github.com/gatanasi/video-converter/issues/303)) ([25016bf](https://github.com/gatanasi/video-converter/commit/25016bf7f0d1f170daf69771c80e1b187eddeaeb))
* **deps:** update golang docker tag to v1.26.5 ([#309](https://github.com/gatanasi/video-converter/issues/309)) ([1a641f1](https://github.com/gatanasi/video-converter/commit/1a641f1dcdd2ed65966a34257333ddb0485a2925))
* **deps:** update npm non-major devdependencies ([#310](https://github.com/gatanasi/video-converter/issues/310)) ([4606bd7](https://github.com/gatanasi/video-converter/commit/4606bd7903865e9b62ff9767634d0071d9f3d794))
* **deps:** update npm non-major devdependencies to v21.2.0 ([#305](https://github.com/gatanasi/video-converter/issues/305)) ([5d2103f](https://github.com/gatanasi/video-converter/commit/5d2103fd100068d3b9ee353d125819e8292bd3ee))
* **deps:** update pnpm to v11.11.0 ([#311](https://github.com/gatanasi/video-converter/issues/311)) ([39eea7a](https://github.com/gatanasi/video-converter/commit/39eea7ae8168579f3389520257e5f4a088c76646))

## [2.5.13](https://github.com/gatanasi/video-converter/compare/v2.5.12...v2.5.13) (2026-07-02)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#280](https://github.com/gatanasi/video-converter/issues/280)) ([0d35230](https://github.com/gatanasi/video-converter/commit/0d3523009d5e8550c4b68c4f472ea9376b355e9b))
* **deps:** lock file maintenance ([#289](https://github.com/gatanasi/video-converter/issues/289)) ([b88d9ed](https://github.com/gatanasi/video-converter/commit/b88d9eddb2c3e8e26cf91f8b0ece5f3bc370f3e1))
* **deps:** lock file maintenance ([#292](https://github.com/gatanasi/video-converter/issues/292)) ([06b58bc](https://github.com/gatanasi/video-converter/commit/06b58bcbc9d5a4739b1239f111bc69dfb647e8a2))
* **deps:** lock file maintenance ([#295](https://github.com/gatanasi/video-converter/issues/295)) ([bc45228](https://github.com/gatanasi/video-converter/commit/bc452284ffda62ee3788a0e6b00409cfb95590f2))
* **deps:** lock file maintenance ([#302](https://github.com/gatanasi/video-converter/issues/302)) ([4fe0f07](https://github.com/gatanasi/video-converter/commit/4fe0f07d9c2025b38528ec2c3e5d997d4f1ec9b9))
* **deps:** update actions/checkout action to v7 ([#288](https://github.com/gatanasi/video-converter/issues/288)) ([a2814ff](https://github.com/gatanasi/video-converter/commit/a2814ff9d232e2e5560dac4d455d53e802536fb2))
* **deps:** update actions/setup-go action to v6.5.0 ([#291](https://github.com/gatanasi/video-converter/issues/291)) ([f8c479f](https://github.com/gatanasi/video-converter/commit/f8c479f0aea0b13af4573da9b3301d3d36bf1ddf))
* **deps:** update alpine docker tag to v3.24.1 ([#284](https://github.com/gatanasi/video-converter/issues/284)) ([e788d7a](https://github.com/gatanasi/video-converter/commit/e788d7a9f648e974d34a94faefbdad2cf54143fc))
* **deps:** update docker/build-push-action action to v7.3.0 ([#296](https://github.com/gatanasi/video-converter/issues/296)) ([58e29d9](https://github.com/gatanasi/video-converter/commit/58e29d9935792cac2b26f75aa48f714525485e80))
* **deps:** update docker/login-action action to v4.3.0 ([#297](https://github.com/gatanasi/video-converter/issues/297)) ([e43404e](https://github.com/gatanasi/video-converter/commit/e43404e16cc2b041bb217eeb9a7180e12a27598f))
* **deps:** update docker/metadata-action action to v6.2.0 ([#298](https://github.com/gatanasi/video-converter/issues/298)) ([104ab43](https://github.com/gatanasi/video-converter/commit/104ab43f7628adccf0827a5d3bd96f6ab95d8a8d))
* **deps:** update docker/setup-buildx-action action to v4.2.0 ([#299](https://github.com/gatanasi/video-converter/issues/299)) ([aa6736b](https://github.com/gatanasi/video-converter/commit/aa6736be49073356b24c6c8917b9594efd4e4394))
* **deps:** update golang:1.26.4-alpine docker digest to 3ad5730 ([#282](https://github.com/gatanasi/video-converter/issues/282)) ([f9064b8](https://github.com/gatanasi/video-converter/commit/f9064b889b7ae9d7209157a76acf1de9adf9f3e9))
* **deps:** update golangci/golangci-lint-action action to v9.3.0 ([#300](https://github.com/gatanasi/video-converter/issues/300)) ([3fc86f0](https://github.com/gatanasi/video-converter/commit/3fc86f0349be7704e4f93b4fd261668cb0297bb4))
* **deps:** update node.js to 156b55f ([#283](https://github.com/gatanasi/video-converter/issues/283)) ([3c47b26](https://github.com/gatanasi/video-converter/commit/3c47b26a25feaf347b3c960a88e373a695b2274a))
* **deps:** update node.js to a0b9bf0 ([#290](https://github.com/gatanasi/video-converter/issues/290)) ([a5880e1](https://github.com/gatanasi/video-converter/commit/a5880e1fe7085a7f266b7a0d13e032781527cb5f))
* **deps:** update npm non-major devdependencies ([#293](https://github.com/gatanasi/video-converter/issues/293)) ([0b756fa](https://github.com/gatanasi/video-converter/commit/0b756fadb8fd5d019bd3233de039f3645b88ba39))
* **deps:** update npm non-major devdependencies to v24.13.2 ([#278](https://github.com/gatanasi/video-converter/issues/278)) ([6c2b8de](https://github.com/gatanasi/video-converter/commit/6c2b8dea87f7911b0be692ca6f279c82bc9bcea6))
* **deps:** update npm non-major devdependencies to v4.3.1 ([#285](https://github.com/gatanasi/video-converter/issues/285)) ([63b8d3e](https://github.com/gatanasi/video-converter/commit/63b8d3e9d4ac24ab1a78a1000d26127ccd9a41de))
* **deps:** update npm non-major devdependencies to v4.3.2 ([#301](https://github.com/gatanasi/video-converter/issues/301)) ([79a2360](https://github.com/gatanasi/video-converter/commit/79a23606d3129619ab6d1175978dd3c998447cdb))
* **deps:** update pnpm to v11.6.0 ([#279](https://github.com/gatanasi/video-converter/issues/279)) ([15e7175](https://github.com/gatanasi/video-converter/commit/15e7175ad7ed2df07dfb5f9c226779b008ffc01a))
* **deps:** update pnpm to v11.8.0 ([#287](https://github.com/gatanasi/video-converter/issues/287)) ([3352b56](https://github.com/gatanasi/video-converter/commit/3352b56fd690e4b10d58000471596295db94b521))
* **deps:** update pnpm to v11.9.0 ([#294](https://github.com/gatanasi/video-converter/issues/294)) ([9441e1c](https://github.com/gatanasi/video-converter/commit/9441e1c27528a2b7463a6073679ba80fe15d7758))
* **deps:** update pnpm/action-setup action to v6.0.9 ([#286](https://github.com/gatanasi/video-converter/issues/286)) ([1746615](https://github.com/gatanasi/video-converter/commit/1746615dab9770ce4a74a6298f948be309d603be))

## [2.5.12](https://github.com/gatanasi/video-converter/compare/v2.5.11...v2.5.12) (2026-06-13)


### Miscellaneous Chores

* **deps-dev:** bump the npm_and_yarn group across 2 directories with 1 update ([#270](https://github.com/gatanasi/video-converter/issues/270)) ([7fe3dcc](https://github.com/gatanasi/video-converter/commit/7fe3dcc1fda669671d278f77eefa3c3c77c237cd))
* **deps:** lock file maintenance ([#266](https://github.com/gatanasi/video-converter/issues/266)) ([249644c](https://github.com/gatanasi/video-converter/commit/249644ce5d2f4e1464e4f13f67d14b452a2e1aeb))
* **deps:** lock file maintenance ([#269](https://github.com/gatanasi/video-converter/issues/269)) ([c6ba575](https://github.com/gatanasi/video-converter/commit/c6ba575c08718b62f576239a49c7d6b163073119))
* **deps:** lock file maintenance ([#277](https://github.com/gatanasi/video-converter/issues/277)) ([3953a2e](https://github.com/gatanasi/video-converter/commit/3953a2ed231ea732109936a27d04c953ba1cf148))
* **deps:** update actions/checkout action to v6.0.3 ([#262](https://github.com/gatanasi/video-converter/issues/262)) ([6acb9e8](https://github.com/gatanasi/video-converter/commit/6acb9e81b8f65e5230ab210c21a5da7ea650d9f3))
* **deps:** update alpine docker tag to v3.24.0 ([#276](https://github.com/gatanasi/video-converter/issues/276)) ([ed07b17](https://github.com/gatanasi/video-converter/commit/ed07b178fa63d13445565123b1278d3c723dce38))
* **deps:** update golang docker tag to v1.26.4 ([#263](https://github.com/gatanasi/video-converter/issues/263)) ([f23a2ae](https://github.com/gatanasi/video-converter/commit/f23a2ae30fb1e067b4578ebaf248e188850c3087))
* **deps:** update golang:1.26.4-alpine docker digest to 7a3e500 ([#272](https://github.com/gatanasi/video-converter/issues/272)) ([1508310](https://github.com/gatanasi/video-converter/commit/1508310abd89bd0dc48b373ff7f41bbdbc41fdfc))
* **deps:** update node.js to fb71d01 ([#273](https://github.com/gatanasi/video-converter/issues/273)) ([cb06248](https://github.com/gatanasi/video-converter/commit/cb0624872de82ddb857030eba8cf7fee540beed1))
* **deps:** update npm non-major devdependencies ([#264](https://github.com/gatanasi/video-converter/issues/264)) ([b0c8f13](https://github.com/gatanasi/video-converter/commit/b0c8f136e0ed7c0114bde90582442c7b002423c9))
* **deps:** update npm non-major devdependencies to v24.13.0 ([#268](https://github.com/gatanasi/video-converter/issues/268)) ([c4204cd](https://github.com/gatanasi/video-converter/commit/c4204cdd2e931b8972406481c7b5009d51a31d6f))
* **deps:** update npm non-major devdependencies to v24.13.1 ([#274](https://github.com/gatanasi/video-converter/issues/274)) ([ef8ace1](https://github.com/gatanasi/video-converter/commit/ef8ace1d2b6ee0df6f8554d59358972774e2c4b5))
* **deps:** update pnpm to v11.5.1 ([#265](https://github.com/gatanasi/video-converter/issues/265)) ([8deb3bc](https://github.com/gatanasi/video-converter/commit/8deb3bc89d14cae2e1d9d42eff097b2cea58fe37))
* **deps:** update pnpm to v11.5.2 ([#275](https://github.com/gatanasi/video-converter/issues/275)) ([4b11e78](https://github.com/gatanasi/video-converter/commit/4b11e784559c64a20051ecb8fc8891a088f1162d))

## [2.5.11](https://github.com/gatanasi/video-converter/compare/v2.5.10...v2.5.11) (2026-05-31)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#256](https://github.com/gatanasi/video-converter/issues/256)) ([92cb70a](https://github.com/gatanasi/video-converter/commit/92cb70a8f89b070d2803cbb9c516abf82db85a23))
* **deps:** lock file maintenance ([#259](https://github.com/gatanasi/video-converter/issues/259)) ([f658198](https://github.com/gatanasi/video-converter/commit/f658198bdce0031baeede8a84262468fe6ed1b13))
* **deps:** update dependency concurrently to v10 ([#261](https://github.com/gatanasi/video-converter/issues/261)) ([b1a9588](https://github.com/gatanasi/video-converter/commit/b1a95887be3da2da72be1d707d9fefc57ccaa16d))
* **deps:** update dependency postcss to v8.5.15 ([#249](https://github.com/gatanasi/video-converter/issues/249)) ([2364b9b](https://github.com/gatanasi/video-converter/commit/2364b9b1c612b1a068e3e29a987901b77e9c74dd))
* **deps:** update docker/build-push-action action to v7.2.0 ([#251](https://github.com/gatanasi/video-converter/issues/251)) ([a3d6360](https://github.com/gatanasi/video-converter/commit/a3d636090574f382db67f18dd36b3b89ddeb9efd))
* **deps:** update docker/login-action action to v4.2.0 ([#252](https://github.com/gatanasi/video-converter/issues/252)) ([2e0be90](https://github.com/gatanasi/video-converter/commit/2e0be900546e30c7a55bc278c928cba561f870ad))
* **deps:** update docker/metadata-action action to v6.1.0 ([#253](https://github.com/gatanasi/video-converter/issues/253)) ([481bbb9](https://github.com/gatanasi/video-converter/commit/481bbb90eb2039b635b09d16ada1d21f65fe23df))
* **deps:** update docker/setup-buildx-action action to v4.1.0 ([#254](https://github.com/gatanasi/video-converter/issues/254)) ([bed8168](https://github.com/gatanasi/video-converter/commit/bed8168cc24cfb37c9035d949481881c7d0e17eb))
* **deps:** update golangci/golangci-lint-action action to v9.2.1 ([#250](https://github.com/gatanasi/video-converter/issues/250)) ([5672c93](https://github.com/gatanasi/video-converter/commit/5672c937f8c567c5dc636410b7a4e4d5c0cc1731))
* **deps:** update node.js to 2bdb65e ([#248](https://github.com/gatanasi/video-converter/issues/248)) ([89ee507](https://github.com/gatanasi/video-converter/commit/89ee50718dde18c3e4da4031fad98de0bbb39068))
* **deps:** update pnpm to v11.2.1 ([#255](https://github.com/gatanasi/video-converter/issues/255)) ([6a510e2](https://github.com/gatanasi/video-converter/commit/6a510e2010ab9ebdaa9c86db7dbc2f202b1966a9))
* **deps:** update pnpm to v11.2.2 ([#258](https://github.com/gatanasi/video-converter/issues/258)) ([f027639](https://github.com/gatanasi/video-converter/commit/f027639e17395e55bb6944850711585bd8e8bd94))
* **deps:** update pnpm to v11.4.0 ([#260](https://github.com/gatanasi/video-converter/issues/260)) ([f613e17](https://github.com/gatanasi/video-converter/commit/f613e172c95c2012d930875f01a10bb9922db8b0))

## [2.5.10](https://github.com/gatanasi/video-converter/compare/v2.5.9...v2.5.10) (2026-05-17)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#247](https://github.com/gatanasi/video-converter/issues/247)) ([8720f99](https://github.com/gatanasi/video-converter/commit/8720f990e4ca2ca78486802836439a802bb0a48d))
* **deps:** update commitlint monorepo to v21 ([#246](https://github.com/gatanasi/video-converter/issues/246)) ([10714f0](https://github.com/gatanasi/video-converter/commit/10714f0f9d5fd6ce826e4aebb1d88909ad3a377b))
* **deps:** update npm non-major devdependencies ([#244](https://github.com/gatanasi/video-converter/issues/244)) ([b8fe6a8](https://github.com/gatanasi/video-converter/commit/b8fe6a8070a971ff3b2823609a123608b0cba38f))
* **deps:** update pnpm to v11 ([#241](https://github.com/gatanasi/video-converter/issues/241)) ([e6c39ae](https://github.com/gatanasi/video-converter/commit/e6c39ae6451367dfe7c97370b9d3d2a269a86556))
* **deps:** update pnpm to v11.1.2 ([#245](https://github.com/gatanasi/video-converter/issues/245)) ([d9a189f](https://github.com/gatanasi/video-converter/commit/d9a189f26cd567d29037dce85c0b4e14c8d8106f))
* **deps:** update pnpm/action-setup action to v6.0.8 ([#243](https://github.com/gatanasi/video-converter/issues/243)) ([3549afb](https://github.com/gatanasi/video-converter/commit/3549afb28a61af853dbe670d249a3dbf5017fb26))

## [2.5.9](https://github.com/gatanasi/video-converter/compare/v2.5.8...v2.5.9) (2026-05-10)


### Miscellaneous Chores

* **deps:** lock file maintenance ([#233](https://github.com/gatanasi/video-converter/issues/233)) ([23ef9aa](https://github.com/gatanasi/video-converter/commit/23ef9aa2958ba5ee25bb57875dc2ca71e0fbd42a))
* **deps:** lock file maintenance ([#236](https://github.com/gatanasi/video-converter/issues/236)) ([7b00512](https://github.com/gatanasi/video-converter/commit/7b005120a560c912f985ac09bf5b473c36c52831))
* **deps:** update dependency postcss to v8.5.13 ([#235](https://github.com/gatanasi/video-converter/issues/235)) ([510f060](https://github.com/gatanasi/video-converter/commit/510f0606805f5e8121604d66ef0c4a0e3d94eee5))
* **deps:** update dependency postcss to v8.5.14 ([#237](https://github.com/gatanasi/video-converter/issues/237)) ([249c04a](https://github.com/gatanasi/video-converter/commit/249c04a2191e4c3a1e1ed03a4afa4e0f9eeb1b37))
* **deps:** update golang docker tag to v1.26.3 ([#238](https://github.com/gatanasi/video-converter/issues/238)) ([321285b](https://github.com/gatanasi/video-converter/commit/321285bbccd83c02dfb626b8dba3614c9bccd1fd))
* **deps:** update npm non-major devdependencies ([#231](https://github.com/gatanasi/video-converter/issues/231)) ([b216fa3](https://github.com/gatanasi/video-converter/commit/b216fa3d7eb25e1ad86ee4faee0f47daf26ecd63))
* **deps:** update pnpm to v10.33.4 ([#239](https://github.com/gatanasi/video-converter/issues/239)) ([d8052a5](https://github.com/gatanasi/video-converter/commit/d8052a51acdd89c20ef8c3b4093262f57a066831))
* **deps:** update pnpm/action-setup action to v6.0.5 ([#232](https://github.com/gatanasi/video-converter/issues/232)) ([1cc0e97](https://github.com/gatanasi/video-converter/commit/1cc0e97a61bf2491b2a0559bbbf57d2d6ef1fd98))
* **deps:** update pnpm/action-setup action to v6.0.6 ([#240](https://github.com/gatanasi/video-converter/issues/240)) ([c27dd27](https://github.com/gatanasi/video-converter/commit/c27dd27ca362f586045fa0edbbb125329d0faaf9))

## [2.5.8](https://github.com/gatanasi/video-converter/compare/v2.5.7...v2.5.8) (2026-04-27)

### Continuous Integration

* optimize release steps for amd64 VM ([#229](https://github.com/gatanasi/video-converter/issues/229)) ([86f915a](https://github.com/gatanasi/video-converter/commit/86f915afdd7450173bee21bba664ca506c2fe08f))

### Documentation

* update workflow documentation for amd64-only releases ([#229](https://github.com/gatanasi/video-converter/issues/229)) ([86f915a](https://github.com/gatanasi/video-converter/commit/86f915afdd7450173bee21bba664ca506c2fe08f))

### Miscellaneous Chores

* force release ([e20d6eb](https://github.com/gatanasi/video-converter/commit/e20d6eb4d41357de8f045d7de1b51243ea3c169d))

## [2.5.7](https://github.com/gatanasi/video-converter/compare/v2.5.6...v2.5.7) (2026-04-26)

### Miscellaneous Chores

* force release ([d78e28e](https://github.com/gatanasi/video-converter/commit/d78e28e563e1292ffdc138a6b2ab2766f201f827))

## [2.5.6](https://github.com/gatanasi/video-converter/compare/v2.5.5...v2.5.6) (2026-04-26)

## [2.5.2](https://github.com/gatanasi/video-converter/compare/v2.5.1...v2.5.2) (2026-03-06)

### Bug Fixes

* exclude active conversions from file list ([#183](https://github.com/gatanasi/video-converter/issues/183)) ([821c304](https://github.com/gatanasi/video-converter/commit/821c304440fc06d5dac0b3f0d4b729924a486891))

## [2.5.0](https://github.com/gatanasi/video-converter/compare/v2.4.2...v2.5.0) (2026-02-24)

### Bug Fixes

* enforce file download behavior for iOS Safari ([#168](https://github.com/gatanasi/video-converter/issues/168)) ([dc2383c](https://github.com/gatanasi/video-converter/commit/dc2383ca0aceb5eadfe9eb738ec949c4aaa98580))

### Features

* **frontend:** add URL hash routing for tabs ([#165](https://github.com/gatanasi/video-converter/issues/165)) ([9d0c8fc](https://github.com/gatanasi/video-converter/commit/9d0c8fc390578c1d8c7f3919b66d978a455b9199))

## [2.4.0](https://github.com/gatanasi/video-converter/compare/v2.3.7...v2.4.0) (2026-01-30)

### Bug Fixes

* **frontend:** address remaining PR review comments ([f967794](https://github.com/gatanasi/video-converter/commit/f96779409a590eb1f03a5204a290881671b23a6e))
* **frontend:** use CSS variables for btn.secondary and btn.ghost dark mode ([467f4a2](https://github.com/gatanasi/video-converter/commit/467f4a2ab76e0b1b18922d5046a3ed359bf819dc))
* **ui:** improve responsive layout and alignment ([#144](https://github.com/gatanasi/video-converter/issues/144)) ([7124163](https://github.com/gatanasi/video-converter/commit/71241633d3ccbb457dc67541ebc4a40f500c7a28))
* **ui:** improve responsive layout and alignment issues ([ef01c42](https://github.com/gatanasi/video-converter/commit/ef01c42c7f6b6cad5081ea360f2387130eebe3d1))

### Features

* **frontend:** migrate CSS from vanilla to Tailwind CSS v4 ([8951397](https://github.com/gatanasi/video-converter/commit/89513978114e8d127a9a7bae8844ff3bd8f754e2))
* **frontend:** migrate CSS from vanilla to Tailwind CSS v4 ([#143](https://github.com/gatanasi/video-converter/issues/143)) ([658e3e8](https://github.com/gatanasi/video-converter/commit/658e3e8850b94a173ca7f1fb5891ac01cfa34720))

### Miscellaneous Chores

* force release ([2a66e37](https://github.com/gatanasi/video-converter/commit/2a66e379a268db92a3f5dafbf0d243e25632937f))

## [2.3.4](https://github.com/gatanasi/video-converter/compare/v2.3.3...v2.3.4) (2025-12-17)

### Bug Fixes

* **ci:** add setup-qemu-action for arm64 builds ([86ee410](https://github.com/gatanasi/video-converter/commit/86ee410b8b48f16bffba1f9859f9482141810255))
* **docker:** enable community repo for alpine 3.23 support ([38addf6](https://github.com/gatanasi/video-converter/commit/38addf672c1cbd874bf8c31bef77df3abdf6af1c))

## [2.3.3](https://github.com/gatanasi/video-converter/compare/v2.3.2...v2.3.3) (2025-11-16)

### Bug Fixes

* **Dockerfile:** correct pnpm filter syntax for frontend dependencies ([3a7c033](https://github.com/gatanasi/video-converter/commit/3a7c03375a724f66d4dbeebcd5cbfe1629f6bf4c))

## [2.3.0](https://github.com/gatanasi/video-converter/compare/v2.2.0...v2.3.0) (2025-10-12)

### Bug Fixes

* **app:** add cleanup on window unload to prevent memory leaks ([83ecfc3](https://github.com/gatanasi/video-converter/commit/83ecfc36a7a69422378f0179d79f6f3c2712de9c))
* **fileList:** remove redundant comment for clearing container ([a5f8807](https://github.com/gatanasi/video-converter/commit/a5f8807a8f7c0d824628844e42b5f14c32f9be16))
* **styles:** clean up media queries and improve layout for responsiveness ([1b2e6ff](https://github.com/gatanasi/video-converter/commit/1b2e6ffeaf242511ffbb3525ba56f9e61a54bb57))
* **styles:** enhance table layout and responsiveness for video and file tables ([692670a](https://github.com/gatanasi/video-converter/commit/692670af1b470399413adbf85c28749792a6beb4))
* **styles:** enhance video and file list container styles for better layout and responsiveness ([625aa8d](https://github.com/gatanasi/video-converter/commit/625aa8db2608f7c8d70675ef235c2c78b0b6ff65))
* **styles:** remove redundant overflow properties and clean up form options styles ([cd75e43](https://github.com/gatanasi/video-converter/commit/cd75e4322b6825754231dd0e94f59d33f68b893e))
* **styles:** remove unused .hidden class to clean up CSS ([50f8eb3](https://github.com/gatanasi/video-converter/commit/50f8eb302dcbe4f3673e1656eb730127038672c7))
* **styles:** update primary color variables and enhance button styles for better theming ([a647714](https://github.com/gatanasi/video-converter/commit/a647714adfd7e2b18decb5e47cd66cbb51716864))
* **theme:** implement AbortController for theme management and cleanup on destroy ([3c73395](https://github.com/gatanasi/video-converter/commit/3c73395742b44567b5a62d5bd92b3c44d4f16243))
* **theme:** update theme handling to listen for system theme changes and apply accordingly ([fd99387](https://github.com/gatanasi/video-converter/commit/fd99387e9383dc590d0c5d5647002a7771cef593))
* **theme:** update theme toggle button aria-label for clarity ([00969a2](https://github.com/gatanasi/video-converter/commit/00969a241d9a9d59151e4cd0bebf67345d1bc6f5))
* **videoList:** update wrapper class name to maintain layout integrity ([755f190](https://github.com/gatanasi/video-converter/commit/755f190c54d28d7ef9db1c46869b0f60f48dc4fc))

### Features

* **theme:** refactor theme storage key and enhance theme initialization logic ([b0b409a](https://github.com/gatanasi/video-converter/commit/b0b409aa92e72009d8a2c70452bbca7704f1345f))
* **ui:** New look & feel ([2111d02](https://github.com/gatanasi/video-converter/commit/2111d02ab5a356a6d2ad92681c0bb11a8ea634a1))
* **ui:** New look & feel ([#91](https://github.com/gatanasi/video-converter/issues/91)) ([77c8c76](https://github.com/gatanasi/video-converter/commit/77c8c7672925fda2cee59ca91ad0571344e7cf36))

## [2.2.0](https://github.com/gatanasi/video-converter/compare/v2.1.2...v2.2.0) (2025-10-12)

### Bug Fixes

* adjust filename sanitization to handle cases where extension exceeds max length ([eac3139](https://github.com/gatanasi/video-converter/commit/eac3139d7d2036d38f316c6c46745b5f9d370db3))
* **sse:** add connection confirmation event to SSE stream handler ([c652a28](https://github.com/gatanasi/video-converter/commit/c652a288b62c275896c05dece0b123a6a4146ae8))
* **tests:** address critical timeout and health check issues ([d6fd658](https://github.com/gatanasi/video-converter/commit/d6fd6586b5c172cf91615953c987a8b26081772f))

### Features

* **tests:** add smoke tests for Video Converter application ([f817de4](https://github.com/gatanasi/video-converter/commit/f817de4db50b3092808c1ebcc7942fe71b8c6910))
* **tests:** add smoke tests for Video Converter application ([#90](https://github.com/gatanasi/video-converter/issues/90)) ([7ab3b4a](https://github.com/gatanasi/video-converter/commit/7ab3b4a853abbe93591aea467c7372131ef3dff8))

## [2.1.2](https://github.com/gatanasi/video-converter/compare/v2.1.1...v2.1.2) (2025-10-11)

### Bug Fixes

* **docker:** add SYS_NICE capability to video-converter service in compose.yaml ([0693f6b](https://github.com/gatanasi/video-converter/commit/0693f6b27ae6410a901e45a5030d5c7899587672))
* **docs:** update allowed origins in .env.example and README for local development ([2b729f2](https://github.com/gatanasi/video-converter/commit/2b729f2475e9a087fc034a4bf3a7a2673d0993b5))
* **docs:** update environment variable loading instructions and improve Docker setup documentation ([ae01c04](https://github.com/gatanasi/video-converter/commit/ae01c048d3636d809798be8232cd31ff754f6a3b))

## [2.1.1](https://github.com/gatanasi/video-converter/compare/v2.1.0...v2.1.1) (2025-10-11)

### Bug Fixes

* **docker:** replace wget with curl in healthcheck and Dockerfile ([7a2fcf5](https://github.com/gatanasi/video-converter/commit/7a2fcf58f85de3bbfaca673fe2f458711f6ab877))

## [2.1.0](https://github.com/gatanasi/video-converter/compare/v2.0.1...v2.1.0) (2025-10-11)

### Bug Fixes

* **docker:** enhance Dockerfile and compose.yaml ([#86](https://github.com/gatanasi/video-converter/issues/86)) ([1c31776](https://github.com/gatanasi/video-converter/commit/1c3177697037d9e6af1a7c6c05c1ab1c16909e64))
* **docker:** enhance Dockerfile and compose.yaml for improved caching and security ([6b5356e](https://github.com/gatanasi/video-converter/commit/6b5356ea138ac1c9d8098f0955ebbc5b3abd5ed8))
* **docker:** enhance entrypoint script for directory validation and ownership management ([644dfa3](https://github.com/gatanasi/video-converter/commit/644dfa3f0f98014b63743d5d5c83d582fa1cfe46))
* **docker:** update PNPM version and improve Dockerfile and compose.yaml structure ([bc1a73f](https://github.com/gatanasi/video-converter/commit/bc1a73f6a34f2b85efad4d2f2ebdde5c081751ce))

### Features

* **docker:** add entrypoint script and update Dockerfile for improved user permissions ([1ca807a](https://github.com/gatanasi/video-converter/commit/1ca807ab1fd382b58d9d0529f8c4a1559f836379))

## [2.0.0](https://github.com/gatanasi/video-converter/compare/v1.4.0...v2.0.0) (2025-10-10)

### Bug Fixes

* **ci:** correct go.sum path for cache key ([054521f](https://github.com/gatanasi/video-converter/commit/054521fb924fb1f821a9014fcff440b744f5d35a))
* **ci:** remove invalid working-directory from setup-go action ([1c9d392](https://github.com/gatanasi/video-converter/commit/1c9d39200e837f5876bd647349781c9a14a7c8c7))
* **ci:** resolve workflow warnings ([3b34a63](https://github.com/gatanasi/video-converter/commit/3b34a63129bf3562d5d863e65c5bae4dd5ab57b8))
* **ci:** specify working directory for Go setup step ([f5a6804](https://github.com/gatanasi/video-converter/commit/f5a680426e76b1f65dba599cd93a91d45f16f3b1))
* **ci:** use built-in Go cache from setup-go action ([b5fccb0](https://github.com/gatanasi/video-converter/commit/b5fccb0e4e32a87bd1d7b6def2012b2a2aa5ed4a))
* disable write timeout for SSE stream endpoint ([802a4dc](https://github.com/gatanasi/video-converter/commit/802a4dcd2e854516afc10e30e97747ae9301c193))
* handle error when setting write deadline for SSE stream ([eeeb9f9](https://github.com/gatanasi/video-converter/commit/eeeb9f9b2f595810ddabaff255c0f73f1496d626))
* update conversion quality option description from 'slow' to 'medium' ([de11837](https://github.com/gatanasi/video-converter/commit/de11837be8c61c521c7a7ecfb4abf317b7388300))
* update default go_lint_version to 'latest' ([3d3a361](https://github.com/gatanasi/video-converter/commit/3d3a361e1ed3c009ccc5a40f45bd6531769d72e2))
* update default go_lint_version to v2.2.0 ([d252a2c](https://github.com/gatanasi/video-converter/commit/d252a2c3f6293ba327793168691cc0badd495e15))
* update npm configuration to use security minimum release age ([9d03891](https://github.com/gatanasi/video-converter/commit/9d03891e3d968492e1b02b74a44ad3310afdd2b5))

### Features

* containerize application with Docker and migrate to GHCR deployment ([092ec88](https://github.com/gatanasi/video-converter/commit/092ec88c3aff1235c583ac354311a49b458c39be))

### BREAKING CHANGES

* Deployment method changed from binary artifacts to Docker images. Previous releases with backend binary and frontend zip are no longer produced. Use Docker images from ghcr.io/gatanasi/video-converter instead.

## [1.4.0](https://github.com/gatanasi/video-converter/compare/v1.3.1...v1.4.0) (2025-09-28)

### Features

* add configuration manager for API base URL retrieval ([99f8e8c](https://github.com/gatanasi/video-converter/commit/99f8e8c455283b4cfa00aea2cb17e10190b05ea8))
* implement Server-Sent Events ([d0d339d](https://github.com/gatanasi/video-converter/commit/d0d339d0cdc587565a9df351c6745e412090e169))

## [1.3.0](https://github.com/gatanasi/video-converter/compare/v1.2.4...v1.3.0) (2025-09-28)

### Features

* add video quality presets ([e8290ad](https://github.com/gatanasi/video-converter/commit/e8290ad4c97fec581239eb3dc9ff55ec6006c7bd))

## [1.2.1](https://github.com/gatanasi/video-converter/compare/v1.2.0...v1.2.1) (2025-05-04)

### Bug Fixes

* remove redundant argument from exiftool command in video conversion ([30ac0e3](https://github.com/gatanasi/video-converter/commit/30ac0e39369965a94e652195f4b284c3a04b4c2f))

## [1.2.0](https://github.com/gatanasi/video-converter/compare/v1.1.4...v1.2.0) (2025-05-03)

### Bug Fixes

* use UUID for fallback sanitized filename in UploadConvertHandler ([61e5997](https://github.com/gatanasi/video-converter/commit/61e59974473654469bb4d3cfbced39168658102d))
* use UUID for unique conversion IDs ([1c86706](https://github.com/gatanasi/video-converter/commit/1c86706fcb8662fcbb7a5937e08cf986394f51c6))
* use UUID for unique conversion IDs ([#41](https://github.com/gatanasi/video-converter/issues/41)) ([3d22f34](https://github.com/gatanasi/video-converter/commit/3d22f34689cf8fd5914c3c696dac964a40637e15))

### Features

* add upload progress bar ([2c392d5](https://github.com/gatanasi/video-converter/commit/2c392d5440edc0bda533842b5bf6767e6d7de6ad))
* Add upload progress bar ([#42](https://github.com/gatanasi/video-converter/issues/42)) ([e464b8f](https://github.com/gatanasi/video-converter/commit/e464b8f95b741db12d48eb97932b00c15d9aa53b))

## [1.1.3](https://github.com/gatanasi/video-converter/compare/v1.1.2...v1.1.3) (2025-04-21)

### Bug Fixes

* Add app_version input to build jobs and update release workflow ([cfd20de](https://github.com/gatanasi/video-converter/commit/cfd20de3c95e9eaeb5dc2f40e97afc37a79fa7c8))

## [1.1.2](https://github.com/gatanasi/video-converter/compare/v1.1.1...v1.1.2) (2025-04-21)

### Bug Fixes

* Add upload artifacts option to build jobs and update workflow names ([e8a111f](https://github.com/gatanasi/video-converter/commit/e8a111f36e02d98c117ba9eff155c20f933fc1ae))

## [1.1.1](https://github.com/gatanasi/video-converter/compare/v1.1.0...v1.1.1) (2025-04-21)

### Bug Fixes

* Correct output path for backend build artifact ([671ba91](https://github.com/gatanasi/video-converter/commit/671ba91ab0d6492eb8d38451454246275bb7c162))
* Correct path for backend build artifact upload ([d10542c](https://github.com/gatanasi/video-converter/commit/d10542c655df61a0c3743173399d48cb1d94a7a8))
* Correct path for backend build artifact upload ([03dfad2](https://github.com/gatanasi/video-converter/commit/03dfad2cd91c7d5df0065e97ff403a99d101e8ea))

## [1.1.0](https://github.com/gatanasi/video-converter/compare/v1.0.0...v1.1.0) (2025-04-21)

### Bug Fixes

* Enhance path validation and error handling in video conversion ([#21](https://github.com/gatanasi/video-converter/issues/21)) ([6b9d9b1](https://github.com/gatanasi/video-converter/commit/6b9d9b1453b70805ec9e81d7962ec45e652e696b))
* Enhance path validation and error handling in video conversion handlers ([a4ecefb](https://github.com/gatanasi/video-converter/commit/a4ecefb87ed806de56d7bba1fd55739cc817261c))

### Features

* Implement path validation for file operations to enhance security ([de9ecab](https://github.com/gatanasi/video-converter/commit/de9ecab941a83437772a6dec73b004bb72db054a))
* Implement safe file removal with security validations in handlers ([8055443](https://github.com/gatanasi/video-converter/commit/8055443e97f3a4cf3786edd95a8af3f8fa1c5b89))
* Refactor file validation logic for improved security and error handling ([ac0ee18](https://github.com/gatanasi/video-converter/commit/ac0ee181f69b7b5003fde6c76eebd613905285f6))
