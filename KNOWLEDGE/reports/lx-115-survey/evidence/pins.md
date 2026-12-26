# 依赖与构建证据

## JJB 实际消费

以锁中 go_modules 为准，对照根和 test 的 replace。发布锁、开工、R6、M-01 消费分别取 0c4deb5a13、cf47e89a87、4d1fa5123c、e060565b3c（R8 pin）。

|模块|发布 / 开工|R6|M-01 集成|根与 test|
|---|---|---|---|---|
|github.com/sagernet/sing|696f5d21c77e|05b87adf9973|05b87adf9973|一致|
|github.com/sagernet/sing-tun|9b2d94171635|9b2d94171635|026a7fec929e|一致|
|github.com/sagernet/sing-quic|e70ba9003b00|e70ba9003b00|e70ba9003b00|一致|
|github.com/sagernet/quic-go|0614fe229ad0|0614fe229ad0|0614fe229ad0|一致|
|github.com/metacubex/utls|c6684e030883|c6684e030883|c6684e030883|一致|
|github.com/sagernet/wireguard-go|20c14314dacf|20c14314dacf|20c14314dacf|一致|
|github.com/sagernet/sing-anytls|71fe2dcbcf16|71fe2dcbcf16|71fe2dcbcf16|一致|
|github.com/sagernet/sing-shadowsocks|22b76cd75792|22b76cd75792|22b76cd75792|一致|
|github.com/sagernet/sing-shadowsocks2|0683bfcbab71|0683bfcbab71|0683bfcbab71|一致|
|github.com/sagernet/sing-vmess|0fd6b4954fb2|1cd23119eab9|1cd23119eab9|一致|
|github.com/enfein/mieru/v3|834596bf16f7|834596bf16f7|834596bf16f7|一致|
|github.com/sagernet/cronet-go|2b465c6aa954|2b465c6aa954|2b465c6aa954|一致|
|github.com/sagernet/cronet-go/all|2b465c6aa954|2b465c6aa954|2b465c6aa954|一致|

### 客户端 gitlink 与发布锁

|路径|JJB|LX|
|---|---|---|
|clients/android|ed0a251201bb6b56ab90c76e33f68118433d8071|7c8204b4ae8dcb27b58c549ab5c37984d7703682|
|clients/apple|b6781677cf1bbe6d03e5d3ad623b7a19f89e0159|072d7c659d0500173d3edc8a915a8e5a3954a127|
|clients/desktop|15ba7327a6613eb646ff8fbdf17a89bee9d26e26|52a20b9758314781c5a1b2dcb92cb41ea35ad890|
|clients/windows|5641cb201bdc2c787ec3676650d94e1f667738cf|5641cb201bdc2c787ec3676650d94e1f667738cf|
|submodules/sing-tailscale|—|49660a48fd3e15139a651c2d3faecfa55b364c5b|
|submodules/sing-tun|—|0e4e31517b75155de95e7fe762e9aa890c6f5166|
|submodules/sing-wireguard|—|f30fcf94dd55e89ae1d095b7dde5b924cd22918f|
|submodules/utls|—|5b1d579d14864b13e142c3567ddfd4fcd320bf57|
|submodules/wireguard-go|—|39a5e884ae607ce9f92d019b1a5d6acade4db8b9|

JJB 发布锁列出 Apple、Android、Desktop 三个入口。Windows gitlink 单列，不能据此认定产物使用。Cronet 各平台原生库独立锁定，见 release/source-lock.json 中 cronet_native。

## LX 版本线依赖轨迹

从第一父链差异提取模块及子模块的订正，合并带来的重复变化保留。go.sum 校验记录不作运行版本。

