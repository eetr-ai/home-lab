# Changelog

## [1.17.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.16.0...admin-v1.17.0) (2026-12-26)


### Features

* **admin-api:** let agents deploy Helm charts ([#180](https://github.com/eetr-ai/home-lab/issues/180)) ([6abc9b4](https://github.com/eetr-ai/home-lab/commit/6abc9b4fc522775b3b0837e79de9d3cc3713fd14))
* **admin-api:** let agents manage databases, Secrets and namespaces ([#179](https://github.com/eetr-ai/home-lab/issues/179)) ([c506921](https://github.com/eetr-ai/home-lab/commit/c506921f041472d8f126757820e615bb21529892))
* **admin-api:** let agents sign in over MCP and read the lab ([#178](https://github.com/eetr-ai/home-lab/issues/178)) ([d88a2a1](https://github.com/eetr-ai/home-lab/commit/d88a2a16fda1cd5e2429b13f97d588e6e8c6054d))


### Bug Fixes

* **admin:** update Next.js, Go and the panel's dependencies for security fixes ([#177](https://github.com/eetr-ai/home-lab/issues/177)) ([dd50ff1](https://github.com/eetr-ai/home-lab/commit/dd50ff1e18f2ad7ca7280af2836daca9db8cbc3e))

## [1.16.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.15.0...admin-v1.16.0) (2026-12-17)


### Features

* **admin:** keep the session renewed and end shells when their tab closes ([#175](https://github.com/eetr-ai/home-lab/issues/175)) ([db1fda0](https://github.com/eetr-ai/home-lab/commit/db1fda069eddfcf097f4c22bcc9cdb82924090c8))

## [1.15.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.14.1...admin-v1.15.0) (2026-12-10)


### Features

* **admin:** overview cards with versions and Helm, and a docked log panel ([#173](https://github.com/eetr-ai/home-lab/issues/173)) ([ef28fca](https://github.com/eetr-ai/home-lab/commit/ef28fca6292f350e6453519b6d56d193d68f4b5e))

## [1.14.1](https://github.com/eetr-ai/home-lab/compare/admin-v1.14.0...admin-v1.14.1) (2026-12-10)


### Bug Fixes

* **admin:** pull the agent's octo runtime from Artifact Registry in Cloud Build ([#170](https://github.com/eetr-ai/home-lab/issues/170)) ([7022158](https://github.com/eetr-ai/home-lab/commit/702215810b4800eb8d78252824a9eeaf54a1a1f8))

## [1.14.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.13.0...admin-v1.14.0) (2026-12-10)


### Features

* **admin:** show the Cloudflare tunnel's status on the overview ([#166](https://github.com/eetr-ai/home-lab/issues/166)) ([8f30d21](https://github.com/eetr-ai/home-lab/commit/8f30d21ec2862e7a52334f76d239be051c0deae9))
* **ansible:** upgrade Kubernetes to v1.37.4 and show versions on the dashboard ([#163](https://github.com/eetr-ai/home-lab/issues/163)) ([eb3f071](https://github.com/eetr-ai/home-lab/commit/eb3f0716d6f2157c331fd40d39f35a85cd51a2ae))

## [1.13.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.12.0...admin-v1.13.0) (2026-11-19)


### Features

* **admin:** add and remove keys on Kubernetes Secrets ([#148](https://github.com/eetr-ai/home-lab/issues/148)) ([781a420](https://github.com/eetr-ai/home-lab/commit/781a42009d6430162a79c67dec93659c568183e0))
* **admin:** manage PostgreSQL role privileges per database ([#149](https://github.com/eetr-ai/home-lab/issues/149)) ([e16d1ec](https://github.com/eetr-ai/home-lab/commit/e16d1ec457f2715688adcfcdef4ae72fbeb666ab))

## [1.12.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.11.0...admin-v1.12.0) (2026-11-14)


### Features

* **admin:** show a spinner on the sign-in button while redirecting ([#146](https://github.com/eetr-ai/home-lab/issues/146)) ([9d96f19](https://github.com/eetr-ai/home-lab/commit/9d96f19e4338beb4d4f6e53c3df381afbb6f5a20))
* **redis:** manage the shared Redis from the admin panel ([#142](https://github.com/eetr-ai/home-lab/issues/142)) ([43c6473](https://github.com/eetr-ai/home-lab/commit/43c64730783df853e4a06b6bf87f0a3ccc0b6aaf))
* **web:** float the inline delete confirmation over the row ([#144](https://github.com/eetr-ai/home-lab/issues/144)) ([2c44218](https://github.com/eetr-ai/home-lab/commit/2c4421801eb64749fbfc60eca29f31e9c981f692))

## [1.11.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.10.1...admin-v1.11.0) (2026-11-09)


### Features

* **secrets:** enter a Secret value as a file's contents ([#139](https://github.com/eetr-ai/home-lab/issues/139)) ([42b33c7](https://github.com/eetr-ai/home-lab/commit/42b33c7ccf83f49a13639215bee87e1db70f1311))


### Bug Fixes

* **console:** give k9s a context so its header and plugins work ([#128](https://github.com/eetr-ai/home-lab/issues/128)) ([095e29b](https://github.com/eetr-ai/home-lab/commit/095e29b2999bdd51ac4fe67db9e54a6715646d51))

## [1.10.1](https://github.com/eetr-ai/home-lab/compare/admin-v1.10.0...admin-v1.10.1) (2026-10-28)


### Bug Fixes

* **console:** k9s, copy and paste, and typing latency in the terminal ([#126](https://github.com/eetr-ai/home-lab/issues/126)) ([6f246fb](https://github.com/eetr-ai/home-lab/commit/6f246fbc205445b7cde04f319fe759a691bbb9ee))

## [1.10.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.9.0...admin-v1.10.0) (2026-10-26)


### Features

* **admin:** a Backups section to connect Drive and manage schedules ([#118](https://github.com/eetr-ai/home-lab/issues/118)) ([679aeb9](https://github.com/eetr-ai/home-lab/commit/679aeb98ec0f92b2b21a90c9c16ea8c68c2d8285))
* **admin:** connect a Google Drive account for database backups ([#116](https://github.com/eetr-ai/home-lab/issues/116)) ([7d0236c](https://github.com/eetr-ai/home-lab/commit/7d0236cb9e5b22fb1994afd5d1c26aae21b97806))
* **admin:** list CronJobs and Jobs in the Kubernetes section ([#123](https://github.com/eetr-ai/home-lab/issues/123)) ([18c041d](https://github.com/eetr-ai/home-lab/commit/18c041dde6d68c83da415a712795ea7bb3dacf2b))
* **admin:** restore a backup from Drive, into a new database or over the original ([#124](https://github.com/eetr-ai/home-lab/issues/124)) ([ec4db86](https://github.com/eetr-ai/home-lab/commit/ec4db86f2e2d0fe47db65c92fe12b1bbedfc2b35))
* **admin:** schedule database backups into Google Drive ([#117](https://github.com/eetr-ai/home-lab/issues/117)) ([d280302](https://github.com/eetr-ai/home-lab/commit/d2803021dc7d520111e5319e1b381e4f778cd3d6))
* **agent:** teach the assistant about backups, and document restoring ([#119](https://github.com/eetr-ai/home-lab/issues/119)) ([535603a](https://github.com/eetr-ai/home-lab/commit/535603a8b141d8fb11876209f9c1044ec61f0461))
* run the panel on a local k3d cluster with task cluster:deploy ([#120](https://github.com/eetr-ai/home-lab/issues/120)) ([3a4f019](https://github.com/eetr-ai/home-lab/commit/3a4f019b98fdb4ee17437770fe2fbefa4287e2a7))

## [1.9.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.8.0...admin-v1.9.0) (2026-10-24)


### Features

* **admin:** a Console section with multi-session terminals on a cluster-admin pod ([#113](https://github.com/eetr-ai/home-lab/issues/113)) ([9f7fe57](https://github.com/eetr-ai/home-lab/commit/9f7fe57862117a0995d786960a7f43dd62d28c46))
* **admin:** save Helm values with Ctrl/Cmd+S ([#114](https://github.com/eetr-ai/home-lab/issues/114)) ([a3dcd7a](https://github.com/eetr-ai/home-lab/commit/a3dcd7af13ad849fd6bc9b1271ded20f12b1a6a6))

## [1.8.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.7.2...admin-v1.8.0) (2026-10-15)


### Features

* **admin:** header namespace switcher and helm job status button ([#109](https://github.com/eetr-ai/home-lab/issues/109)) ([6458df5](https://github.com/eetr-ai/home-lab/commit/6458df594dc0da5d9fbc0dea121c40c404773d32))

## [1.7.2](https://github.com/eetr-ai/home-lab/compare/admin-v1.7.1...admin-v1.7.2) (2026-09-14)


### Bug Fixes

* **admin:** one namespace scope, cluster-wide listings, and two Helm papercuts ([#98](https://github.com/eetr-ai/home-lab/issues/98)) ([39dfa9b](https://github.com/eetr-ai/home-lab/commit/39dfa9b4cc5911d1ae468dd6df8bcccdff686ac0))

## [1.7.1](https://github.com/eetr-ai/home-lab/compare/admin-v1.7.0...admin-v1.7.1) (2026-09-13)


### Bug Fixes

* ship namespace management on, and say what a refusal refused ([#96](https://github.com/eetr-ai/home-lab/issues/96)) ([9980454](https://github.com/eetr-ai/home-lab/commit/998045441ef5efee421c867514408913043201eb))

## [1.7.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.6.0...admin-v1.7.0) (2026-09-03)


### Features

* **admin:** schema tree and stable table browsing in the SQL console ([#94](https://github.com/eetr-ai/home-lab/issues/94)) ([e87ea72](https://github.com/eetr-ai/home-lab/commit/e87ea728c5eb2a01f2113d943a9f0b6c2c7c9bf7))

## [1.6.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.5.3...admin-v1.6.0) (2026-09-01)


### Features

* **admin:** a Secrets tab, and a password field that generates one ([#82](https://github.com/eetr-ai/home-lab/issues/82)) ([2b5f11d](https://github.com/eetr-ai/home-lab/commit/2b5f11d7cdbbfb640a6ae222393cb0dcd4b318fa))
* **admin:** enrol a namespace as a Helm target without reinstalling the chart ([#79](https://github.com/eetr-ai/home-lab/issues/79)) ([3d38067](https://github.com/eetr-ai/home-lab/commit/3d3806740f6abc485b7078cfe5015ef4233ea882))
* **admin:** install a minted database credential as a Secret ([#78](https://github.com/eetr-ai/home-lab/issues/78)) ([44ff242](https://github.com/eetr-ai/home-lab/commit/44ff242da14fde101644dbafce6211c7960ff3ba))
* **admin:** manage a namespace's Secrets from the panel ([#81](https://github.com/eetr-ai/home-lab/issues/81)) ([84f3405](https://github.com/eetr-ai/home-lab/commit/84f340554fcf6a6ec3bcb9741dbfe9657cfe77d2))

## [1.5.3](https://github.com/eetr-ai/home-lab/compare/admin-v1.5.2...admin-v1.5.3) (2026-08-30)


### Bug Fixes

* **admin-web:** put the pipeline snippet behind a button and fold the log ([#76](https://github.com/eetr-ai/home-lab/issues/76)) ([e27cbe2](https://github.com/eetr-ai/home-lab/commit/e27cbe2596ae7b88089fad8a512f992035be9977))

## [1.5.2](https://github.com/eetr-ai/home-lab/compare/admin-v1.5.1...admin-v1.5.2) (2026-08-30)


### Bug Fixes

* **admin-web:** stop asking for a client id as a resource indicator ([#74](https://github.com/eetr-ai/home-lab/issues/74)) ([ad39e50](https://github.com/eetr-ai/home-lab/commit/ad39e508d55ce3bd565f3719e7c8bd7cc33e6b56))

## [1.5.1](https://github.com/eetr-ai/home-lab/compare/admin-v1.5.0...admin-v1.5.1) (2026-08-30)


### Bug Fixes

* **admin-api:** apply as "helm" so the panel is not a second writer ([#72](https://github.com/eetr-ai/home-lab/issues/72)) ([d7fc8f1](https://github.com/eetr-ai/home-lab/commit/d7fc8f17c6b49c8a35bf71ea7e5184cf64ea9142))

## [1.5.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.4.0...admin-v1.5.0) (2026-08-30)


### Features

* deploy from a pipeline with an eetr-auth API key ([#70](https://github.com/eetr-ai/home-lab/issues/70)) ([d1cbb1b](https://github.com/eetr-ai/home-lab/commit/d1cbb1b45666b944ec7141f145ec3d78bdb40a73))

## [1.4.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.3.0...admin-v1.4.0) (2026-08-30)


### Features

* **admin-api:** add the namespace protection policy ([#65](https://github.com/eetr-ai/home-lab/issues/65)) ([d337e8d](https://github.com/eetr-ai/home-lab/commit/d337e8dfe46f3824c6945c5b4c6ecfa31ce55262))
* **admin-api:** create and delete cluster namespaces ([#43](https://github.com/eetr-ai/home-lab/issues/43)) ([583aa40](https://github.com/eetr-ai/home-lab/commit/583aa4038548a3cac1540d22ee08483a51c4f9f5))
* **admin-api:** declare, version, and roll out Helm deployments ([#54](https://github.com/eetr-ai/home-lab/issues/54)) ([7459d54](https://github.com/eetr-ai/home-lab/commit/7459d549247f69e76a5869a7eb803cf6bbb0b03a))
* **admin-api:** install charts by reference, and take values as YAML ([#53](https://github.com/eetr-ai/home-lab/issues/53)) ([17d1aa4](https://github.com/eetr-ai/home-lab/commit/17d1aa4189b07d912232d5175d7fe7a56e95d9b2))
* **admin-api:** read Helm releases through the Helm SDK ([#45](https://github.com/eetr-ai/home-lab/issues/45)) ([2dbdd1c](https://github.com/eetr-ai/home-lab/commit/2dbdd1c8a359118691a3dd3f90399862a3d6e470))
* **admin-api:** resolve the caller on every request ([#64](https://github.com/eetr-ai/home-lab/issues/64)) ([5fe1a9b](https://github.com/eetr-ai/home-lab/commit/5fe1a9bfacd06266e0ea40c36eb0c51ed0b04eac))
* **admin-web:** edit Helm values and roll them out from the panel ([#55](https://github.com/eetr-ai/home-lab/issues/55)) ([81d6dd8](https://github.com/eetr-ai/home-lab/commit/81d6dd897b1653f982b1286b5a4e21fbd8678173))
* **admin-web:** give the Helm section a dashboard, and somewhere to go back to ([#60](https://github.com/eetr-ai/home-lab/issues/60)) ([470717b](https://github.com/eetr-ai/home-lab/commit/470717b20aae3baab0b9f81002d1ad7e36604e54))
* **admin-web:** manage namespaces from the cluster section ([#44](https://github.com/eetr-ai/home-lab/issues/44)) ([05abb03](https://github.com/eetr-ai/home-lab/commit/05abb031076116fda9285a8ed5adbd972c5f4412))
* **admin:** let the panel deploy its own namespace, and its own release ([#62](https://github.com/eetr-ai/home-lab/issues/62)) ([dd910f3](https://github.com/eetr-ai/home-lab/commit/dd910f33b66d0e918ef64e9f73af975b965cebde))
* **admin:** run Helm operations in a Job, not in the API's own pods ([#68](https://github.com/eetr-ai/home-lab/issues/68)) ([68327ee](https://github.com/eetr-ai/home-lab/commit/68327ee84a2394a3fe7ae5a66704ca942d6caa22))

## [1.3.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.2.0...admin-v1.3.0) (2026-08-28)


### Features

* **admin-agent:** upgrade to octo v0.8.8, and take the memory it now offers ([#35](https://github.com/eetr-ai/home-lab/issues/35)) ([34f575a](https://github.com/eetr-ai/home-lab/commit/34f575afb31e67aa5e275f4f8950b811e7984d76))
* **admin-web:** coordinate the token refresh, and run two replicas ([#38](https://github.com/eetr-ai/home-lab/issues/38)) ([ccf0fe9](https://github.com/eetr-ai/home-lab/commit/ccf0fe96c3699d1ea003b9557c18fa212dbea4d5))
* **charts:** run the API at two, add Redis, and keep what storage is given ([#36](https://github.com/eetr-ai/home-lab/issues/36)) ([0afb4a1](https://github.com/eetr-ai/home-lab/commit/0afb4a11d9dacc19e6df7e0389e970deb36f0371))

## [1.2.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.1.0...admin-v1.2.0) (2026-08-26)


### Features

* **admin-web:** the assistant's drawer, its Markdown, and page scope in the URL ([#32](https://github.com/eetr-ai/home-lab/issues/32)) ([909e6fc](https://github.com/eetr-ai/home-lab/commit/909e6fc0268a4408b24d1f595df686e140d58bf6))
* Sous, an assistant for the admin panel ([#29](https://github.com/eetr-ai/home-lab/issues/29)) ([ce7831c](https://github.com/eetr-ai/home-lab/commit/ce7831c5dd41dc8a627a0781a86816f3b265f933))


### Bug Fixes

* **admin-api:** the query console runs as the panel's own superuser ([#30](https://github.com/eetr-ai/home-lab/issues/30)) ([ad5768c](https://github.com/eetr-ai/home-lab/commit/ad5768c3a39c430d624bc2780f20ae9e150bc7a9))

## [1.1.0](https://github.com/eetr-ai/home-lab/compare/admin-v1.0.0...admin-v1.1.0) (2026-08-26)


### Features

* **admin:** dashboard with cluster metrics, nodes, and storage ([#24](https://github.com/eetr-ai/home-lab/issues/24)) ([a2498cd](https://github.com/eetr-ai/home-lab/commit/a2498cd7de2fabb801549d7582aebb4119774ec1))

## 1.0.0 (2026-08-26)


### Features

* **admin-api:** manage MongoDB databases, collections, and users ([#13](https://github.com/eetr-ai/home-lab/issues/13)) ([81d375c](https://github.com/eetr-ai/home-lab/commit/81d375cbcbc4437036ce5ad25350e569ac6f4eea))
* **admin-api:** manage PostgreSQL databases, roles, and extensions ([#12](https://github.com/eetr-ai/home-lab/issues/12)) ([3d1c2fa](https://github.com/eetr-ai/home-lab/commit/3d1c2fa7474f8860d672184703be79d0672a965b))
* **admin-api:** read the cluster ([#14](https://github.com/eetr-ai/home-lab/issues/14)) ([d640c9f](https://github.com/eetr-ai/home-lab/commit/d640c9ff8fdb3b9ebaf14f63c420a428de7a82a4))
* **admin-api:** serve health, auth, and the OpenAPI description ([#11](https://github.com/eetr-ai/home-lab/issues/11)) ([768cc5e](https://github.com/eetr-ai/home-lab/commit/768cc5ee3754b1f5432512a31d01905c1dcbde17))
* **admin-web:** manage the databases and read the cluster ([#16](https://github.com/eetr-ai/home-lab/issues/16)) ([fc85969](https://github.com/eetr-ai/home-lab/commit/fc85969989b13b34051ed3cd5cdf58e98baa3ceb))
* **admin-web:** sign in against eetr-auth and call the API as the operator ([#15](https://github.com/eetr-ai/home-lab/issues/15)) ([27c2ae1](https://github.com/eetr-ai/home-lab/commit/27c2ae11247c1270e555057527ccef47e9bd36dc))
