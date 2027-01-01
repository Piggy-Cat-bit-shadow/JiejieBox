# 主仓与关联仓库

2027-01-01 的正式分支祖先覆盖参见 [上游祖先与台账覆盖](docs/fork/upstream-ancestry-2027-01-01.md)。下方仍为此前的消费 pin 快照。

2026-12-16 核对。主仓取 `testing`，其余取[源码锁](release/source-lock.json)中的实际消费版本，Dashboard 随 Desktop 固定。上游取当日各仓默认分支。领先 / 落后分别是两侧独有的可达提交数，包含历史合并，不衡量功能差距。

| 仓库 | 比较点 | 对应上游与分支 | 上游提交 | 领先 / 落后 |
| --- | --- | --- | --- | ---: |
| JiejieBox | [50a00344d1ee](https://github.com/Piggy-Cat-bit-shadow/JiejieBox/commit/50a00344d1ee675e13e72bf179da85de2c5a58e7) | [SagerNet/sing-box](https://github.com/SagerNet/sing-box) `testing` | [a5eca4d79c13](https://github.com/SagerNet/sing-box/commit/a5eca4d79c13d8e1e52a38f26a6e758064739354) | 6437 / 134 |
| sing | [ba6f3196f2f8](https://github.com/Piggy-Cat-bit-shadow/sing/commit/ba6f3196f2f8) | [SagerNet/sing](https://github.com/SagerNet/sing) `dev` | [5380e42d66c5](https://github.com/SagerNet/sing/commit/5380e42d66c55d154c2cf269a68ae8f6c4b62433) | 174 / 20 |
| sing-tun | [1b52be1b22cc](https://github.com/Piggy-Cat-bit-shadow/sing-tun/commit/a5acba8dbb23) | [SagerNet/sing-tun](https://github.com/SagerNet/sing-tun) `dev` | [9b1f375535b1](https://github.com/SagerNet/sing-tun/commit/9b1f375535b15a1bd2923d008a2e48a7c3084e36) | 700 / 81 |
| sing-quic | [fc25c33986b6](https://github.com/Piggy-Cat-bit-shadow/sing-quic/commit/fc25c33986b6) | [SagerNet/sing-quic](https://github.com/SagerNet/sing-quic) `main` | [a512d1004402](https://github.com/SagerNet/sing-quic/commit/a512d1004402f29e00a07249077335253adf1445) | 32 / 0 |
| quic-go | [5dcec28705e3](https://github.com/Piggy-Cat-bit-shadow/quic-go/commit/5dcec28705e3) | [SagerNet/quic-go](https://github.com/SagerNet/quic-go) `dev` | [65dfae751cb1](https://github.com/SagerNet/quic-go/commit/65dfae751cb1479acf32bfdcb1d87af4bdf0a398) | 90 / 0 |
| utls | [66ffa90de8c2](https://github.com/Piggy-Cat-bit-shadow/utls/commit/66ffa90de8c2) | [MetaCubeX/utls](https://github.com/MetaCubeX/utls) `v1.9.0-mod-meta` | [89a07ad380e2](https://github.com/MetaCubeX/utls/commit/89a07ad380e263f7c3b406a3f7beb2a70dea263c) | 79 / 0 |
| wireguard-go | [6d7af26281a1](https://github.com/Piggy-Cat-bit-shadow/wireguard-go/commit/6d7af26281a1) | [SagerNet/wireguard-go](https://github.com/SagerNet/wireguard-go) `main` | [e688beddfd07](https://github.com/SagerNet/wireguard-go/commit/e688beddfd07bc57fbe99cc814432efa644e9edf) | 78 / 1 |
| sing-anytls | [63e840ef247f](https://github.com/Piggy-Cat-bit-shadow/sing-anytls/commit/63e840ef247f) | [SagerNet/sing-anytls](https://github.com/SagerNet/sing-anytls) `main` | [3d7db6ab4eb1](https://github.com/SagerNet/sing-anytls/commit/3d7db6ab4eb153b7597f8c24782ea673b9b422d7) | 16 / 0 |
| mieru | [5f60842f44d4](https://github.com/Piggy-Cat-bit-shadow/mieru/commit/5f60842f44d4) | [enfein/mieru](https://github.com/enfein/mieru) `main` | [adc9a97a6133](https://github.com/enfein/mieru/commit/adc9a97a613353578f06784b2cd61f3816e4cc69) | 30 / 1 |
| cronet-go | [4d7e0c54](https://github.com/Piggy-Cat-bit-shadow/cronet-go/commit/4d7e0c54) | [SagerNet/cronet-go](https://github.com/SagerNet/cronet-go) `main` | [653bbe75c44b](https://github.com/SagerNet/cronet-go/commit/653bbe75c44b1d74102a2e11803f53530703871e) | 40 / 7 |
| sing-box-for-android | [5f5ffb31572e](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-android/commit/5f5ffb31572ee079e42468eb381487b559275f76) | [SagerNet/sing-box-for-android](https://github.com/SagerNet/sing-box-for-android) `dev` | [c97956fba726](https://github.com/SagerNet/sing-box-for-android/commit/c97956fba726db7b10e87110fb8f81f5134a2627) | 99 / 0 |
| sing-box-for-apple | [a81301467058](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-apple/commit/a81301467058ff33317c03090b39a3467e5e3bed) | [SagerNet/sing-box-for-apple](https://github.com/SagerNet/sing-box-for-apple) `dev` | [142bbdc7605d](https://github.com/SagerNet/sing-box-for-apple/commit/142bbdc7605d6b7aa438eff3316232b4dd1b768f) | 342 / 0 |
| sing-box-for-desktop | [27b10746eced](https://github.com/Piggy-Cat-bit-shadow/sing-box-for-desktop/commit/27b10746eced24458814d0bd39434f1c449a8d17) | [SagerNet/sing-box-for-desktop](https://github.com/SagerNet/sing-box-for-desktop) `main` | [35d68a68845e](https://github.com/SagerNet/sing-box-for-desktop/commit/35d68a68845ee2a29a8d96713fa90ffd326a7538) | 59 / 2 |
| sing-box-dashboard | [455285d09f7b](https://github.com/Piggy-Cat-bit-shadow/sing-box-dashboard/commit/455285d09f7bd99a9e5ca8b7c1fc983a4b13cfdb) | [SagerNet/sing-box-dashboard](https://github.com/SagerNet/sing-box-dashboard) `main` | [df56a68bc9f1](https://github.com/SagerNet/sing-box-dashboard/commit/df56a68bc9f19fbff02ec6001a69aeac2a750a83) | 21 / 1 |

Cronet 的 `main` 维护源码，`go` 提供生成包。根模块、`all` 与原生库锁定 [956013155a1e](https://github.com/Piggy-Cat-bit-shadow/cronet-go/commit/956013155a1e)，其父提交 [0a08bed931b8](https://github.com/Piggy-Cat-bit-shadow/cronet-go/commit/0a08bed931b8) 标明构建自 `4d7e0c54`，表中比较该源码与上游 `main`。历史日志按实际产物提交计数。

刷新时从当前源码锁重新读取各仓提交，用 `git ls-remote --symref upstream HEAD` 获取上游比较点，再运行 `git rev-list --left-right --count 本地提交...上游提交`。独立分发的 [Satelite](https://github.com/Piggy-Cat-bit-shadow/satelite-one/releases) 按发布记录核对。
