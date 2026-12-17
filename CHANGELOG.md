# Changelog

## [0.2.0](https://github.com/eetr-ai/home-lab/compare/lab-v0.1.0...lab-v0.2.0) (2026-12-17)


### Features

* **admin:** keep the session renewed and end shells when their tab closes ([#175](https://github.com/eetr-ai/home-lab/issues/175)) ([db1fda0](https://github.com/eetr-ai/home-lab/commit/db1fda069eddfcf097f4c22bcc9cdb82924090c8))


### Bug Fixes

* **admin:** pull the agent's octo runtime from Artifact Registry in Cloud Build ([#170](https://github.com/eetr-ai/home-lab/issues/170)) ([7022158](https://github.com/eetr-ai/home-lab/commit/702215810b4800eb8d78252824a9eeaf54a1a1f8))

## 0.1.0 (2026-12-10)


### ⚠ BREAKING CHANGES

* **networking:** an existing cluster must cut over with the migration runbook; the CNI cannot be swapped in place.

### Features

* **ansible:** upgrade Kubernetes to v1.37.4 and show versions on the dashboard ([#163](https://github.com/eetr-ai/home-lab/issues/163)) ([eb3f071](https://github.com/eetr-ai/home-lab/commit/eb3f0716d6f2157c331fd40d39f35a85cd51a2ae))
* **networking:** replace Cilium with Calico ([#162](https://github.com/eetr-ai/home-lab/issues/162)) ([e920b2c](https://github.com/eetr-ai/home-lab/commit/e920b2c00619692409d7a41c406be9b8123e8ae3))


### Bug Fixes

* **ansible:** always finish an upgraded node, and only uncordon what the upgrade cordoned ([#169](https://github.com/eetr-ai/home-lab/issues/169)) ([3d40b98](https://github.com/eetr-ai/home-lab/commit/3d40b98e6eedf5cc2a4f6aeb8360f2450cc8e3d8))
* **helm:** keep the cloudflared replicas on separate nodes ([#164](https://github.com/eetr-ai/home-lab/issues/164)) ([816a7fa](https://github.com/eetr-ai/home-lab/commit/816a7fab24e9358b86d10f0f6f2c18ead37f90f6))