|首父提交|文件|变化|
|---|---|---|
|aee8dd8660|submodules/sing-tun|-Subproject commit 94280f68f97bd4a296fa6a8648bcf312f304f69f|
|aee8dd8660|submodules/sing-tun|+Subproject commit 02095c36751e3a1f7cdd6039db12a38cb634c1f7|
|aee8dd8660|submodules/wireguard-go|-Subproject commit 9115d9022cd0b2606ca1967d9b189d4c5936b543|
|aee8dd8660|submodules/wireguard-go|+Subproject commit c1d613822262d31524d0ab48330b346918f44723|
|d83f565dac|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261023115459-5dc452e537bf|
|d83f565dac|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261023115510-03a6cce64bf7|
|d83f565dac|go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20260928104022-580984e4d8cb|
|d83f565dac|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261103042343-d47571aba517|
|d83f565dac|go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261020061838-432d37b47c92|
|d83f565dac|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261103042440-6c98622bada6|
|d83f565dac|go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261020061844-7d24ecd92837|
|d83f565dac|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261103032833-620991cbdec9|
|d83f565dac|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261103032840-7ac0256fa09d|
|d83f565dac|go.mod|-	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261019070639-79c1732442a9|
|d83f565dac|go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261022215841-e4d85ef2ed38|
|d83f565dac|go.mod|+	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261028024127-670967df7dbf|
|d83f565dac|go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261022215849-fdf0ad046586|
|d83f565dac|go.mod|-replace github.com/sagernet/gvisor =› ./submodules/gvisor|
|d83f565dac|submodules/gvisor|-Subproject commit 117243aa02fa2915cb53d1d4549bfca3a3ebf238|
|d83f565dac|test/go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.4|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing v0.9.0-beta.2|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-openvpn v0.0.0-20260729104525-103eb5fe5eb6|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-quic v0.7.0-beta.2|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-shadowsocks v0.2.8|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.1|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-tun v0.8.12-0.20260810013717-909ab10ad507|
|d83f565dac|test/go.mod|+	github.com/sagernet/quic-go v0.61.0-sing-box-mod.12|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing v0.9.7-0.20261022103141-f5a5e6943fa1|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261020061844-7d24ecd92837|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261020082049-7e0a5869a5f4|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-shadowsocks v0.2.9-0.20260929204512-65740e0f0e3e|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20260929152114-a69d1086332b|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261022212940-94f495401aa8|
|d83f565dac|test/go.mod|+	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261022105140-481f8d5be5e6|
|d83f565dac|test/go.mod|-	github.com/sagernet/bbolt v0.0.0-20231014093535-ea5cb2fe9f0a // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/bbolt v0.0.0-20260915102804-500ee1e84832 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go v0.0.0-20260807162344-ec9a39c5ba3b // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20260807162344-ec9a39c5ba3b // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20260807161529-8d42107dcdfc // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go v0.0.0-20260929213745-4d18a60dc3a8 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20260929213745-4d18a60dc3a8 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/gliderssh v0.3.4-0.20260531100337-2194faca5648 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/gliderssh v0.3.4-0.20261019052224-9a4de39cf131 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/netlink v0.0.0-20240612041022-b9a21c07ac6a // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/netlink v0.0.0-20260814022025-64455d367bbf // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-cloudflared v0.1.3-0.20260706062323-d9787e794aa3 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-mux v0.3.5 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-openconnect v0.0.0-20260810065514-53aa8058f8df // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-shadowtls v0.2.1 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-snell v0.0.0-20260727093646-7cb813e07b73 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20260616101517-efb91521eddb // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/sing-vmess v0.2.8-0.20250909125414-3aed155119a1 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20260928104022-580984e4d8cb // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261021152903-2d40d788fcf6 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20260929204512-caf09fe32475 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20260929151226-29757281a247 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20260928201441-a9c0127d5c99 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-snell v0.0.0-20260904135315-bc5a12ac736f // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20260817040617-28bd42667eca // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261019223527-a0c58542bd9d // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.2 // indirect|
|d83f565dac|test/go.mod|-	github.com/sagernet/wireguard-go v0.0.5-0.20260810121456-c6c8a831ef70 // indirect|
|d83f565dac|test/go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261022213449-0cb362526d05 // indirect|
|9f10c8c6f6|go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.12|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261023115510-03a6cce64bf7|
|9f10c8c6f6|go.mod|+	github.com/sagernet/quic-go v0.61.0-sing-box-mod.13|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261110095940-27b73774b240|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261021152903-2d40d788fcf6|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20260929204512-caf09fe32475|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261103042440-6c98622bada6|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261020061844-7d24ecd92837|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261020082049-7e0a5869a5f4|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261108120326-83391fb7b139|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261110064256-375087483ea2|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261110063215-cd35f41e8f69|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261110111939-ad7a6ce7d11b|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261109110824-5253224b67cf|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20260929152114-a69d1086332b|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20260928201441-a9c0127d5c99|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-snell v0.0.0-20260904135315-bc5a12ac736f|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261103032840-7ac0256fa09d|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261110092058-52ade8ab7e95|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261110092247-ce8a3b8474bb|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261110094602-04667b0a321c|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261109145802-79ed0653fdc6|
|9f10c8c6f6|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261019223527-a0c58542bd9d|
|9f10c8c6f6|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261110093549-d800eb57f96c|
|9f10c8c6f6|submodules/sing-tun|-Subproject commit 02095c36751e3a1f7cdd6039db12a38cb634c1f7|
|9f10c8c6f6|submodules/sing-tun|+Subproject commit 3b8ccd9cf8e605a9882377118afe4d1f46514431|
|139782d6a5|submodules/sing-tun|-Subproject commit 3b8ccd9cf8e605a9882377118afe4d1f46514431|
|139782d6a5|submodules/sing-tun|+Subproject commit 2770588fdf1f0e3492e0faf62bb1fc35bfafb628|
|139782d6a5|submodules/utls|-Subproject commit ad69b191e2f83367ec0ac5f3a1a61310732c43b9|
|139782d6a5|submodules/utls|+Subproject commit 5b1d579d14864b13e142c3567ddfd4fcd320bf57|
|139782d6a5|submodules/wireguard-go|-Subproject commit c1d613822262d31524d0ab48330b346918f44723|
|139782d6a5|submodules/wireguard-go|+Subproject commit 9289670d358351a75f21e144c15eb7357ebc0e34|
|4802351f73|go.mod|-	github.com/metacubex/utls v1.8.7|
|4802351f73|go.mod|+	github.com/metacubex/utls v1.9.0-alpha.1|
|4802351f73|go.mod|-	github.com/sagernet/netlink v0.0.0-20260814022025-64455d367bbf|
|4802351f73|go.mod|-	github.com/sagernet/nftables v0.3.0-mod.4|
|4802351f73|go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.13|
|4802351f73|go.mod|+	github.com/sagernet/netlink v0.0.0-20261114050611-bf24b30b925f|
|4802351f73|go.mod|+	github.com/sagernet/nftables v0.3.0-mod.4.0.20261114074246-0b310c3e010b|
|4802351f73|go.mod|+	github.com/sagernet/quic-go v0.61.0-sing-box-mod.14|
|4802351f73|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261109110824-5253224b67cf|
|4802351f73|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261114063120-0979e001618d|
|4802351f73|go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20261110092247-ce8a3b8474bb|
|4802351f73|go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261114073233-97863830a3b3|
|4802351f73|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261109145802-79ed0653fdc6|
|4802351f73|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261114080632-40bd6cff5647|
|4802351f73|test/go.mod|-	github.com/metacubex/utls v1.8.7 // indirect|
|4802351f73|test/go.mod|+	github.com/metacubex/utls v1.9.0-alpha.1 // indirect|
|ce540d6236|submodules/sing-tun|-Subproject commit 2770588fdf1f0e3492e0faf62bb1fc35bfafb628|
|ce540d6236|submodules/sing-tun|+Subproject commit 0c06833229819a06595e8e134940abdc05750080|
|ce540d6236|submodules/wireguard-go|-Subproject commit 9289670d358351a75f21e144c15eb7357ebc0e34|
|ce540d6236|submodules/wireguard-go|+Subproject commit ffd50fabcc4abae2510036b7a801d158ad99cd62|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261103043844-095cb9e06046|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261103043844-095cb9e06046|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261118105239-7a29333436ca|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261118105239-7a29333436ca|
|c93fba3226|go.mod|-	github.com/sagernet/netlink v0.0.0-20261114050611-bf24b30b925f|
|c93fba3226|go.mod|+	github.com/sagernet/netlink v0.0.0-20261116064630-4ea47d5d44b1|
|c93fba3226|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261110063215-cd35f41e8f69|
|c93fba3226|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261119021124-31db24231feb|
|c93fba3226|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261114080632-40bd6cff5647|
|c93fba3226|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261119022030-4486c14ba472|
|c93fba3226|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261110093549-d800eb57f96c|
|c93fba3226|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261116164733-ca746ebade33|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261103043047-3aac4ed44c5c // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|c93fba3226|go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|dcb897b1ea|go.mod|-	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1|
|dcb897b1ea|go.mod|+	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1 // indirect|
|e6a7d1dd00|submodules/wireguard-go|-Subproject commit ffd50fabcc4abae2510036b7a801d158ad99cd62|
|e6a7d1dd00|submodules/wireguard-go|+Subproject commit 0928aa3630c1e53fca9e07c3210d260852df21b6|
|6c1b8b3bc9|submodules/sing-tun|-Subproject commit 0c06833229819a06595e8e134940abdc05750080|
|6c1b8b3bc9|submodules/sing-tun|+Subproject commit 9dfbf145f9ee8c51dfe9e6bf0ca86f7061005d52|
|6c1b8b3bc9|submodules/wireguard-go|-Subproject commit 0928aa3630c1e53fca9e07c3210d260852df21b6|
|6c1b8b3bc9|submodules/wireguard-go|+Subproject commit 49b6f6278849598249c0664f74765c07ab9236df|
|e58fda600e|go.mod|-	github.com/sagernet/bbolt v0.0.0-20260915102804-500ee1e84832|
|e58fda600e|go.mod|+	github.com/sagernet/bbolt v0.0.0-20261124060517-2ab7bd6d2bff|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261118105239-7a29333436ca|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261118105239-7a29333436ca|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261125172323-72c4e6f77628|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261125172323-72c4e6f77628|
|e58fda600e|go.mod|-	github.com/sagernet/netlink v0.0.0-20261116064630-4ea47d5d44b1|
|e58fda600e|go.mod|+	github.com/sagernet/netlink v0.0.0-20261125120807-b006b90aa077|
|e58fda600e|go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.14|
|e58fda600e|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261110095940-27b73774b240|
|e58fda600e|go.mod|-	github.com/sagernet/sing-anytls v0.0.0-20260928104022-580984e4d8cb|
|e58fda600e|go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261108120326-83391fb7b139|
|e58fda600e|go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261110064256-375087483ea2|
|e58fda600e|go.mod|+	github.com/sagernet/quic-go v0.61.0-sing-box-mod.15|
|e58fda600e|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261125122036-9b11dbe28a7d|
|e58fda600e|go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20261124060518-f3865241cc12|
|e58fda600e|go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261125132439-71e2e5ed8ed0|
|e58fda600e|go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261125130604-1dd833b8fc3a|
|e58fda600e|go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261110111939-ad7a6ce7d11b|
|e58fda600e|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261114063120-0979e001618d|
|e58fda600e|go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261125120933-28a40b4ceb1f|
|e58fda600e|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261124143824-14ca3448d44b|
|e58fda600e|go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20261114073233-97863830a3b3|
|e58fda600e|go.mod|-	github.com/sagernet/sing-snell v0.0.0-20261110094602-04667b0a321c|
|e58fda600e|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261119022030-4486c14ba472|
|e58fda600e|go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261125124310-5028b2558ebf|
|e58fda600e|go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261125120456-6dfe590430a8|
|e58fda600e|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261125154233-2e93ae4ab5ab|
|e58fda600e|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261116164733-ca746ebade33|
|e58fda600e|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261124075649-4acc92a6f6c6|
|e58fda600e|go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261022215849-fdf0ad046586|
|e58fda600e|go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261125120826-57cdac3d7d2c|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261118104455-4ecba4761b20 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|e58fda600e|go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|703f9621c2|submodules/wireguard-go|-Subproject commit 49b6f6278849598249c0664f74765c07ab9236df|
|703f9621c2|submodules/wireguard-go|+Subproject commit e4a59bc38cb63e3a0bcdc87f9ef200b19e6ef48c|
|c2b9ebd5d0|go.mod|-go 1.26.0|
|c2b9ebd5d0|go.mod|+go 1.26.11|
|c2b9ebd5d0|go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.15|
|c2b9ebd5d0|go.mod|+	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1|
|c2b9ebd5d0|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261124143824-14ca3448d44b|
|c2b9ebd5d0|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261126001928-6dfcdb4a5abf|
|c2b9ebd5d0|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261125154233-2e93ae4ab5ab|
|c2b9ebd5d0|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261125222744-24464fedf70b|
|c2b9ebd5d0|go.mod|-	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261028024127-670967df7dbf|
|c2b9ebd5d0|go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261125120826-57cdac3d7d2c|
|c2b9ebd5d0|go.mod|+	github.com/sagernet/tailscale v1.106.1-sing-box-1.15-mod.1|
|c2b9ebd5d0|go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261126003404-5825d8004736|
|c2b9ebd5d0|submodules/sing-tun|-Subproject commit 9dfbf145f9ee8c51dfe9e6bf0ca86f7061005d52|
|c2b9ebd5d0|submodules/sing-tun|+Subproject commit e579cfa9e1dff8e9bf0dccf63f41d9d53775fdc5|
|c2b9ebd5d0|submodules/wireguard-go|-Subproject commit e4a59bc38cb63e3a0bcdc87f9ef200b19e6ef48c|
|c2b9ebd5d0|submodules/wireguard-go|+Subproject commit 33504317f45b055111dbd76d7291902dda43be21|
|c2b9ebd5d0|test/go.mod|-go 1.25.5|
|c2b9ebd5d0|test/go.mod|+go 1.26.11|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/quic-go v0.61.0-sing-box-mod.12|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing v0.9.7-0.20261022103141-f5a5e6943fa1|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261020061844-7d24ecd92837|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261020082049-7e0a5869a5f4|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing v0.9.7-0.20261125122036-9b11dbe28a7d|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261125120933-28a40b4ceb1f|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261126001928-6dfcdb4a5abf|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20260929152114-a69d1086332b|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261022212940-94f495401aa8|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/tailscale v1.102.1-sing-box-1.14-mod.5.0.20261022105140-481f8d5be5e6|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261110092058-52ade8ab7e95|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261125222744-24464fedf70b|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/tailscale v1.106.1-sing-box-1.15-mod.1|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/bbolt v0.0.0-20260915102804-500ee1e84832 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/bbolt v0.0.0-20261124060517-2ab7bd6d2bff // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go v0.0.0-20260929213745-4d18a60dc3a8 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20260929213745-4d18a60dc3a8 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20260929213014-a1cafd93eb1f // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261125172323-72c4e6f77628 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261125172323-72c4e6f77628 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/gliderssh v0.3.4-0.20261019052224-9a4de39cf131 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/gliderssh v0.3.4-0.20261023092853-e0cad6d28647 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/netlink v0.0.0-20260814022025-64455d367bbf // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/nftables v0.3.0-mod.4 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-anytls v0.0.0-20260928104022-580984e4d8cb // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261021152903-2d40d788fcf6 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20260929204512-caf09fe32475 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20260929151226-29757281a247 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20260928201441-a9c0127d5c99 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-snell v0.0.0-20260904135315-bc5a12ac736f // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/netlink v0.0.0-20261125120807-b006b90aa077 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/nftables v0.3.0-mod.4.0.20261114074246-0b310c3e010b // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20261124060518-f3865241cc12 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261125132439-71e2e5ed8ed0 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261125130604-1dd833b8fc3a // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261119021124-31db24231feb // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261125124310-5028b2558ebf // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261125120456-6dfe590430a8 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261019223527-a0c58542bd9d // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261124075649-4acc92a6f6c6 // indirect|
|c2b9ebd5d0|test/go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261022213449-0cb362526d05 // indirect|
|c2b9ebd5d0|test/go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261126003404-5825d8004736 // indirect|
|b77aa8c978|submodules/wireguard-go|-Subproject commit 33504317f45b055111dbd76d7291902dda43be21|
|b77aa8c978|submodules/wireguard-go|+Subproject commit 9c750825c06dd365fc18a3f0004b60777e3e3e1c|
|82c4194a0b|submodules/sing-tun|-Subproject commit e579cfa9e1dff8e9bf0dccf63f41d9d53775fdc5|
|82c4194a0b|submodules/sing-tun|+Subproject commit 49887afe6b8f29e95d8176fc459665062adf833d|
|82c4194a0b|submodules/wireguard-go|-Subproject commit 9c750825c06dd365fc18a3f0004b60777e3e3e1c|
|82c4194a0b|submodules/wireguard-go|+Subproject commit 79944c38d2abd4fbda78cffb13a836d183e30b52|
|9a65820a12|clients/android|-Subproject commit f87c2ebdb7e34754be751bb5e58926db2fed8f8c|
|9a65820a12|clients/android|+Subproject commit 80b0d5b043727c0047324438ced33e55f352b46e|
|9a65820a12|clients/apple|-Subproject commit 2dd154e7586188d5fff8de615e8c821ed25ec089|
|9a65820a12|clients/apple|+Subproject commit 1f7f6b953730e75382a1049a6aaa43c144e5932c|
|9a65820a12|clients/desktop|-Subproject commit 8aab8eab022366e1032e952d499c9252b833e6c3|
|9a65820a12|clients/desktop|+Subproject commit ef88e35729038694956240674e74eaa2c3d039ba|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261125172323-72c4e6f77628|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261125172323-72c4e6f77628|
|9a65820a12|go.mod|-	github.com/sagernet/fswatch v0.1.2|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261126083600-ccefd17767e7|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261126083600-ccefd17767e7|
|9a65820a12|go.mod|+	github.com/sagernet/fswatch v0.1.3-0.20261206004412-0f3da2cc8c36|
|9a65820a12|go.mod|-	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1|
|9a65820a12|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261125122036-9b11dbe28a7d|
|9a65820a12|go.mod|-	github.com/sagernet/sing-anytls v0.0.0-20261124060518-f3865241cc12|
|9a65820a12|go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261125132439-71e2e5ed8ed0|
|9a65820a12|go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261125130604-1dd833b8fc3a|
|9a65820a12|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261119021124-31db24231feb|
|9a65820a12|go.mod|+	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1.0.20261130042949-65dfae751cb1|
|9a65820a12|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261206004715-de294b3b5cc2|
|9a65820a12|go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20261130041010-3d7db6ab4eb1|
|9a65820a12|go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261130041832-2a193a6e353e|
|9a65820a12|go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261130041448-9cdc0254e52b|
|9a65820a12|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261203142752-e51fea22dc3c|
|9a65820a12|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261126001928-6dfcdb4a5abf|
|9a65820a12|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261207120018-5d931954bd65|
|9a65820a12|go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261110092058-52ade8ab7e95|
|9a65820a12|go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20261125124310-5028b2558ebf|
|9a65820a12|go.mod|-	github.com/sagernet/sing-snell v0.0.0-20261125120456-6dfe590430a8|
|9a65820a12|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261125222744-24464fedf70b|
|9a65820a12|go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20260817040617-28bd42667eca|
|9a65820a12|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261124075649-4acc92a6f6c6|
|9a65820a12|go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261130040933-46f0d2cda3d6|
|9a65820a12|go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261130041900-48a23e99c5db|
|9a65820a12|go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261130040758-408285b2f496|
|9a65820a12|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261207094018-decb0699c650|
|9a65820a12|go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261207105222-acdb2783a594|
|9a65820a12|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261130040717-f97239c0f17e|
|9a65820a12|go.mod|-	github.com/sagernet/tailscale v1.106.1-sing-box-1.15-mod.1|
|9a65820a12|go.mod|+	github.com/sagernet/tailscale v1.106.3-sing-box-1.15-mod.1|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing v0.9.7-0.20261125122036-9b11dbe28a7d|
|9a65820a12|test/go.mod|+	github.com/sagernet/quic-go v0.66.0-sing-box-mod.1.0.20261130042949-65dfae751cb1|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing v0.9.7-0.20261206004715-de294b3b5cc2|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261126001928-6dfcdb4a5abf|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261207120018-5d931954bd65|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261110092058-52ade8ab7e95|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261125222744-24464fedf70b|
|9a65820a12|test/go.mod|-	github.com/sagernet/tailscale v1.106.1-sing-box-1.15-mod.1|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261130040933-46f0d2cda3d6|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261207094018-decb0699c650|
|9a65820a12|test/go.mod|+	github.com/sagernet/tailscale v1.106.3-sing-box-1.15-mod.1|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261125172323-72c4e6f77628 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261125172323-72c4e6f77628 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261125171601-f5981756df23 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/fswatch v0.1.2 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261126083600-ccefd17767e7 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261126083600-ccefd17767e7 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/fswatch v0.1.3-0.20261206004412-0f3da2cc8c36 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-anytls v0.0.0-20261124060518-f3865241cc12 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261125132439-71e2e5ed8ed0 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261125130604-1dd833b8fc3a // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261119021124-31db24231feb // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-shadowtls v0.2.2-0.20261125124310-5028b2558ebf // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-snell v0.0.0-20261125120456-6dfe590430a8 // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20260817040617-28bd42667eca // indirect|
|9a65820a12|test/go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261124075649-4acc92a6f6c6 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-anytls v0.0.0-20261130041010-3d7db6ab4eb1 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261130041832-2a193a6e353e // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261130041448-9cdc0254e52b // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261203142752-e51fea22dc3c // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-shadowtls v0.2.2-0.20261130041900-48a23e99c5db // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261130040758-408285b2f496 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261207105222-acdb2783a594 // indirect|
|9a65820a12|test/go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261130040717-f97239c0f17e // indirect|
|14d080c223|submodules/sing-tun|-Subproject commit 49887afe6b8f29e95d8176fc459665062adf833d|
|14d080c223|submodules/sing-tun|+Subproject commit 7e380434f85ef5436860c57059f49b51c28ac3f3|
|8016fd1279|submodules/wireguard-go|-Subproject commit 79944c38d2abd4fbda78cffb13a836d183e30b52|
|8016fd1279|submodules/wireguard-go|+Subproject commit fd44b0d9cd86b558e484c3fe8e3cc4be86f732ae|
|2b67d98b41|submodules/sing-tun|-Subproject commit 7e380434f85ef5436860c57059f49b51c28ac3f3|
|2b67d98b41|submodules/sing-tun|+Subproject commit 79342845891af8745ddac8f2ae400079671afcb3|
|a14fccf209|clients/android|-Subproject commit 80b0d5b043727c0047324438ced33e55f352b46e|
|a14fccf209|clients/android|+Subproject commit 532c73b9f03001ff6b4c03c10667acc371445479|
|a14fccf209|clients/apple|-Subproject commit 1f7f6b953730e75382a1049a6aaa43c144e5932c|
|a14fccf209|clients/apple|+Subproject commit 2136aed2fe5dc1429901850c04c12eba60cbc589|
|a14fccf209|clients/desktop|-Subproject commit ef88e35729038694956240674e74eaa2c3d039ba|
|a14fccf209|clients/desktop|+Subproject commit 6ba25806b0744ad55d66359beb9de81ef465ba83|
|a14fccf209|go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261212033313-16fa337ebd5d|
|a14fccf209|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261203142752-e51fea22dc3c|
|a14fccf209|go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261125120933-28a40b4ceb1f|
|a14fccf209|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261212042432-a68be7bbf3dd|
|a14fccf209|go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261212042432-d665e5f26dc0|
|a14fccf209|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261207094018-decb0699c650|
|a14fccf209|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261210153315-5f062b671157|
|a14fccf209|submodules/sing-tun|-Subproject commit 79342845891af8745ddac8f2ae400079671afcb3|
|a14fccf209|submodules/sing-tun|+Subproject commit 0aaab1225de06b87c032e6c4c21fd90613d77525|
|a14fccf209|test/go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261125120933-28a40b4ceb1f|
|a14fccf209|test/go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261212033313-16fa337ebd5d|
|a14fccf209|test/go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261212042432-d665e5f26dc0|
|a14fccf209|test/go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261207094018-decb0699c650|
|a14fccf209|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261210153315-5f062b671157|
|a14fccf209|test/go.mod|-	github.com/sagernet/gvisor v0.0.0-20250822052253-5558536cf237 // indirect|
|a14fccf209|test/go.mod|+	github.com/sagernet/gvisor v0.0.0-20260727.0-sing-box-mod.1 // indirect|
|a14fccf209|test/go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261203142752-e51fea22dc3c // indirect|
|a14fccf209|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261212042432-a68be7bbf3dd // indirect|
|848b2ea7a1|submodules/wireguard-go|-Subproject commit fd44b0d9cd86b558e484c3fe8e3cc4be86f732ae|
|848b2ea7a1|submodules/wireguard-go|+Subproject commit cadd7a25b8e0b202758d4ab89b0559e40845d1db|
|09def68815|submodules/sing-tun|-Subproject commit 0aaab1225de06b87c032e6c4c21fd90613d77525|
|09def68815|submodules/sing-tun|+Subproject commit f2db1d17f810f929244733ffe6f36cf2a3b010a4|
|e60e2c7550|submodules/sing-tun|-Subproject commit f2db1d17f810f929244733ffe6f36cf2a3b010a4|
|e60e2c7550|submodules/sing-tun|+Subproject commit 9830d3a8d50dbda5b278809f4d765b78d3e5b229|
|c81812e478|submodules/sing-tun|-Subproject commit 9830d3a8d50dbda5b278809f4d765b78d3e5b229|
|c81812e478|submodules/sing-tun|+Subproject commit 7e0bc3154a16a32e01eca5933adb0949e3470822|
|1194f58087|submodules/sing-tun|-Subproject commit 7e0bc3154a16a32e01eca5933adb0949e3470822|
|1194f58087|submodules/sing-tun|+Subproject commit 1666eee8df84aefe7d4c97000cc5cbe237b1c5ab|
|be825e3665|submodules/sing-tun|-Subproject commit 1666eee8df84aefe7d4c97000cc5cbe237b1c5ab|
|be825e3665|submodules/sing-tun|+Subproject commit 9bd8573fe2835b38e210aeeeda8e04cd19e526da|
|be825e3665|submodules/wireguard-go|-Subproject commit cadd7a25b8e0b202758d4ab89b0559e40845d1db|
|be825e3665|submodules/wireguard-go|+Subproject commit 3fcd4242194e111d97aa195e757d05c52db4ad77|
|a9ed5b2013|clients/android|-Subproject commit 532c73b9f03001ff6b4c03c10667acc371445479|
|a9ed5b2013|clients/android|+Subproject commit fc61ee31227bd2e6a23a578969c4ceca45b1652f|
|a9ed5b2013|clients/apple|-Subproject commit 2136aed2fe5dc1429901850c04c12eba60cbc589|
|a9ed5b2013|clients/apple|+Subproject commit 2e711da1c4a1534dce1f7a7dc95e17cb1147c809|
|a9ed5b2013|clients/desktop|-Subproject commit 6ba25806b0744ad55d66359beb9de81ef465ba83|
|a9ed5b2013|clients/desktop|+Subproject commit b2f513a74965180cbee48848ed0b0c558b162d10|
|a9ed5b2013|clients/windows|+Subproject commit 5641cb201bdc2c787ec3676650d94e1f667738cf|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261126083600-ccefd17767e7|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261126083600-ccefd17767e7|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261219121230-29b0a1b87e3e|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261219121230-29b0a1b87e3e|
|a9ed5b2013|go.mod|-	github.com/sagernet/gomobile v0.1.12|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261206004715-de294b3b5cc2|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261219001901-c2d2d0790875|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261130041832-2a193a6e353e|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-ikev2 v0.0.0-20261212033313-16fa337ebd5d|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261130041448-9cdc0254e52b|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261212042432-a68be7bbf3dd|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261212042432-d665e5f26dc0|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261217042009-10b5bf01520b|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261218213903-3bbfeb3d261e|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261219010209-a3fcf367a93b|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261217042010-ab47cee6201b|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-shadowsocks v0.2.9-0.20260929204512-65740e0f0e3e|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261213145502-4f499931b16e|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261210153315-5f062b671157|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20261207105222-acdb2783a594|
|a9ed5b2013|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261130040717-f97239c0f17e|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-sstp v0.0.0-20261219002605-1b06ff5a4363|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261217104837-1f4fbb5fdec8|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261215065319-9b98aa2e5327|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261215040148-b26a184b5b73|
|a9ed5b2013|go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261126003404-5825d8004736|
|a9ed5b2013|go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|go.mod|+	github.com/sagernet/sing-ffi v0.1.0-beta.5 // indirect|
|a9ed5b2013|go.mod|+tool github.com/sagernet/sing-ffi/cmd/sing-ffi|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing v0.9.7-0.20261206004715-de294b3b5cc2|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-ikev2 v0.0.0-20261212033313-16fa337ebd5d|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-openvpn v0.1.1-0.20261212042432-d665e5f26dc0|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing v0.9.7-0.20261219001901-c2d2d0790875|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261217042009-10b5bf01520b|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-openvpn v0.1.1-0.20261217042010-ab47cee6201b|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-shadowsocks v0.2.9-0.20260929204512-65740e0f0e3e|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261213145502-4f499931b16e|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261210153315-5f062b671157|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-sstp v0.0.0-20261219002605-1b06ff5a4363|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261217104837-1f4fbb5fdec8|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go v0.0.0-20261126083600-ccefd17767e7 // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/all v0.0.0-20261126083600-ccefd17767e7 // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261126082848-2767273ce7ab // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go v0.0.0-20261219121230-29b0a1b87e3e // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/all v0.0.0-20261219121230-29b0a1b87e3e // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_386 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/android_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/darwin_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/ios_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_386_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_amd64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_arm_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_loong64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mips64le v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_mipsle_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/linux_riscv64_musl v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_amd64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/tvos_arm64_simulator v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_amd64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/cronet-go/lib/windows_arm64 v0.0.0-20261219120536-6931229edef8 // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261130041832-2a193a6e353e // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261130041448-9cdc0254e52b // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261212042432-a68be7bbf3dd // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261218213903-3bbfeb3d261e // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261219010209-a3fcf367a93b // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20261207105222-acdb2783a594 // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261130040717-f97239c0f17e // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261215065319-9b98aa2e5327 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261215040148-b26a184b5b73 // indirect|
|a9ed5b2013|test/go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261126003404-5825d8004736 // indirect|
|a9ed5b2013|test/go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed // indirect|
|f827d6d494|go.mod|+replace github.com/sagernet/sing-quic =› ./submodules/sing-quic|
|f827d6d494|submodules/sing-quic|+Subproject commit 9185de37774bf46883193da646bb990bf684dab0|
|ffe4db96e0|submodules/wireguard-go|-Subproject commit 3fcd4242194e111d97aa195e757d05c52db4ad77|
|ffe4db96e0|submodules/wireguard-go|+Subproject commit 719d42be460c1e3703e9ffd8c525fe257dbc19d0|
|97fad22edc|submodules/wireguard-go|-Subproject commit 719d42be460c1e3703e9ffd8c525fe257dbc19d0|
|97fad22edc|submodules/wireguard-go|+Subproject commit 39a5e884ae607ce9f92d019b1a5d6acade4db8b9|
|b7cc4b827b|clients/android|-Subproject commit fc61ee31227bd2e6a23a578969c4ceca45b1652f|
|b7cc4b827b|clients/android|+Subproject commit 7c8204b4ae8dcb27b58c549ab5c37984d7703682|
|b7cc4b827b|clients/apple|-Subproject commit 2e711da1c4a1534dce1f7a7dc95e17cb1147c809|
|b7cc4b827b|clients/apple|+Subproject commit 072d7c659d0500173d3edc8a915a8e5a3954a127|
|b7cc4b827b|clients/desktop|-Subproject commit b2f513a74965180cbee48848ed0b0c558b162d10|
|b7cc4b827b|clients/desktop|+Subproject commit 52a20b9758314781c5a1b2dcb92cb41ea35ad890|
|b7cc4b827b|go.mod|-	github.com/sagernet/gliderssh v0.3.4-0.20261023092853-e0cad6d28647|
|b7cc4b827b|go.mod|+	github.com/sagernet/gliderssh v0.3.4-0.20261220033922-3c435f70482b|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing v0.9.7-0.20261219001901-c2d2d0790875|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing v0.9.7-0.20261221092956-36ef201ba833|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-ikev2 v0.0.0-20261217042009-10b5bf01520b|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261218213903-3bbfeb3d261e|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261219010209-a3fcf367a93b|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261222102955-90d26f53df6a|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261222092754-9048c43ef92e|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261223024355-29cb9368ad34|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-netbird v0.0.0-20261224114524-a860c75bc845|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261220134724-1a09e4663452|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261207120018-5d931954bd65|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261213145502-4f499931b16e|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261130040933-46f0d2cda3d6|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261223024356-8f876198ea59|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261222105445-c2a6315dad87|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261222105445-5a07ac6276e6|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-snell v0.0.0-20261130040758-408285b2f496|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-sstp v0.0.0-20261219002605-1b06ff5a4363|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261217104837-1f4fbb5fdec8|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20261215065319-9b98aa2e5327|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261215040148-b26a184b5b73|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261222102955-6be4ed9421fb|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-sstp v0.0.0-20261222094048-e0309992b8c5|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-tailscale v0.0.0-20261224114521-7521a19e3e83|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261222125858-302c4921e72c|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261221003954-546702904739|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261223024356-cfd88b812f47|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-wireguard v0.0.0-20261224114454-d60b035e83bc|
|b7cc4b827b|go.mod|-	github.com/sagernet/tailscale v1.106.3-sing-box-1.15-mod.1|
|b7cc4b827b|go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed|
|b7cc4b827b|go.mod|+	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed // lx: tests only, see the replace below|
|b7cc4b827b|go.mod|-	github.com/sagernet/sing-ffi v0.1.0-beta.5 // indirect|
|b7cc4b827b|go.mod|+	github.com/sagernet/sing-ffi v0.1.0-beta.6 // indirect|
|b7cc4b827b|go.mod|-replace github.com/sagernet/sing-quic =› ./submodules/sing-quic|
|b7cc4b827b|submodules/sing-quic|-Subproject commit 9185de37774bf46883193da646bb990bf684dab0|
|b7cc4b827b|submodules/sing-tun|-Subproject commit 9bd8573fe2835b38e210aeeeda8e04cd19e526da|
|b7cc4b827b|submodules/sing-tun|+Subproject commit eec8477147e7a4e630b407a1e82dd20010ef691a|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing v0.9.7-0.20261219001901-c2d2d0790875|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-ikev2 v0.0.0-20261217042009-10b5bf01520b|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing v0.9.7-0.20261221092956-36ef201ba833|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-ikev2 v0.0.0-20261222092754-9048c43ef92e|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-quic v0.7.2-0.20261207120018-5d931954bd65|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261213145502-4f499931b16e|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261130040933-46f0d2cda3d6|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-sstp v0.0.0-20261219002605-1b06ff5a4363|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-tun v0.9.7-0.20261217104837-1f4fbb5fdec8|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/tailscale v1.106.3-sing-box-1.15-mod.1|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-quic v0.7.2-0.20261223024356-8f876198ea59|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-shadowsocks v0.2.9-0.20261222105445-c2a6315dad87|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-shadowsocks2 v0.2.2-0.20261222105445-5a07ac6276e6|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-sstp v0.0.0-20261222094048-e0309992b8c5|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-tailscale v0.0.0-20261224114521-7521a19e3e83|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-tun v0.9.7-0.20261222125858-302c4921e72c|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/gliderssh v0.3.4-0.20261023092853-e0cad6d28647 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/gliderssh v0.3.4-0.20261220033922-3c435f70482b // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-cloudflared v0.1.4-0.20261215151234-52a3a5dde868 // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-mux v0.3.10-0.20261218213903-3bbfeb3d261e // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-openconnect v0.1.1-0.20261219010209-a3fcf367a93b // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-cloudflared v0.1.4-0.20261222102955-90d26f53df6a // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-mux v0.3.10-0.20261223024355-29cb9368ad34 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-netbird v0.0.0-20261224114524-a860c75bc845 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-openconnect v0.1.1-0.20261220134724-1a09e4663452 // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-snell v0.0.0-20261130040758-408285b2f496 // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-usbip v0.0.0-20261215065319-9b98aa2e5327 // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/sing-vmess v0.2.9-0.20261215040148-b26a184b5b73 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-snell v0.0.0-20261222102955-6be4ed9421fb // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-usbip v0.0.0-20261221003954-546702904739 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-vmess v0.2.9-0.20261223024356-cfd88b812f47 // indirect|
|b7cc4b827b|test/go.mod|+	github.com/sagernet/sing-wireguard v0.0.0-20261224114454-d60b035e83bc // indirect|
|b7cc4b827b|test/go.mod|-	github.com/sagernet/wireguard-go v0.0.8-0.20261213132850-1f513125c8ed // indirect|
|2c6e1de24d|go.mod|+replace github.com/sagernet/sing-wireguard =› ./submodules/sing-wireguard|
|2c6e1de24d|go.mod|+replace github.com/sagernet/sing-tailscale =› ./submodules/sing-tailscale|
|2c6e1de24d|submodules/sing-tailscale|+Subproject commit a120868f480875e0139c2497e25a6b2a54b55f25|
|2c6e1de24d|submodules/sing-wireguard|+Subproject commit 7a63ea64dcb42ce45569a73f7ba5900b4c796b55|
|a51ebbb985|submodules/sing-wireguard|-Subproject commit 7a63ea64dcb42ce45569a73f7ba5900b4c796b55|
|a51ebbb985|submodules/sing-wireguard|+Subproject commit 0e99da1ebf4de3c0355c7225616dba89ce700e3c|
|2e5872bebf|submodules/sing-wireguard|-Subproject commit 0e99da1ebf4de3c0355c7225616dba89ce700e3c|
|2e5872bebf|submodules/sing-wireguard|+Subproject commit 2ab0e3da191a012d4fba19a60a0ce3e8851b6cca|
|7e5f31ec5c|submodules/sing-tailscale|-Subproject commit a120868f480875e0139c2497e25a6b2a54b55f25|
|7e5f31ec5c|submodules/sing-tailscale|+Subproject commit 732dfa28bce7336fde8829d0e0a40ed40699c180|
|7845a64a4f|submodules/sing-tailscale|-Subproject commit 732dfa28bce7336fde8829d0e0a40ed40699c180|
|7845a64a4f|submodules/sing-tailscale|+Subproject commit 49660a48fd3e15139a651c2d3faecfa55b364c5b|
|41e9c7cc0a|submodules/sing-tun|-Subproject commit eec8477147e7a4e630b407a1e82dd20010ef691a|
|41e9c7cc0a|submodules/sing-tun|+Subproject commit bcbfab128c7b532a60fbd8a2149bc5c019218334|
|c58933457f|submodules/sing-wireguard|-Subproject commit 2ab0e3da191a012d4fba19a60a0ce3e8851b6cca|
|c58933457f|submodules/sing-wireguard|+Subproject commit 2fa4e261643cd42f24bd72e6acef3e93141c227c|
|b6798473a2|submodules/sing-wireguard|-Subproject commit 2fa4e261643cd42f24bd72e6acef3e93141c227c|
|b6798473a2|submodules/sing-wireguard|+Subproject commit ea1d791591007ae793c3c2829e6ed6e14b43debf|
|f9ed69f2c2|submodules/sing-wireguard|-Subproject commit ea1d791591007ae793c3c2829e6ed6e14b43debf|
|f9ed69f2c2|submodules/sing-wireguard|+Subproject commit 495f88c574f98901c6fc6b4553bada54a4c68df2|
|bb520e7b30|submodules/sing-wireguard|-Subproject commit 495f88c574f98901c6fc6b4553bada54a4c68df2|
|bb520e7b30|submodules/sing-wireguard|+Subproject commit 5620c266913caf39a0d7d2182fa96625def7e828|
|3adc95969f|submodules/sing-wireguard|-Subproject commit 5620c266913caf39a0d7d2182fa96625def7e828|
|3adc95969f|submodules/sing-wireguard|+Subproject commit f30fcf94dd55e89ae1d095b7dde5b924cd22918f|
|52a969e2c8|submodules/sing-tun|-Subproject commit bcbfab128c7b532a60fbd8a2149bc5c019218334|
|52a969e2c8|submodules/sing-tun|+Subproject commit 0e4e31517b75155de95e7fe762e9aa890c6f5166|

