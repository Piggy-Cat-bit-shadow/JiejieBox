# 2027-01-01 上游祖先与台账覆盖

本轮以台账登记覆盖作为推进 Git 共同祖先的依据。源码行为是否吸收、是否已经通过验证，继续使用各条目原有的内容处置状态。未找到原台账对应项的上游提交已登记为 `PENDING_TRIAGE`；不得将新登记解释为已实现或已验收。

## 冻结比较点

截至本轮比较，26 个仓库共有 656 个尚未成为各自正式分支祖先的上游提交，其中 354 个已有台账对应项，302 个是本轮新增登记项。覆盖全集包含所有 Git 可达提交，包括上游合并提交（如有）。

完整的逐 SHA 清单见 [upstream-ancestry-register-2027-01-01.tsv](upstream-ancestry-register-2027-01-01.tsv)。`content_disposition` 保留旧台账的原始决定，`match` 记录精确 SHA、稳定 patch-id、历史处置台账 SHA 或新登记。原条目的证据、限制与下一步仍由 [v0.1.71 台账](../../KNOWLEDGE/reports/0.1.71-upstream-fusion/registers/upstream-events.tsv) 的 `event_id` 定位。

| 仓库 | 正式分支 | 上游分支 | 正式分支冻结 SHA | 上游冻结 SHA | Behind | 已有台账 | 新登记 |
| --- | --- | --- | --- | --- | ---: | ---: | ---: |
| JiejieBox | `testing` | `SagerNet/sing-box:testing` | `62bd712ebc373b572f187d559f44e761e405b39b` | `6ce13cc0689d78a035b90d350103a7a5ac3f592c` | 227 | 135 | 92 |
| sing | `dev` | `SagerNet/sing:dev` | `e51548d08f7a6a46267974ea2eb8e3b573c1071f` | `6616830d5bce600239ac362684bc73537bb02d02` | 29 | 3 | 26 |
| sing-tun | `dev` | `SagerNet/sing-tun:dev` | `ee382fbcf9bcd088cef9024dc104479a2489d37d` | `d68d7f3ac45dee9d7ba2994f570057e6493918a7` | 113 | 101 | 12 |
| sing-quic | `main` | `SagerNet/sing-quic:main` | `60f87a76104bd0bd8ba8ed54740271389d5f772c` | `f9ebbd469c9af0cdd6ddd544cb7c1ee9e8583bff` | 7 | 5 | 2 |
| quic-go | `sagernet` | `SagerNet/quic-go:dev` | `d709a498751f00185c9fc458e48c4ec860d8ac96` | `80da2e178c54bc3ec65196f008ad7c0536605d98` | 1 | 1 | 0 |
| utls | `main` | `MetaCubeX/utls:v1.9.0-mod-meta` | `c6684e0308830430cd99941659eb6a10744997f9` | `89a07ad380e263f7c3b406a3f7beb2a70dea263c` | 0 | 0 | 0 |
| wireguard-go | `awg3-inject` | `SagerNet/wireguard-go:main` | `20c14314dacf4074a9a7910b9b7e7db28f06169e` | `fe59096fca7cf8f4926e5fe5719258ff675015bb` | 1 | 0 | 1 |
| cronet-go | `main` | `SagerNet/cronet-go:main` | `3fc684b5354b7d4838eed11e056467ad31060864` | `c5c3f24f3da995d6f61816de346988056ae41cf8` | 2 | 2 | 0 |
| sing-anytls | `main` | `SagerNet/sing-anytls:main` | `73917437d02be0dd43f43212400bdbddea0587a5` | `3d7db6ab4eb153b7597f8c24782ea673b9b422d7` | 0 | 0 | 0 |
| mieru | `main` | `enfein/mieru:main` | `834596bf16f76534a5239c8550f8b880fcbea3c7` | `36efbffcbc247d61136a4073d171fe0d02cb0bd0` | 12 | 1 | 11 |
| sing-usbip | `maintenance` | `SagerNet/sing-usbip:main` | `45cf17b55ae536bd46398f9679ce0d47c25293a7` | `15aa21b7d7387aa022bf64b32e14637fee2f977d` | 4 | 4 | 0 |
| sing-vmess | `dev` | `SagerNet/sing-vmess:dev` | `6a8cac5c40b9decfe60b757610168d6fc4863940` | `cfd88b812f47f27d6ddce378442e3066ea4573db` | 6 | 6 | 0 |
| sing-shadowsocks | `dev` | `SagerNet/sing-shadowsocks:dev` | `ad597980a2ee0035fc8724a0216dd0c10f1a9c64` | `fe6915e413ab58d1991b10953bbc0a32d9dec9b8` | 2 | 1 | 1 |
| sing-shadowsocks2 | `dev` | `SagerNet/sing-shadowsocks2:dev` | `526e5ea332fadf5477a7e5369bf559c28771f4df` | `b7c6f2b799f399edb144a19af0978f755d3e062c` | 25 | 24 | 1 |
| sing-mux | `maintenance` | `SagerNet/sing-mux:main` | `f1652b9a6e77b5b3a060fc8eb4f003f9ed074e36` | `5a3948a84c7e8a111aeeab4b79030371bb0e0552` | 3 | 2 | 1 |
| sing-ikev2 | `maintenance` | `SagerNet/sing-ikev2:main` | `5bd8e02afba12332eb9b8ddc8e5f27bc4f6a72ad` | `f5e460948da943a2c268a4850e20a3e7004a4e86` | 5 | 0 | 5 |
| tailscale | `dev` | `SagerNet/tailscale:dev` | `8b84cd1404c8b38013df094a0a95f3193b6d3061` | `ebd0640814fe40c40787e784454da0a53fbacd45` | 0 | 0 | 0 |
| sing-openconnect | `maintenance` | `SagerNet/sing-openconnect:main` | `e9d7982ee7abdc8a0e7fa0d113acf7ce4c377bf3` | `89c742e0821531676bad77d32587031b117f4351` | 1 | 1 | 0 |
| sing-cloudflared | `maintenance` | `SagerNet/sing-cloudflared:main` | `5e5d4e97223eab0234c35b68481130bd03232380` | `51adfce56aec814428497fa9da62d1e227401434` | 2 | 1 | 1 |
| net | `maintenance` | `golang/net:master` | `b6668d91e6c35e7fdd61c6b34e7dd50fe597771d` | `7da33bd95475ae6783a81c3e37e5f08ec81efd6f` | 9 | 0 | 9 |
| sing-box-for-android | `main` | `SagerNet/sing-box-for-android:dev` | `2606f3de3049c3754c4b70fe01f401f2489fb079` | `176cc080b440283b41133efaecd086ff4e3f34c3` | 42 | 28 | 14 |
| sing-box-for-apple | `main` | `SagerNet/sing-box-for-apple:dev` | `4b5800e697e5533d1a89268632174f0a9667e3da` | `0adba2bc06378d3ce4a056949c70923cfb3d7125` | 51 | 30 | 21 |
| sing-box-for-desktop | `main` | `SagerNet/sing-box-for-desktop:main` | `642111f7222a120150d42c51417661c2f4927ff8` | `d58265065e0035424019b0ce8cfef2962b5f7530` | 12 | 8 | 4 |
| sing-box-dashboard | `main` | `SagerNet/sing-box-dashboard:main` | `a342eae3f28571ff39c9397724b21e55114fcaa9` | `6ff810e90e5fba3a23aafa0d6773604edd9f1ab7` | 3 | 1 | 2 |
| sing-box-for-windows | `dev` | `SagerNet/sing-box-for-windows:dev` | `2c6ff463db99d13a5e0b35200a50166ebeb53786` | `bae63cbe335095fefdf79a4da96aa3389f5b09d4` | 3 | 0 | 3 |
| naiveproxy | `cronet-go-dev-v154-patch5` | `SagerNet/naiveproxy:cronet-go` | `fd822b95363c084a17e3911b895faf2a9e4792eb` | `2be061b6c2e9b316f75ec1e329e345406cd4c62d` | 96 | 0 | 96 |

