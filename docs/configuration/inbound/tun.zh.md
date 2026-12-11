---
icon: material/new-box
---

!!! quote "sing-box 1.15.0 涓殑鏇存敼"

    :material-plus: [auto_redirect_tproxy_mark](#auto_redirect_tproxy_mark)  
    :material-plus: [file_descriptor](#file_descriptor)  
    :material-plus: [multi_queue](#multi_queue)  
    :material-delete-clock: [stack](#stack)

!!! quote "sing-box 1.14.0 涓殑鏇存敼"

    :material-plus: [include_mac_address](#include_mac_address)  
    :material-plus: [exclude_mac_address](#exclude_mac_address)  
    :material-plus: [dns_mode](#dns_mode)  
    :material-plus: [dns_address](#dns_address)  
    :material-plus: [netns](#netns)  
    :material-plus: [udp_mapping](/zh/configuration/shared/udp-nat/#udp_mapping)  
    :material-plus: [udp_filtering](/zh/configuration/shared/udp-nat/#udp_filtering)  
    :material-plus: [udp_nat_max](/zh/configuration/shared/udp-nat/#udp_nat_max)

!!! quote "sing-box 1.13.3 涓殑鏇存敼"

    :material-alert: [strict_route](#strict_route)

!!! quote "sing-box 1.13.0 涓殑鏇存敼"

    :material-plus: [auto_redirect_reset_mark](#auto_redirect_reset_mark)  
    :material-plus: [auto_redirect_nfqueue](#auto_redirect_nfqueue)  
    :material-plus: [exclude_mptcp](#exclude_mptcp)  
    :material-plus: [auto_redirect_iproute2_fallback_rule_index](#auto_redirect_iproute2_fallback_rule_index)

!!! quote "sing-box 1.12.0 涓殑鏇存敼"

    :material-plus: [loopback_address](#loopback_address)

!!! quote "sing-box 1.11.0 涓殑鏇存敼"

    :material-delete-alert: [gso](#gso)  
    :material-alert-decagram: [route_address_set](#stack)  
    :material-alert-decagram: [route_exclude_address_set](#stack)

!!! quote "sing-box 1.10.0 涓殑鏇存敼"

    :material-plus: [address](#address)  
    :material-delete-clock: [inet4_address](#inet4_address)  
    :material-delete-clock: [inet6_address](#inet6_address)  
    :material-plus: [route_address](#route_address)  
    :material-delete-clock: [inet4_route_address](#inet4_route_address)  
    :material-delete-clock: [inet6_route_address](#inet6_route_address)  
    :material-plus: [route_exclude_address](#route_address)  
    :material-delete-clock: [inet4_route_exclude_address](#inet4_route_exclude_address)  
    :material-delete-clock: [inet6_route_exclude_address](#inet6_route_exclude_address)  
    :material-plus: [iproute2_table_index](#iproute2_table_index)  
    :material-plus: [iproute2_rule_index](#iproute2_table_index)  
    :material-plus: [auto_redirect](#auto_redirect)  
    :material-plus: [auto_redirect_input_mark](#auto_redirect_input_mark)  
    :material-plus: [auto_redirect_output_mark](#auto_redirect_output_mark)  
    :material-plus: [route_address_set](#route_address_set)  
    :material-plus: [route_exclude_address_set](#route_address_set)

!!! quote "sing-box 1.9.0 涓殑鏇存敼"

    :material-plus: [platform.http_proxy.bypass_domain](#platformhttp_proxybypass_domain)  
    :material-plus: [platform.http_proxy.match_domain](#platformhttp_proxymatch_domain)

!!! quote "sing-box 1.8.0 涓殑鏇存敼"

    :material-plus: [gso](#gso)  
    :material-alert-decagram: [stack](#stack)

!!! quote ""

    浠呮敮鎸?Linux銆乄indows 鍜?macOS銆?
### 缁撴瀯

```json
{
  "type": "tun",
  "tag": "tun-in",
  "interface_name": "tun0",
  "address": [
    "172.18.0.1/30",
    "fdfe:dcba:9876::1/126"
  ],
  "mtu": 9000,
  "dns_mode": "hijack",
  "dns_address": [
    "172.18.0.2",
    "fdfe:dcba:9876::2"
  ],
  "auto_route": true,
  "iproute2_table_index": 2022,
  "iproute2_rule_index": 9000,
  "auto_redirect": true,
  "auto_redirect_input_mark": "0x2023",
  "auto_redirect_output_mark": "0x2024",
  "auto_redirect_reset_mark": "0x2025",
  "auto_redirect_tproxy_mark": "0x2026",
  "auto_redirect_nfqueue": 100,
  "auto_redirect_iproute2_fallback_rule_index": 32768,
  "exclude_mptcp": false,
  "loopback_address": [
    "10.7.0.1"
  ],
  "strict_route": true,
  "route_address": [
    "0.0.0.0/1",
    "128.0.0.0/1",
    "::/1",
    "8000::/1"
  ],

  "route_exclude_address": [
    "192.168.0.0/16",
    "fc00::/7"
  ],
  "route_address_set": [
    "geoip-cloudflare"
  ],
  "route_exclude_address_set": [
    "geoip-cn"
  ],
  "endpoint_independent_nat": false,

  ... // UDP NAT 瀛楁

  "multi_queue": false,
  "include_interface": [
    "lan0"
  ],
  "exclude_interface": [
    "lan1"
  ],
  "include_uid": [
    0
  ],
  "include_uid_range": [
    "1000:99999"
  ],
  "exclude_uid": [
    1000
  ],
  "exclude_uid_range": [
    "1000:99999"
  ],
  "include_android_user": [
    0,
    10
  ],
  "include_package": [
    "com.android.chrome"
  ],
  "exclude_package": [
    "com.android.captiveportallogin"
  ],
  "include_mac_address": [
    "00:11:22:33:44:55"
  ],
  "exclude_mac_address": [
    "66:77:88:99:aa:bb"
  ],
  "platform": {
    "http_proxy": {
      "enabled": false,
      "server": "127.0.0.1",
      "server_port": 8080,
      "bypass_domain": [],
      "match_domain": []
    }
  },

  // 宸插純鐢?  "stack": "system",
  "gso": false,
  "inet4_address": [
    "172.19.0.1/30"
  ],
  "inet6_address": [
    "fdfe:dcba:9876::1/126"
  ],
  "inet4_route_address": [
    "0.0.0.0/1",
    "128.0.0.0/1"
  ],
  "inet6_route_address": [
    "::/1",
    "8000::/1"
  ],
  "inet4_route_exclude_address": [
    "192.168.0.0/16"
  ],
  "inet6_route_exclude_address": [
    "fc00::/7"
  ],
  
  ... // 鐩戝惉瀛楁
}
```

!!! note ""

    褰撳唴瀹瑰彧鏈変竴椤规椂锛屽彲浠ュ拷鐣?JSON 鏁扮粍 [] 鏍囩銆?
!!! warning ""

    濡傛灉 tun 鍦ㄩ潪鐗规潈妯″紡涓嬭繍琛岋紝鍦板潃鍜?MTU 灏嗕笉浼氳嚜鍔ㄩ厤缃紝璇风‘淇濊缃纭€?
### Tun 瀛楁

#### interface_name

铏氭嫙璁惧鍚嶇О锛岄粯璁よ嚜鍔ㄩ€夋嫨銆?
#### file_descriptor

!!! quote ""

    仅支持 Linux。

使用已经打开的 TUN 设备，而不是新建一个。由启动器（容器运行时、Android 应用或测试夹具）打开设备，
把描述符传入进程，并在这里指定。

```json
{
  "type": "tun",
  "tag": "tun-in",
  "file_descriptor": 3,
  "stack": "system"
}
```

sing-box 用 `F_DUPFD_CLOEXEC` 复制该描述符，把副本交给设备并由设备持有：入站停止时关闭的是副本，
启动器原来的描述符保持打开。这里不会新建设备，也不会配置设备的地址与 MTU——这些应由启动器在交出
描述符之前完成。

因为设备由启动器持有，本选项与所有"让 sing-box 创建或配置设备"的字段冲突：`interface_name`、
`netns`、`auto_route`、`auto_redirect`、`multi_queue` 以及平台接口。与其中任何一个同时使用，入站会以
明确的冲突错误启动失败，而不是悄悄忽略其中一个。描述符未打开或不是 TUN 设备时同样启动失败。

#### netns

!!! question "鑷?sing-box 1.14.0 璧?

!!! quote ""

    浠呮敮鎸?Linux銆?
鍦ㄦ寚瀹氱殑缃戠粶鍛藉悕绌洪棿涓垱寤?tun 鎺ュ彛锛屽彲浠ユ槸鍚嶇О銆佽矾寰勶紝鎴朳缃戠粶鍛藉悕绌洪棿](/zh/configuration/network-namespace/)鐨勬爣绛俱€?
璁剧疆鍚庯紝`auto_route` 鍜?`auto_redirect` 鍦ㄨ鍛藉悕绌洪棿鍐呯敓鏁堬紱鑻ュ懡鍚嶇┖闂村綊褰撳墠鐢ㄦ埛鎵€鏈夛紝鍒欐棤闇€ root 鏉冮檺銆?
涓?`platform` 鍐茬獊銆?
#### address

!!! question "鑷?sing-box 1.10.0 璧?

==蹇呭～==

tun 鎺ュ彛鐨?IPv4 鍜?IPv6 鍓嶇紑銆?
#### inet4_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet4_address` 宸插悎骞跺埌 `address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
==蹇呭～==

tun 鎺ュ彛鐨?IPv4 鍓嶇紑銆?
#### inet6_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet6_address` 宸插悎骞跺埌 `address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
tun 鎺ュ彛鐨?IPv6 鍓嶇紑銆?
#### mtu

鏈€澶т紶杈撳崟鍏冦€?
#### dns_mode

!!! question "鑷?sing-box 1.14.0 璧?

TUN 鎺ュ彛涓?DNS 鐨勫鐞嗘柟寮忋€?
| 妯″紡       | 鎻忚堪                                                                                                  |
|------------|-------------------------------------------------------------------------------------------------------|
| `disabled` | 涓嶈缃師鐢?DNS锛屼篃涓嶅姭鎸?DNS 娴侀噺銆?                                                                   |
| `native`   | 灏藉彲鑳借缃钩鍙扮殑鍘熺敓鎺ュ彛 DNS锛歐indows 涓?Apple 涓婄殑鎺ュ彛 DNS锛孡inux 涓婄殑 `systemd-resolved` 鎺ュ彛 DNS銆?  |
| `hijack`   | 涓?`native` 鐩稿悓锛屽苟棰濆鎵ц涓嬫枃鎵€杩扮殑 53 绔彛鍔寔銆?                                                 |

鍚敤 [`auto_route`](#auto_route) 鏃堕粯璁や娇鐢?`hijack`锛屽惁鍒欓粯璁や娇鐢?`disabled`銆?
`hijack` 鍦?`native` 涔嬩笂棰濆鎵ц锛?
*Linux*锛氬彂寰€鏈満鎺ュ彛鍦板潃锛堝 `127.0.0.53` 鎴栨湰鏈?LAN 鎺ュ彛 IP锛夌殑 DNS 涓嶄細琚姭鎸併€?
- 鏈惎鐢?`auto_redirect` 鏃讹細鍙戝線鐩磋繛瀛愮綉鐨?53 绔彛娴侀噺涔熶細缁忕敱 TUN 璺敱銆?- 鍚敤 `auto_redirect` 鏃讹細53 绔彛娴侀噺琚噸瀹氬悜鑷?  [`dns_address`](#dns_address)銆?
*Windows 鍚敤 [`strict_route`](#strict_route) 鏃?锛氶樆姝㈢粡鐢遍潪 TUN 鎺ュ彛鐨?53 绔彛娴侀噺銆?
#### dns_address

!!! question "鑷?sing-box 1.14.0 璧?

[`dns_mode`](#dns_mode) 浣跨敤鐨?DNS 鏈嶅姟鍣ㄥ湴鍧€鍒楄〃銆?
鏈缃椂锛屼娇鐢?[`address`](#address) 涓涓€涓?IPv4 鍜?IPv6 鏉＄洰鐨勪笅涓€涓湴鍧€锛?鍙戝線璇ュ湴鍧€鐨勮繛鎺ユ寜 [`hijack-dns`](/zh/configuration/route/rule_action/#hijack-dns) 璺敱鍔ㄤ綔澶勭悊銆?
璁剧疆鍚庯紝璇烽厤缃?[`hijack-dns`](/zh/configuration/route/rule_action/#hijack-dns)
璺敱瑙勫垯浠ュ鐞嗗彂寰€杩欎簺鍦板潃鐨?DNS 娴侀噺銆?
#### gso

!!! failure "宸插湪 sing-box 1.11.0 搴熷純"

    GSO 瀵逛簬閫忔槑浠ｇ悊鍦烘櫙娌℃湁浼樺娍锛屽凡搴熷純鍜屼笉鍐嶇敓鏁堬紝涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
!!! question "鑷?sing-box 1.8.0 璧?

!!! quote ""

    浠呮敮鎸?Linux銆?
鍚敤閫氱敤鍒嗘鍗歌浇銆?
#### auto_route

璁剧疆鍒?Tun 鐨勯粯璁よ矾鐢便€?
!!! quote ""

    涓洪伩鍏嶆祦閲忕幆鍥烇紝璇疯缃?`route.auto_detect_interface` 鎴?`route.default_interface` 鎴?`outbound.bind_interface`銆?
!!! note "涓?Android VPN 涓€璧蜂娇鐢?

    VPN 榛樿浼樺厛浜?tun銆傝浣?tun 缁忚繃 VPN锛屽惎鐢?`route.override_android_vpn`銆?
!!! note "涔熷惎鐢?`auto_redirect`"

  鍦?Linux 涓婂缁堟帹鑽愪娇鐢?`auto_redirect`锛屽畠鎻愪緵鏇村ソ鐨勮矾鐢憋紝 鏇撮珮鐨勬€ц兘锛堜紭浜?tproxy锛夛紝 骞堕伩鍏?TUN 涓?Docker 妗ユ帴缃戠粶鍐茬獊銆?
#### iproute2_table_index

!!! question "鑷?sing-box 1.10.0 璧?

`auto_route` 鐢熸垚鐨?iproute2 璺敱琛ㄧ储寮曘€?
榛樿浣跨敤 `2022`銆?
#### iproute2_rule_index

!!! question "鑷?sing-box 1.10.0 璧?

`auto_route` 鐢熸垚鐨?iproute2 瑙勫垯璧峰绱㈠紩銆?
榛樿浣跨敤 `9000`銆?
#### auto_redirect

!!! question "鑷?sing-box 1.10.0 璧?

!!! quote ""

    浠呮敮鎸?Linux锛屼笖闇€瑕?`auto_route` 宸插惎鐢ㄣ€?
閫氳繃浣跨敤 nftables 鏀瑰杽 TUN 璺敱鍜屾€ц兘銆?
鍦?Linux 涓婂缁堟帹鑽愪娇鐢?`auto_redirect`锛屽畠鎻愪緵鏇村ソ鐨勮矾鐢便€佹洿楂樼殑鎬ц兘锛堜紭浜?tproxy锛夛紝骞堕伩鍏嶄簡 TUN 鍜?Docker 妗ユ帴缃戠粶涔嬮棿鐨勫啿绐併€?
棰勫尮閰嶉渶瑕佸唴鏍告敮鎸?nfqueue锛坄nfnetlink_queue`锛夈€?
`auto_redirect` 鍦?Android 涓婇€氳繃鍥惧舰瀹㈡埛绔殑 root 鏈嶅姟鎴?root shell 寰楀埌瀹屾暣鏀寔锛屽寘鎷浆鍙戞祦閲忥紙鐑偣銆佷腑缁у櫒锛夈€?
`auto_redirect` 杩樹細鑷姩灏嗗吋瀹规€ц鍒欐彃鍏?OpenWrt 鐨?fw4 琛ㄤ腑锛屽嵆鏃犻渶棰濆閰嶇疆鍗冲彲鍦ㄨ矾鐢卞櫒涓婂伐浣溿€?
涓?`route.default_mark` 鍜?`[dialOptions].routing_mark` 鍐茬獊銆?
#### auto_redirect_input_mark

!!! question "鑷?sing-box 1.10.0 璧?

`auto_redirect` 浣跨敤鐨勮繛鎺ヨ緭鍏ユ爣璁般€?
榛樿浣跨敤 `0x2023`锛圓ndroid 涓婁负 `0x400000`锛夈€?
#### auto_redirect_output_mark

!!! question "鑷?sing-box 1.10.0 璧?

`auto_redirect` 浣跨敤鐨勮繛鎺ヨ緭鍑烘爣璁般€?
榛樿浣跨敤 `0x2024`锛圓ndroid 涓婁负 `0x200000`锛夈€?
#### auto_redirect_reset_mark

!!! question "鑷?sing-box 1.13.0 璧?

`auto_redirect` 棰勫尮閰嶄娇鐢ㄧ殑杩炴帴閲嶇疆鏍囪銆?
榛樿浣跨敤 `0x2025`锛圓ndroid 涓婁负 `0x600000`锛夈€?
#### auto_redirect_tproxy_mark

!!! question "鑷?sing-box 1.15.0 璧?

`auto_redirect` iptables 鍚庣涓?IPv6 TCP 浣跨敤鐨勮繛鎺?TPROXY 鏍囪銆?
榛樿浣跨敤 `0x2026`锛圓ndroid 涓婁负 `0x800000`锛夈€?
#### auto_redirect_nfqueue

!!! question "鑷?sing-box 1.13.0 璧?

`auto_redirect` 棰勫尮閰嶄娇鐢ㄧ殑 NFQueue 缂栧彿銆?
榛樿浣跨敤 `100`銆?
#### auto_redirect_iproute2_fallback_rule_index

!!! question "鑷?sing-box 1.12.18 璧?

`auto_redirect` 鐢熸垚鐨?iproute2 鍥為€€瑙勫垯绱㈠紩銆?
姝よ鍒欏湪绯荤粺榛樿瑙勫垯锛?2766: main锛?2767: default锛変箣鍚庢鏌ワ紝
浠呭綋绯荤粺璺敱琛ㄤ腑鏈壘鍒拌矾鐢辨椂鎵嶅皢娴侀噺璺敱鍒?sing-box 璺敱琛ㄣ€?
榛樿浣跨敤 `32768`銆?
#### exclude_mptcp

!!! question "鑷?sing-box 1.13.0 璧?

!!! quote ""

    浠呮敮鎸?Linux锛屼笖闇€瑕?nftables锛宍auto_route` 鍜?`auto_redirect` 宸插惎鐢ㄣ€?
鐢变簬鍗忚闄愬埗锛孧PTCP 鏃犳硶琚€忔槑浠ｇ悊銆?
姝ょ被娴侀噺閫氬父鐢?Apple 绯荤粺鍒涘缓銆?
鍚敤鏃讹紝MPTCP 杩炴帴灏嗙粫杩?sing-box 鐩存帴杩炴帴锛屽惁鍒欙紝灏嗚鎷掔粷浠ラ伩鍏嶉敊璇€?
#### loopback_address

!!! question "鑷?sing-box 1.12.0 璧?

鐜洖鍦板潃鏄敤浜庝娇鎸囧悜鎸囧畾鍦板潃鐨?TCP 杩炴帴杩炴帴鍒版潵婧愬湴鍧€鐨勩€?
灏嗛€夐」鍊艰缃负 `10.7.0.1` 鍙疄鐜颁笌 SideStore/StosVPN 鐩稿悓鐨勮涓恒€?
IPv4-mapped IPv6 鍐欐硶锛堝 `::ffff:10.7.0.1`锛変細鍦?TUN 杈圭晫瑙勮寖鍖栦负 IPv4锛氭爤浼氭妸鏁版嵁鍖呯洰鐨勫湴
Unmap 鍚庝笌 IPv4 鍒楄〃姣旇緝锛屽钩鍙颁富鏈鸿矾鐢变篃浣跨敤鍚屼竴鏃忋€傛櫘閫?IPv4/IPv6 鏉＄洰淇濇寔鍘熸棌涓庨『搴忋€?
褰撳惎鐢?`auto_redirect` 鏃讹紝鍙互浣滀负缃戝叧涓哄眬鍩熺綉璁惧锛堣€屼笉浠呬粎鏄湰鍦帮級瀹炵幇鐩稿悓鐨勮涓恒€?
#### strict_route

褰撳惎鐢?`auto_route` 鏃讹紝寮哄埗鎵ц涓ユ牸鐨勮矾鐢辫鍒欙細

*鍦?Linux 涓?锛?
* 浣夸笉鏀寔鐨勭綉缁滀笉鍙揪銆?* 鍑轰簬鍘嗗彶閬楃暀鍘熷洜锛屽綋鏈惎鐢?`strict_route` 鎴?`auto_redirect` 鏃讹紝鎵€鏈?ICMP 娴侀噺灏嗕笉浼氶€氳繃 TUN銆?* 褰撳惎鐢?`auto_redirect` 鏃讹紝`strict_route` 涔熷奖鍝?`SO_BINDTODEVICE` 娴侀噺锛?    * 鍚敤锛歚SO_BINDTODEVICE` 娴侀噺琚噸瀹氬悜閫氳繃 sing-box銆?    * 绂佺敤锛歚SO_BINDTODEVICE` 娴侀噺缁曡繃 sing-box銆?
*鍦?Windows 涓?锛?
* 浣夸笉鏀寔鐨勭綉缁滀笉鍙揪銆?* 闃绘 Windows 鐨?[鏅€氬瀹夸富 DNS 瑙ｆ瀽琛屼负](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-server-2008-R2-and-2008/dd197552%28v%3Dws.10%29) 閫犳垚鐨?DNS 娉勯湶

瀹冨彲鑳戒細浣挎煇浜?Windows 搴旂敤绋嬪簭锛堝 VirtualBox锛夊湪鏌愪簺鎯呭喌涓嬫棤娉曟甯稿伐浣溿€?
#### route_address

!!! question "鑷?sing-box 1.10.0 璧?

璁剧疆鍒?Tun 鐨勮嚜瀹氫箟璺敱銆?
#### inet4_route_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet4_route_address` 宸插悎骞跺埌 `route_address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
鍚敤 `auto_route` 鏃朵娇鐢ㄨ嚜瀹氫箟璺敱鑰屼笉鏄粯璁よ矾鐢便€?
#### inet6_route_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet6_route_address` 宸插悎骞跺埌 `route_address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
鍚敤 `auto_route` 鏃朵娇鐢ㄨ嚜瀹氫箟璺敱鑰屼笉鏄粯璁よ矾鐢便€?
#### route_exclude_address

!!! question "鑷?sing-box 1.10.0 璧?

璁剧疆鍒?Tun 鐨勬帓闄よ嚜瀹氫箟璺敱銆?
#### inet4_route_exclude_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet4_route_exclude_address` 宸插悎骞跺埌 `route_exclude_address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
鍚敤 `auto_route` 鏃舵帓闄よ嚜瀹氫箟璺敱銆?
#### inet6_route_exclude_address

!!! failure "宸插湪 sing-box 1.10.0 搴熷純"

    `inet6_route_exclude_address` 宸插悎骞跺埌 `route_exclude_address` 涓斿皢鍦?sing-box 1.12.0 涓绉婚櫎銆?
鍚敤 `auto_route` 鏃舵帓闄よ嚜瀹氫箟璺敱銆?
#### route_address_set

=== "`auto_redirect` 宸插惎鐢?

    !!! question "鑷?sing-box 1.10.0 璧?
    
    !!! quote ""
    
        浠呮敮鎸?Linux锛屼笖闇€瑕?`auto_route` 鍜?`auto_redirect` 宸插惎鐢ㄣ€?    
    鍦ㄩ鍖归厤涓尮閰嶆寚瀹氳鍒欓泦涓殑鐩爣 IP CIDR 瑙勫垯銆?    涓嶅尮閰嶇殑娴侀噺灏嗙粫杩?sing-box 璺敱銆?
=== "`auto_redirect` 鏈惎鐢?

    !!! question "鑷?sing-box 1.11.0 璧?

    灏嗘寚瀹氳鍒欓泦涓殑鐩爣 IP CIDR 瑙勫垯娣诲姞鍒拌矾鐢憋紝鐩稿綋浜庢坊鍔犲埌 `route_address`銆?    涓嶅尮閰嶇殑娴侀噺灏嗙粫杩?sing-box 璺敱銆?
    璇锋敞鎰忥紝鐢变簬 Android VpnService 鏃犳硶澶勭悊澶ч噺璺敱锛圖eadSystemException锛夛紝
    鍥犳瀹?*鍦?Android 鍥惧舰瀹㈡埛绔笂涓嶈捣浣滅敤**锛屼絾闄ゆ涔嬪锛屽畠鍦ㄦ墍鏈夊懡浠よ瀹㈡埛绔拰 Apple 骞冲彴涓婇兘鍙互姝ｅ父宸ヤ綔銆?
#### route_exclude_address_set

=== "`auto_redirect` 宸插惎鐢?

    !!! question "鑷?sing-box 1.10.0 璧?
    
    !!! quote ""
    
        浠呮敮鎸?Linux锛屼笖闇€瑕?`auto_route` 鍜?`auto_redirect` 宸插惎鐢ㄣ€?
    鍦ㄩ鍖归厤涓尮閰嶆寚瀹氳鍒欓泦涓殑鐩爣 IP CIDR 瑙勫垯銆?    鍖归厤鐨勬祦閲忓皢缁曡繃 sing-box 璺敱銆?
    涓?`route.default_mark` 鍜?`[dialOptions].routing_mark` 鍐茬獊銆?
=== "`auto_redirect` 鏈惎鐢?

    !!! question "鑷?sing-box 1.11.0 璧?

    灏嗘寚瀹氳鍒欓泦涓殑鐩爣 IP CIDR 瑙勫垯娣诲姞鍒拌矾鐢憋紝鐩稿綋浜庢坊鍔犲埌 `route_exclude_address`銆?    鍖归厤鐨勬祦閲忓皢缁曡繃 sing-box 璺敱銆?
    璇锋敞鎰忥紝鐢变簬 Android VpnService 鏃犳硶澶勭悊澶ч噺璺敱锛圖eadSystemException锛夛紝
    鍥犳瀹?*鍦?Android 鍥惧舰瀹㈡埛绔笂涓嶈捣浣滅敤**锛屼絾闄ゆ涔嬪锛屽畠鍦ㄦ墍鏈夊懡浠よ瀹㈡埛绔拰 Apple 骞冲彴涓婇兘鍙互姝ｅ父宸ヤ綔銆?
#### endpoint_independent_nat

姝ら€夐」鑷?sing-box 1.11.0 璧蜂笉鍐嶇敓鏁堬紝鍙粠閰嶇疆涓Щ闄ゃ€?
鑷?sing-box 1.14.0 璧凤紝鍙娇鐢?[UDP NAT 瀛楁](/zh/configuration/shared/udp-nat/)鑷畾涔夋槧灏勫拰杩囨护琛屼负銆?
#### stack

!!! failure "宸插湪 sing-box 1.15.0 搴熷純"

    `stack` 宸插簾寮冿紝骞跺皢鍦?sing-box 1.17.0 涓绉婚櫎銆?    绉婚櫎 `stack` 鍙傛暟浠ヤ娇鐢?sing-tun 鑷湁鐨?TCP/IP stack銆?    鍙傞槄[杩佺Щ鎸囧崡](/zh/migration/#杩佺Щ-tun-stack)銆?
!!! quote "sing-box 1.15.0 涓殑鏇存敼"

    鑷?1.15.0 璧凤紝sing-tun 浣跨敤鑷湁 TCP/IP stack锛屾瀬闄愭€ц兘銆佽兘鏁堜互鍙婂唴瀛樺崰鐢ㄥ潎澶у箙棰嗗厛浜庢墍鏈夋棫瀹炵幇銆?
!!! quote "sing-box 1.8.0 涓殑鏇存敼"

    :material-delete-alert: 鏃х殑 LWIP 鏍堝凡琚純鐢ㄥ苟绉婚櫎銆?
TCP/IP 鏍堛€?
| 鏍?      | 鎻忚堪                                                                                                  | 
|----------|-------------------------------------------------------------------------------------------------------|
| `system` | 鍩轰簬绯荤粺缃戠粶鏍堟墽琛?L3 鍒?L4 杞崲                                                                        |
| `gvisor` | 鍩轰簬 [gVisor](https://github.com/google/gvisor) 铏氭嫙缃戠粶鏍堟墽琛?L3 鍒?L4 杞崲                            |
| `mixed`  | 娣峰悎 `system` TCP 鏍堜笌 `gvisor` UDP 鏍?                                                                |

#### multi_queue

!!! quote ""

    浠呭湪 Linux 涓嬭鏀寔锛屼笖闇€瑕佷娇鐢?sing-tun 鑷湁鐨?TCP/IP stack銆?
鍚敤鍩轰簬 `IFF_MULTI_QUEUE` 鐨勫闃熷垪鏀寔锛屼娇鍚炲悙閲忚兘澶熼殢 CPU 鏍稿績鏁伴噺鎵╁睍銆?
#### include_interface

!!! quote ""

    鎺ュ彛瑙勫垯浠呭湪 Linux 涓嬭鏀寔锛屽苟涓旈渶瑕?`auto_route`銆?
闄愬埗琚矾鐢辩殑鎺ュ彛銆傞粯璁や笉闄愬埗銆?
涓?`exclude_interface` 鍐茬獊銆?
#### exclude_interface

!!! warning ""

    褰?`strict_route` 鍚敤锛屽埌琚帓闄ゆ帴鍙ｇ殑鍥炵▼娴侀噺灏嗕笉浼氳鑷姩鎺掗櫎锛屽洜姝や篃瑕佹坊鍔犲畠浠紙渚嬶細`br-lan` 涓?`pppoe-wan`锛夈€?
鎺掗櫎璺敱鐨勬帴鍙ｃ€?
涓?`include_interface` 鍐茬獊銆?
#### include_uid

!!! quote ""

    UID 瑙勫垯浠呭湪 Linux 涓嬭鏀寔锛屽苟涓旈渶瑕?`auto_route`銆?
闄愬埗琚矾鐢辩殑鐢ㄦ埛銆傞粯璁や笉闄愬埗銆?
#### include_uid_range

闄愬埗琚矾鐢辩殑鐢ㄦ埛鑼冨洿銆?
#### exclude_uid

鎺掗櫎璺敱鐨勭敤鎴枫€?
#### exclude_uid_range

鎺掗櫎璺敱鐨勭敤鎴疯寖鍥淬€?
#### include_android_user

!!! quote ""

    Android 鐢ㄦ埛鍜屽簲鐢ㄨ鍒欎粎鍦?Android 涓嬭鏀寔锛屽苟涓旈渶瑕?`auto_route`銆?
闄愬埗琚矾鐢辩殑 Android 鐢ㄦ埛銆?
| 甯哥敤鐢ㄦ埛 | ID |
|------|----|
| 鎮?   | 0  |
| 宸ヤ綔璧勬枡 | 10 |

#### include_package

闄愬埗琚矾鐢辩殑 Android 搴旂敤鍖呭悕銆?
#### exclude_package

鎺掗櫎璺敱鐨?Android 搴旂敤鍖呭悕銆?
#### include_mac_address

!!! question "鑷?sing-box 1.14.0 璧?

!!! quote ""

    浠呮敮鎸?Linux锛屼笖闇€瑕?`auto_route` 鍜?`auto_redirect` 宸插惎鐢ㄣ€?
闄愬埗琚矾鐢辩殑 MAC 鍦板潃銆傞粯璁や笉闄愬埗銆?
涓?`exclude_mac_address` 鍐茬獊銆?
#### exclude_mac_address

!!! question "鑷?sing-box 1.14.0 璧?

!!! quote ""

    浠呮敮鎸?Linux锛屼笖闇€瑕?`auto_route` 鍜?`auto_redirect` 宸插惎鐢ㄣ€?
鎺掗櫎璺敱鐨?MAC 鍦板潃銆?
涓?`include_mac_address` 鍐茬獊銆?
#### platform

骞冲彴鐗瑰畾鐨勮缃紝鐢卞鎴风搴旂敤鎻愪緵銆?
#### platform.http_proxy

绯荤粺 HTTP 浠ｇ悊璁剧疆銆?
##### platform.http_proxy.enabled

鍚敤绯荤粺 HTTP 浠ｇ悊銆?
##### platform.http_proxy.server

==蹇呭～==

绯荤粺 HTTP 浠ｇ悊鏈嶅姟鍣ㄥ湴鍧€銆?
##### platform.http_proxy.server_port

==蹇呭～==

绯荤粺 HTTP 浠ｇ悊鏈嶅姟鍣ㄧ鍙ｃ€?
##### platform.http_proxy.bypass_domain

!!! note ""

    鍦?Apple 骞冲彴锛宍bypass_domain` 椤瑰尮閰嶄富鏈哄悕 **鍚庣紑**.

缁曡繃浠ｇ悊鐨勪富鏈哄悕鍒楄〃銆?
##### platform.http_proxy.match_domain

!!! quote ""

    浠呭湪 Apple 骞冲彴鍥惧舰瀹㈡埛绔腑鏀寔銆?
浠ｇ悊鐨勪富鏈哄悕鍒楄〃銆?
### UDP NAT 瀛楁

鍙傞槄 [UDP NAT 瀛楁](/zh/configuration/shared/udp-nat/)銆?
### 鐩戝惉瀛楁

鍙傞槄 [鐩戝惉瀛楁](/zh/configuration/shared/listen/)銆?