## 依赖源码差异

子模块以实际 Git 指针并集取可达范围，以 11 月 4 日前最后一个首父提交为下界。新仓从根开始。独立模块以分叉时的 require 为下界，缺失时取时间下界。此处是扩展复核范围，具体随版本消费情况见上表。

|仓库|下界|终点或指针数|提交数|
|---|---|---|---|
|sing-tun-lx|1cb218d05b8d|35 个指针|575|
|sing-wireguard-lx|根|10 个指针|16|
|sing-tailscale-lx|根|3 个指针|17|
|utls-lx|ad69b191e2f8|1 个指针|186|
|wireguard-go-awg2-lx|7188e1516995|29 个指针|257|
|quic-go|aa265c3fc648|65dfae751cb1|189|
|sing|5dc452e537bf|36ef201ba833|56|
|sing-anytls|580984e4d8cb|3d7db6ab4eb1|1|
|sing-cloudflared|2d40d788fcf6|90d26f53df6a|7|
|sing-ikev2|根|9048c43ef92e|8|
|sing-mux|caf09fe32475|29cb9368ad34|15|
|sing-netbird|根|a860c75bc845|1|
|sing-openconnect|d47571aba517|1a09e4663452|15|
|sing-openvpn|432d37b47c92|ab47cee6201b|23|
|sing-shadowsocks|65740e0f0e3e|c2a6315dad87|4|
|sing-shadowsocks2|a69d1086332b|5a07ac6276e6|3|
|sing-shadowtls|a9c0127d5c99|48a23e99c5db|7|
|sing-snell|bc5a12ac736f|6be4ed9421fb|21|
|sing-sstp|根|e0309992b8c5|7|
|sing-usbip|28bd42667eca|546702904739|20|
|sing-vmess|a0c58542bd9d|cfd88b812f47|15|
|sing-ffi|根|v0.1.0-beta.6|9|

## 各依赖变更入口

下列是独立依赖的差异清单。无版本映射的项目需逐条查对应时期 go.mod。

### sing-tun-lx