## 后续处置

- 祖先合并采用双父提交。第一父为各仓正式分支的冻结 SHA（内核先加入本台账及本轮合并守卫配置），第二父为上游冻结 SHA。合并树与第一父树相同。每条上游代码差异的处置继续查本轮逐 SHA 台账。
- `sing-shadowsocks2`、`sing-ikev2`、`naiveproxy` 的当前上游和 fork 没有共同祖先，需显式连接历史。`wireguard-go` 是独立仓库，按 SagerNet 的 main 维护手工比较。
- `cronet-go` 的源码正式线与生成线独立。这里只推进正式源码线 `main` 的祖先，生成包与 native 版本仍由现有源码锁固定。
- 未来的上游任务从本轮新登记项和旧台账未完成项继续，结合新出现的 `git rev-list <fork>..<upstream>` 追加登记。祖先合并使已登记的历史不再重复出现于 Behind。
- 已发布版本的 tag、release/source-lock.json、Go module pin、客户端 gitlink 均沿用正式版本的原有对象。

## 依赖仓正式分支发布回读

截至 2027-01-01，本批 22 个依赖仓完成双父 fast-forward 发布，3 个原本为 Behind 0。GitHub fork compare 已核实 24 个依赖仓的 Behind 为 0；独立仓 wireguard-go 通过 Git 对象及远端 ref 核实为 0。