- c6ca69e Fix TUN default route with RAS connections on Windows
- 620991c Fix strict route without kernel IPv6 support
- 94280f6 Merge sagernet/sing-tun 620991cbdec9 (v0.9.7-0.20261103032833-620991cbdec9, the sing-box stable pin of 2026-11-03) into lx
- bfb1ee7 Fix IP headers of synthesized UDP replies
- ca2e7b5 Fix auto redirect capturing flows to local addresses
- 73e684c Fix auto redirect routing replies of inbound flows into tun
- 74aedee Fix redirected connections hanging after auto-redirect close
- 27e188f Fix Android default network changes not detected
- cb941cc Fix GSO frames with more segments than a TUN read batch
- 3a0e66c Merge sagernet/sing-tun cb941cc824bf (v0.9.7-0.20261109145621-cb941cc824bf, the sing-box stable pin of 2026-11-10) into lx
- 1d66398 Fix auto-redirect overwriting marks of other programs
- 65f9c2a Fix nftables flush failing with ENOBUFS on large rulesets
- 1c2bf98 Fix auto-redirect reject on Linux before 5.9
- 7ae968b Fix strict route rejecting own ICMPv6 with auto-redirect
- dfc3edb Report the kernel requirement of nftables auto-redirect
- 8e272a1 Fix auto-redirect failing without nft_fib or nft_queue modules
- 78e734e Fix uid rules silently ignored on Linux before 4.10
- 5138715 Merge sagernet/sing-tun 78e734ea0994 (v0.9.7-0.20261114080500-78e734ea0994, the sing-box stable pin of 2026-11-14) into lx
- e7af358 Fix unbounded ICMP sockets in ping port
- 16ce82e Fix auto-redirect not capturing traffic marked by other programs
- 092ddc1 Fix auto-redirect routing replies of tun flows out directly
- 294efec Fix auto-redirect not hijacking DNS from link-local sources
- ce427b7 Merge sagernet/sing-tun 294efeca1ba7 (v0.9.7-0.20261117043832-294efeca1ba7, the sing-box stable pin of 2026-11-23) into lx
- 0f4b046 Remove DNS server change detection from default interface monitor
- dfb4a97 Fix ICMP flows published before attaching to tracker in gvisor stack
- 7961214 Fix system stack looping packets of unknown protocols
- 3675361 Fix TCP sessions closed by RST reopened by late FIN in system stack NAT
- 9277f93 Fix system stack TCP sessions expiring on the UDP timeout
- cbdec1b Fix auto-redirect marks clashing with other programs
- 63a3cee Fix auto-redirect DNS hijack loop and link-local DNS redirect
- 111dc3d Fix strict_route rejecting local traffic of the disabled family
- ca894db Fix panic on IPv4-only /32 tun address with DNS enabled
- ce11438 Ignore unsupported TUN UDP offload
- 17ed9a7 Fix auto-redirect resetting bypassed TCP connections picked up mid-stream
- 8e45dda Fix interface monitor overhead with large routing tables
- 4aac76d Fix default interface detection with multipath or blackhole default routes
- 9c1abb5 Refresh UDP NAT sessions on replies
- ba4c6ed Fix ICMP forwarder answering pings it cannot forward
- 27fb37e Fix system stack TCP keepalive probes every 15 seconds
- 6736ad2 Enable IP forwarding for auto-redirect
- 725b9b9 Fix lint errors
- 53e0731 Merge sagernet/sing-tun 725b9b9a17ff (v0.9.7-0.20261125154220-725b9b9a17ff, the sing-box stable pin of 2026-11-25) into lx
- adc31e2 Disable DNS over TLS on the TUN link for systemd-resolved
- 9204da0 Merge sagernet/sing-tun adc31e26d330 (v0.9.7-0.20261126024553-adc31e26d330, the sing-box stable pin of 2026-11-26) into lx
- 0ec7ffa Keep forwarding sysctls enabled after auto-redirect close
- 7247a83 Fix auto-redirect forwarded packets dropped by rp_filter
- 3281352 Merge sagernet/sing-tun 7247a83ce02d (v0.9.7-0.20261129041447-7247a83ce02d, the sing-box stable pin of 2026-11-29) into lx
- 92e253b lx/040: keep the TCP listener through descriptor exhaustion
- e2a9a87 Fix auto-redirect default marks and mark masks on Linux
- 14a10cb Fix auto-redirect link-local DNS destination and address set precedence
- f2ddcd3 Fix Darwin interface state monitoring and export InterfaceChanged
- ffa64c2 Keep weak host send disabled after TUN close on Windows
- dcdf1d3 Share unconnected ICMP sockets per address family in ping port
- 47e46b7 Merge sagernet/sing-tun dcdf1d3ba7de (v0.9.7-0.20261130044644-dcdf1d3ba7de, the sing-box v1.14.7 pin) into lx
- a7cbc75 lx: restore rp_filter after auto-redirect close
- fe7934b Fix auto-redirect DNS hijack bypassed by route address rules
- 5ecc80f Fix UDP NAT dropping bursts and losing backpressure
- 411ec97 Fix panic when enabling GSO on Linux TUN without IFF_VNET_HDR
- 4fd1bfc Fix external TUN file descriptor handling on Linux
- 35c4fa5 Fix IFF_VNET_HDR detection for external Linux TUN descriptors
- 907a5bc Merge sagernet/sing-tun 35c4fa56c3e7 (v0.9.7-0.20261207093654-35c4fa56c3e7, the sing-box stable pin of 2026-12-07) into lx
- 895d485 lx: log the rp_filter save and restore of auto-redirect
- 076c8b8 Fix darwin scoped route removal deleting routes of other interfaces
- 9920e84 Fix darwin auto route missing IPv6 interface prefix
- cab9bc0 Merge sagernet/sing-tun 9920e8469dfc (v0.9.7-0.20261210153310-9920e8469dfc, the sing-box stable pin of 2026-12-10) into lx
- 6f54083 Fix system stack TCP NAT retaining memory after sessions expire
- f7b8233 Fix system stack TCP connection leaks on missing NAT sessions
- d9a8db2 Fix persistent flow rejection after NAT port exhaustion
- 8d3879e Restore IPv4 reverse path filtering when auto-redirect closes
- 9382563 Revert "Restore IPv4 reverse path filtering when auto-redirect closes"
- 57b9a48 Reclaim expired forward mappings on NAT port exhaustion
- dc468b4 Avoid scanning all forward flows on NAT port exhaustion
- f932241 Preserve authenticated users in gVisor flows
- 475c580 Merge sagernet/sing-tun f9322412d883 (v0.9.7-0.20261213145835-f9322412d883, the sing-box stable pin of 2026-12-13) into lx
- 2afbf1c Fix flow tables retaining memory after connection peaks
- 247f635 Revert "Preserve authenticated users in gVisor flows"
- 72d5a0b Fix reverse NAT tables retaining memory after connection peaks
- 382ff0b Merge sagernet/sing-tun 72d5a0b1f096 into lx
- 26306a0 lx: rp_filter — do not count the own TUN, so the trace of a killed run is logged
- bd93f7e Implement fully functional auto redirect for Android
- aeb6be6 Fix lint errors
- d79fab7 Add NEON checksum for arm64
- b9932f5 Keep the forward packet network header as a byte slice
- f8867f1 Drop IPv6 packets carrying extension headers from the forward dispatcher
- 2cea728 Raise the utun receive buffer and derive the pending packet limit from it
- 1a44567 Add go stack
- 50700c0 Fix go stack
- b73837d Mark Android bypass routes as static to keep them out of NetworkStack
- 8d5ad4b Rework go conn concurrency
- d13c2bb Add userspace API and improve qdisc for stack
- 5660c2c Fix iptables DNS hijack skipped by input connmark
- 3e3f509 Refactor go stack memory
- 7d771ed Fix Android VPNService kernel bypass
- 21016bd Exit go stack engine on unrecoverable read errors
- 7983cec Add ICMP error builder and IP transport protocol helper
- 577fba2 Fix auto-redirect interfering with bridge
- 19df5a7 Add per-destination outbound queues to memory tun
- 9281693 Fix zero UDP checksum in checksum completion
- 0f337b8 Avoid allocations in checksum paths
- f779008 Optimize header and NAT checksums
- b67af45 Fix packet splice reads on darwin
- 59a5fa5 Fix protocol input validation
- 531cc04 Add Options.AutoRedirectOutputMarkOrDefault
- 505faca Rework forward NAT with UDP mapping and fragment support
- 55decee Batch loopback hairpin writes in go stack
- 70de72c Add blocking inbound write to memory tun
- 32bc2fe Judge flows without blocking packet processing
- 2e47518 Fix redirect port reject for TPROXY connections
- 55c7bb5 Fix packets dropped after closing forward flows
- 7ac0256 Add routed port support
- 02095c3 Merge SagerNet/sing-tun 7ac0256fa09d into lx-1.15
- 735e80a Implement fully functional auto redirect for Android
- 02cfffa Fix lint errors
- 6bf5133 Add NEON checksum for arm64
- 8b60edd Keep the forward packet network header as a byte slice
- 3c6a222 Drop IPv6 packets carrying extension headers from the forward dispatcher
- 6351378 Raise the utun receive buffer and derive the pending packet limit from it
- f29641b Add go stack
- 3bfe466 Fix go stack
- e4b389f Mark Android bypass routes as static to keep them out of NetworkStack
- 25ac2ab Rework go conn concurrency
- a53540d Add userspace API and improve qdisc for stack
- e8f7386 Fix iptables DNS hijack skipped by input connmark
- 28528e4 Refactor go stack memory
- bd0c3bf Fix Android VPNService kernel bypass
- b1e8644 Exit go stack engine on unrecoverable read errors
- 46050ab Add ICMP error builder and IP transport protocol helper
- 1cc248f Fix auto-redirect interfering with bridge
- b0d3f8b Add per-destination outbound queues to memory tun
- 4d09ffb Fix zero UDP checksum in checksum completion
- 8f62a41 Avoid allocations in checksum paths
- bf0af62 Optimize header and NAT checksums
- 216351f Fix packet splice reads on darwin
- 3532fbd Fix protocol input validation
- fec0058 Add Options.AutoRedirectOutputMarkOrDefault
- 37a6966 Rework forward NAT with UDP mapping and fragment support
- 00fc7f2 Batch loopback hairpin writes in go stack
- 81c79cb Add blocking inbound write to memory tun
- a4b562c Judge flows without blocking packet processing
- a936cc5 Fix redirect port reject for TPROXY connections
- 2c5c7b3 Fix packets dropped after closing forward flows
- 4b38f83 Add routed port support
- b091626 Fix go stack UDP replies sharing a single IPv4 ID
- 916240b Fix auto redirect capturing flows to local addresses with iptables
- 4f879c2 Fix auto redirect not routing replies of tun flows back into tun
- d42b35f Fix redirected connections hanging after auto-redirect close
- 79ed065 Fix go stack resetting connections on tun write ENOBUFS
- 3b8ccd9 Merge SagerNet/sing-tun 79ed0653fdc6 (v0.9.7-0.20261109145802-79ed0653fdc6, the sing-box testing pin of 2026-11-10) into lx-1.15
- 5f28bad Implement fully functional auto redirect for Android
- 1387ff6 Fix lint errors
- 64e5a33 Add NEON checksum for arm64
- f4456b9 Keep the forward packet network header as a byte slice
- e86e58a Drop IPv6 packets carrying extension headers from the forward dispatcher
- ca1e6be Raise the utun receive buffer and derive the pending packet limit from it
- 7417471 Add go stack
- e5c595b Fix go stack
- a38a0ab Mark Android bypass routes as static to keep them out of NetworkStack
- 2b8cf65 Rework go conn concurrency
- e2779ba Add userspace API and improve qdisc for stack
- fff6dbe Fix iptables DNS hijack skipped by input connmark
- 9fbd68a Refactor go stack memory
- f475e5b Fix Android VPNService kernel bypass
- 8f3b634 Exit go stack engine on unrecoverable read errors
- 21eaa5b Add ICMP error builder and IP transport protocol helper
- 06ae25a Fix auto-redirect interfering with bridge
- 4d196be Add per-destination outbound queues to memory tun
- e466195 Fix zero UDP checksum in checksum completion
- 48c04ef Avoid allocations in checksum paths
- 53c746e Optimize header and NAT checksums
- 49ccf0b Fix packet splice reads on darwin
- ee2e114 Fix protocol input validation
- 9d81f76 Add Options.AutoRedirectOutputMarkOrDefault
- d495096 Rework forward NAT with UDP mapping and fragment support
- b094599 Batch loopback hairpin writes in go stack
- a546eff Add blocking inbound write to memory tun
- 7aaf65c Judge flows without blocking packet processing
- b6f3f5e Fix redirect port reject for TPROXY connections
- 488b53a Fix packets dropped after closing forward flows
- 25e798a Add routed port support
- 275a476 Fix go stack UDP replies sharing a single IPv4 ID
- 1b49f15 Fix auto redirect capturing flows to local addresses with iptables
- ec94453 Fix auto redirect not routing replies of tun flows back into tun
- c2e8d1a Fix redirected connections hanging after auto-redirect close
- 38f31a2 Fix go stack resetting connections on tun write ENOBUFS
- 7d7649e Fix Android kernel bypass NAT skipped after vendor mark rewrite
- 010332d Fix auto-redirect overwriting marks of other programs
- bcbc8d2 Fix auto-redirect reject on Linux before 5.9
- 5d1132d Fix strict route rejecting own ICMPv6 with auto-redirect
- 8855883 Fall back to iptables when nftables lacks inet nat
- e51634c Fix auto-redirect failing without nft_fib or nft_queue modules
- 40bd6cf Fix uid rules silently ignored on Linux before 4.10
- 2770588 Merge SagerNet/sing-tun 40bd6cff5647 (v0.9.7-0.20261114080632-40bd6cff5647, the sing-box testing pin of 2026-11-14) into lx-1.15
- 3834fc5 Implement fully functional auto redirect for Android
- 21437be Fix lint errors
- d895b17 Add NEON checksum for arm64
- 1385941 Keep the forward packet network header as a byte slice
- b407b45 Drop IPv6 packets carrying extension headers from the forward dispatcher
- f13af60 Raise the utun receive buffer and derive the pending packet limit from it
- c8449c5 Add go stack
- 40d2a27 Fix go stack
- da335db Mark Android bypass routes as static to keep them out of NetworkStack
- 7d2ae6b Rework go conn concurrency
- 0b8305b Add userspace API and improve qdisc for stack
- 8a07289 Fix iptables DNS hijack skipped by input connmark
- 16e2b4f Refactor go stack memory
- b01fcde Fix Android VPNService kernel bypass
- 997cb2b Exit go stack engine on unrecoverable read errors
- 42064c3 Add ICMP error builder and IP transport protocol helper
- b16e3fd Fix auto-redirect interfering with bridge
- 864eef7 Add per-destination outbound queues to memory tun
- 268687f Fix zero UDP checksum in checksum completion
- 6344eac Avoid allocations in checksum paths
- 8b47ea4 Optimize header and NAT checksums
- 3f30824 Fix packet splice reads on darwin
- cdfc49c Fix protocol input validation
- 0891a88 Add Options.AutoRedirectOutputMarkOrDefault
- 5ef8856 Rework forward NAT with UDP mapping and fragment support
- 5691b48 Batch loopback hairpin writes in go stack
- b907f55 Add blocking inbound write to memory tun
- b129794 Judge flows without blocking packet processing
- 6dda715 Fix redirect port reject for TPROXY connections
- 7d00de9 Fix packets dropped after closing forward flows
- b0e8dce Add routed port support
- e512c87 Fix go stack UDP replies sharing a single IPv4 ID
- 96039d1 Fix auto redirect capturing flows to local addresses with iptables
- 7d5dff7 Fix auto redirect not routing replies of tun flows back into tun
- 7921d7f Fix redirected connections hanging after auto-redirect close
- 5f58b46 Fix go stack resetting connections on tun write ENOBUFS
- c8ccd97 Fix Android kernel bypass NAT skipped after vendor mark rewrite
- f75ad1e Fix auto-redirect overwriting marks of other programs
- 9f72f04 Fix auto-redirect reject on Linux before 5.9
- d15bb42 Fix strict route rejecting own ICMPv6 with auto-redirect
- 37be1cb Fall back to iptables when nftables lacks inet nat
- f445bed Fix auto-redirect failing without nft_fib or nft_queue modules
- dc14c99 Fix uid rules silently ignored on Linux before 4.10
- ba29531 Fix auto-redirect not capturing traffic marked by other programs
- 6dff86e Fix auto-redirect routing replies of tun flows out directly
- 6bde9ed Fix auto-redirect not hijacking DNS from link-local sources
- 4486c14 Fix splice scratch vectors pointing into unmapped slabs
- 0c06833 Merge SagerNet/sing-tun 4486c14ba472 (v0.9.7-0.20261119022030-4486c14ba472, the sing-box testing pin of 2026-11-19) into lx-1.15
- c688187 Implement fully functional auto redirect for Android
- c6347ef Fix lint errors
- 30ca7a8 Add NEON checksum for arm64
- 0bec597 Keep the forward packet network header as a byte slice
- 0048ff0 Drop IPv6 packets carrying extension headers from the forward dispatcher
- adfa6b6 Raise the utun receive buffer and derive the pending packet limit from it
- 3f43539 Add go stack
- 996c584 Fix go stack
- b68530f Mark Android bypass routes as static to keep them out of NetworkStack
- a05c572 Rework go conn concurrency
- 3ddb9ce Add userspace API and improve qdisc for stack
- 4d57a64 Fix iptables DNS hijack skipped by input connmark
- 1aa13a0 Refactor go stack memory
- 96f44fb Fix Android VPNService kernel bypass
- 3fa7bc7 Exit go stack engine on unrecoverable read errors
- 55f9969 Add ICMP error builder and IP transport protocol helper
- 23c8ba8 Fix auto-redirect interfering with bridge
- 940fc23 Add per-destination outbound queues to memory tun
- 20bde73 Fix zero UDP checksum in checksum completion
- d1c95f0 Avoid allocations in checksum paths
- 8bce75f Optimize header and NAT checksums
- 3ae80b4 Fix packet splice reads on darwin
- 6062c42 Fix protocol input validation
- 53dc9bb Add Options.AutoRedirectOutputMarkOrDefault
- 276569d Rework forward NAT with UDP mapping and fragment support
- 9d50a7d Batch loopback hairpin writes in go stack
- 8bd2344 Add blocking inbound write to memory tun
- eaf7241 Judge flows without blocking packet processing
- 3f00021 Fix redirect port reject for TPROXY connections
- 6f8d653 Fix packets dropped after closing forward flows
- 9ecea9c Add routed port support
- 10c39ee Fix go stack UDP replies sharing a single IPv4 ID
- 2130bd0 Fix auto redirect capturing flows to local addresses with iptables
- a2229f7 Fix auto redirect not routing replies of tun flows back into tun
- 2cd1b72 Fix redirected connections hanging after auto-redirect close
- c8c2517 Fix go stack resetting connections on tun write ENOBUFS
- 80a169d Fix Android kernel bypass NAT skipped after vendor mark rewrite
- 15db14c Fix auto-redirect overwriting marks of other programs
- 8f7bf5f Fix auto-redirect reject on Linux before 5.9
- 93da2de Fix strict route rejecting own ICMPv6 with auto-redirect
- 3f416b1 Fall back to iptables when nftables lacks inet nat
- 40fa683 Fix auto-redirect failing without nft_fib or nft_queue modules
- b4a871d Fix uid rules silently ignored on Linux before 4.10
- 2bfd951 Fix auto-redirect not capturing traffic marked by other programs
- 4e60fda Fix auto-redirect routing replies of tun flows out directly
- 15a481c Fix auto-redirect not hijacking DNS from link-local sources
- 1ad481b Fix splice scratch vectors pointing into unmapped slabs
- 36451cb Add native socket poller, Ethernet framing, and virtio offload to memory tun
- 771ddb6 Apply BufferProfile to engine, ring, and NAT capacities
- 92ecf44 Fix system stack UDP writer ignoring headroom of downstream buffers
- 8af120c Fix go stack publishing UDP tracker before attaching flow
- 4c3e941 Fix go stack reassembling fragments of forwarded flows
- efcbbb7 Fix go stack keeping references into released read and arena buffers
- cd0028c Fix go stack engine sleeping on recoverable read errors
- c6879a9 Fix go stack resetting connections on tun write ENOMEM
- 8c4b006 Fix auto-redirect marks clashing with other programs
- 0602789 Fix iptables auto-redirect keeping foreign mark bits on Linux
- dbc84e4 Fix auto-redirect DNS hijack loop and link-local DNS redirect
- 341f60d Fix strict_route rejecting local traffic of the disabled family
- 922af3f Fix ICMP forwarder answering pings it cannot forward
- 2d1070e Fix auto-redirect resetting bypassed TCP connections picked up mid-stream
- 1217329 Refresh UDP NAT sessions on replies
- 2e93ae4 Fix iptables strict route rejecting the disabled family with port unreachable
- 9dfbf14 Merge sagernet/sing-tun 2e93ae4ab5ab (v0.9.7-0.20261125154233-2e93ae4ab5ab, the sing-box testing pin of 2026-11-26) into lx-1.15
- 1c08d61 Fix keepalive test tripping Linux out-of-window ACK rate limit
- 0325b70 Fix Windows packet mapping test blocked by inbound firewall
- 24464fe Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer
- e579cfa Merge sagernet/sing-tun 24464fedf70b (v0.9.7-0.20261125222744-24464fedf70b, the sing-box testing pin of 2026-11-26) into lx-1.15
- e6ac4c4 Implement fully functional auto redirect for Android
- a50927f Fix lint errors
- e97a563 Add NEON checksum for arm64
- 48764ef Keep the forward packet network header as a byte slice
- 67bbb44 Drop IPv6 packets carrying extension headers from the forward dispatcher
- 24fb0bf Raise the utun receive buffer and derive the pending packet limit from it
- 66ebdac Add go stack
- 25a99ff Fix go stack
- 555c958 Mark Android bypass routes as static to keep them out of NetworkStack
- 3387921 Rework go conn concurrency
- 50f60db Add userspace API and improve qdisc for stack
- a777042 Fix iptables DNS hijack skipped by input connmark
- 576c268 Refactor go stack memory
- abba4e5 Fix Android VPNService kernel bypass
- 4210bba Exit go stack engine on unrecoverable read errors
- 565b696 Add ICMP error builder and IP transport protocol helper
- c7739f2 Fix auto-redirect interfering with bridge
- f035836 Add per-destination outbound queues to memory tun
- ab5997f Fix zero UDP checksum in checksum completion
- e44e3bb Avoid allocations in checksum paths
- bb94553 Optimize header and NAT checksums
- f0c4015 Fix packet splice reads on darwin
- 0a4d519 Fix protocol input validation
- c382524 Add Options.AutoRedirectOutputMarkOrDefault
- 17c27a5 Rework forward NAT with UDP mapping and fragment support
- b3a9a6f Batch loopback hairpin writes in go stack
- a82aa45 Add blocking inbound write to memory tun
- 70d29be Judge flows without blocking packet processing
- 756db6d Fix redirect port reject for TPROXY connections
- 6caf12f Fix packets dropped after closing forward flows
- cc5ccea Add routed port support
- 1489b16 Fix go stack UDP replies sharing a single IPv4 ID
- 07553f3 Fix auto redirect capturing flows to local addresses with iptables
- 638db81 Fix auto redirect not routing replies of tun flows back into tun
- f140e12 Fix redirected connections hanging after auto-redirect close
- ea6b982 Fix go stack resetting connections on tun write ENOBUFS
- f1f28eb Fix Android kernel bypass NAT skipped after vendor mark rewrite
- f423a2a Fix auto-redirect overwriting marks of other programs
- d12f1fb Fix auto-redirect reject on Linux before 5.9
- 8cf8c8f Fix strict route rejecting own ICMPv6 with auto-redirect
- 4941783 Fall back to iptables when nftables lacks inet nat
- 74770cc Fix auto-redirect failing without nft_fib or nft_queue modules
- b0bcdb3 Fix uid rules silently ignored on Linux before 4.10
- 0076662 Fix auto-redirect not capturing traffic marked by other programs
- 1ebe3ec Fix auto-redirect routing replies of tun flows out directly
- 35b1e33 Fix auto-redirect not hijacking DNS from link-local sources
- edf1331 Fix splice scratch vectors pointing into unmapped slabs
- cac3717 Add native socket poller, Ethernet framing, and virtio offload to memory tun
- d0b833e Apply BufferProfile to engine, ring, and NAT capacities
- 7bdf49e Fix system stack UDP writer ignoring headroom of downstream buffers
- c00114b Fix go stack publishing UDP tracker before attaching flow
- af48c54 Fix go stack reassembling fragments of forwarded flows
- a92a8c6 Fix go stack keeping references into released read and arena buffers
- 6ef118d Fix go stack engine sleeping on recoverable read errors
- ed100b4 Fix go stack resetting connections on tun write ENOMEM
- cd5de22 Fix auto-redirect marks clashing with other programs
- 45af1d5 Fix iptables auto-redirect keeping foreign mark bits on Linux
- e6e374c Fix auto-redirect DNS hijack loop and link-local DNS redirect
- f8acfec Fix strict_route rejecting local traffic of the disabled family
- 6e27b55 Fix ICMP forwarder answering pings it cannot forward
- 180752e Fix auto-redirect resetting bypassed TCP connections picked up mid-stream
- fdb715e Refresh UDP NAT sessions on replies
- f296473 Fix iptables strict route rejecting the disabled family with port unreachable
- 775f340 Fix keepalive test tripping Linux out-of-window ACK rate limit
- d31572f Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer
- 25c422c Add OpenUDPSession to Go stack
- 9a218c0 Disable Windows firewall before running tests in CI
- 0b9017b Pass control function directly to ping.NewPort
- 03e4aa3 Fix auto-redirect default marks and mark masks
- 6d94fb1 Unify auto-redirect route address sets by family and rewrite hijacked DNS destinations
- e88f9e6 Support forwarding UDP multicast in Go stack
- 161dc60 Fix auto-redirect DNS hijack bypassed by route address filters
- ac541cf Fix Android auto-redirect dropping bypassed replies under lockdown VPN
- 83ca745 Apply UDP NAT backpressure to go stack
- decb069 Handle external Linux TUN descriptors in go stack
- ca9d200 Merge sagernet/sing-tun decb0699c650 (v0.9.7-0.20261207094018-decb0699c650, the sing-box testing pin of 2026-12-07) into lx-1.15
- 1d3bd3b lx/040: keep the TCP listener through descriptor exhaustion
- 49887af lx: restore rp_filter after auto-redirect close
- 7e38043 lx: log the rp_filter save and restore of auto-redirect
- 7934284 Merge sagernet/sing-tun 9920e8469dfc (v0.9.7-0.20261210153310-9920e8469dfc, the sing-box stable pin of 2026-12-10) into lx-1.15
- 69aa78a Implement fully functional auto redirect for Android
- 60db0a3 Fix lint errors
- 94fd469 Add NEON checksum for arm64
- 72d914b Keep the forward packet network header as a byte slice
- ed1622c Drop IPv6 packets carrying extension headers from the forward dispatcher
- eb9f53b Raise the utun receive buffer and derive the pending packet limit from it
- 575d3f5 Add go stack
- b3ea8ff Fix go stack
- 7bb21ee Mark Android bypass routes as static to keep them out of NetworkStack
- 0b3b4cd Rework go conn concurrency
- c63e884 Add userspace API and improve qdisc for stack
- b252531 Fix iptables DNS hijack skipped by input connmark
- 31385ba Refactor go stack memory
- 485a0a5 Fix Android VPNService kernel bypass
- 59a8641 Exit go stack engine on unrecoverable read errors
- ff308f9 Add ICMP error builder and IP transport protocol helper
- 7694a1e Fix auto-redirect interfering with bridge
- e051451 Add per-destination outbound queues to memory tun
- 96d376d Fix zero UDP checksum in checksum completion
- 335576b Avoid allocations in checksum paths
- 7a16069 Optimize header and NAT checksums
- cc4edee Fix packet splice reads on darwin
- 35fe63f Fix protocol input validation
- 85936a1 Add Options.AutoRedirectOutputMarkOrDefault
- b837b92 Rework forward NAT with UDP mapping and fragment support
- f32bbf7 Batch loopback hairpin writes in go stack
- 163dae5 Add blocking inbound write to memory tun
- ace3758 Judge flows without blocking packet processing
- c5f45ca Fix redirect port reject for TPROXY connections
- ae5f847 Fix packets dropped after closing forward flows
- 07e657d Add routed port support
- 6a6cd08 Fix go stack UDP replies sharing a single IPv4 ID
- e077368 Fix auto redirect capturing flows to local addresses with iptables
- b154c92 Fix auto redirect not routing replies of tun flows back into tun
- 24e827c Fix redirected connections hanging after auto-redirect close
- 4e6cb4f Fix go stack resetting connections on tun write ENOBUFS
- 820b404 Fix Android kernel bypass NAT skipped after vendor mark rewrite
- 5960b0b Fix auto-redirect overwriting marks of other programs
- 3df0023 Fix auto-redirect reject on Linux before 5.9
- 03da417 Fix strict route rejecting own ICMPv6 with auto-redirect
- 88c16b6 Fall back to iptables when nftables lacks inet nat
- d086728 Fix auto-redirect failing without nft_fib or nft_queue modules
- 06f4aa6 Fix uid rules silently ignored on Linux before 4.10
- 4de2db9 Fix auto-redirect not capturing traffic marked by other programs
- 540eb99 Fix auto-redirect routing replies of tun flows out directly
- 680e078 Fix auto-redirect not hijacking DNS from link-local sources
- 429f530 Fix splice scratch vectors pointing into unmapped slabs
- aa2eb8d Add native socket poller, Ethernet framing, and virtio offload to memory tun
- f730acf Apply BufferProfile to engine, ring, and NAT capacities
- 79477de Fix system stack UDP writer ignoring headroom of downstream buffers
- 27729ba Fix go stack publishing UDP tracker before attaching flow
- abc0210 Fix go stack reassembling fragments of forwarded flows
- e4cf0b3 Fix go stack keeping references into released read and arena buffers
- 1ada5b5 Fix go stack engine sleeping on recoverable read errors
- 6a45174 Fix go stack resetting connections on tun write ENOMEM
- 05c7fac Fix auto-redirect marks clashing with other programs
- f12c345 Fix iptables auto-redirect keeping foreign mark bits on Linux
- 5e1df50 Fix auto-redirect DNS hijack loop and link-local DNS redirect
- 01c4059 Fix strict_route rejecting local traffic of the disabled family
- 8386a8d Fix ICMP forwarder answering pings it cannot forward
- 868bf0d Fix auto-redirect resetting bypassed TCP connections picked up mid-stream
- 8195cda Refresh UDP NAT sessions on replies
- b0a96b5 Fix iptables strict route rejecting the disabled family with port unreachable
- d3874ff Fix keepalive test tripping Linux out-of-window ACK rate limit
- 48c9d39 Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer
- 7271da4 Add OpenUDPSession to Go stack
- 5283f7f Disable Windows firewall before running tests in CI
- ae7bf18 Pass control function directly to ping.NewPort
- 684ae74 Fix auto-redirect default marks and mark masks
- 158d539 Unify auto-redirect route address sets by family and rewrite hijacked DNS destinations
- cad52e2 Support forwarding UDP multicast in Go stack
- 10ee15e Fix auto-redirect DNS hijack bypassed by route address filters
- d2eb870 Fix Android auto-redirect dropping bypassed replies under lockdown VPN
- 5a8140b Apply UDP NAT backpressure to go stack
- 0cfbe97 Handle external Linux TUN descriptors in go stack
- 5f062b6 Add flow inspector to go stack
- 0aaab12 Merge sagernet/sing-tun 5f062b671157 (v0.9.7-0.20261210153315-5f062b671157, the sing-box v1.15.0-beta.1 pin) into lx-1.15
- f2db1d1 lx/186: close a half-closed spliced connection after 2 minutes idle
- 9830d3a lx/186: tell a clean close from a reset by SO_ERROR
- 7e0bc31 lx/186: reset a half-closed splice whose read stalled
- 1666eee lx/186: take in the acknowledged tail right after arming
- 5c7e94d Implement fully functional auto redirect for Android
- f3122f4 Fix lint errors
- 17d6793 Add NEON checksum for arm64
- ebe48dd Keep the forward packet network header as a byte slice
- 50503ce Drop IPv6 packets carrying extension headers from the forward dispatcher
- 32f63c7 Raise the utun receive buffer and derive the pending packet limit from it
- d9b3582 Add go stack
- 3514dc7 Fix go stack
- 82fe202 Mark Android bypass routes as static to keep them out of NetworkStack
- 232ac9b Rework go conn concurrency
- 78139c6 Add userspace API and improve qdisc for stack
- de2a6ce Fix iptables DNS hijack skipped by input connmark
- d3e3c72 Refactor go stack memory
- 03f7e8f Fix Android VPNService kernel bypass
- 191e85a Exit go stack engine on unrecoverable read errors
- 8f0d6b3 Add ICMP error builder and IP transport protocol helper
- 4193e64 Fix auto-redirect interfering with bridge
- 7ed806d Add per-destination outbound queues to memory tun
- 67614cd Fix zero UDP checksum in checksum completion
- 70f3d13 Avoid allocations in checksum paths
- d0a2a2f Optimize header and NAT checksums
- 970b010 Fix packet splice reads on darwin
- 1ba0811 Fix protocol input validation
- b14bd38 Add Options.AutoRedirectOutputMarkOrDefault
- b41c0ee Rework forward NAT with UDP mapping and fragment support
- ce1d71e Batch loopback hairpin writes in go stack
- df55f36 Add blocking inbound write to memory tun
- b32cd08 Judge flows without blocking packet processing
- ba95e0c Fix redirect port reject for TPROXY connections
- 17eb102 Fix packets dropped after closing forward flows
- c504a90 Add routed port support
- 7d486cb Fix go stack UDP replies sharing a single IPv4 ID
- fab73da Fix auto redirect capturing flows to local addresses with iptables
- fc37608 Fix auto redirect not routing replies of tun flows back into tun
- f429aad Fix redirected connections hanging after auto-redirect close
- 7a7d167 Fix go stack resetting connections on tun write ENOBUFS
- b743258 Fix Android kernel bypass NAT skipped after vendor mark rewrite
- a916a1d Fix auto-redirect overwriting marks of other programs
- 94d2b4e Fix auto-redirect reject on Linux before 5.9
- bf8c30b Fix strict route rejecting own ICMPv6 with auto-redirect
- 14580dc Fall back to iptables when nftables lacks inet nat
- b3d5973 Fix auto-redirect failing without nft_fib or nft_queue modules
- ba7fad2 Fix uid rules silently ignored on Linux before 4.10
- fa0fbf8 Fix auto-redirect not capturing traffic marked by other programs
- ba6e183 Fix auto-redirect routing replies of tun flows out directly
- 88eca46 Fix auto-redirect not hijacking DNS from link-local sources
- d5d8960 Fix splice scratch vectors pointing into unmapped slabs
- 2198ff5 Add native socket poller, Ethernet framing, and virtio offload to memory tun
- c8ca7f4 Apply BufferProfile to engine, ring, and NAT capacities
- 29725ca Fix system stack UDP writer ignoring headroom of downstream buffers
- 44d7c07 Fix go stack publishing UDP tracker before attaching flow
- d61abfd Fix go stack reassembling fragments of forwarded flows
- 885c2bd Fix go stack keeping references into released read and arena buffers
- bd217d1 Fix go stack engine sleeping on recoverable read errors
- cc70d46 Fix go stack resetting connections on tun write ENOMEM
- 4fe325b Fix auto-redirect marks clashing with other programs
- 777ecad Fix iptables auto-redirect keeping foreign mark bits on Linux
- 57e8d5a Fix auto-redirect DNS hijack loop and link-local DNS redirect
- 889be81 Fix strict_route rejecting local traffic of the disabled family
- c2bf59a Fix ICMP forwarder answering pings it cannot forward
- bd37217 Fix auto-redirect resetting bypassed TCP connections picked up mid-stream
- 03dd888 Refresh UDP NAT sessions on replies
- 29d94aa Fix iptables strict route rejecting the disabled family with port unreachable
- 36a425b Fix keepalive test tripping Linux out-of-window ACK rate limit
- 158fb01 Fix darwin packet tests assuming IPv6 fragment ordering and default receive buffer
- 232eaf7 Add OpenUDPSession to Go stack
- 55a71ad Disable Windows firewall before running tests in CI
- 3afe58f Pass control function directly to ping.NewPort
- 0d0543b Fix auto-redirect default marks and mark masks
- 43db45b Unify auto-redirect route address sets by family and rewrite hijacked DNS destinations
- 2cb14f9 Support forwarding UDP multicast in Go stack
- 07f51d4 Fix auto-redirect DNS hijack bypassed by route address filters
- 410c6f4 Fix Android auto-redirect dropping bypassed replies under lockdown VPN
- 07d62ae Apply UDP NAT backpressure to go stack
- a79a382 Handle external Linux TUN descriptors in go stack
- 15e928c Add flow inspector to go stack
- 8cbd53b Fix Android VPN service routing for tethered clients
- 9b1f375 Fix forward NAT flow tables retaining memory after connection peaks
- fbff76d Extend gtcpip packet and neighbor discovery helpers
- 3745e39 Honor per-peer path MTU in the network stack
- f007fa4 Update TUN addresses and routes in place
- 1f4fbb5 Fix TCP dispatch loops in the Go stack
- 9bd8573 Merge sagernet/sing-tun 1f4fbb5fdec8 (v0.9.7-0.20261217104837-1f4fbb5fdec8, the sing-box testing pin of 2026-12-19) into lx-1.15
- f0b1f82 Fix lint failures and duplicate Go module cache restores
- 61fe5bd Fix IPv6 ping reads on Windows
- e96f28a Speed up and stabilize network integration tests
- aed5b13 Support direct frame TUN devices in the Go stack
- c167bca Fix stalled TCP relays after peer shutdown
- 61ccf53 Add build tag to load Wintun from the executable directory
- ebc7b80 Support interface routes, memory TUN buffers and batched UDP egress
- 0a662cd Support watching UDP egress members
- f52e750 Support batched packet reads on Windows
- aa5f3b3 Fix iptables auto-redirect hijacking replies and existing connections
- efb571f Fix iptables auto-redirect hijacking IPv6 DNS queries from the host to itself
- eb4f19f Fix lost data at the end of streams in the Go stack
- f85abee Fix stalled IPv6 connections with large MTU on Darwin
- 2358c9c Fix delayed dials before the peer MAC address is resolved
- e1bf750 Fix unstable SACK and CPU usage tests
- 2509219 Collect diagnostics on integration test failures
- 1dabe32 Fix large IPv6 UDP datagram loss on Darwin
- 45c4a39 Fix crash when forwarding hijacked IPv6 DNS packets
- 302c492 Fix IPv6 DNS hijack in iptables auto-redirect
- eec8477 Merge sagernet/sing-tun 302c4921e72c (v0.9.7-0.20261222125858-302c4921e72c, the sing-box testing pin of 2026-12-24) into lx-1.15-sync-20261224
- 133f683 lx: go stack — end the zero window probes a vanished peer does not answer
- bcbfab1 lx: go stack — how long the zero window probes last
- 0e4e315 lx: rp_filter — do not count the own TUN, so the trace of a killed run is logged

### sing-wireguard-lx

- 34e63e4 Initial commit
- 7d1ce27 Support per-peer delivery of unmatched WireGuard packets
- b7ad010 Fix packet loss when the outbound queue is full
- d60b035 Support UDP GSO and GRO on all sockets and registered I/O on Windows
- 260edbb lx: seams for AmneziaWG and WARP
- d97e92a lx: an endpoint may take the handshake response apart from data
- 7a63ea6 lx: a cookie reply keeps the bytes a layer put behind the type
- 0e99da1 lx: a handshake type of 0 on the wire is a type like any other
- 2ab0e3d lx: a suspend closes the sockets before it waits for the sends; the datagrams of a handshake go to one address; a listen forgives a missing address family only
- ac5d22e lx: a socket that is reopened keeps its port; the sessions of a suspended device can be dropped
- 2fa4e26 lx: a new socket repeats the initiation that waits for an answer; the self-heal, which has one to send, does not
- ea1d791 lx: only an initiation whose answer is lost is repeated, and the handshake gives up when it would have; one requested handshake after a new socket does not wait for the limit
- 3d1ce7d lx: an initiation cut by a new socket on the same port is repeated after 300 ms, not 5 seconds
- 495f88c lx: data that stays unanswered for a second after a new socket starts a handshake, once for a socket
- 5620c26 lx: a packet given while the socket is replaced goes out on one of the two; a handshake goes along with the first data on a new socket; an answer has a second before the initiation is repeated
- f30fcf9 lx: the replacement of a socket does not wait for a send that hangs; no lock on the way of a packet but the one that holds the socket; no handshake for a new socket in the same network while the session goes on; a sleep takes the mark of a new socket off

### sing-tailscale-lx

- aac6db6 Initial commit
- 954b5af Support per-connection Tailscale exit nodes
- 062206f Support UDP GSO, GRO and registered I/O for peer traffic
- 90dd15b Support per-node TLS configuration for DERP servers
- 146b283 Fix DERP map ignoring insecure certificate option
- ae3873d Fix slow DERP fallback when a node is unreachable
- 215da6d Fix exit node exposing local networks to peers
- 4015d3d Fix home DERP region flapping on STUN packet loss
- b8ee761 Fix peers unreachable via DERP due to missing home region
- 8ce7aa0 Fix handling of removed nodes and temporary control server rejections
- 8ef88e0 Fix auth key not used when re-registering nodes
- 22c0dd3 Fix DNS lookups for DERP nodes without a host name
- 7521a19 Fix DERP nodes with explicit addresses unreachable while DNS is unavailable
- 8fb2cf3 lx: diagnostics, login with a new key and a hook on received files
- a120868 lx: test of OnCreate
- 732dfa2 lx: a rejected auth key is among the warnings; a received file is listed with the ID of its sender
- 49660a4 lx: the ID of a sender is forgotten with its file

### utls-lx

- c567269 fix: use go 1.24 instead of 1.24.0
- a7bb5ea fix: prevent copying outer server name in inner
- dbca939 feat: generate different ecdhe key for pq key
- 5c20b85 feat: add TLS fingerprint chrome 133+ (draft)
- 0557f61 feat: support new codepoint in ECH
- 64d3e83 fix: malformed cookie payload
- 41ce3ba chore: add documentation
- 8464bdd feat: Implement Certificate Compression Algorithm
- 69c3729 feat: include a original byte field for certificateRequestMsgTLS13
- 5abccec refactor: only keeps the second approach and passes test in the same way with severHelloMsg and clientHelloMsg
- cbb1923 Update u_parrots.go
- 7bcdf24 Fix test data
- 8d029b9 Expose `serverHello` earlier in clientHandshake()
- 2d11d53 Export `Mlkem` and `MlkemEcdhe` in struct `KeySharePrivateKeys`
- be0c457 u_parrots.go: Minumum randomized TLS version 1.2
- 5490d70 feat: randomize minimum TLS version selection
- b8c41e9 feat: enhanced generateRandomizedSpec() with randomized keyShare and curveIDs
- 80dbaa4 refactor: rm unused cloudflare pq code
- d319820 refactor: use stdlib ech functions for grease ech
- ab37775 refactor: remove unused cf circl ech config
- a5511b3 fix: `PubServerHelloMsg.ServerShare` is not exported correctly
- 24bd1e0 fix: use AES in GREASE ECH for Chrome fingerprint
- 8fe0b08 fix: add missing padding extension for chrome 120
- 1ba92b0 Hide ALPN in ECH
- 65880c4 README: Fix incorrect link
- 4ad58d9 Expose ServerHello (un)marshal
- fc716b2 feat: add ff 148 spec and impl keyshare reuse
- ddebe39 fix: dont add unexported field
- aa6edf4 feat: add safari 26.3
- 8b159d9 crypto/tls: disable additional SSLv2 bogo tests
- e432235 all: use slices.Contains to simplify code
- 70def38 crypto/tls: document FIPS 140-3 mode behavior
- acdb801 crypto/tls: fix incorrect EncryptedClientHelloKey comment
- 3ac071d crypto/tls: improve ech parsing errors
- 47de581 crypto/tls: require EMS in FIPS 140-3 mode
- fe2ede9 crypto/tls: small bogo shim test tidying
- e9e3ed7 crypto/tls: reject empty TLS 1.3 session ticket
- 9cf27ea crypto/tls: run SkipNewSessionTicket bogo test
- 9c64bb5 crypto/tls: ignore TLS 1.3 user canceled alerts
- 8240c4c crypto/tls: support bogo -wait-for-debugger
- a056a55 crypto/tls: update GREASE-Server-TLS13 BoGo skip
- 72c2909 crypto/tls: align cert decode alert w/ BSSL
- 0d36914 crypto/tls: reject TLS 1.3 compat session ID in TLS 1.2
- 5094205 crypto/tls: allow P-521 in FIPS 140-3 mode and Go+BoringCrypto
- fdf7df4 crypto/tls: add ConnectionState.CurveID
- 7e88eb9 crypto/tls: clean up supported/default/allowed parameters
- 2e090b9 crypto/tls: relax native FIPS 140-3 mode
- b466731 crypto/tls/internal/fips140tls: use crypto/fips140
- be65dde crypto/tls: fix ECH compatibility
- 7724060 crypto/tls: add missing RUnlock in ticketKeys
- 50036e1 crypto/tls: use crypto/hkdf
- c07bd16 crypto/tls: add offered cipher suites to the handshake error
- 9039e1b crypto/tls: fix a testing deadlock that occurs on a TLS protocol error
- 177adaa crypto/tls: skip part of the test based on GOOS instead of GOARCH
- 1532716 crypto/internal/hpke: rename Receipient to Recipient
- 9120280 crypto/tls: use runtime.AddCleanup instead of runtime.SetFinalizer
- 1b23367 crypto/tls: add scheduler call to TestCertCache refcount timeout loop
- b902acb crypto/tls: use runtime.Gosched instead of time.After in TestCertCache
- 66ddf5a crypto/tls: use illegal param alert for bad compression
- aaf27ba crypto/tls: update TLS 1.3 client compression validation
- 38816c4 crypto/tls: err for unsupported point format configs
- 8d42058 crypto/tls: skip BadRSAClientKeyExchange-[4,5]
- 3365473 crypto/tls: enable more large record bogo tests
- 9718ee6 crypto/tls: fix TLS ‹1.3 client cert required alert
- 3eb74a5 crypto/tls: handle client hello version too high
- b8a9055 crypto/tls: fix bogo IgnoreClientVersionOrder skip reason
- 3a8b9c2 crypto/tls: replace custom intern cache with weak cache
- 0e880fe crypto/tls: add GetEncryptedClientHelloKeys
- f82ab19 crypto/tls: have servers prefer TLS 1.3 when supported
- 1666573 crypto/tls: verify server chooses advertised curve
- 4c06048 crypto/tls: delete dead code curveIDForCurve
- 7f8864d crypto/tls: match compression method alert across versions
- be7464f crypto/tls: enable BoGo DisabledCurve-HelloRetryRequest-TLS13
- e24b728 crypto/tls: update BoGo SessionID test skip reasons
- 7c3dc4e crypto/tls: don't advertise TLS 1.2-only sigAlgs in TLS 1.3
- 8266169 crypto/tls: disable SHA-1 signature algorithms in TLS 1.2
- aff60d2 crypto/tls: use decode alert for handshake msg unmarshal err
- 12ed2be crypto/tls: reject duplicate TLS 1.3 EncryptedExtensions
- 0d0d00a crypto/tls: signature_algorithms in CertificateRequest can't be empty
- a9f726f crypto/tls: enable signature algorithm BoGo tests (and fix two bugs)
- 4064318 crypto/tls: update bogo version
- 87a83d2 crypto/tls: ensure the ECDSA curve matches the signature algorithm
- 5a54793 crypto/tls: empty server_name conf. ext. from server
- 1cd2e41 crypto/tls: use standard chacha20-poly1305 cipher suite names
- ab8a9f1 crypto/tls: check if quic conn can send session ticket
- 5c4870e crypto/tls: fix quic comment typo
- 41b1260 crypto/tls: use hash.Cloner
- 9f68549 crypto/tls: use context.AfterFunc in handshakeContext
- 2b90a70 crypto: use clear built-in
- 4ed9452 all:  fix typos
- dbcf369 crypto/tls: quote protocols in ALPN error message
- f87d949 crypto/tls: rm marshalEncryptedClientHelloConfigList dead code
- 1aff74d crypto/tls: add flag to render HTML BoGo report
- b43bbcd crypto/tls: streamline BoGo testing w/ -bogo-local-dir
- 24ab43a all: replace calls to errors.As with errors.AsType
- f7604ee all: remove unnecessary loop variable copies in tests
- 2a4cbf1 crypto/tls: add BetterTLS test coverage
- f7bfc40 std,cmd: go fix -any std cmd
- 90795e1 crypto/x509: move BetterTLS suite from crypto/tls
- 0ae5aea std: fix printf("%q", int) mistakes
- 6eacc6b crypto/tls: add QUICErrorEvent
- a4264a9 crypto/internal/hpke: modularize API and support more ciphersuites
- 38240ff crypto/internal/hpke: separate KEM and PublicKey/PrivateKey interfaces
- 3dac251 crypto/tls: use inner hello for earlyData when using QUIC and ECH
- f0cba60 crypto/tls: expose HelloRetryRequest state
- dabb9c3 crypto/ecdsa: clean up ECDSA parsing and serialization paths
- eb2a2c5 crypto/hpke: expose crypto/internal/hpke
- 5afee90 crypto/tls: add SecP256r1/SecP384r1MLKEM1024 hybrid post-quantum key exchanges
- 〔略〕
- de64813 crypto,testing/cryptotest: ignore random io.Reader params, add SetGlobalRandom
- a3557b1 all: fix some comment issues
- 07eb9d4 crypto: clean up subprocess-spawning tests
- 590d34e crypto/tls: reject trailing messages after client/server hello
- 3c43796 [release-branch.go1.26] crypto/tls: don't copy auto-rotated session ticket keys in Config.Clone
- 9eb9ef0 crypto: use testenv.Executable(t) instead of os.Args[0] in tests
- 8175d2a crypto/tls: don't copy auto-rotated session ticket keys in Config.Clone
- 35ec5bf [release-branch.go1.26] all: merge master (2baa1d1) into release-branch.go1.26
- 0e3bd90 [release-branch.go1.26] Revert "crypto/tls: don't copy auto-rotated session ticket keys in Config.Clone"
- 6d07980 [release-branch.go1.26] crypto/tls: add verifiedChains expiration checking during resumption
- 1dcb033 [release-branch.go1.26] crypto/tls: check verifiedChains roots when resuming sessions
- 2cf02ea [release-branch.go1.26] crypto/tls: revalidate whole chain on resumption on Windows and macOS
- fd5128b [release-branch.go1.26] crypto/tls: document resumption behavior across Configs
- 1c3a4d1 [release-branch.go1.26] crypto/tls: avoid data race when canceling a QUICConn's Context
- ec54fa8 sync: merge changes from go 1.26.0
- 9104d1f fix: remove tests with tlssha1=1
- 98f1bbc fix: ech broken after sync
- 63aeec7 feat: add quic changes from stdlib
- 6d6e1c6 Add ML-KEM to supported groups
- 880e27d Merge branch 'add-pq-named-groups'
- ffd9d0f FEATURE GAP: VersionInformation GREASE value is not randomized to a valid GREASE pattern per-connection
- 23b1dac Feature Gap for QTP grease values
- 510ea00 feat: support PSK binder reprocessing on HelloRetryRequest
- d0ba706 Add AlwaysIncludePSK config option to force PSK extension inclusion
- 1892ef4 Add ConnectionMetrics to expose session ticket/PSK usage
- 6af3858 Fix race condition in loadSession with shared session cache
- 88ba76a Merge master into upd1.26 and resolve conn.go conflict
- 8f7be73 remove unused
- 257a23f add module_rename.py
- 53aa2a6 module rename
- 8750919 Revert "crypto/tls: replace custom intern cache with weak cache"
- dba6e90 Revert "crypto/tls: use runtime.AddCleanup instead of runtime.SetFinalizer"
- 05d2e68 skip hostname test
- d52bd80 change back to go1.20
- 7262977 replace internal/cpu
- 5293e88 replace crypto/hkdf
- d56b00d replace crypto/mlkem
- 9bcc0c8 replace crypto/hpke
- 8a54df9 replace crypto/fips140
- 8d1b807 replace slices
- 8c20b17 replace slices.Concat
- 572cab9 fix slices.Collect
- d925c7a replace context.AfterFunc
- 237b7ee replace crypto.SignMessage
- 344bda4 replace errors.AsType
- 647903f replace hash.Cloner
- d189622 replace wg.Go
- fd42da4 skip ECDSA test go‹1.24
- 618631f fix test on old version golang
- 095339d add session id generator for shadowtls
- fac21b1 remove deprecated EcdheKey (Defensive programming)
- 02986d0 add reality server
- 104cdfd support X25519MLKEM768 for reality server
- 〔略〕
- 845ad52 use X25519MLKEM768's data if X25519 doesn't exist in Client Hello for reality server
- d0dba67 add X25519MLKEM768 log for reality server
- ffb4d78 fix reality log
- 870cc23 fix config.Time not apply to reality server
- 462d7a2 remove ChaCha20-Poly1305 support for REALITY's session id auth
- ce5e7ff more test
- 055bbfb increase REALITY target TLS record buffer to 16 KiB
- 729153a lazy init reality server cert
- 058015f add .gitignore
- b0fc952 fix loong64 for internal/cpu
- 0401062 add jls support
- 78c9290 populate HWCap from auxv on linux for internal/cpu
- 8853e10 keep in sync of UQUICConn and QUICConn
- 72aa219 fix BuildHandshakeState error handle for UConn
- 183cd00 keep in sync of UConn and Conn
- a6a364a Only compress ALPN for standard ClientHellos where inner and outer match
- 89a07ad Fix UQUICConn preset transport parameters
- 162c1cd crypto/tls: add ML-DSA signature scheme codepoints
- e4b1808 Add Chrome 155 fingerprint verified against a fresh browser capture
- 8a87f04 test: drop ML-DSA handshake test (no crypto/mldsa before Go 1.27)
- 5878f85 keep HelloChrome_Auto at Chrome 133
- cf9f705 add UConn.ReleaseHandshakeState for sing-box-lx
- 5b1d579 Move lx onto metacubex/utls v1.9.0-alpha.1 (the sing-box stable pin of 2026-11-14)

### wireguard-go-awg2-lx