| 仓库 | 正式分支回读 SHA | 原 Behind | 回读 Behind |
| --- | --- | ---: | ---: |
| sing | `bc722c86c577824b8f245fbdd263b08cc87e057b` | 29 | 0 |
| sing-tun | `66a2c2e89e1cc8f50f42b3f37ce4dd33a07bfe13` | 113 | 0 |
| sing-quic | `7710628833d8406fb780337c06e9f7de4b2dbb93` | 7 | 0 |
| quic-go | `f43f84e3b23a12a93557474f3678042c4446e7d2` | 1 | 0 |
| utls | `c6684e0308830430cd99941659eb6a10744997f9` | 0 | 0 |
| wireguard-go | `f6c3e92db8421ed8e379897a06f1bb2106acdb83` | 1 | 0 |
| cronet-go | `d1bed667d6a85e79ed3d20617f1c122baf508792` | 2 | 0 |
| sing-anytls | `73917437d02be0dd43f43212400bdbddea0587a5` | 0 | 0 |
| mieru | `b25df0e7f31c99ef9f0303ae7c7fdfa86b5df40e` | 12 | 0 |
| sing-usbip | `37ba7c77223eaaa9e357d6b743f9a79d6061d8e5` | 4 | 0 |
| sing-vmess | `42cb6d8d963dbd6b355292305680b323c6aca1fc` | 6 | 0 |
| sing-shadowsocks | `fc8d68ac3bc69b4e2aa3ff9f38369978c22dbb62` | 2 | 0 |
| sing-shadowsocks2 | `f0337cbe94b8e7f144ac1355017af4691bf4353e` | 25 | 0 |
| sing-mux | `01f891468eacb63b34fd15d1ac37841880ac6e88` | 3 | 0 |
| sing-ikev2 | `f37f9a209d02a0d17ec9594460e48f65ab1048d6` | 5 | 0 |
| tailscale | `8b84cd1404c8b38013df094a0a95f3193b6d3061` | 0 | 0 |
| sing-openconnect | `77a4071467b2ac8776abb0674d035720d09a4bbe` | 1 | 0 |
| sing-cloudflared | `d602e64b3923997f395d7f99f9a76ff1025012bf` | 2 | 0 |
| net | `75397cf674847d589bf45ae332c15ffc5d3e509f` | 9 | 0 |
| sing-box-for-android | `867103ce1476d90949c6d67d4ccf0f32185aa616` | 42 | 0 |
| sing-box-for-apple | `77cbac671fef5823c7aa28d8a926d02b03d5be23` | 51 | 0 |
| sing-box-for-desktop | `7db3df3d8eb6942522dcf24ca53473f17bc2fabc` | 12 | 0 |
| sing-box-dashboard | `106329ea76c006028fddebda9b3ea676097601d1` | 3 | 0 |
| sing-box-for-windows | `206c26d4fdd1d8c6f2b0ec76052e1f929439548a` | 3 | 0 |
| naiveproxy | `0e33545603c8c3b9d8e2cc8a4d25b971e3252660` | 96 | 0 |

Cronet 源码主线的 `dfe0c787de62` 已登记，现有消费 go pin 已包含修复，但当时的 main 仍缺 `paddingRemaining` 条件，保留为待处理的源码差异。

## 内核发布回读

- 内核原正式分支 `62bd712ebc373b572f187d559f44e761e405b39b` 的 Behind 为 227。正式祖先合并 `36bf94e1e8dce3c8d9487952b45e0cca03dfff69` 的第二父为 `6ce13cc0689d78a035b90d350103a7a5ac3f592c`，合并树与第一父 `abfc2fecee51289cbf5d5a0ae185261f76ac8f5a` 完全相同。
- 严格本地 `upstream-merge-guard.py --premerge` 结果 PASS，台账精确覆盖 227 条，祖先关系验证与 Behind 0 通过。GitHub compare 回读 Behind 0，原有内容完成状态继续按第一个表对应的逐条台账维护。
- 仓库共计 26 个，25 个 GitHub Fork 的正式分支全部通过 GitHub compare 验证 Behind 0，独立仓 `wireguard-go` 经 Git 对象及远端 ref 验证同样为 0。所有合并均为 fast-forward 发布，产品源码、Go pin、原生库和客户端 gitlink 保持原发布对象。
- 本轮最终内核祖先合并使用 `[skip ci]`，本地严格守卫已完成。先前台账提交与 Cronet 祖先提交触发的仍在运行的 Verify/Build 已取消；不对发布、设备及运行时验收作新结论。