- 9115d90 device: masquerade burst filter hook ahead of the handshake initiation (lx SPEC 153)
- eec0f4c device: make the self-heal rebind opt-in (lx SPEC 041)
- 0beee41 device: AWG 3.x per-packet paths without an allocation or a syscall
- 34bcc31 device: test that AWG 3.x padding sources are per worker
- 7e80e35 device: re-initiate at once after a self-heal rebind (lx SPEC 041)
- 3ed0471 device: one initiation after a self-heal rebind (lx SPEC 041)
- f1e73df device: packet-sized buffers for queued transport packets
- 34269a2 conn: reset only the messages a call used
- b565d0c conn, device: a configurable read batch and a switch for sized TUN reads
- 012c2e9 conn, device: an optional connected socket for a single-peer bind on Linux
- dc21fea device: send the handshake burst one datagram per bind send
- d624878 conn: report each connect and disconnect of the connected socket
- afd160a conn: Keep the listen port when an address family is unsupported
- 5e0ba64 Merge sagernet/wireguard-go afd160a (v0.0.8-0.20261125120826-afd160a056dc, the sing-box stable pin of 2026-11-25)
- 0d6763b device: make I1-I5 safe to change while handshakes are sent
- bd7e9d3 all: rename module (#7)
- e26adb8 go.mod,tun/netstack: bump gvisor
- e06231b conn, device: use UDP GSO and GRO on Linux
- d831fef device: distribute crypto work as slice of elements
- 915962d tun: unwind summing loop in checksumNoFold()
- ceb9a09 tun: reduce redundant checksumming in tcpGRO()
- cc7b29b device: move Queue{In,Out}boundElement Mutex to container type
- ec6f23b tun: checksum tests and benchmarks
- 88b11b4 tun: AMD64 optimized checksum
- 6cd5922 all: adjust build tags for plan9
- 202a340 adjust build tags for tamago
- 2f6748d tun: fix crash when ForceMTU is called after close
- 24f8d7c tun: implement UDP GSO/GRO for Linux
- db7604d tun: don't assume UDP GRO is supported
- 8cc8b8b device: change Peer.endpoint locking to reduce contention
- cc193a0 device: reduce redundant per-packet overhead in RX path
- 64040e6 ipc: build on aix
- 03c5a0c tun: implement API for disabling UDP GRO on Linux
- 1e08883 device: fix WaitPool sync.Cond usage
- cfa4567 device: fix missed return of QueueOutboundElementsContainer to its WaitPool
- 2f5d148 conn,device: enable cryptorouting via PeerAwareEndpoint
- 60eeedf tun: export GSOSplit() for external Device implementers
- 6c039a1 tun: export optimized IP checksum funcs
- 71393c5 tun: fix checksum test failures on non-4KiB page sizes
- 799c197 tun: add method for disabling TCP GRO on Linux
- 4e883d3 tun: use x/sys/unix IoctlIfreq/NewIfreq to set MTU on Linux
- 0b8b355 ipc: build on solaris/illumos
- 91a0587 tun: add plan9 support
- 6413b49 .github/workflows: establish basic build and test actions jobs
- 2b55512 device: do atomic 64-bit add outside of vector loop
- f74ff38 device: fix possible deadlock in close method
- 19f7e29 device: reduce RoutineHandshake allocations
- ae06362 device: make unmarshall length checks exact
- 0225465 device: optimize message encoding
- 65cd6ee conn,device: provide 8 free bytes at packet head to conn.Bind.Send()
- 24483d7 conn,device: always perform PeerAwareEndpoint check
- 1f398ae conn,device: implement InitiationAwareEndpoint
- 4064566 device: fix keepalive detection in TX path
- 1d0488a conn,device: eval conn.PeerAwareEndpoint per-packet
- f8eafb7 Update .gitignore
- e4aedc6 Add remove unused script
- 177dea9 Remove unused
- dfa4a89 Add module_rename.py
- 558e1e0 Rename module
- d79d3c8 Reformat code
- 2835be4 Add custom worker size params
- 606102e Add pause support
- b2a20cd Add device.InputPacket
- c63bc19 Export std net bind
- 16510ac Fix input packet
- 506b763 Fix reserved bytes offset in StdNetBind.Send
- 8f1a6a1 Advanced security (#2)
- f30419e Manage advanced sec via uapi
- b34974c Merge pull request #3 from amnezia-vpn/bugfix/uapi_adv_sec_onoff
- b81ca92 peer.device.aSecMux.RLock added
- c493b95 Update README.md
- 7af55a3 Merge remote-tracking branch 'upstream/master'
- b431180 Merge pull request #4 from amnezia-vpn/upstream-merge
- 015e118 Add Dockerfile
- 180c928 Merge pull request #7 from amnezia-vpn/docker
- c05b2ee Merge remote-tracking branch 'upstream/master' into upstream-merge
- e5f355e Fix incorrect configuration handling for zero-valued Jc
- ce9d386 Merge pull request #10 from amnezia-vpn/upstream-merge
- e3c9ec8 Naming unify
- bfeb395 Update Dockerfile
- 7155d20 Merge pull request #14 from amnezia-vpn/docker
- cbd414d Add pipeline
- 9195025 Merge pull request #16 from amnezia-vpn/pipeline
- f0dfb5e Fix pipeline
- 8bcfbac Merge pull request #17 from amnezia-vpn/fix-pipeline
- 59101fd Bump crypto, net, sys modules to the latest versions
- 032e33f Fix Android UDP GRO check
- 6705978 Add debug udp offload info
- 0c34752 Fix go.sum
- 7de7a9a Merge pull request #19 from amnezia-vpn/fix/go_sum
- 9c6b3ff Update Dockerfile
- 52fed4d Merge pull request #20 from amnezia-vpn/update_dockerfile
- 92e28a0 Fix Dockerfile
- 827ec6e Merge pull request #21 from amnezia-vpn/fix-dockerfile
- 4dddf62 Update Dockerfile
- 3f0a3bc Fix wg reconnection problem after awg connection
- 3ddf952 unsafe rebranding: change pipe name
- e433d13 Add disabling UDP GSO when an error occurs due to inconsistent peer mtu
- 77d39ff Minor naming changes
- d2b0fc9 Add resetting of message types when closing the device
- c00bda9 Fix output of the version command
- 87d8c00 Up go to 1.22.3, up crypto to 0.21.0
- 2e77804 Remove GetOffloadInfo() (#32)
- 2e3f7d1 Update Go version in Dockerfile
- b8da08c Update Dockerfile
- 668ddfd Update go.mod
- c97b5b7 Update go.sum
- e3f1273 Merge pull request #64 from drkivi/master
- 71be0eb faster and more secure junk creation
- 27e661d Merge pull request #70 from marko1777/junk-improvements
- deedce4 device: fix WaitPool sync.Cond usage
- c803ce1 device: fix missed return of QueueOutboundElementsContainer to its WaitPool
- c0b6e6a global: bump copyright notice
- 704d57c mod: bump deps
- 6a7c878 tun/netstack: remove usage of pkt.IsNil()
- ac8a885 tun/netstack: cleanup network stack at closing time
- 75d6c67 tun: use add-with-carry in checksumNoFold()
- 8a2b2bf tun: darwin: fetch flags and mtu from if_msghdr directly
- ace3e11 global: replaced unused function params with _
- 8051f17 device: use rand.NewSource instead of rand.Seed
- 2cad62c rwcancel: fix wrong poll event flag on ReadyWrite
- 6768090 version: bump snapshot
- d5359f5 device: add support for removing allowedips individually
- 99f2e6d conn: don't enable GRO on Linux ‹ 5.12
- eeb8aae version: bump snapshot
- 169ed49 fix formatting discrepancy
- fe75b63 Merge pull request #78 from jmwample/jmwample/upstream
- c207898 AmneziaWG v1.5 (#84)
- 3f19f1c fix: restore Dockerfile
- 1abd24b Merge pull request #85 from amnezia-vpn/hotfix/docker-script
- f654220 feat: awg 2.0 (#91)
- 0361c54 fix: refactor processing of junk packets (#103)
- 730d6c3 chore: add docs for the params from awg2
- e796d47 chore: update license (#105)
- 449d7cf Feature/outline glue (#106)
- e7ef433 readme: remove ‹c› tag from tag reference
- 12a0122 readme: actualize type for H1-H4
- f4f4c99 fix: apply S4 transport padding to keepalive packets
- 27290b6 lx: graft AmneziaWG 2.0 obfuscation onto sagernet/wireguard-go
- 58f534f docs: add README — sagernet/wireguard-go + AmneziaWG 2.0 (3-way merge)
- 7e50606 docs: bilingual README (EN + RU); repo renamed to wireguard-go-awg2-lx
- a2307b5 docs: drop dangling "(A)" label; explain the merge direction inline
- 7b15aac docs: spell out why neither fork alone works (each gives half) before the merge rationale
- fb8d8d8 fix(010): never enable UDP_GRO on android (GRO split-brain killed download)
- 6513629 docs(010): spec folder O→C in fix comments
- 0c0c10b docs(010): use rename-stable SPECS folder ref in fix comments
- e587a0f Merge branch 'lx' into lx-awg2-v007 — lx follows the release line again
- ab64027 lx: AmneziaWG decoys and junk go out verbatim, reserved only on WireGuard messages (sing-box-lx SPEC 026)
- 65816f1 device: traffic demand leaves a pending handshake cycle to the retry timer (lx SPEC 041)
- e688bed device: Preserve the configured listen port after a failed bind
- 2a1d5c9 Merge sagernet/wireguard-go e688beddfd07 (v0.0.8-0.20261213132849-e688beddfd07, the sing-box stable pin of 2026-12-13) into lx
- 2774bce device: WARP's 16-byte refusal of a roamed session starts a handshake (sing-box-lx SPEC 195)
- 8aa8c79 conn: the receive path asks a flag for reserved, not the table (sing-box-lx SPEC 026)
- 5fa4e77 device: JunkPackets returns bare payloads; test that a failed burst datagram holds the initiation back
- d82c3df conn: the connected-socket fixture tracks message sets before the reader starts
- 76bf5ff device: send the handshake of a WARP refusal off the receive routine (sing-box-lx SPEC 195)
- b7b5490 device: self-heal does not restart itself without traffic (sing-box-lx SPEC 041)
- 97aca9a device: Apply pre-shared keys to lazily created peers
- fdf0ad0 device: Add blocking per-peer packet injection
- c1d6138 Merge sagernet/wireguard-go fdf0ad046586 into lx-1.15
- 9289670 Merge lx-awg2-v007 3ed0471 (SPEC 041 opt-in self-heal, AWG 3.x per-packet paths) into lx-1.15
- f711112 Merge lx-awg2-v007 f1e73df (SPEC 158 packet-sized buffers for queued transport packets) into lx-1.15
- ffd50fa device: the backlog stand injects through the InputPackets helper on lx-1.15
- 0928aa3 Merge lx-awg2-v007 012c2e9 (SPEC 158 part 2, SPEC 160: send cost, read batch, connected socket) into lx-1.15
- 49b6f62 Merge lx-awg2 5e0ba64 (sagernet afd160a, the sing-box pin of 2026-11-25; handshake burst per send, connect/disconnect report) into lx-1.15
- e4a59bc device: make I1-I5 safe to change while handshakes are sent
- b0e5b16 device: implement ScheduleHandshakeOnUserSend
- 56095b1 device: implement atomics-based actor accounting for Peer.queue's
- e753690 device: add options for queue configuration
- 1557bb3 device: fix memory leak in mkIPInCIDRsTestFunc (#85)
- e40b935 device: add const for AllowedIPs linear search max (#86)
- d756c53 device, tsasm/amd64: restore ChaCha20-Poly1305 assembly for SSSE3 amd64
- 8a31e65 device: support PSKs in lazy peer config
- 28672ac tun: Sync with tailscale/wireguard-go
- 983dd16 conn,device,tun: use single ~128KiB packet buf for batched i/o
- 84d6c35 tun: remove extra read buf/mutex on Linux
- b5a733a device: use small packet bufs for outbound when possible
- 25c5097 device: implement WithMetrics
- 22f490f device,tun: shard the tun side of the dataplane across queues (#96)
- 4e0fa73 device: count cookie reply tx
- bb5ea9f device: count replay-filter drops (#102)
- f2b94cb device: serialize nonce stamping with the outbound enqueue (#103)
- c4210bc device: make peer queue sizing explicit and independent of global (#100)
- 574ce0e device,conn: shard the UDP side of the dataplane across queues (#106)
- 627c4e6 device,cmd/check-lockorder: fix race on reading peer.deleteOnIdle (#108)
- 0dddd3a device: add support for optional hybrid PQ handshake
- dbf1216 device: add metrics to track hybrid handshake progression
- be77add device: signal handshake retries explicitly in packet header
- 28bd5d6 device: avoid a panic when checking retry bit of short packet
- 9ac9cdf device: retry receive funcs on every read error but net.ErrClosed (#116)
- 01ed9b2 tun: open the multiqueue group best effort (#115)
- c81d076 device: fix data race on Peer.handshake.precomputedStaticStatic
- 43c248f device: reject duplicate handshake responses (#119)
- b758960 tun: set IFF_TUN_EXCL on the first queue open (#124)
- 97d11ea device: fix two Peer leaks, in NewIndexForHandshake and Timer.Mod (#126)
- 89b164a device: implement global staged queue packet container limit
- e6e88ad device: remove WaitPool wrapper
- fc97cce device: make crypto worker scaling cgroup-aware
- 7297b55 device: don't overflow uint16 when adding v6 header length
- 1270a14 tun: darwin: fetch flags and mtu from if_msghdr directly
- da5520e tun: stop polling tun link state once a second on Linux
- 7875ee1 device: report the type of handshake messages sent/received in logs
- aa17c19 device: reject duplicate handshake initiation messages (#122)
- 03ff9ea tun: acquire existing Linux interfaces with active-queue checks
- 3739167 tun: validate acquired Linux TUN packet formats
- 5825d80 device: Add blocking per-peer packet injection
- 8333666 Merge sagernet/wireguard-go 5825d80 (the sing-box testing pin of 2026-11-26) into lx-1.15
- 3350431 device: message type constants untyped again, as upstream (tailscale compares them with a byte)
- 9c75082 conn: drop SetReadDatagramCount; upstream reads a batch into one ~128 KiB buffer (owner decision 2026-11-26)
- 79944c3 lx: AmneziaWG decoys and junk go out verbatim, reserved only on WireGuard messages (sing-box-lx SPEC 026)
- fd44b0d device: traffic demand leaves a pending handshake cycle to the retry timer (lx SPEC 041)
- cadd7a2 device: recognize hybrid (post-quantum) handshakes on plain WireGuard
- 88260e3 device: implement ScheduleHandshakeOnUserSend
- 168b66e device: implement atomics-based actor accounting for Peer.queue's
- c277d0a device: add options for queue configuration
- b08454a device: fix memory leak in mkIPInCIDRsTestFunc (#85)
- 325afc1 device: add const for AllowedIPs linear search max (#86)
- 3204c10 device, tsasm/amd64: restore ChaCha20-Poly1305 assembly for SSSE3 amd64
- b1537ef device: support PSKs in lazy peer config
- cd12d60 tun: Sync with tailscale/wireguard-go
- 4e43e47 conn,device,tun: use single ~128KiB packet buf for batched i/o
- ec6583d tun: remove extra read buf/mutex on Linux
- c60551a device: use small packet bufs for outbound when possible
- 7183413 device: implement WithMetrics
- b852f49 device,tun: shard the tun side of the dataplane across queues (#96)
- 58ddebc device: count cookie reply tx
- 4fb51ad device: count replay-filter drops (#102)
- f4ec72b device: serialize nonce stamping with the outbound enqueue (#103)
- e9b1e9c device: make peer queue sizing explicit and independent of global (#100)
- 80fef69 device,conn: shard the UDP side of the dataplane across queues (#106)
- 0ff7f4f device,cmd/check-lockorder: fix race on reading peer.deleteOnIdle (#108)
- 3ba5f43 device: add support for optional hybrid PQ handshake
- b35d249 device: add metrics to track hybrid handshake progression
- 7c0eea0 device: signal handshake retries explicitly in packet header
- f265f0d device: avoid a panic when checking retry bit of short packet
- 201b633 device: retry receive funcs on every read error but net.ErrClosed (#116)
- a1602cb tun: open the multiqueue group best effort (#115)
- 385dfb5 device: fix data race on Peer.handshake.precomputedStaticStatic
- 9e5f4c0 device: reject duplicate handshake responses (#119)
- 5b10702 tun: set IFF_TUN_EXCL on the first queue open (#124)
- 34b857b device: fix two Peer leaks, in NewIndexForHandshake and Timer.Mod (#126)
- f85cd5a device: implement global staged queue packet container limit
- b312e8d device: remove WaitPool wrapper
- 119eadf device: make crypto worker scaling cgroup-aware
- fee1f48 device: don't overflow uint16 when adding v6 header length
- 0d91d4d tun: darwin: fetch flags and mtu from if_msghdr directly
- 5845e25 tun: stop polling tun link state once a second on Linux
- 0092410 device: report the type of handshake messages sent/received in logs
- b34359f device: reject duplicate handshake initiation messages (#122)
- 459e2fb tun: acquire existing Linux interfaces with active-queue checks
- fb4f872 tun: validate acquired Linux TUN packet formats
- 1f51312 device: Add blocking per-peer packet injection
- 3fcd424 Merge sagernet/wireguard-go 1f513125c8ed (v0.0.8-0.20261213132850-1f513125c8ed, the sing-box testing pin of 2026-12-19) into lx-1.15
- 719d42b device: WARP's 16-byte refusal of a roamed session starts a handshake (sing-box-lx SPEC 195)
- 7f5d4a5 device: JunkPackets returns bare payloads; test that a failed burst datagram holds the initiation back
- 00edc59 device: send the handshake of a WARP refusal off the receive routine (sing-box-lx SPEC 195)
- 39a5e88 device: self-heal does not restart itself without traffic (sing-box-lx SPEC 041)

### quic-go

- 4ba9d8a7886e remove leftover rawConn type assertion from Transport initialization (#6135) · transport.go
- 8d24944738e8 move UDP connection handling and packet buffers to internal/udp (#5944) · buffer_pool.go、closed_conn.go、connection.go、internal/udp/buffer_pool.go 等
- ef3475626688 http3: add Server.ReadHeaderTimeout (#6144) · http3/server.go、http3/server_conn.go
- 72c826bbcf27 http3: reject writes exceeding a Content-Length of 0 (#6142) · http3/response_writer.go
- 06372df45c4f ci: run UDP tests on FreeBSD and OpenBSD (#6139) ·
- 192a63a8201b set the source address of IPv4 packets sent on FreeBSD (#6145) · internal/udp/conn_darwin.go、internal/udp/conn_freebsd.go、internal/udp/conn_linux.go、internal/udp/conn_oob.go
- 22153b8f0194 fix the source address of IPv4 packets sent on macOS (#6146) · internal/udp/conn_darwin.go
- d7df639575d2 ackhandler: count ECN testing packets declared lost on PTO (#6149) · internal/ackhandler/sent_packet_handler.go
- 2042fa0a492a start the servers in TestMultiplexingServerAndClientOnSameConn (#6151) ·
- 3dcf64dcee00 use synctest for the MTU tests by making SimConn implement udp.Conn (#6152) · internal/udp/conn.go、testutils/simnet/simconn.go
- 0d39eb7c01bb simnet: carry ECN marks (#6153) · testutils/simnet/simconn.go
- 66e7553417ff add integration tests for ECN validation (#6154) ·
- dae2e71cb011 use synctest for the ACK bundling integration test (#6156) ·
- ed723f9e9b23 use synctest for the NAT rebinding integration tests (#6159) ·
- abfd7048d28c http3: use an atomic for the Alt-Svc header and a plain server mutex (#6163) · http3/server.go
- 1e5c48c26068 http3: fix Server.Close deadlock when a handler calls SetQUICHeaders (#6162) · http3/server.go
- 82b5d81b06a9 use synctest for the MITM integration tests (#6158) ·
- 42cba33383fe fix flaky TestHTTP3ListenerGracefulShutdown (#6164) ·
- d5a8ae6bb7e9 ackhandler: subtract spurious losses from PacketsLost and BytesLost (#6169) · connection.go、internal/ackhandler/lost_packet_tracker.go、internal/ackhandler/sent_packet_handler.go、internal/congestion/cubic_sender.go 等
- ab98fc2ad5e6 move the congestion window stat from the cubic sender to the ackhandler (#6171) · internal/ackhandler/sent_packet_handler.go、internal/congestion/cubic_sender.go
- 254a5393706b fix leak of send streams reset during a blocked Write (#6157) · send_stream.go
- 1c07d8bf7223 congestion: remove unused Cubic code, rename cubicSender to renoSender (#6175) · internal/ackhandler/sent_packet_handler.go、internal/congestion/clock.go、internal/congestion/cubic.go、internal/congestion/cubic_sender.go 等
- 2f766d1f4632 congestion: remove the unused OnConnectionMigration method (#6176) · internal/congestion/reno_sender.go
- d45648dabb2b congestion: drop unused parameters from SendAlgorithm methods (#6177) · internal/ackhandler/sent_packet_handler.go、internal/congestion/interface.go、internal/congestion/reno_sender.go、internal/mocks/congestion.go
- d4ad67960d4d congestion: merge SendAlgorithmWithDebugInfos into SendAlgorithm (#6178) · internal/ackhandler/sent_packet_handler.go、internal/congestion/interface.go、internal/congestion/reno_sender.go、internal/mocks/congestion.go 等
- 325ffc4c3d29 congestion: remove dead code from the Reno sender (#6180) · internal/congestion/hybrid_slow_start.go、internal/congestion/interface.go、internal/congestion/reno_sender.go、internal/mocks/congestion.go
- 2d95e479adb9 congestion: use the configured InitialPacketSize in the pacer (#6182) · internal/congestion/pacer.go、internal/congestion/reno_sender.go
- 057500b3f1d6 ci: bump CodSpeedHQ/action from 5.6.0 to 5.6.3 (#6187) ·
- d8963d1bd8e5 ci: bump docker/login-action from 4.7.0 to 4.8.0 (#6188) ·
- 1515bdad6fef congestion: unexport identifiers only used inside the package (#6183) · internal/congestion/bandwidth.go、internal/congestion/hybrid_slow_start.go、internal/congestion/pacer.go、internal/congestion/reno_sender.go
- 28f46208865b simnet: start links in NewEndpoint, remove Simnet.Start (#6165) · testutils/simnet/simnet.go
- b7964ff1869c use synctest for the HTTP integration tests (#6173) ·
- 7bc7b722fabf add benchmarks for the frame sorter (#6184) ·
- 8d34dbcccc21 use a two-level slice for the frame sorter gaps, raise limit to 4096 (#6185) · frame_sorter.go、internal/protocol/params.go
- 900ea49ebec7 ci: build OSS-Fuzz with Go 1.27.4 to fix inflated coverage counts (#6196) ·
- a25e4be74ad0 http3: use H3_NO_ERROR when the Transport closes connections (#6193) · http3/transport.go
- 21e738576159 drop the Initial and Handshake crypto streams with their keys (#6197) · connection.go、crypto_stream_manager.go、packet_packer.go
- 6128c23eb245 qlogwriter: log the replacement version when quic-go is replaced (#6199) · qlogwriter/trace.go
- b273c05b8ac4 qlogwriter: replace code_version with the implementation field (#6200) · qlogwriter/trace.go
- 9a267db0deaa ackhandler: count the last ECN testing packet as ECT(0) (#6203) · internal/ackhandler/ecn.go
- 7dfdd075de13 ackhandler: disable ECN after path migration (#6206) · internal/ackhandler/ecn.go、internal/ackhandler/sent_packet_handler.go
- 2f22322bb815 qlogwriter: test that the qlog file type can be sniffed (#6207) ·
- 35e0af55765b use synctest for the server close and accept queue tests (#6208) ·
- 6844301a563c ci: use a daily Go build cache for golangci-lint (#6209) ·
- 6433a6b6d746 ci: disable setup-go's built-in cache (#6210) ·
- 59b8e04b4c7e use synctest for the version negotiation integration tests (#6213) ·
- 1d3df0769c91 ci: limit push triggers to master and release branches (#6214) ·
- d79d6e4c9060 use synctest for the early data integration test (#6215) ·
- 6dd1dae4a912 use synctest for the connection migration integration test (#6216) ·
- ae2ac386c87d stop single-use transports when the last connection is destroyed (#6218) · transport.go
- 45ee45062a17 ackhandler: revalidate ECN after path migration (#6219) · internal/ackhandler/ecn.go、internal/ackhandler/sent_packet_handler.go
- e18ca1d898e9 move the ListenAddr socket close check to the address helpers test (#6221) ·
- eab9cbb019a0 add configuration for Anthropic's OSS Scanner (#6222) ·
- 5a6c94ec6cec fix stall when the send queue frees up before the run loop checks (#6223) · connection.go
- b638c8b53731 remove outdated Listen doc about closing established connections (#6226) · server.go
- 05836b4f0b28 destroy quic.Listen connections when the net.PacketConn is closed (#6227) · transport.go
- 290a67d332ca http3: reject requests without an http or https :scheme (#6228) · http3/headers.go
- 7ed54fdfd0a9 http3: close the connection on DATA or HEADERS frames after trailers (#6232) · http3/stream.go
- dd6ac8fee297 http3: reject requests with a malformed :authority (#6231) · http3/headers.go
- 9a70ef89c275 http3: reject responses with an invalid :status (#6236) · http3/headers.go
- 903612ec4807 http3: ignore Content-Length in successful CONNECT responses (#6238) · http3/stream.go
- 038a01b2d58d http3: document why we skip CANCEL_PUSH, PUSH_PROMISE and MAX_PUSH_ID (#6239) · http3/frames.go
- b399c116dfc8 http3: ignore 101 (Switching Protocols) responses (#6237) · http3/client.go
- ce7f758bd7ab ci: add aggregate checks with stable names for branch protection (#6240) ·
- e33363a89393 ci: post the Codecov status once all coverage is uploaded (#6241) ·
- f714fdc884e9 ci: add ClusterFuzzLite coverage job to skip unaffected PR fuzzers (#6243) ·
- 32e814febbd7 wire: fix CONNECTION_CLOSE reason phrase length check on 32-bit (#6244) · internal/wire/connection_close_frame.go
- bbb09b6c7d36 ci: replace the ECN-disabled integration test run with a unit test (#6246) ·
- 96ef91d02e36 simnet: add a bandwidth limit with a CoDel queue (#6247) · testutils/simnet/codel.go、testutils/simnet/simlink.go
- ebcbd4bf2bfb add an integration test for congestion control with and without ECN (#6248) ·
- 12625b6bba51 http3: announce each port only once in the Alt-Svc header (#6252) · http3/server.go
- 23800fa545e4 wire: allow transport CONNECTION_CLOSE frames in 0-RTT packets (#6253) · internal/wire/frame_type.go
- dcc7295ec182 wire: reject HANDSHAKE_DONE frames in 0-RTT packets (#6255) · internal/wire/frame_type.go
- f32b269bac78 wire: use PROTOCOL_VIOLATION for frames at the wrong encryption level (#6254) · internal/wire/frame_parser.go
- be186a578ac9 wire: reject frame types that aren't minimally encoded (#6258) · internal/wire/frame_parser.go
- e1304c33f13e wire: document how frames of unnegotiated extensions are handled (#6259) · internal/wire/frame_parser.go
- bf790727c694 handshake: keep 0-RTT keys for 3 PTOs after the first 1-RTT packet (#6260) · internal/handshake/crypto_setup.go
- d1b4746607d0 handshake: close with TRANSPORT_PARAMETER_ERROR on invalid parameters (#6266) · internal/handshake/crypto_setup.go
- 5ee231316ef6 limit out-of-order CRYPTO data instead of the crypto stream offset (#6265) · crypto_stream.go、frame_sorter.go、internal/protocol/params.go
- 85c847d4d4e2 handshake: only use old keys for packets below every new-key packet (#6267) · internal/handshake/updatable_aead.go
- fc303d20ded1 http3: don't send connection-specific header fields (#6264) · http3/headers.go、http3/request_writer.go、http3/response_writer.go
- 494ed4dc8a9f don't treat datagrams shorter than 21 bytes as stateless resets (#6273) · transport.go
- 2f12c6454b2b 〔略〕 · connection.go
- 785de96f85a7 ackhandler: report lost ACK-only packets to the ECN tracker (#6275) · internal/ackhandler/sent_packet_handler.go
- a55c66deb838 ackhandler: only use ECN after the handshake is confirmed (#6276) · internal/ackhandler/ecn.go、internal/ackhandler/sent_packet_handler.go
- a02d45147721 don't set the FIN bit on STREAM frames sent after RESET_STREAM_AT (#6261) · send_stream.go
- 1b3f89279d2d 〔略〕 · connection.go
- 813be4241712 don't send NEW_CONNECTION_ID frames in 0-RTT packets (#6279) · connection.go
- d87f153cf728 issue a new connection ID when the peer retires the initial one (#6280) · conn_id_generator.go
- a4a56ff7835b drop Initial packets in small datagrams on existing connections (#6287) · connection.go
- 867529a0f2b5 〔略〕 · 〔略〕
- 034af22724e7 reject 0-RTT for session tickets from a different QUIC version (#6292) · internal/handshake/crypto_setup.go、internal/handshake/session_ticket.go
- 0132cc288cf2 reject preferred_address from servers using zero-length connection IDs (#6286) · connection.go
- 15c43f9c2d51 send Version Negotiation for destination connection IDs over 20 bytes (#6294) · transport.go
- 697808218064 githooks: fix go.mod tidy check in git worktrees (#6298) ·
- ca30d479f4a8 discard Handshake packets with a different source connection ID (#6288) · connection.go
- 56348c1459a5 fix data race on the peer's transport parameters during 0-RTT (#6297) · connection.go
- a9ebf9c296c0 always check for reduced server limits when 0-RTT is accepted (#6291) · connection.go、internal/handshake/crypto_setup.go
- d430c39f0c92 〔略〕 · 〔略〕
- 52f11da021c9 decode 0-RTT and 1-RTT packet numbers in one packet number space (#6299) · internal/handshake/aead.go、internal/handshake/interface.go、internal/handshake/updatable_aead.go、internal/mocks/long_header_opener.go 等
- 70daf2e506f5 only send RESET_STREAM_AT once the reliable data has flow control credit (#6263) · send_stream.go、stream.go
- 4cfc2ea94ee0 keep the Final Size when STOP_SENDING follows a RESET_STREAM_AT (#6262) · send_stream.go
- 90eebbaf0d09 refuse Conn.AddPath during the 0-RTT handshake (#6281) · connection.go
- 48250ad65540 ackhandler: reject packets from discarded ACK ranges (#6308) · internal/ackhandler/received_packet_history.go
- e506eb9c49e4 http3: document why the server doesn't validate GOAWAY push IDs (#6313) · http3/server_conn.go
- 8157f30c288e wire: document why some transport parameters aren't saved for 0-RTT (#6306) · internal/wire/transport_parameters.go
- c777cbb23b2a include max_ack_delay in the closing and draining period (#6305) · connection.go
- 9c0ad7ddc436 http3: don't send a Content-Length in 2xx responses to CONNECT (#6325) · http3/response_writer.go、http3/server_conn.go
- 2142b2c997f3 http3: reset the stream with H3_MESSAGE_ERROR on malformed trailers (#6312) · http3/client.go、http3/headers.go、http3/server_conn.go
- df125bcd67ca handshake: document why we don't wait 3 PTOs between key updates (#6309) · internal/handshake/updatable_aead.go
- fb5af35c8048 〔略〕 · stateless_reset.go
- 3a605aeff885 http3: make SendRequestHeader wait for SETTINGS for Extended CONNECT (#6315) · http3/client.go、http3/conn.go、http3/stream.go
- c005a897d224 don't apply a reliable boundary to 0-RTT streams that were already reset (#6331) · send_stream.go
- 836389000b4e drop DATAGRAM frames exceeding the peer's max_datagram_frame_size (#6278) · connection.go、packet_packer.go
- b0f4a05189a9 reject empty datagrams if the peer's max_datagram_frame_size is 1 (#6316) · connection.go
- 5626d56be407 http3: don't modify the caller's quic.Config in the Transport (#6333) · http3/transport.go
- b98bc2288529 use synctest for the handshake tests, remove the QUIC proxy (#6334) · integrationtests/tools/proxy/proxy.go
- d15873318d02 http3: document why the client doesn't accept bidirectional streams (#6314) · http3/transport.go
- ea3b271aee93 http3: read all frame payloads through the frame parser (#6335) · http3/client.go、http3/frames.go、http3/headers.go、http3/server_conn.go 等
- 5a86f9211870 http3: close the connection when a stream ends inside a frame (#6336) · http3/frames.go
- 2131d06edd90 ci: run all handshake package tests in FIPS mode (#6339) ·
- 5d415583b4b1 handshake: apply the AEAD integrity limit across all keys (#6340) · internal/handshake/aead.go、internal/handshake/updatable_aead.go、internal/protocol/protocol.go
- 3f8632b6db5c handshake: derive the 1-RTT integrity limit from the cipher suite (#6341) · internal/handshake/cipher_suite.go、internal/handshake/updatable_aead.go
- b46b6107db2c fix flaky TestHandshakePacketBuffering (#6346) ·
- 75a14060a642 http3: don't send the response header from HTTPStream (#6245) · http3/response_writer.go、http3/server_conn.go、http3/stream.go
- 81d1aff7094f utils: fix flaky TestRandomNumbers (#6347) ·
- 18192ed56bd4 http3: don't send trailers on CONNECT streams (#6320) · http3/request_writer.go、http3/response_writer.go
- 3f4b7aafece3 http3: collect decoded header fields only when qlog is enabled (#6348) · http3/headers.go、http3/server_conn.go、http3/stream.go
- 3befef3e5047 http3: move the QPACK decoder and field section limit to the rawConn (#6349) · http3/client.go、http3/conn.go、http3/headers.go、http3/server_conn.go 等
- 20537ac8687c http3: decode trailers in the Stream instead of using a callback (#6343) · http3/body.go、http3/client.go、http3/conn.go、http3/headers.go 等
- 4fb809e2939d http3: treat HEADERS frames on CONNECT streams as H3_FRAME_UNEXPECTED (#6321) · http3/server_conn.go、http3/stream.go
- 8dc86adddf34 http3: read the response header in the Stream (#6350) · http3/headers.go、http3/stream.go
- 3797431c494b http3: read the request header in the Stream (#6351) · http3/server_conn.go、http3/stream.go
- 8e67d639adbf http3: reset streams closed in the middle of a DATA frame (#6318) · http3/stream.go
- 18d0e7102466 http3: don't interrupt unread response bodies in CloseIdleConnections (#6353) · http3/client.go、http3/conn.go、http3/transport.go
- 098776f6acce http3: abort requests without datagram semantics on HTTP Datagrams (#6322) · http3/conn.go、http3/server_conn.go、http3/state_tracking_stream.go、http3/stream.go
- 0498b7cb8cd3 ci: report the required ClusterFuzzLite check on Dependabot PRs (#6356) ·
- cb08e8f26d10 ci: bump cross-platform-actions/action from 1.7.0 to 1.8.0 (#6355) ·
- bbaf7610042d send STREAM_DATA_BLOCKED when the peer's stream limit is 0 (#6301) · flow_controller_stream.go、send_stream.go
- 3232c18cd85b don't schedule streams that are blocked on flow control (#6357) · connection.go、flow_controller_connection.go、flow_controller_stream.go、framer.go 等
- d08d86670a1b send DATA_BLOCKED when the peer's connection limit is 0 (#6358) · flow_controller_connection.go、framer.go
- 634e5c64c939 Update .gitignore ·
- 9afbefaa52b4 Add scripts ·
- d1e492b3913a Remove unused · example/client/main.go、example/echo/echo.go、example/main.go、http3/headers.go 等
- 5b1432691a5f feat: disable set DF errors · internal/udp/conn_linux.go、internal/udp/conn_windows.go
- ecc313235cb3 feat: disable buffer warning · internal/udp/conn.go
- f706a3e7cdba feat: tuned default parameters · frame_sorter.go、internal/protocol/params.go、internal/udp/conn_darwin.go、internal/udp/conn_freebsd.go 等
- 5b6d2328ce5f fix: isGSOError · internal/udp/conn_linux.go
- f5447e7b74c1 export monotime · monotime/time.go
- 453c1059da8b feat: custom congestion control interface · congestion/interface.go、connection.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go 等
- adc91626dd94 change DatagramTooLargeError message · errors.go
- e656ab9194e5 expose MaxDatagramFrameSize config · config.go、connection.go、interface.go
- 4c393bb5f2f3 add DatagramFrameMaxPeekTimes to avoid big packet hang whole connection · packet_packer.go
- bdba63351b43 handle quic-go's DatagramTooLargeError in sendQueue too · send_queue.go
- b9c118b91b70 release unused buffer when error · internal/udp/conn.go、packet_packer.go
- 8fbc3ba02f9b expose SetRemoteAddr to Connection · connection.go、send_conn.go
- b67da7dc6a35 expose Config to Connection · connection.go
- d1ec26dcc7e5 don't automatically set the tls.Config.ServerName if unset · transport.go
- 437163dce01b add DisablePathManager for hysteria2 port hopping, direct change remote address without connection migration logic · config.go、connection.go、interface.go
- 0cee1df78639 Add AckedPacketInfo.SentTime · congestion/interface.go、internal/ackhandler/sent_packet_handler.go
- 573612a72517 Add CongestionControl.ExOnPacketsLost and OnPacketsLost · congestion/interface.go、connection.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go
- 7f3ec8a2c6b3 http3: add StreamDispatcher prefetch hook · http3/server.go
- b7f041643125 Rename module · client.go、closed_conn.go、config.go、congestion/interface.go 等
- bfae30b79e17 allow MTU discovery working on non-raw connections · internal/udp/conn.go
- e7a07d36bdab fix: Modify UDP GSO request logic for payload segmentation · internal/udp/conn_oob.go
- b70dbc9b50ab feat: support omitted DATAGRAM TP with assumed peer size · config.go、connection.go、interface.go
- aa1e9b2d4fa2 feat: expose Conn.InitialPacketSize for congestion controller seeding · connection.go
- 7b2e89abf018 feat: chrome parrot · chrome_parrot.go、config.go、connection.go、crypto_stream.go 等
- 8b02872089af Use zero-length connection IDs for ChromeParrot in dial helpers · client.go
- 08b504f56588 Probe socket capabilities through syscall.Conn and add DialConn/DialEarlyConn · client.go、internal/udp/buffers.go、internal/udp/buffers_inspect.go、internal/udp/buffers_write.go 等
- c412274deea8 Batch darwin packet I/O with recvmsg_x and sendmsg_x · internal/udp/conn_darwin.go、internal/udp/conn_msgx_darwin.go、internal/udp/conn_msgx_ios.go、internal/udp/conn_msgx_other.go 等
- 6c8d8bafac99 fix: chrome parrot packet number length, Initial ACK and coalescing · connection.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go、packet_packer.go 等
- 2aeb35c9b858 Tolerate ENOBUFS on the send path · internal/udp/conn_nobufs_other.go、internal/udp/conn_nobufs_unix.go、internal/udp/conn_nobufs_windows.go、send_queue.go
- 3efe3ece8968 Enable msgx for connected sockets on iOS · internal/udp/conn_freebsd.go、internal/udp/conn_linux.go、internal/udp/conn_msgx_darwin.go、internal/udp/conn_msgx_ios.go 等
- 709adc09915d expose `createdConn` and `isSingleUse` for Transport · transport.go
- 1a1c638318ce add I/O activity callbacks for the file descriptor path · internal/udp/conn.go、internal/udp/conn_oob.go、transport.go
- f57bfedbb0e0 Fix reporting to injected congestion controllers · congestion/interface.go、connection.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go
- b5ddb033143e Fix application limited reporting to injected congestion controllers · connection.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go
- 7434af7f9594 Fix OOB conn batch reads · internal/udp/conn_msgx_darwin.go、internal/udp/conn_oob.go、internal/udp/conn_udp_eof_kqueue.go、internal/udp/conn_udp_eof_linux.go
- 4e82553dae1c Ignore EMSGSIZE on connected socket reads · internal/udp/conn_darwin.go、internal/udp/conn_linux.go、internal/udp/conn_refused_other.go、internal/udp/conn_refused_unix.go 等
- 87ebe25182a1 Use Chrome's IPv6 packet size for ChromeParrot · chrome_parrot.go、transport.go
- e34ab763ca79 feat: add trust_anchors extension to the Chrome ClientHello · internal/handshake/chrome_client_hello.go
- af60709640bc Fix application limited detection · connection.go、framer.go、internal/ackhandler/interfaces.go、internal/ackhandler/sent_packet_handler.go
- 697a4977b6ae Fix ACK-only packets consuming pacing budget · internal/congestion/reno_sender.go
- 21fc514f2399 Export SetDesiredBufferSizes · internal/udp/conn.go、transport.go
- b999835b8c57 Add packet codec and interceptor to Transport · internal/udp/conn.go、packet_codec.go、transport.go
- 4529d8683f9d Export ErrNoMoreStreams · http3/client.go
- 086ba0c42a41 http3: don't set Request.TLS for requests with the http :scheme · http3/conn.go、http3/headers.go、http3/server_conn.go、http3/stream.go
- 65dfae751cb1 Fix Transport packet codec capabilities, receive sizing, and raw packet I/O · client.go、connection.go、internal/udp/buffer_pool.go、internal/udp/conn.go 等

### sing

- dcc5d99d7554 bufio: Fix race between Read and Close in cached connections · common/bufio/cache.go
- c94ca2e81985 socks: Fix UDP packet conn byte counts · protocol/socks/packet.go
- a397ed94b782 socks: Fix UDP WritePacket buffer handling · protocol/socks/lazy.go、protocol/socks/packet.go
- 88ca72637655 uot: Fix write byte count and payload leak on non-vectorised conns · common/uot/conn.go
- eabb991488a1 socks: Drop UDP associate datagrams from other hosts · common/bufio/bind.go、common/bufio/bind_wait.go、protocol/socks/handshake.go
- 696c1ba41424 control: Fix finding interface by link-local address · common/control/bind_finder_default.go
- bc07cc0db510 bufio: Fix data race on server packet conn remote address · common/bufio/bind.go
- 42640184ff05 socks: Fix remote address of UDP associate conns · protocol/socks/packet.go、protocol/socks/packet_wait.go
- 492048d905a7 uot: Fix remote address of connected conns · common/uot/conn.go
- e06ab43806e8 bufio: Keep domain destinations in ExtendedPacketConn · common/bufio/conn.go
- bc1bff7451a2 bufio: Split vectorised writes at IOV_MAX · common/bufio/vectorised_unix.go
- e0fa4db8bca8 bufio: Return poller errors from vectorised writes · common/bufio/vectorised_unix.go
- 7391fdb83135 socks: Fix dropping data pipelined after the request · protocol/socks/handshake.go、protocol/socks/lazy.go
- f545d0260412 socks: Stop the handshake after rejecting all auth methods · protocol/socks/handshake.go
- a051ea3a1822 socks: Accept UDP associate datagrams from any host · common/bufio/bind.go、common/bufio/bind_wait.go、protocol/socks/handshake.go
- 8badbba80825 network: Add ErrPacketTooBig · common/bufio/copy.go、common/bufio/copy_direct.go、common/bufio/copy_direct_posix.go、common/bufio/copy_direct_windows.go 等
- 879f83111cc3 udpnat: Refresh sessions on replies · common/udpnat/service.go、common/udpnat2/conn.go
- 5575e0b4358b http: Add explanation to error responses · protocol/http/handshake.go
- a9dd132e8b7a http: Fix Proxy-Authenticate challenge syntax · protocol/http/handshake.go
- 7790cecb41eb http: Fix forwarding close-delimited responses · protocol/http/handshake.go
- 4546271810a5 baderror: Treat closed HTTP/2 streams as closed connections · common/baderror/baderror.go
- 562466b5af05 http: Close result connection on canceled client handshake · protocol/http/client.go
- 2b102eae955f network: Remove lazy headroom · common/network/thread.go
- df9020087e22 http: Limit request header size · protocol/http/handshake.go、protocol/http/reader.go
- 5acdaeaaee5c socks: Complete LazyConn handshake on packet connections · protocol/socks/lazy.go
- fdbcdfd4788f uot: Preserve vectorised writes over lazy connections · common/uot/conn.go
- 35ec1cec3f60 filemanager: Add OpenRoot · service/filemanager/default.go、service/filemanager/manager.go、service/filemanager/root.go
- dac15a0dc17c udpnat2: Bound session packet queues by bytes · common/udpnat2/conn.go、common/udpnat2/queue_limit.go、common/udpnat2/service.go
- 46da6330808e uot: Add packet batch writes · common/uot/conn.go
- d8ca16fe28c6 socks: Fix UDP relaying with unspecified bind addresses · protocol/socks/client.go
- 1e6af4a416e8 http: Close upstream connections on client read errors · common/bufio/read_error.go、protocol/http/handshake.go
- a04fd3e97e84 socks: Preserve the authenticated user on unauthenticated SOCKS4 connections · protocol/socks/handshake.go
- ed0a126fcbb2 Fix deadline timers retaining closed connections · common/bufio/deadline/pipe.go、common/pipe/pipe.go
- 46dcc7828494 Revert "http: Close upstream connections on client read errors" · common/bufio/read_error.go、protocol/http/handshake.go
- 7151e5119da6 canceler: Respect earlier read deadlines on timeout packet connections · common/canceler/packet_timeout.go、common/canceler/packet_wait.go
- 6182573b7cdb domain: Add mmap constructors for matchers · common/domain/adguard_matcher.go、common/domain/matcher.go、common/domain/set.go
- 4354056bea2d winiphlpapi: Add socket owner lookup with service name · common/winiphlpapi/helper.go、common/winiphlpapi/iphlpapi.go、common/winiphlpapi/syscall_windows.go、common/winiphlpapi/zsyscall_windows.go
- c08155a6e2ac control: Add UDP socket buffer support · common/control/socket_buffer.go、common/control/socket_buffer_linux.go、common/control/socket_buffer_other.go、common/control/socket_buffer_unix.go 等
- 53267c3304da Add SOCKS UDP batch writes and Darwin batch sendto · common/bufio/bind.go、common/bufio/bind_batch.go、common/bufio/copy_direct.go、common/bufio/counter_packet_conn.go 等
- b83f5bd854fc control: Ignore UDP socket buffer failures · common/control/socket_buffer.go、common/control/socket_buffer_linux.go、common/control/socket_buffer_other.go、common/control/socket_buffer_unix.go 等
- 251b16a516d8 memory: Add Limit · common/memory/memory.go、common/memory/memory_darwin.go、common/memory/memory_linux.go、common/memory/memory_stub.go 等
- 6e0762d3f96b winiphlpapi: Look up TCP socket owners by connection key · common/winiphlpapi/helper.go、common/winiphlpapi/nsi.go、common/winiphlpapi/syscall_windows.go、common/winiphlpapi/zsyscall_windows.go
- 5293d133c6d2 network: Stagger connection attempts in parallel dial · common/network/multi.go
- 36a109007d6a bufio: Reduce batch packet allocations · common/bufio/packet_batch_mmsg.go、common/bufio/packet_batch_msgx_darwin.go、common/bufio/packet_batch_read.go、common/bufio/packet_batch_sendto_darwin.go
- 0633157b1750 network: Cancel winning attempt context in parallel dial · common/network/multi.go
- 0a9c3f041c18 network: Dial single address directly in parallel dial · common/network/multi.go
- 42efab3c98f8 socks: Share UDP header encoding with the packet offload · protocol/socks/packet.go、protocol/socks/packet_batch.go
- 293aea5148c7 socks: Fix remote address of UDP associate conns on batch reads · protocol/socks/packet_batch.go
- b73a4000db8d network: Fix parallel dial panic on empty destination addresses · common/network/multi.go
- f465ac9edeb6 cache: Fix LruCache.Clear, lock reads, and remove per-entry expiry · common/cache/lrucache.go
- 65ec0bd39b31 control: Remove SetKeepAlivePeriod · common/control/tcp_keep_alive_linux.go、common/control/tcp_keep_alive_stub.go
- 37b826970241 winiphlpapi: Fix lint ·
- 5380e42d66c5 network: Allow syscall read without error handler · common/network/direct.go
- c2d2d0790875 bufio: Fix dropped empty datagrams in bound UDP batch writes · common/bufio/bind_batch.go
- 4600cb2a55be Fix stalled bidirectional relays after half-close · common/bufio/copy.go、common/bufio/relay.go、common/internal/winsock/tcpinfo.go、common/network/close.go 等
- 36ef201ba833 filemanager: Add atomic file write · service/filemanager/manager.go

### sing-anytls

- 3d7db6ab4eb1 Fix session control frame write deadline race · session.go

### sing-cloudflared

- d98994744c34 Add locally managed and quick tunnels · internal/config/runtime_config.go、internal/control/control.go、internal/transport/connection_http2.go、internal/transport/connection_quic.go 等
- 186dd490e040 Retry duplicate edge registrations · internal/control/control.go
- 3219093893e9 Fail start when the tunnel is rejected for good · service.go
- dabe4f1703d1 Use control resolver for feature lookup · internal/discovery/edge_discovery.go、internal/transport/features.go、service.go
- 2a193a6e353e Balance HA connections across edge regions and address families · service.go
- 52a3a5dde868 Fix origin connect timeout cutting off HTTP responses and missing QUIC stream cancellation · dispatch.go、internal/transport/connection_quic.go、router_pipe.go、special_service.go
- 90d26f53df6a Propagate tunnel stream closure to connection relays · dispatch.go、internal/transport/connection_http2.go、internal/transport/connection_quic.go

### sing-ikev2

- 16fa337ebd5d Initial commit · client.go、client_mobility.go、client_session.go、crypto_certificate.go 等
- 78f5eafc9d0f Expose authenticated usernames on incoming IKEv2 packets · client.go、eap_method.go、eap_mschapv2_server.go、eap_tls_server.go 等
- c5de721caf95 Support per-user IKEv2 address pools · options.go、server.go、server_peer.go、server_pool.go
- 3ccc2fd0e583 Expose authenticated usernames by tunnel address instead of per packet · client.go、server.go、server_dispatch.go、server_peer.go 等
- e3a8e7055c6a Simplify README ·
- 10b5bf01520b Use gtcpip for packet processing · esp.go、ike_packet.go、path.go、server.go 等
- cb455528536d Fix authentication of certificate clients using legacy signature methods · crypto_certificate.go
- 9048c43ef92e Remove overly strict validation of peers · crypto_certificate.go、crypto_dh.go、eap_method.go、eap_mschapv2_client.go 等

### sing-mux

- f49bcb152037 Fix protocol conn first write byte count · protocol_conn.go
- 375087483ea2 Fix remote address of client packet conns · client_conn.go
- aa428dfc9967 Fix repeated close of HTTP/2 response bodies · h2mux_conn.go
- d48c34be00f0 Fix client blocked by session dial · client.go
- b6d88a5c7116 Fix brutal exchange ignoring session dial timeout · client.go
- be62aa2f9f05 Remove h2mux server stream limit · h2mux.go
- 87821950f36d Raise h2mux server connection-level flow control limit · h2mux.go
- 6c5b46f55eeb Migrate to golangci-lint v2 · brutal.go、client.go、client_conn.go、h2mux.go 等
- 6681c2396b3d Cancel pending client session dials when all waiters leave · client.go
- f20f812e78df Reject opening streams on closed h2mux client sessions · h2mux.go
- bc4e03cf6f04 Bound h2mux server connection window and concurrent streams · h2mux.go
- cea218a74cf3 Fix missing destination addresses on UDP stream reads · client_conn.go、client_conn_wait.go、server_conn.go
- e0956bd0503b Fix uninitialized padding in requests and frames · padding.go、protocol.go
- 69e57ac81acc Fix min_streams ignored without max_connections · client.go
- 29cb9368ad34 Fix stalled relays after h2mux peer shutdown · client.go、client_conn.go、error.go、h2mux.go 等

### sing-netbird

- a860c75bc845 Initial commit · client.go、configuration.go、control/auth.go、control/dns.go 等

### sing-openconnect

- 6640d51a5532 Retry sessions ended by the server · anyconnect_session.go、pulse_session.go
- 5e9fbd8da3c2 Fix AnyConnect authentication loops · anyconnect_auth.go
- 319773804bdb Fix Fortinet login failures starting SAML · fortinet_auth.go、fortinet_form.go
- 9641733a4d44 Fix AnyConnect disabled timers parsing · cstp_client.go
- 4cf825ac7ac5 Fix sessions through proxied dialers · anyconnect_auth.go、anyconnect_csd.go、cstp_client.go、f5_auth.go 等
- 0b1d63c5595c Remove deprecated NegotiatedProtocolIsMutual · dtls_certificate.go、dtls_certificate_legacy_crypto.go
- a72ef1dd4ddf 〔略〕 · fortinet_auth.go、fortinet_form.go
- 61861c9f342a Fix Fortinet HTML challenges inside tables · fortinet_form.go
- 89c742e08215 Fix stalled tunnel writes blocking dead peer detection · anyconnect_session.go、cstp_keepalive.go、gp_gpst.go、ppp_negotiation.go
- 7a7f321162e0 Add packet rear headroom · esp_packet.go、packet_buffer.go
- 9361132a2cb3 Remove milestone prefixes from test names ·
- c4d0c421f1f8 Separate client authentication, dialing and tunnel sessions · anyconnect_auth.go、anyconnect_csd.go、anyconnect_mca.go、anyconnect_session.go 等
- 77e1a44b4a62 Use gtcpip for packet processing · anyconnect_compression.go、anyconnect_session.go、client.go、cstp_client.go 等
- a3fcf367a93b Define browser authentication modes and form defaults · anyconnect_auth.go、auth_form.go、fortinet_auth.go、gp_auth.go 等
- 1a09e4663452 Add SAML authentication for F5 VPNs · auth_form.go、f5_auth.go

### sing-openvpn

- 6f704e9abb52 Close renegotiated control channels with the transport · control_channel.go、renegotiation.go
- 614dc3b32368 Fix control link write failures resetting key states · control_channel.go
- 43508e943d83 Fix control channel writes blocking on unacknowledged packets · control_channel.go
- b71e3c237bb8 Fix key-method messages without trailing fields · key_method.go
- f007d2a5034f Send the same peer-info on renegotiation · client_session_tls.go
- b04c54bc803b Fix peer-initiated renegotiation · renegotiation.go
- aaf2e09f0549 Fix OpenVPN 2.5.11 interop image package version ·
- f17db6f0e94b Fix sending with renegotiated key before deferred authentication · client_control.go、client_session_tls.go、peer_data.go、peer_session.go 等
- 4e95f1a2d109 Reconnect client after failed renegotiation · client_session_tls.go、client_supervisor.go、peer_session.go、renegotiation.go 等
- d32722242661 Fix tls-cipher and tls-groups name compatibility · tls_config.go
- d960c91f9c4e Fix suiteb profile not restricting TLS groups · tls_config.go
- 6e716c66e2a8 Fix Netscape certificate type with nonzero unused bits · certificate_purpose.go
- d1e498f993a0 Fix CA purpose check rejecting Netscape certificate type · certificate_purpose.go
- 494cce526aab Fix OCC messages reaching the tunnel in static key mode · client_session_static.go、keepalive.go、peer_data.go
- 1e0240d161ee 〔略〕 · auth.go、challenge.go、client.go、client_supervisor.go 等
- 81b5ce22be5f Fix authenticated user propagation on OpenVPN server packets · server_data.go
- 52dde8efce12 Fix interactive authentication skipped without a configured username · auth.go
- a00012cb7687 Revert "Fix authenticated user propagation on OpenVPN server packets" · server_data.go
- 541f0c235023 Add authenticated username lookup by tunnel address to server · peer_route_registry.go、server_data.go、server_static.go、server_tunnel.go
- 2f2f3d5217db Route outbound data through per-session queues · client.go、client_data.go、client_session_tls.go、errors.go 等
- a14bb01db297 Separate tunnel state, data keys and TLS renegotiation · auth.go、challenge.go、client.go、client_control.go 等
- 74f4ff0a0eea Support per-user OpenVPN address pools · ip_pool.go、options.go、options_validation.go、server_data.go 等
- ab47cee6201b Use gtcpip for packet processing · client_data.go、client_session_static.go、client_session_tls.go、client_tunnel.go 等

### sing-shadowsocks

- 854fa8eed597 Fix SS2022 client request salt check · shadowaead_2022/protocol.go
- b7c69cd26154 Isolate multi-user AEAD UDP sessions by user · shadowaead/service_multi.go
- 4f499931b16e Merge multi-user AEAD UDP session isolation · shadowaead/service_multi.go
- c2a6315dad87 Fix uninitialized padding in Shadowsocks 2022 · shadowaead_2022/protocol.go、shadowaead_2022/service.go

### sing-shadowsocks2

- 52ade8ab7e95 Drop invalid packets in client packet conns · cipher/method_none.go、cipher/method_none_wait.go、shadowaead/method.go、shadowaead/method_wait.go 等
- 46f0d2cda3d6 Propagate non-replay packet read errors in client packet conns · cipher/method_none.go、cipher/method_none_wait.go、shadowaead/method.go、shadowaead/method_wait.go 等
- 5a07ac6276e6 Fix uninitialized padding in Shadowsocks 2022 · shadowaead_2022/method.go

### sing-shadowtls

- ce8a3b8474bb Fix TLS record framing of v2/v3 writes · v2_conn.go、v3_conn.go、v3_constrat.go
- 97863830a3b3 Hash whole socket reads in v2 client · v2_hash.go
- 7a3381b36001 Parse v3 ServerHello with cryptobyte · service.go、v3_client.go、v3_constrat.go、v3_server.go
- 75afc2811389 Tear down both sides when the v3 handshake relay fails · service.go
- 36b642e471d2 Migrate to golangci-lint v2 · service.go
- 7889ef31e05f Frame v2/v3 buffer writes in place and reserve upstream headroom · v2_client.go、v2_conn.go、v3_conn.go
- 48a23e99c5db Relay v3 server handshake records in place with client headroom · v3_server.go

### sing-snell

- 35f4c8bb0c15 Report truncated streams as unexpected EOF · internal/eof/reader.go、snellv4/client.go、snellv4/record.go、snellv4/reuse.go 等
- 044bedded29c Close server reuse sessions on client EOF · snellv5/reuse.go、snellv6/reuse.go
- 6055ff14ad94 Drop UDP responses with non-IP sources · snellv5/packet.go、snellv6/packet.go
- 5f17be4c7a1c Reject writes on closed reuse connections · snellv4/reuse.go、snellv6/reuse.go
- 3016d1926652 Do not let server reuse Close wait for blocked writes · snellv5/reuse.go、snellv6/reuse.go
- 72a9d48fcda7 Do not send EOF on empty v4 writes · snellv4/record.go
- 7077fcaa9718 Return EOF from reuse conn reads after server EOF · snellv4/reuse.go、snellv6/reuse.go
- ff8534efc568 Skip dead idle sessions in client reuse · internal/reuse/conn.go、snellv4/reuse.go、snellv6/reuse.go
- 543d2cb0cbe4 Prefer the most recently pooled reuse session · internal/reuse/reuse.go
- 4c925cc89747 Scope the reuse keep-session flag to one logical connection · snellv4/reuse.go、snellv6/reuse.go
- 52e3444c5a85 Clear reuse conn deadlines before the closing zero chunk · snellv4/reuse.go、snellv6/reuse.go
- ebc566143396 Keep server reuse EOF sticky · snellv5/reuse.go、snellv6/reuse.go
- c01da6d40892 Reply server reuse dial failures with snell-server error codes · internal/reuse/reuse.go、snellv5/reuse.go、snellv6/reuse.go
- dddf94e9e472 Stop limiting UDP datagrams to the frame payload limit · snellv4/packet.go、snellv4/record.go、snellv5/packet.go、snellv5/record.go
- 02ededadbe08 Drop over-maximum UDP datagrams like EMSGSIZE · error_posix.go、error_windows.go、snell.go、snellv4/record.go 等
- 7801e3f7a861 Use the packet too big errno from sing · error_posix.go、error_windows.go、snell.go
- cf11245c5d9c Allocate split vectorised records with upstream headroom · snellv4/record.go、snellv5/record.go、snellv6/record.go、snellv6/shaped.go
- 88e7b3e7e529 Remove the v4 packet write headroom fallback · snellv4/record.go
- a2db2d21ec06 Send all records of a v4 write in one upstream write · snellv4/record.go
- 408285b2f496 Tidy test module for sing update ·
- 6be4ed9421fb Fix stalled relays over reused Snell connections · internal/reuse/conn.go、internal/reuse/read.go、obfs.go、snellv4/reuse.go 等

### sing-sstp

- 138156d31ded Initial commit · call.go、client.go、internal/auth/chap.go、internal/auth/config.go 等
- 7984c15784a9 Use gtcpip for packet processing · internal/ip/dhcp4.go、internal/ip/dhcp6.go、internal/ip/discovery.go、internal/ip/ipv6.go 等
- 1b06ff5a4363 Fix stalled writes blocking SSTP echo timeouts · call.go、network.go
- 6364445b0f84 Fix default client Host header fallback to TLS server name · client.go
- 7015ca634cbb Fix lost disconnect cause after stalled SSTP writes · call.go、packet.go
- ea01cc0ca99a Fix overly strict validation rejecting compatible SSTP peers · call.go、internal/auth/chap.go、internal/auth/eap.go、internal/auth/eap_chap.go 等
- e0309992b8c5 〔略〕 · internal/auth/eap_tls.go

### sing-usbip

- acdb2783a594 Fix missing endpoint interval on macOS client · client_darwin.go、endpoint_darwin.go、usbhost_darwin.go
- a33fc94e1a16 Fix control transfers interrupted by endpoint pauses on macOS · endpoint_darwin.go
- 0f936bd57231 Support filtered USB/IP listeners, remote device discovery and iOS hosts · client.go、client_assignment.go、client_shared.go、control_protocol.go 等
- 3940192b4255 Fix USB/IP transfer completion and cancellation ordering · session_userspace.go、usbip_peer.go
- 4f0c50219ac4 Tie USB/IP imports to the lifetime of the exported device · dynamic_host.go、export_ledger.go、handoff_linux.go、host_darwin.go 等
- e18944114f47 Share USB/IP discovery and import all matching devices once · client.go、client_assignment.go、client_shared.go、cmd/sing-usbip/list.go 等
- 85f9c3e9d2f5 Restore Linux USB interface drivers and synchronize usbfs configuration · data_protocol.go、local_device_linux.go、usbfs_linux.go
- a01636df5a1d Fix Apple USB/IP transfer status, bulk termination and controller teardown · data_protocol.go、endpoint_darwin.go、engine_darwin.go、engine_windows.go 等
- 319ba1040798 Fix Windows USB device capture, serial matching and transfer boundaries · engine_windows.go、host_windows.go、internal/vboxusb/device_windows.go、internal/vboxusb/pnp_windows.go 等
- 20ca06a085d0 Preserve USB transfer results across cancellation and endpoint pauses · data_protocol.go、endpoint_darwin.go、session_userspace.go、urb_transaction.go 等
- bae4aa0628ab Remove control transfer wait on macOS endpoint pause · endpoint_darwin.go
- a529b3230967 Fix Linux exports left bound to usbip-host after release · host_linux.go
- 73b171fd93f4 Fix clearing halt of the default control endpoint on Linux usbfs · usbfs_linux.go
- 0c4b356e3632 Fix duplicated bulk writes and endless capture retries on Windows · engine_windows.go、host_windows.go
- 9b98aa2e5327 Fix canceled USB transfers reported as stalls on Windows · engine_windows.go
- 1dddbdd2f7b6 Fix USB control read transfers on Windows · engine_windows.go
- 7b255b498dca Fix USB control transfers interrupted by endpoint pauses on macOS · endpoint_darwin.go、usbhost_controller_darwin.go
- 8c7044b630de Notify USB/IP clients of an empty initial device list · remote_client.go
- bab083214ecb Fix Linux USB/IP integration tests and Windows lint · host_windows.go
- 546702904739 Replace locked device filter callbacks with explicit device keys and snapshots · client.go、match.go、remote_client.go、server.go 等

### sing-vmess

- b01463cef941 packetaddr: Fix WriteTo byte count and buffer handling · packetaddr/conn.go
- f1405f49d0f3 Fix remote address of client packet conns · client.go、vless/client.go、xudp.go
- 2647710d7c0d Remove locks from chunk writers · chunk_length_aead.go、chunk_length_stream.go、chunk_stream_checksum.go
- b60f11eb338a Fix concurrent writes in mux server · mux.go
- 79ff640611a6 Fix buffer leaks in write paths · client.go、mux_wrapper.go、service.go、xudp.go
- d800eb57f96c Fix legacy request data read after release · service.go
- ca746ebade33 Fix mux wrapper reads into short buffers · mux_wrapper.go
- 4acc92a6f6c6 Fix xudp unexpected frame error reading wrong byte · xudp.go
- f97239c0f17e Remove headroom copy fallback in packetaddr WritePacket · packetaddr/conn.go
- fbec9c294e40 Fix redundant close replies and sending to ended sessions in mux server · mux.go
- 85fef2d8184a Fix uninitialized padding in VMess requests and Vision · client.go、vless/vision.go
- 389585b06e6f Fix VMess request sent after header encoding failure · client.go
- 5c5b8b6b1e07 vless: Support bidirectional splice for Vision direct mode · vless/vision.go、vless/vision_utls.go
- 561306bba469 vless: Remove redundant closed state from Vision conn · vless/vision.go
- cfd88b812f47 Close the VMess mux connection when its stream ends · mux_wrapper.go

### sing-ffi

- 00539dd57a02 Initial commit · cmd/sing-ffi/cache.go、cmd/sing-ffi/cmd_package.go、cmd/sing-ffi/cmd_project.go、cmd/sing-ffi/main.go 等
- 1b392eaed326 Reduce Android library size with packed relocations · internal/android/toolchain.go
- d80032520d4d Support Go 1.26 · internal/project/load.go
- 59be07dba098 Support asynchronous Go interface callbacks · cmd/sing-ffi/testdata/catalog/catalog.go、internal/android/build.go、internal/bind/bind.go、internal/bind/csharp.go 等
- ff1e8abacaf7 Add GPL-3.0-or-later license ·
- 028fd555e833 Rename .NET native libraries and binding assemblies · internal/bind/csharp.go、internal/csharp/build.go、internal/csharp/target.go
- 2b882691a125 Bind context.Context as host async and build only from ffi.json projects · cmd/sing-ffi/cache.go、cmd/sing-ffi/cmd_project.go、cmd/sing-ffi/main.go、cmd/sing-ffi/testdata/catalog/catalog.go 等
- eb49af008adb Reject object slices in value struct fields and skip linker search directories in build cache · cmd/sing-ffi/cache.go、internal/bind/bind.go
- aebf69fa744d Support Go standard library overlays · internal/bind/bind.go、internal/native/build.go、internal/native/inspect.go、internal/project/load.go 等

## 未解析的 pin

LX sing-quic 8f876198ea59 不在本次 Git 可达分支中。第二轮在隔离副本下载精确模块 v0.7.2-0.20261223024356-8f876198ea59，Origin Hash 为 8f876198ea599b16336ef4ca3ebaa7b6db09fa4f，Sum 为 h1:vggh018+rLq/zzdso3eOBZkpKhURTR1ANPPWfS8DLK4=。已按精确模块源码对照三个接收循环。历史中间 pin 仍待逐项核实。
