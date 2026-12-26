# DEP 文件事件 1

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|1 aee8dd866|submodules/sing-tun|M +1/−1|94280f68f97b → 02095c36751e|改 9f10c8c6f|核消费|
|1 aee8dd866|submodules/wireguard-go|M +1/−1|9115d9022cd0 → c1d613822262|改 139782d6a|核消费|
|3 b7eb47b30|go.mod|M +1/−1|见 pins.md|改 20fd7be5c|核消费|
|3 b7eb47b30|go.sum|M +2/−2||改 20fd7be5c|核消费|
|4 20fd7be5c|go.mod|M +2/−2|见 pins.md|改 469f672e1|核消费|
|4 20fd7be5c|go.sum|M +4/−4||改 469f672e1|核消费|
|7 469f672e1|go.mod|M +1/−1|见 pins.md|改 ffb08ea1b ≈cd7b85f4f|核消费|
|7 469f672e1|go.sum|M +2/−2||改 ffb08ea1b ≈cd7b85f4f|核消费|
|8 ffb08ea1b|go.mod|M +3/−3|见 pins.md|改 3c5862c6b|核消费|
|8 ffb08ea1b|go.sum|M +6/−6||改 3c5862c6b|核消费|
|13 3c5862c6b|go.mod|M +3/−3|见 pins.md|改 298e7af3e ≈f312124af|核消费|
|13 3c5862c6b|go.sum|M +4/−4||改 a9dfdf427 ≈f312124af|核消费|
|14 298e7af3e|go.mod|M +1/−1|见 pins.md|改 a9dfdf427 ≈0dc59c075|核消费|
|25 a9dfdf427|go.mod|M +1/−1|见 pins.md|改 ed6c781b2 ≈d61d0b24e|核消费|
|25 a9dfdf427|go.sum|M +2/−2||改 ed6c781b2 ≈d61d0b24e|核消费|
|32 ed6c781b2|go.mod|M +1/−1|见 pins.md|改 f8193e79a ≈367438220|核消费|
|32 ed6c781b2|go.sum|M +2/−2||改 f8193e79a ≈367438220|核消费|
|40 f8193e79a|go.mod|M +1/−1|见 pins.md|改 4e49f2deb ≈2d428961d|核消费|
|40 f8193e79a|go.sum|M +2/−2||改 4e49f2deb ≈2d428961d|核消费|
|41 4e49f2deb|go.mod|M +1/−1|见 pins.md|改 1a55e9ed2|核消费|
|41 4e49f2deb|go.sum|M +2/−2||改 1a55e9ed2|核消费|
|44 1a55e9ed2|go.mod|M +1/−1|见 pins.md|改 d83f565da ≈55b0591c3|核消费|
|44 1a55e9ed2|go.sum|M +2/−2||改 d83f565da ≈55b0591c3|核消费|
|46 d83f565da|.gitmodules|M +0/−4||改 c0cbee00a|核消费|
|46 d83f565da|go.mod|M +8/−22|见 pins.md|改 30fcffc22|核消费|
|46 d83f565da|go.sum|M +12/−10||改 30fcffc22|核消费|
|46 d83f565da|submodules/gvisor|D +0/−1|117243aa02fa|离 |核消费|
|72 30fcffc22|go.mod|M +1/−1|见 pins.md|改 eabdca618|核消费|
|72 30fcffc22|go.sum|M +2/−2||改 eabdca618|核消费|
|73 eabdca618|go.mod|M +1/−1|见 pins.md|改 02838aff0|核消费|
|73 eabdca618|go.sum|M +2/−2||改 02838aff0|核消费|
|74 02838aff0|go.mod|M +1/−1|见 pins.md|改 f1a71152b|核消费|
|74 02838aff0|go.sum|M +2/−2||改 f1a71152b|核消费|
|76 f1a71152b|go.mod|M +1/−1|见 pins.md|改 1595596e3|核消费|
|76 f1a71152b|go.sum|M +2/−2||改 1595596e3|核消费|
|78 1595596e3|go.mod|M +1/−1|见 pins.md|改 ae5818949|核消费|
|78 1595596e3|go.sum|M +2/−2||改 ae5818949|核消费|
|82 ae5818949|go.mod|M +1/−1|见 pins.md|改 6a8ad0938|核消费|
|82 ae5818949|go.sum|M +2/−2||改 6a8ad0938|核消费|
|83 6a8ad0938|go.mod|M +1/−1|见 pins.md|改 ffe1590c7|核消费|
|83 6a8ad0938|go.sum|M +2/−2||改 ffe1590c7|核消费|
|84 ffe1590c7|go.mod|M +1/−1|见 pins.md|改 f6b7c85ca|核消费|
|84 ffe1590c7|go.sum|M +2/−2||改 f6b7c85ca|核消费|
|85 f6b7c85ca|go.mod|M +1/−1|见 pins.md|改 00b3ac9e8|核消费|
|85 f6b7c85ca|go.sum|M +2/−2||改 00b3ac9e8|核消费|
|86 00b3ac9e8|go.mod|M +1/−1|见 pins.md|改 44e418a35|核消费|
|86 00b3ac9e8|go.sum|M +2/−2||改 44e418a35|核消费|
|87 44e418a35|go.mod|M +1/−1|见 pins.md|改 5127ae901|核消费|
|87 44e418a35|go.sum|M +2/−2||改 5127ae901|核消费|
|88 5127ae901|go.mod|M +2/−2|见 pins.md|改 9ac9a2989|核消费|
|88 5127ae901|go.sum|M +4/−4||改 9ac9a2989|核消费|
|89 9ac9a2989|go.mod|M +1/−1|见 pins.md|改 a5f1d8bb1|核消费|
|89 9ac9a2989|go.sum|M +2/−2||改 a5f1d8bb1|核消费|
|90 a5f1d8bb1|go.mod|M +2/−2|见 pins.md|改 c029b3596|核消费|
|90 a5f1d8bb1|go.sum|M +4/−4||改 c029b3596|核消费|
|93 c029b3596|go.mod|M +1/−1|见 pins.md|改 97f996fac|核消费|
|93 c029b3596|go.sum|M +2/−2||改 97f996fac|核消费|
|94 97f996fac|go.mod|M +1/−1|见 pins.md|改 586b48065|核消费|
|94 97f996fac|go.sum|M +2/−2||改 586b48065|核消费|
|97 586b48065|go.mod|M +1/−1|见 pins.md|改 44e700375|核消费|
|97 586b48065|go.sum|M +2/−2||改 44e700375|核消费|
|99 44e700375|go.mod|M +1/−1|见 pins.md|改 0b83b66c4|核消费|
|99 44e700375|go.sum|M +2/−2||改 0b83b66c4|核消费|
|100 0b83b66c4|go.mod|M +1/−1|见 pins.md|改 b56e1872d|核消费|
|100 0b83b66c4|go.sum|M +2/−2||改 b56e1872d|核消费|
|101 b56e1872d|go.mod|M +1/−1|见 pins.md|改 a907a2c2a|核消费|
|101 b56e1872d|go.sum|M +2/−2||改 a907a2c2a|核消费|
|102 a907a2c2a|go.mod|M +1/−1|见 pins.md|改 9766191e9|核消费|
|102 a907a2c2a|go.sum|M +2/−2||改 9766191e9|核消费|
|103 9766191e9|go.mod|M +1/−1|见 pins.md|改 befb3129a|核消费|
|103 9766191e9|go.sum|M +2/−2||改 befb3129a|核消费|
|104 befb3129a|go.mod|M +3/−3|见 pins.md|改 bff28239c|核消费|
|104 befb3129a|go.sum|M +6/−6||改 bff28239c|核消费|
|105 bff28239c|go.mod|M +2/−2|见 pins.md|改 412e9de45|核消费|
|105 bff28239c|go.sum|M +4/−4||改 412e9de45|核消费|
|106 412e9de45|go.mod|M +1/−1|见 pins.md|改 01a98c303|核消费|
|106 412e9de45|go.sum|M +2/−2||改 01a98c303|核消费|
|107 01a98c303|go.mod|M +1/−1|见 pins.md|改 15ad18ab5|核消费|
|107 01a98c303|go.sum|M +2/−2||改 15ad18ab5|核消费|
|108 15ad18ab5|go.mod|M +1/−1|见 pins.md|改 b03f8b149|核消费|
|108 15ad18ab5|go.sum|M +2/−2||改 b03f8b149|核消费|
|109 b03f8b149|go.mod|M +1/−1|见 pins.md|改 b33a1a5c6|核消费|
|109 b03f8b149|go.sum|M +2/−2||改 b33a1a5c6|核消费|
|110 b33a1a5c6|go.mod|M +1/−1|见 pins.md|改 39545f00a|核消费|
|110 b33a1a5c6|go.sum|M +2/−2||改 39545f00a|核消费|
|112 39545f00a|go.mod|M +1/−1|见 pins.md|改 4234d4cc8|核消费|
|112 39545f00a|go.sum|M +2/−2||改 4234d4cc8|核消费|
|113 4234d4cc8|go.mod|M +2/−2|见 pins.md|改 31aacbfb4 ≈183ce816d|核消费|
|113 4234d4cc8|go.sum|M +4/−4||改 31aacbfb4 ≈183ce816d|核消费|
|116 31aacbfb4|go.mod|M +1/−1|见 pins.md|改 729230af1 ≈cd7b85f4f|核消费|
|116 31aacbfb4|go.sum|M +2/−2||改 729230af1 ≈cd7b85f4f|核消费|
|117 729230af1|go.mod|M +3/−3|见 pins.md|改 c1cc12b3f ≈805852a33|核消费|
|117 729230af1|go.sum|M +6/−6||改 c1cc12b3f ≈805852a33|核消费|
|122 c1cc12b3f|go.mod|M +3/−3|见 pins.md|改 1ec54398d ≈f312124af|核消费|
|122 c1cc12b3f|go.sum|M +4/−4||改 3a8c595be ≈f312124af|核消费|
|123 1ec54398d|go.mod|M +1/−1|见 pins.md|改 3a8c595be ≈0dc59c075|核消费|
|134 3a8c595be|go.mod|M +1/−1|见 pins.md|改 3cd77ab49 ≈d61d0b24e|核消费|
|134 3a8c595be|go.sum|M +2/−2||改 3cd77ab49 ≈d61d0b24e|核消费|
|141 3cd77ab49|go.mod|M +1/−1|见 pins.md|改 495d9fe45 ≈367438220|核消费|
|141 3cd77ab49|go.sum|M +2/−2||改 495d9fe45 ≈367438220|核消费|
|149 495d9fe45|go.mod|M +1/−1|见 pins.md|改 9feaa2315 ≈2d428961d|核消费|
|149 495d9fe45|go.sum|M +2/−2||改 9feaa2315 ≈2d428961d|核消费|
|153 9feaa2315|go.mod|M +1/−1|见 pins.md|改 9f10c8c6f ≈55b0591c3|核消费|
|153 9feaa2315|go.sum|M +2/−2||改 9f10c8c6f ≈55b0591c3|核消费|
|156 9f10c8c6f|go.mod|M +12/−12|见 pins.md|改 7536c99e8|核消费|
|156 9f10c8c6f|go.sum|M +22/−22||改 7536c99e8|核消费|
|156 9f10c8c6f|submodules/sing-tun|M +1/−1|02095c36751e → 3b8ccd9cf8e6|改 139782d6a|核消费|
|163 139782d6a|submodules/sing-tun|M +1/−1|3b8ccd9cf8e6 → 2770588fdf1f|改 7536c99e8|核消费|
|163 139782d6a|submodules/utls|M +1/−1|ad69b191e2f8 → 5b1d579d1486|同 1d596afa1 ≈1d596afa1|核消费|
|163 139782d6a|submodules/wireguard-go|M +1/−1|c1d613822262 → 9289670d3583|改 c39e43a6f|核消费|
|165 7536c99e8|go.mod|M +12/−12|见 pins.md|改 761e59fc9|核消费|
|165 7536c99e8|go.sum|M +22/−22||改 761e59fc9|核消费|
|165 7536c99e8|submodules/sing-tun|M +1/−1|94280f68f97b → 3a0e66ce84ec|改 1d596afa1|核消费|
|180 c39e43a6f|submodules/wireguard-go|M +1/−1|9115d9022cd0 → eec0f4c61a8d|改 fe8d36e8d ≈fe8d36e8d|核消费|
|181 fe8d36e8d|submodules/wireguard-go|M +1/−1|9115d9022cd0 → eec0f4c61a8d|改 c49d2548f ≈c39e43a6f|核消费|
|187 c49d2548f|submodules/wireguard-go|M +1/−1|eec0f4c61a8d → 3ed047160c14|改 ce540d623|核消费|
|196 761e59fc9|go.mod|M +1/−1|见 pins.md|改 0c0a65513|核消费|
|196 761e59fc9|go.sum|M +2/−2||改 0c0a65513|核消费|
|204 0c0a65513|go.mod|M +1/−1|见 pins.md|改 53440b357|核消费|
|204 0c0a65513|go.sum|M +2/−2||改 53440b357|核消费|
|206 53440b357|go.mod|M +2/−2|见 pins.md|改 c6770bf15|核消费|
|206 53440b357|go.sum|M +4/−4||改 c6770bf15|核消费|
|207 c6770bf15|go.mod|M +1/−1|见 pins.md|改 3e34bc176|核消费|
|207 c6770bf15|go.sum|M +2/−2||改 3e34bc176|核消费|
|210 3e34bc176|go.mod|M +1/−1|见 pins.md|改 56bf27b23|核消费|
|210 3e34bc176|go.sum|M +2/−2||改 56bf27b23|核消费|
|215 56bf27b23|go.mod|M +2/−2|见 pins.md|改 1d596afa1|核消费|
|215 56bf27b23|go.sum|M +4/−4||改 1d596afa1|核消费|
|216 1d596afa1|go.mod|M +23/−27|见 pins.md|改 4802351f7|核消费|
|216 1d596afa1|go.sum|M +10/−10||改 4802351f7 ≈4802351f7|核消费|
|216 1d596afa1|submodules/sing-tun|M +1/−1|3a0e66ce84ec → 513871512fb3|改 ce540d623|核消费|
|216 1d596afa1|submodules/utls|M +1/−1|ad69b191e2f8 → 5b1d579d1486|同  ≈139782d6a|核消费|
|218 4802351f7|go.mod|M +23/−27|见 pins.md|改 f3bf0b59c|核消费|
|218 4802351f7|go.sum|M +10/−10||改 f3bf0b59c ≈1d596afa1|核消费|
|220 f3bf0b59c|go.mod|M +1/−1|见 pins.md|改 e6e78f75e|核消费|
|220 f3bf0b59c|go.sum|M +2/−2||改 e6e78f75e|核消费|
|221 e6e78f75e|go.mod|M +2/−2|见 pins.md|改 6eb171cba ≈183ce816d|核消费|
|221 e6e78f75e|go.sum|M +4/−4||改 6eb171cba ≈183ce816d|核消费|
|224 6eb171cba|go.mod|M +1/−1|见 pins.md|改 805852a33 ≈cd7b85f4f|核消费|
|224 6eb171cba|go.sum|M +2/−2||改 805852a33 ≈cd7b85f4f|核消费|
|225 805852a33|go.mod|M +3/−3|见 pins.md|改 bb3e3b132 ≈729230af1|核消费|
|225 805852a33|go.sum|M +6/−6||改 bb3e3b132 ≈729230af1|核消费|
|230 bb3e3b132|go.mod|M +3/−3|见 pins.md|改 bcb605417 ≈f312124af|核消费|
|230 bb3e3b132|go.sum|M +4/−4||改 6bd19c629 ≈f312124af|核消费|
|231 bcb605417|go.mod|M +1/−1|见 pins.md|改 6bd19c629 ≈0dc59c075|核消费|
|242 6bd19c629|go.mod|M +1/−1|见 pins.md|改 fa3defc03 ≈d61d0b24e|核消费|
|242 6bd19c629|go.sum|M +2/−2||改 fa3defc03 ≈d61d0b24e|核消费|
|249 fa3defc03|go.mod|M +1/−1|见 pins.md|改 203e36746 ≈367438220|核消费|
|249 fa3defc03|go.sum|M +2/−2||改 203e36746 ≈367438220|核消费|
|257 203e36746|go.mod|M +1/−1|见 pins.md|改 7047f9b84 ≈2d428961d|核消费|
|257 203e36746|go.sum|M +2/−2||改 7047f9b84 ≈2d428961d|核消费|
|261 7047f9b84|go.mod|M +1/−1|见 pins.md|改 9e27f3413 ≈55b0591c3|核消费|
|261 7047f9b84|go.sum|M +2/−2||改 9e27f3413 ≈55b0591c3|核消费|
|267 ce540d623|submodules/sing-tun|M +1/−1|2770588fdf1f → 0c0683322981|改 567655d3f|核消费|
|267 ce540d623|submodules/wireguard-go|M +1/−1|9289670d3583 → ffd50fabcc4a|改 b9d2bf459|核消费|
|286 b9d2bf459|submodules/wireguard-go|M +1/−1|3ed047160c14 → f1e73df96b1e|改 e6a7d1dd0|核消费|
|287 9e27f3413|go.mod|M +1/−1|见 pins.md|改 a9c5944e0|核消费|
|287 9e27f3413|go.sum|M +2/−2||改 a9c5944e0|核消费|
|290 a9c5944e0|go.mod|M +2/−2|见 pins.md|改 7c4ea1129|核消费|
|290 a9c5944e0|go.sum|M +4/−4||改 7c4ea1129|核消费|
|291 7c4ea1129|go.mod|M +1/−1|见 pins.md|改 b61ad737e|核消费|
|291 7c4ea1129|go.sum|M +2/−2||改 b61ad737e|核消费|
|292 b61ad737e|go.mod|M +1/−1|见 pins.md|改 b449501f1|核消费|
|292 b61ad737e|go.sum|M +2/−2||改 b449501f1|核消费|
|293 b449501f1|go.mod|M +1/−1|见 pins.md|改 f4e75a44e|核消费|
|293 b449501f1|go.sum|M +2/−2||改 f4e75a44e|核消费|
|294 f4e75a44e|go.mod|M +31/−31|见 pins.md|改 a17bc0ff4|核消费|
|294 f4e75a44e|go.sum|M +62/−62||改 a17bc0ff4|核消费|
|296 a17bc0ff4|go.mod|M +1/−1|见 pins.md|改 567655d3f|核消费|
|296 a17bc0ff4|go.sum|M +2/−2||改 567655d3f|核消费|
|298 567655d3f|go.mod|M +35/−35|见 pins.md|改 c93fba322|核消费|
|298 567655d3f|go.sum|M +68/−68||改 c93fba322|核消费|
|298 567655d3f|submodules/sing-tun|M +1/−1|513871512fb3 → ce427b7b54f8|改 eee84c384|核消费|
|305 c93fba322|go.mod|M +35/−35|见 pins.md|改 ea106ba86|核消费|
|305 c93fba322|go.sum|M +70/−64||改 1f4468f85|核消费|
|306 1f4468f85|go.sum|M +2/−8||改 ea106ba86|核消费|
|308 ea106ba86|go.mod|M +1/−1|见 pins.md|改 183ce816d|核消费|
|308 ea106ba86|go.sum|M +2/−2||改 183ce816d|核消费|
|309 183ce816d|go.mod|M +2/−2|见 pins.md|改 2c6129178 ≈e6e78f75e|核消费|
|309 183ce816d|go.sum|M +4/−4||改 2c6129178 ≈e6e78f75e|核消费|
|312 2c6129178|go.mod|M +1/−1|见 pins.md|改 ad02246f6 ≈cd7b85f4f|核消费|
|312 2c6129178|go.sum|M +2/−2||改 ad02246f6 ≈cd7b85f4f|核消费|
|313 ad02246f6|go.mod|M +3/−3|见 pins.md|改 f312124af|核消费|
|313 ad02246f6|go.sum|M +6/−6||改 f312124af|核消费|
|318 f312124af|go.mod|M +3/−3|见 pins.md|改 d9e9e216f ≈bb3e3b132|核消费|
|318 f312124af|go.sum|M +4/−4||改 51d2a33f3 ≈bb3e3b132|核消费|
|319 d9e9e216f|go.mod|M +1/−1|见 pins.md|改 51d2a33f3 ≈0dc59c075|核消费|
|330 51d2a33f3|go.mod|M +1/−1|见 pins.md|改 8e6079212 ≈d61d0b24e|核消费|
|330 51d2a33f3|go.sum|M +2/−2||改 8e6079212 ≈d61d0b24e|核消费|
|337 8e6079212|go.mod|M +1/−1|见 pins.md|改 c0b7bb98b ≈367438220|核消费|
|337 8e6079212|go.sum|M +2/−2||改 c0b7bb98b ≈367438220|核消费|
|345 c0b7bb98b|go.mod|M +1/−1|见 pins.md|改 f8bb17cbd ≈2d428961d|核消费|
|345 c0b7bb98b|go.sum|M +2/−2||改 f8bb17cbd ≈2d428961d|核消费|
|349 f8bb17cbd|go.mod|M +1/−1|见 pins.md|改 039d829d2 ≈55b0591c3|核消费|
|349 f8bb17cbd|go.sum|M +2/−2||改 039d829d2 ≈55b0591c3|核消费|
|355 039d829d2|go.mod|M +1/−1|见 pins.md|改 dcb897b1e|核消费|
|355 039d829d2|go.sum|M +2/−2||改 929eb38cc|核消费|
|356 dcb897b1e|go.mod|M +1/−1|见 pins.md|改 929eb38cc ≈ea1d4fbac|核消费|
|363 e6a7d1dd0|submodules/wireguard-go|M +1/−1|ffd50fabcc4a → 0928aa3630c1|改 d0c4b1716|核消费|
|368 d0c4b1716|submodules/wireguard-go|M +1/−1|f1e73df96b1e → 012c2e9ea6dd|改 a93137eac|核消费|
|385 a93137eac|submodules/wireguard-go|M +1/−1|012c2e9ea6dd → dc21feae3588|改 8ba7a22ee|核消费|
|407 8ba7a22ee|submodules/wireguard-go|M +1/−1|dc21feae3588 → d62487829317|改 eee84c384|核消费|
|648 929eb38cc|go.mod|M +1/−1|见 pins.md|改 ef3c5a4f0|核消费|
|648 929eb38cc|go.sum|M +2/−2||改 ef3c5a4f0|核消费|
|649 ef3c5a4f0|go.mod|M +1/−1|见 pins.md|改 66502b620|核消费|
|649 ef3c5a4f0|go.sum|M +2/−2||改 66502b620|核消费|
|651 66502b620|go.mod|M +1/−1|见 pins.md|改 e4573eb17|核消费|
|651 66502b620|go.sum|M +2/−2||改 e4573eb17|核消费|
|655 e4573eb17|go.mod|M +2/−2|见 pins.md|改 b7faa4a5d|核消费|
|655 e4573eb17|go.sum|M +4/−4||改 b7faa4a5d|核消费|
|656 b7faa4a5d|go.mod|M +1/−1|见 pins.md|改 fde8bf924|核消费|
|656 b7faa4a5d|go.sum|M +2/−2||改 fde8bf924|核消费|
|657 fde8bf924|go.mod|M +1/−1|见 pins.md|改 b126cbe02|核消费|
|657 fde8bf924|go.sum|M +2/−2||改 b126cbe02|核消费|
|659 b126cbe02|go.mod|M +1/−1|见 pins.md|改 5ac9b57f2|核消费|
|659 b126cbe02|go.sum|M +23/−23||改 5ac9b57f2|核消费|
|661 5ac9b57f2|go.mod|M +1/−1|见 pins.md|改 c7f675a68|核消费|
|661 5ac9b57f2|go.sum|M +2/−2||改 c7f675a68|核消费|
|665 c7f675a68|go.mod|M +1/−1|见 pins.md|改 e012b5721|核消费|
|665 c7f675a68|go.sum|M +2/−2||改 e012b5721|核消费|
|667 e012b5721|go.mod|M +5/−5|见 pins.md|改 7a0448f3f|核消费|
|667 e012b5721|go.sum|M +10/−10||改 7a0448f3f|核消费|
|668 7a0448f3f|go.mod|M +1/−1|见 pins.md|改 25a5e2952|核消费|
|668 7a0448f3f|go.sum|M +2/−2||改 25a5e2952|核消费|
|674 25a5e2952|go.mod|M +1/−1|见 pins.md|改 6df127451|核消费|
|674 25a5e2952|go.sum|M +2/−2||改 6df127451|核消费|
|679 6df127451|go.mod|M +1/−1|见 pins.md|改 46af2314f|核消费|
|679 6df127451|go.sum|M +2/−2||改 46af2314f|核消费|
|683 46af2314f|go.mod|M +1/−1|见 pins.md|改 86cbf8d6c|核消费|
|683 46af2314f|go.sum|M +2/−2||改 86cbf8d6c|核消费|
|684 86cbf8d6c|go.mod|M +2/−2|见 pins.md|改 1e0365bdd|核消费|
|684 86cbf8d6c|go.sum|M +25/−25||改 1e0365bdd|核消费|
|699 1e0365bdd|go.mod|M +1/−1|见 pins.md|改 060f54a9a|核消费|
|699 1e0365bdd|go.sum|M +2/−2||改 060f54a9a|核消费|
|701 060f54a9a|go.mod|M +31/−31|见 pins.md|改 eee84c384|核消费|
|701 060f54a9a|go.sum|M +62/−62||改 eee84c384|核消费|
|702 eee84c384|go.mod|M +45/−45|见 pins.md|改 1831b0e29 ≈1831b0e29|核消费|
|702 eee84c384|go.sum|M +86/−86||改 1831b0e29 ≈1831b0e29|核消费|
|702 eee84c384|submodules/sing-tun|M +1/−1|ce427b7b54f8 → 53e07316c682|改 1831b0e29 ≈1831b0e29|核消费|
|702 eee84c384|submodules/wireguard-go|M +1/−1|d62487829317 → 5e0ba6440ba3|改 1831b0e29 ≈1831b0e29|核消费|
|709 1831b0e29|go.mod|M +45/−45|见 pins.md|改 3cb86e6e0 ≈eee84c384|核消费|
|709 1831b0e29|go.sum|M +86/−86||改 8a1da2acd ≈eee84c384|核消费|
|709 1831b0e29|submodules/sing-tun|M +1/−1|ce427b7b54f8 → 53e07316c682|改 6c1b8b3bc ≈eee84c384|核消费|
|709 1831b0e29|submodules/wireguard-go|M +1/−1|d62487829317 → 5e0ba6440ba3|改 6c1b8b3bc ≈eee84c384|核消费|
|742 6c1b8b3bc|submodules/sing-tun|M +1/−1|0c0683322981 → 9dfbf145f9ee|改 c2b9ebd5d|核消费|
|742 6c1b8b3bc|submodules/wireguard-go|M +1/−1|0928aa3630c1 → 49b6f6278849|改 703f9621c|核消费|
|744 8a1da2acd|go.sum|M +21/−21||改 3cb86e6e0|核消费|
|745 3cb86e6e0|go.mod|M +1/−1|见 pins.md|改 67fc1daef|核消费|
|745 3cb86e6e0|go.sum|M +10/−10||改 67fc1daef|核消费|
|748 67fc1daef|go.mod|M +1/−1|见 pins.md|改 512c8cf9b ≈cd7b85f4f|核消费|
|748 67fc1daef|go.sum|M +2/−2||改 512c8cf9b ≈cd7b85f4f|核消费|
|749 512c8cf9b|go.mod|M +2/−2|见 pins.md|改 d319942c0|核消费|
|749 512c8cf9b|go.sum|M +4/−4||改 d319942c0|核消费|
|754 d319942c0|go.mod|M +2/−2|见 pins.md|改 bddbd4c94 ≈383b046cb|核消费|
|754 d319942c0|go.sum|M +2/−2||改 54cbc3137 ≈383b046cb|核消费|
|755 bddbd4c94|go.mod|M +1/−1|见 pins.md|改 54cbc3137 ≈0dc59c075|核消费|
|766 54cbc3137|go.mod|M +1/−1|见 pins.md|改 d04ad1b50 ≈d61d0b24e|核消费|
|766 54cbc3137|go.sum|M +2/−2||改 d04ad1b50 ≈d61d0b24e|核消费|
|773 d04ad1b50|go.mod|M +1/−1|见 pins.md|改 bc4071bbd ≈367438220|核消费|
|773 d04ad1b50|go.sum|M +2/−2||改 bc4071bbd ≈367438220|核消费|
|781 bc4071bbd|go.mod|M +1/−1|见 pins.md|改 9b479c68d ≈2d428961d|核消费|
|781 bc4071bbd|go.sum|M +2/−2||改 9b479c68d ≈2d428961d|核消费|
|784 9b479c68d|go.mod|M +1/−1|见 pins.md|改 10498536b ≈55b0591c3|核消费|
|784 9b479c68d|go.sum|M +2/−2||改 bbac44789 ≈55b0591c3|核消费|
|796 bbac44789|go.sum|M +8/−8||改 10498536b|核消费|
|797 10498536b|go.mod|M +1/−1|见 pins.md|改 d981edb20 ≈1f69a7bf3|核消费|
|797 10498536b|go.sum|M +2/−2||改 d981edb20 ≈1f69a7bf3|核消费|
|804 d981edb20|go.mod|M +5/−5|见 pins.md|改 e58fda600|核消费|
|804 d981edb20|go.sum|M +31/−31||改 e58fda600|核消费|
|806 e58fda600|go.mod|M +46/−46|见 pins.md|改 b9fe68f6c|核消费|
|806 e58fda600|go.sum|M +88/−88||改 b9fe68f6c|核消费|
|817 703f9621c|submodules/wireguard-go|M +1/−1|49b6f6278849 → e4a59bc38cb6|改 c2b9ebd5d|核消费|
|818 c0cbee00a|.gitmodules|M +1/−1||改 b0bc300aa|核消费|
|820 b9fe68f6c|go.mod|M +16/−16|见 pins.md|改 bc83649e7|核消费|
|820 b9fe68f6c|go.sum|M +32/−50||改 bc83649e7|核消费|
|825 bc83649e7|go.mod|M +5/−5|见 pins.md|改 f6cc046fa|核消费|
|825 bc83649e7|go.sum|M +10/−9||改 f6cc046fa|核消费|
|826 f6cc046fa|go.mod|M +25/−23|见 pins.md|改 c2b9ebd5d|核消费|
|826 f6cc046fa|go.sum|M +59/−57||改 c2b9ebd5d|核消费|
|828 c2b9ebd5d|go.mod|M +45/−48|见 pins.md|改 93f5075d0|核消费|
|828 c2b9ebd5d|go.sum|M +93/−108||改 93f5075d0|核消费|
|828 c2b9ebd5d|submodules/sing-tun|M +1/−1|9dfbf145f9ee → e579cfa9e1df|改 20f43baec|核消费|
|828 c2b9ebd5d|submodules/wireguard-go|M +1/−1|e4a59bc38cb6 → 33504317f45b|改 b77aa8c97|核消费|
|829 b77aa8c97|submodules/wireguard-go|M +1/−1|33504317f45b → 9c750825c06d|改 c29e3700f|核消费|
|833 c29e3700f|submodules/wireguard-go|M +1/−1|5e0ba6440ba3 → 0d6763bbcc66|改 b0bc300aa|核消费|
|834 b0bc300aa|.gitmodules|M +1/−1||改 1c91ee0f1|核消费|
|834 b0bc300aa|submodules/wireguard-go|M +1/−1|0d6763bbcc66 → e587a0f47cfe|改 399cff702|核消费|
|840 93f5075d0|go.mod|M +1/−1|见 pins.md|改 ff43da278|核消费|
|840 93f5075d0|go.sum|M +2/−2||改 ff43da278|核消费|
|841 ff43da278|go.mod|M +1/−1|见 pins.md|改 a459df92d|核消费|
|841 ff43da278|go.sum|M +2/−2||改 a459df92d|核消费|
|842 a459df92d|go.mod|M +1/−1|见 pins.md|改 20f43baec|核消费|
|842 a459df92d|go.sum|M +2/−2||改 20f43baec|核消费|
|843 20f43baec|go.mod|M +3/−3|见 pins.md|改 0f4eb6b0d|核消费|
|843 20f43baec|go.sum|M +4/−4||改 8dbc70bec|核消费|
|843 20f43baec|submodules/sing-tun|M +1/−1|53e07316c682 → 9204da09505e|改 43f39b0f7|核消费|
|844 0f4eb6b0d|go.mod|M +2/−2|见 pins.md|改 8dbc70bec|核消费|
|886 43f39b0f7|submodules/sing-tun|M +1/−1|9204da09505e → 32813525cb64|改 1e967ee65|核消费|
|887 8dbc70bec|go.mod|M +31/−31|见 pins.md|改 d016839c0|核消费|
|887 8dbc70bec|go.sum|M +62/−62||改 d016839c0|核消费|
|891 a6844a780|clients/android|M +1/−1|f87c2ebdb7e3 → 886ee92cc452|改 1070f8f50|核消费|
|891 a6844a780|clients/apple|M +1/−1|2dd154e75861 → 4e3e8e12b43e|改 a713aee30|核消费|
|891 a6844a780|clients/desktop|M +1/−1|8aab8eab0223 → cfde874386d0|改 1070f8f50|核消费|
|892 d016839c0|go.mod|M +3/−3|见 pins.md|改 5c03f548d|核消费|
|892 d016839c0|go.sum|M +4/−4||改 5c03f548d|核消费|
|893 1070f8f50|clients/android|M +1/−1|886ee92cc452 → a4925dcc2d58|改 a713aee30|核消费|
|893 1070f8f50|clients/desktop|M +1/−1|cfde874386d0 → 8526cb636feb|改 a713aee30|核消费|
|897 5c03f548d|go.mod|M +1/−1|见 pins.md|改 dbf478091|核消费|
|897 5c03f548d|go.sum|M +2/−2||改 dbf478091|核消费|
|898 a713aee30|clients/android|M +1/−1|a4925dcc2d58 → 164f71c135f5|改 169c60e4a|核消费|
|898 a713aee30|clients/apple|M +1/−1|4e3e8e12b43e → 65377ed027d4|改 169c60e4a|核消费|
|898 a713aee30|clients/desktop|M +1/−1|8526cb636feb → 9fea2530e2dc|改 169c60e4a|核消费|
|900 dbf478091|go.mod|M +1/−1|见 pins.md|改 169c60e4a|核消费|
|900 dbf478091|go.sum|M +2/−2||改 169c60e4a|核消费|
|905 169c60e4a|clients/android|M +1/−1|f87c2ebdb7e3 → 164f71c135f5|改 36c518d82|核消费|
|905 169c60e4a|clients/apple|M +1/−1|2dd154e75861 → 65377ed027d4|改 36c518d82|核消费|
|905 169c60e4a|clients/desktop|M +1/−1|8aab8eab0223 → 9fea2530e2dc|改 36c518d82|核消费|
|905 169c60e4a|go.mod|M +40/−40|见 pins.md|改 34948cee2|核消费|
|905 169c60e4a|go.sum|M +66/−66||改 34948cee2|核消费|
|923 34948cee2|go.mod|M +8/−4|见 pins.md|改 0d8233546|核消费|
|923 34948cee2|go.sum|M +8/−7||改 0d8233546|核消费|
|929 1e967ee65|submodules/sing-tun|M +1/−1|32813525cb64 → 92e253bb6d49|改 7be691602|核消费|
|943 0d8233546|go.mod|M +1/−1|见 pins.md|改 124a4f4ce|核消费|
|943 0d8233546|go.sum|M +2/−2||改 124a4f4ce|核消费|
|944 124a4f4ce|go.mod|M +1/−1|见 pins.md|改 c2f00876a|核消费|
|944 124a4f4ce|go.sum|M +2/−2||改 c2f00876a|核消费|
|945 c2f00876a|go.mod|M +2/−2|见 pins.md|改 6566c4250|核消费|
|945 c2f00876a|go.sum|M +4/−4||改 6566c4250|核消费|
|946 6566c4250|go.mod|M +1/−1|见 pins.md|改 9c6361ca2|核消费|
|946 6566c4250|go.sum|M +2/−2||改 9c6361ca2|核消费|
|947 9c6361ca2|go.mod|M +3/−3|见 pins.md|改 6dd43e0dc ≈10cbb54ff|核消费|
|947 9c6361ca2|go.sum|M +6/−6||改 6dd43e0dc ≈10cbb54ff|核消费|
|948 6dd43e0dc|go.mod|M +1/−1|见 pins.md|改 4fc4579bb ≈cea6668f6|核消费|
|948 6dd43e0dc|go.sum|M +2/−2||改 4fc4579bb ≈cea6668f6|核消费|
|949 4fc4579bb|go.mod|M +1/−1|见 pins.md|改 380bcdd4e ≈670558e3e|核消费|
|949 4fc4579bb|go.sum|M +2/−2||改 380bcdd4e ≈670558e3e|核消费|
|950 380bcdd4e|go.mod|M +1/−1|见 pins.md|改 7be691602|核消费|
|950 380bcdd4e|go.sum|M +2/−2||改 7be691602|核消费|
|952 36c518d82|clients/android|M +1/−1|164f71c135f5 → f8d872366f15|改 7be691602 ≈7be691602|核消费|
|952 36c518d82|clients/apple|M +1/−1|65377ed027d4 → 47bb90d8fd12|改 7be691602 ≈7be691602|核消费|
|952 36c518d82|clients/desktop|M +1/−1|9fea2530e2dc → 42303f4e9b91|改 7be691602 ≈7be691602|核消费|
|953 7be691602|clients/android|M +1/−1|164f71c135f5 → f8d872366f15|改 b5576563d ≈36c518d82|核消费|
|953 7be691602|clients/apple|M +1/−1|65377ed027d4 → 47bb90d8fd12|改 b5576563d ≈36c518d82|核消费|
|953 7be691602|clients/desktop|M +1/−1|9fea2530e2dc → 42303f4e9b91|改 b5576563d ≈36c518d82|核消费|
|953 7be691602|go.mod|M +11/−11|见 pins.md|改 44ec15efa|核消费|
|953 7be691602|go.sum|M +20/−20||改 9ceabd283|核消费|
|953 7be691602|submodules/sing-tun|M +1/−1|92e253bb6d49 → 47e46b77d6b9|改 5767dd52d|核消费|
|977 5767dd52d|submodules/sing-tun|M +1/−1|47e46b77d6b9 → a7cbc75d1462|改 18515695b ≈18515695b|核消费|
|978 44ec15efa|go.mod|M +3/−2|见 pins.md|改 9bd4c5b3f|核消费|
|979 9bd4c5b3f|go.mod|M +1/−1|见 pins.md|改 18515695b|核消费|
|980 18515695b|go.mod|M +3/−2|见 pins.md|改 9ceabd283|核消费|
|980 18515695b|submodules/sing-tun|M +1/−1|47e46b77d6b9 → a7cbc75d1462|改 474f5c2f3 ≈5767dd52d|核消费|
|994 399cff702|submodules/wireguard-go|M +1/−1|e587a0f47cfe → ab64027f4b8b|改 82c4194a0|核消费|
|1036 9ceabd283|go.mod|M +1/−1|见 pins.md|改 36a1609f8|核消费|
|1036 9ceabd283|go.sum|M +2/−2||改 36a1609f8|核消费|
|1037 36a1609f8|go.mod|M +1/−1|见 pins.md|改 0bbd796da|核消费|
|1037 36a1609f8|go.sum|M +2/−2||改 0bbd796da|核消费|
|1039 0bbd796da|go.mod|M +1/−1|见 pins.md|改 082f7270b|核消费|
|1039 0bbd796da|go.sum|M +2/−2||改 082f7270b|核消费|
|1040 082f7270b|go.mod|M +1/−1|见 pins.md|改 ec4eadbd9|核消费|
|1040 082f7270b|go.sum|M +2/−2||改 ec4eadbd9|核消费|
|1045 ec4eadbd9|go.mod|M +6/−6|见 pins.md|改 8c1ccdcbf|核消费|
|1045 ec4eadbd9|go.sum|M +12/−11||改 8c1ccdcbf|核消费|
|1047 b5576563d|clients/android|M +1/−1|f8d872366f15 → 80b0d5b04372|改 474f5c2f3 ≈474f5c2f3|核消费|
|1047 b5576563d|clients/apple|M +1/−1|47bb90d8fd12 → 1f7f6b953730|改 474f5c2f3 ≈474f5c2f3|核消费|
|1047 b5576563d|clients/desktop|M +1/−1|42303f4e9b91 → ef88e3572903|改 474f5c2f3 ≈474f5c2f3|核消费|
|1052 8c1ccdcbf|go.mod|M +3/−3|见 pins.md|改 474f5c2f3|核消费|
|1052 8c1ccdcbf|go.sum|M +6/−6||改 474f5c2f3|核消费|
|1053 474f5c2f3|clients/android|M +1/−1|f8d872366f15 → 80b0d5b04372|改 9a65820a1 ≈b5576563d|核消费|
|1053 474f5c2f3|clients/apple|M +1/−1|47bb90d8fd12 → 1f7f6b953730|改 9a65820a1 ≈b5576563d|核消费|
|1053 474f5c2f3|clients/desktop|M +1/−1|42303f4e9b91 → ef88e3572903|改 9a65820a1 ≈b5576563d|核消费|
|1053 474f5c2f3|go.mod|M +8/−8|见 pins.md|改 82c4194a0|核消费|
|1053 474f5c2f3|go.sum|M +14/−14||改 82c4194a0|核消费|
|1053 474f5c2f3|submodules/sing-tun|M +1/−1|a7cbc75d1462 → 907a5bc1487d|改 82c4194a0|核消费|
|1080 82c4194a0|go.mod|M +9/−4|见 pins.md|改 805ae8e05|核消费|
|1080 82c4194a0|go.sum|M +25/−21||改 805ae8e05|核消费|
|1080 82c4194a0|submodules/sing-tun|M +1/−1|e579cfa9e1df → 49887afe6b8f|改 5d4531bc9|核消费|
|1080 82c4194a0|submodules/wireguard-go|M +1/−1|9c750825c06d → 79944c38d2ab|改 0e30193b8|核消费|
|1083 805ae8e05|go.mod|M +13/−13|见 pins.md|改 d10e1cbe0|核消费|
|1083 805ae8e05|go.sum|M +26/−26||改 d10e1cbe0|核消费|
|1086 d10e1cbe0|go.mod|M +1/−1|见 pins.md|改 f9f50220b ≈cd7b85f4f|核消费|
|1086 d10e1cbe0|go.sum|M +2/−2||改 f9f50220b ≈cd7b85f4f|核消费|
|1087 f9f50220b|go.mod|M +1/−1|见 pins.md|改 f19d29f65 ≈8d035c948|核消费|
|1087 f9f50220b|go.sum|M +2/−2||改 f19d29f65 ≈8d035c948|核消费|
|1092 f19d29f65|go.mod|M +2/−2|见 pins.md|改 9355cdcad ≈383b046cb|核消费|
|1092 f19d29f65|go.sum|M +2/−2||改 1c243848d ≈383b046cb|核消费|
|1093 9355cdcad|go.mod|M +1/−1|见 pins.md|改 1c243848d ≈0dc59c075|核消费|
|1102 1c243848d|go.mod|M +1/−1|见 pins.md|改 9431f6737 ≈d61d0b24e|核消费|
|1102 1c243848d|go.sum|M +2/−2||改 9431f6737 ≈d61d0b24e|核消费|
|1109 9431f6737|go.mod|M +1/−1|见 pins.md|改 0d2b3647c ≈367438220|核消费|
|1109 9431f6737|go.sum|M +2/−2||改 0d2b3647c ≈367438220|核消费|
|1116 0d2b3647c|go.mod|M +1/−1|见 pins.md|改 459c5b6a0 ≈2d428961d|核消费|
|1116 0d2b3647c|go.sum|M +2/−2||改 459c5b6a0 ≈2d428961d|核消费|
|1118 459c5b6a0|go.mod|M +1/−1|见 pins.md|改 ffb746376 ≈55b0591c3|核消费|
|1118 459c5b6a0|go.sum|M +2/−2||改 ffb746376 ≈55b0591c3|核消费|
|1127 ffb746376|go.mod|M +1/−1|见 pins.md|改 93eca309f ≈1f69a7bf3|核消费|
|1127 ffb746376|go.sum|M +2/−2||改 93eca309f ≈1f69a7bf3|核消费|
|1131 93eca309f|go.mod|M +3/−3|见 pins.md|改 0e64605d2 ≈6cc0cf5a7|核消费|
|1131 93eca309f|go.sum|M +6/−6||改 0e64605d2 ≈6cc0cf5a7|核消费|
|1133 0e64605d2|go.mod|M +16/−16|见 pins.md|改 8c612153d ≈b79ef3eaa|核消费|
|1133 0e64605d2|go.sum|M +32/−50||改 8c612153d ≈b79ef3eaa|核消费|
|1137 8c612153d|go.mod|M +24/−22|见 pins.md|改 dd8c7ea49 ≈e4081db13|核消费|
|1137 8c612153d|go.sum|M +57/−55||改 dd8c7ea49 ≈e4081db13|核消费|
|1148 dd8c7ea49|go.mod|M +1/−1|见 pins.md|改 1359c8869 ≈d0d332a7e|核消费|
|1148 dd8c7ea49|go.sum|M +2/−2||改 1359c8869 ≈d0d332a7e|核消费|
|1149 1359c8869|go.mod|M +1/−1|见 pins.md|改 28493c313 ≈6ddcfb685|核消费|
|1149 1359c8869|go.sum|M +2/−2||改 28493c313 ≈6ddcfb685|核消费|
|1150 28493c313|go.mod|M +3/−3|见 pins.md|改 0d7a6ad4b ≈10cbb54ff|核消费|
|1150 28493c313|go.sum|M +6/−6||改 0d7a6ad4b ≈10cbb54ff|核消费|
|1151 0d7a6ad4b|go.mod|M +1/−1|见 pins.md|改 b147eb5c1 ≈cea6668f6|核消费|
|1151 0d7a6ad4b|go.sum|M +2/−2||改 b147eb5c1 ≈cea6668f6|核消费|
|1152 b147eb5c1|go.mod|M +1/−1|见 pins.md|改 2ad8e2fc1 ≈670558e3e|核消费|
|1152 b147eb5c1|go.sum|M +2/−2||改 2ad8e2fc1 ≈670558e3e|核消费|
|1153 2ad8e2fc1|go.mod|M +1/−1|见 pins.md|改 9a65820a1 ≈b1da7d357|核消费|
|1153 2ad8e2fc1|go.sum|M +2/−2||改 9a65820a1 ≈b1da7d357|核消费|
|1160 9a65820a1|clients/android|M +1/−1|f87c2ebdb7e3 → 80b0d5b04372|改 45705f2fd|核消费|
|1160 9a65820a1|clients/apple|M +1/−1|2dd154e75861 → 1f7f6b953730|改 45705f2fd|核消费|
|1160 9a65820a1|clients/desktop|M +1/−1|8aab8eab0223 → ef88e3572903|改 45705f2fd|核消费|
|1160 9a65820a1|go.mod|M +48/−48|见 pins.md|改 8bc288a08|核消费|
|1160 9a65820a1|go.sum|M +115/−119||改 8bc288a08|核消费|
|1184 5d4531bc9|submodules/sing-tun|M +1/−1|907a5bc1487d → 895d485db915|改 14d080c22|核消费|
|1203 14d080c22|submodules/sing-tun|M +1/−1|49887afe6b8f → 7e380434f85e|改 4ff7b16ad|核消费|
|1222 0e30193b8|submodules/wireguard-go|M +1/−1|ab64027f4b8b → 65816f192a26|改 8016fd127|核消费|
|1224 8016fd127|submodules/wireguard-go|M +1/−1|79944c38d2ab → fd44b0d9cd86|改 848b2ea7a|核消费|
|1345 8bc288a08|go.mod|M +1/−1|见 pins.md|改 4ff7b16ad|核消费|
|1345 8bc288a08|go.sum|M +2/−2||改 aefe83afe|核消费|
|1346 45705f2fd|clients/android|M +1/−1|80b0d5b04372 → 532c73b9f030|改 4ff7b16ad ≈a14fccf20|核消费|
|1346 45705f2fd|clients/apple|M +1/−1|1f7f6b953730 → 2136aed2fe5d|改 4ff7b16ad ≈a14fccf20|核消费|
|1346 45705f2fd|clients/desktop|M +1/−1|ef88e3572903 → 6ba25806b074|改 4ff7b16ad ≈a14fccf20|核消费|
|1347 4ff7b16ad|clients/android|M +1/−1|80b0d5b04372 → 532c73b9f030|改 e784ce5a6 ≈a14fccf20|核消费|
|1347 4ff7b16ad|clients/apple|M +1/−1|1f7f6b953730 → 2136aed2fe5d|改 e784ce5a6 ≈a14fccf20|核消费|
|1347 4ff7b16ad|clients/desktop|M +1/−1|ef88e3572903 → 6ba25806b074|改 e784ce5a6 ≈a14fccf20|核消费|
|1347 4ff7b16ad|go.mod|M +2/−2|见 pins.md|改 e784ce5a6 ≈e784ce5a6|核消费|
|1347 4ff7b16ad|submodules/sing-tun|M +1/−1|895d485db915 → cab9bc0fdbe8|改 e784ce5a6 ≈e784ce5a6|核消费|
|1363 e784ce5a6|clients/android|M +1/−1|80b0d5b04372 → 532c73b9f030|改 a14fccf20 ≈a14fccf20|核消费|
|1363 e784ce5a6|clients/apple|M +1/−1|1f7f6b953730 → 2136aed2fe5d|改 a14fccf20 ≈a14fccf20|核消费|
|1363 e784ce5a6|clients/desktop|M +1/−1|ef88e3572903 → 6ba25806b074|改 a14fccf20 ≈a14fccf20|核消费|
|1363 e784ce5a6|go.mod|M +2/−2|见 pins.md|改 2b67d98b4 ≈4ff7b16ad|核消费|
|1363 e784ce5a6|submodules/sing-tun|M +1/−1|895d485db915 → cab9bc0fdbe8|改 2b67d98b4 ≈4ff7b16ad|核消费|
|1373 2b67d98b4|go.mod|M +4/−3|见 pins.md|改 aefe83afe|核消费|
|1373 2b67d98b4|submodules/sing-tun|M +1/−1|7e380434f85e → 79342845891a|改 a14fccf20|核消费|
|1406 aefe83afe|go.mod|M +13/−13|见 pins.md|改 71071ba7e|核消费|
|1406 aefe83afe|go.sum|M +26/−26||改 71071ba7e|核消费|
|1409 71071ba7e|go.mod|M +1/−1|见 pins.md|改 ce4f96db8 ≈cd7b85f4f|核消费|
|1409 71071ba7e|go.sum|M +2/−2||改 ce4f96db8 ≈cd7b85f4f|核消费|
|1410 ce4f96db8|go.mod|M +1/−1|见 pins.md|改 383b046cb ≈8d035c948|核消费|
|1410 ce4f96db8|go.sum|M +2/−2||改 383b046cb ≈8d035c948|核消费|
|1415 383b046cb|go.mod|M +2/−2|见 pins.md|改 4b95aeefe ≈f19d29f65|核消费|
|1415 383b046cb|go.sum|M +2/−2||改 7b1401806 ≈f19d29f65|核消费|
|1416 4b95aeefe|go.mod|M +1/−1|见 pins.md|改 7b1401806 ≈0dc59c075|核消费|
|1425 7b1401806|go.mod|M +1/−1|见 pins.md|改 df26ce6e5 ≈d61d0b24e|核消费|
|1425 7b1401806|go.sum|M +2/−2||改 df26ce6e5 ≈d61d0b24e|核消费|
|1432 df26ce6e5|go.mod|M +1/−1|见 pins.md|改 2d428961d ≈367438220|核消费|
|1432 df26ce6e5|go.sum|M +2/−2||改 2d428961d ≈367438220|核消费|
|1439 2d428961d|go.mod|M +1/−1|见 pins.md|改 55b0591c3 ≈0d2b3647c|核消费|
|1439 2d428961d|go.sum|M +2/−2||改 55b0591c3 ≈0d2b3647c|核消费|
|1441 55b0591c3|go.mod|M +1/−1|见 pins.md|改 523250f8c ≈459c5b6a0|核消费|
|1441 55b0591c3|go.sum|M +2/−2||改 523250f8c ≈459c5b6a0|核消费|
|1450 523250f8c|go.mod|M +1/−1|见 pins.md|改 6cc0cf5a7 ≈1f69a7bf3|核消费|
|1450 523250f8c|go.sum|M +2/−2||改 6cc0cf5a7 ≈1f69a7bf3|核消费|
|1454 6cc0cf5a7|go.mod|M +3/−3|见 pins.md|改 f918184bd ≈93eca309f|核消费|
|1454 6cc0cf5a7|go.sum|M +6/−6||改 f918184bd ≈93eca309f|核消费|
|1456 f918184bd|go.mod|M +16/−16|见 pins.md|改 e4081db13 ≈b79ef3eaa|核消费|
|1456 f918184bd|go.sum|M +32/−50||改 e4081db13 ≈b79ef3eaa|核消费|
|1460 e4081db13|go.mod|M +24/−22|见 pins.md|改 3f29a4013 ≈8c612153d|核消费|
|1460 e4081db13|go.sum|M +57/−55||改 3f29a4013 ≈8c612153d|核消费|
|1471 3f29a4013|go.mod|M +1/−1|见 pins.md|改 68b0748fe ≈d0d332a7e|核消费|
|1471 3f29a4013|go.sum|M +2/−2||改 68b0748fe ≈d0d332a7e|核消费|
|1472 68b0748fe|go.mod|M +1/−1|见 pins.md|改 9d254e0be ≈6ddcfb685|核消费|
|1472 68b0748fe|go.sum|M +2/−2||改 9d254e0be ≈6ddcfb685|核消费|
|1473 9d254e0be|go.mod|M +3/−3|见 pins.md|改 77ac7599a ≈10cbb54ff|核消费|
|1473 9d254e0be|go.sum|M +6/−6||改 77ac7599a ≈10cbb54ff|核消费|
|1474 77ac7599a|go.mod|M +1/−1|见 pins.md|改 670558e3e ≈cea6668f6|核消费|
|1474 77ac7599a|go.sum|M +2/−2||改 670558e3e ≈cea6668f6|核消费|
|1475 670558e3e|go.mod|M +1/−1|见 pins.md|改 8eb86a489 ≈b147eb5c1|核消费|
|1475 670558e3e|go.sum|M +2/−2||改 8eb86a489 ≈b147eb5c1|核消费|
|1476 8eb86a489|go.mod|M +1/−1|见 pins.md|改 ae97ff2fd ≈b1da7d357|核消费|
|1476 8eb86a489|go.sum|M +2/−2||改 ae97ff2fd ≈b1da7d357|核消费|
|1489 ae97ff2fd|go.mod|M +2/−0|见 pins.md|改 cfa5502a9 ≈a236f2c5b|核消费|
|1489 ae97ff2fd|go.sum|M +4/−0||改 cfa5502a9 ≈a236f2c5b|核消费|
|1490 cfa5502a9|go.mod|M +2/−2|见 pins.md|改 a14fccf20|核消费|
|1490 cfa5502a9|go.sum|M +4/−4||改 a14fccf20|核消费|
|1499 a14fccf20|clients/android|M +1/−1|80b0d5b04372 → 532c73b9f030|改 275588f69 ≈e784ce5a6|核消费|
|1499 a14fccf20|clients/apple|M +1/−1|1f7f6b953730 → 2136aed2fe5d|改 275588f69 ≈e784ce5a6|核消费|
|1499 a14fccf20|clients/desktop|M +1/−1|ef88e3572903 → 6ba25806b074|改 59c2e5a8b ≈e784ce5a6|核消费|
|1499 a14fccf20|go.mod|M +8/−6|见 pins.md|改 09def6881|核消费|
|1499 a14fccf20|go.sum|M +8/−4||改 34c699d50|核消费|
|1499 a14fccf20|submodules/sing-tun|M +1/−1|79342845891a → 0aaab1225de0|改 09def6881|核消费|
|1505 848b2ea7a|submodules/wireguard-go|M +1/−1|fd44b0d9cd86 → cadd7a25b8e0|改 3adaf962a|核消费|
|1523 09def6881|go.mod|M +3/−1|见 pins.md|改 34c699d50|核消费|
|1523 09def6881|submodules/sing-tun|M +1/−1|0aaab1225de0 → f2db1d17f810|改 e60e2c755|核消费|
|1525 e60e2c755|submodules/sing-tun|M +1/−1|f2db1d17f810 → 9830d3a8d50d|改 c81812e47|核消费|
|1530 c81812e47|submodules/sing-tun|M +1/−1|9830d3a8d50d → 7e0bc3154a16|改 1194f5808|核消费|
|1533 1194f5808|submodules/sing-tun|M +1/−1|7e0bc3154a16 → 1666eee8df84|改 3adaf962a|核消费|
|1545 34c699d50|go.mod|M +10/−4|见 pins.md|改 0b807cccb|核消费|
|1545 34c699d50|go.sum|M +4/−4||改 00bebf442|核消费|
|1554 0b807cccb|go.mod|M +2/−2|见 pins.md|改 00bebf442|核消费|
|1566 00bebf442|go.mod|M +1/−1|见 pins.md|改 f7e825881|核消费|
|1566 00bebf442|go.sum|M +2/−2||改 f7e825881|核消费|
|1568 f7e825881|go.mod|M +1/−1|见 pins.md|改 ff7715f07|核消费|
|1568 f7e825881|go.sum|M +2/−2||改 ff7715f07|核消费|
|1569 ff7715f07|go.mod|M +0/−7|见 pins.md|改 9ac45583f|核消费|
|1569 ff7715f07|go.sum|M +0/−20||改 9ac45583f|核消费|
|1573 9ac45583f|go.mod|M +1/−1|见 pins.md|改 e792a91e3|核消费|
|1573 9ac45583f|go.sum|M +2/−2||改 e792a91e3|核消费|
|1575 e792a91e3|go.mod|M +1/−1|见 pins.md|改 4226bb92c|核消费|
|1575 e792a91e3|go.sum|M +2/−2||改 4226bb92c|核消费|
|1579 4226bb92c|go.mod|M +1/−1|见 pins.md|改 e57ec9b9f|核消费|
|1579 4226bb92c|go.sum|M +2/−2||改 e57ec9b9f|核消费|
|1581 e57ec9b9f|go.mod|M +1/−1|见 pins.md|改 9ab15aa20|核消费|
|1581 e57ec9b9f|go.sum|M +2/−2||改 9ab15aa20|核消费|
|1582 9ab15aa20|go.mod|M +1/−1|见 pins.md|改 3ed7de139|核消费|
|1582 9ab15aa20|go.sum|M +2/−2||改 3ed7de139|核消费|
|1583 3ed7de139|go.mod|M +1/−1|见 pins.md|改 ba8568727|核消费|
|1583 3ed7de139|go.sum|M +2/−2||改 ba8568727|核消费|
|1586 ba8568727|go.mod|M +1/−1|见 pins.md|改 fedf2db21|核消费|
|1586 ba8568727|go.sum|M +2/−2||改 fedf2db21|核消费|
|1588 fedf2db21|go.mod|M +1/−1|见 pins.md|改 bad847626|核消费|
|1588 fedf2db21|go.sum|M +2/−2||改 bad847626|核消费|
|1591 bad847626|go.mod|M +1/−1|见 pins.md|改 1a4d6eb14|核消费|
|1591 bad847626|go.sum|M +2/−2||改 1a4d6eb14|核消费|
|1592 1a4d6eb14|go.mod|M +2/−2|见 pins.md|改 c07264ab1|核消费|
|1592 1a4d6eb14|go.sum|M +4/−4||改 c07264ab1|核消费|
|1593 c07264ab1|go.mod|M +2/−2|见 pins.md|改 3adaf962a|核消费|
|1593 c07264ab1|go.sum|M +4/−4||改 3adaf962a|核消费|
|1595 3adaf962a|go.mod|M +8/−15|见 pins.md|改 c549feb93|核消费|
|1595 3adaf962a|go.sum|M +10/−30||改 c549feb93|核消费|
|1595 3adaf962a|submodules/sing-tun|M +1/−1|cab9bc0fdbe8 → 475c580afdc9|改 be825e366|核消费|
|1595 3adaf962a|submodules/wireguard-go|M +1/−1|65816f192a26 → 2a1d5c99382c|改 be825e366|核消费|
|1636 be825e366|submodules/sing-tun|M +1/−1|1666eee8df84 → 9bd8573fe283|改 f5bd99fde|核消费|
|1636 be825e366|submodules/wireguard-go|M +1/−1|cadd7a25b8e0 → 3fcd4242194e|改 429bb28f3|核消费|
|1638 c549feb93|go.mod|M +1/−1|见 pins.md|改 810351fd0|核消费|
|1638 c549feb93|go.sum|M +2/−2||改 810351fd0|核消费|
|1639 810351fd0|go.mod|M +1/−1|见 pins.md|改 3861f71a3|核消费|
|1639 810351fd0|go.sum|M +2/−2||改 3861f71a3|核消费|
|1641 3861f71a3|go.mod|M +2/−2|见 pins.md|改 a0d29e281|核消费|
|1641 3861f71a3|go.sum|M +4/−4||改 a0d29e281|核消费|
|1642 a0d29e281|go.mod|M +1/−1|见 pins.md|改 5bc58e5eb|核消费|
|1642 a0d29e281|go.sum|M +2/−2||改 5bc58e5eb|核消费|
|1644 59c2e5a8b|clients/desktop|M +1/−1|6ba25806b074 → 35d68a68845e|改 275588f69|核消费|
|1645 5bc58e5eb|go.mod|M +1/−1|见 pins.md|改 671ef45f7|核消费|
|1645 5bc58e5eb|go.sum|M +2/−2||改 671ef45f7|核消费|
|1646 275588f69|clients/android|M +1/−1|532c73b9f030 → f136f6782f4f|改 c23e2ed67|核消费|
|1646 275588f69|clients/apple|M +1/−1|2136aed2fe5d → 2269c98f4e5b|改 c23e2ed67|核消费|
|1646 275588f69|clients/desktop|M +1/−1|35d68a68845e → 226ba3519c71|改 c23e2ed67|核消费|
|1647 c23e2ed67|clients/android|M +1/−1|f136f6782f4f → 8bc9c729a63f|改 dd137b2c1|核消费|
|1647 c23e2ed67|clients/apple|M +1/−1|2269c98f4e5b → 2e711da1c4a1|改 a9ed5b201|核消费|
|1647 c23e2ed67|clients/desktop|M +1/−1|226ba3519c71 → 8cb1b97eea7d|改 dd137b2c1|核消费|
|1648 dd137b2c1|clients/android|M +1/−1|8bc9c729a63f → fc61ee31227b|改 a9ed5b201|核消费|
|1648 dd137b2c1|clients/desktop|M +1/−1|8cb1b97eea7d → 770cde6f5e56|改 b28881c98|核消费|
|1649 671ef45f7|go.mod|M +1/−1|见 pins.md|改 40958d644|核消费|
|1649 671ef45f7|go.sum|M +2/−2||改 40958d644|核消费|
|1653 b28881c98|clients/desktop|M +1/−1|770cde6f5e56 → b2f513a74965|改 a9ed5b201|核消费|
|1658 40958d644|go.mod|M +13/−13|见 pins.md|改 34717e4d8|核消费|
|1658 40958d644|go.sum|M +26/−26||改 34717e4d8|核消费|
|1661 34717e4d8|go.mod|M +1/−1|见 pins.md|改 d667b3cac ≈cd7b85f4f|核消费|
|1661 34717e4d8|go.sum|M +2/−2||改 d667b3cac ≈cd7b85f4f|核消费|
|1662 d667b3cac|go.mod|M +1/−1|见 pins.md|改 10b0c6df0 ≈8d035c948|核消费|
|1662 d667b3cac|go.sum|M +2/−2||改 3bd1f606e ≈8d035c948|核消费|
|1667 10b0c6df0|go.mod|M +1/−1|见 pins.md|改 bd358c670 ≈ea1d4fbac|核消费|
|1668 bd358c670|go.mod|M +1/−1|见 pins.md|改 3bd1f606e ≈0dc59c075|核消费|
|1677 3bd1f606e|go.mod|M +1/−1|见 pins.md|改 be0456e75 ≈d61d0b24e|核消费|
|1677 3bd1f606e|go.sum|M +2/−2||改 be0456e75 ≈d61d0b24e|核消费|
|1684 be0456e75|go.mod|M +1/−1|见 pins.md|改 94679f0b5 ≈367438220|核消费|
|1684 be0456e75|go.sum|M +2/−2||改 94679f0b5 ≈367438220|核消费|
|1701 94679f0b5|go.mod|M +1/−1|见 pins.md|改 e7e51fefd ≈1f69a7bf3|核消费|
|1701 94679f0b5|go.sum|M +2/−2||改 e7e51fefd ≈1f69a7bf3|核消费|
|1705 e7e51fefd|go.mod|M +4/−4|见 pins.md|改 36f3ea666|核消费|
|1705 e7e51fefd|go.sum|M +8/−8||改 36f3ea666|核消费|
|1707 36f3ea666|go.mod|M +16/−16|见 pins.md|改 ec51bb57a ≈b79ef3eaa|核消费|
|1707 36f3ea666|go.sum|M +32/−50||改 ec51bb57a ≈b79ef3eaa|核消费|
|1711 ec51bb57a|go.mod|M +22/−20|见 pins.md|改 d0d332a7e|核消费|
|1711 ec51bb57a|go.sum|M +53/−51||改 d0d332a7e|核消费|
|1722 d0d332a7e|go.mod|M +1/−1|见 pins.md|改 532228da1 ≈3f29a4013|核消费|
|1722 d0d332a7e|go.sum|M +2/−2||改 532228da1 ≈3f29a4013|核消费|
|1723 532228da1|go.mod|M +1/−1|见 pins.md|改 10cbb54ff ≈6ddcfb685|核消费|
|1723 532228da1|go.sum|M +2/−2||改 10cbb54ff ≈6ddcfb685|核消费|
|1724 10cbb54ff|go.mod|M +3/−3|见 pins.md|改 cea6668f6 ≈9d254e0be|核消费|
|1724 10cbb54ff|go.sum|M +6/−6||改 cea6668f6 ≈9d254e0be|核消费|
|1725 cea6668f6|go.mod|M +1/−1|见 pins.md|改 6cb56bd51 ≈77ac7599a|核消费|
|1725 cea6668f6|go.sum|M +2/−2||改 6cb56bd51 ≈77ac7599a|核消费|
|1726 6cb56bd51|go.mod|M +1/−1|见 pins.md|改 08eeb394d ≈b1da7d357|核消费|
|1726 6cb56bd51|go.sum|M +2/−2||改 08eeb394d ≈b1da7d357|核消费|
|1738 08eeb394d|go.mod|M +2/−0|见 pins.md|改 84cee8e37 ≈a236f2c5b|核消费|
|1738 08eeb394d|go.sum|M +4/−0||改 84cee8e37 ≈a236f2c5b|核消费|
|1746 84cee8e37|go.mod|M +1/−1|见 pins.md|改 f084c7b87|核消费|
|1746 84cee8e37|go.sum|M +2/−2||改 f084c7b87|核消费|
|1747 f084c7b87|go.mod|M +3/−1|见 pins.md|改 5edb6a7b8 ≈ce1e4a5f7|核消费|
|1747 f084c7b87|go.sum|M +2/−2||改 5edb6a7b8 ≈ce1e4a5f7|核消费|
|1750 5edb6a7b8|go.mod|M +1/−1|见 pins.md|改 2edec954e ≈1cf19ba38|核消费|
|1750 5edb6a7b8|go.sum|M +2/−2||改 2edec954e ≈1cf19ba38|核消费|
|1751 2edec954e|go.mod|M +31/−31|见 pins.md|改 e61b468d7 ≈21da15b5a|核消费|
|1751 2edec954e|go.sum|M +62/−62||改 e61b468d7 ≈21da15b5a|核消费|
|1761 e61b468d7|go.mod|M +1/−1|见 pins.md|改 835a7d843 ≈1d88c4072|核消费|
|1761 e61b468d7|go.sum|M +2/−2||改 835a7d843 ≈1d88c4072|核消费|
|1762 835a7d843|go.mod|M +1/−1|见 pins.md|改 f4ff2cdc3 ≈02ddc1a49|核消费|
|1762 835a7d843|go.sum|M +2/−2||改 f4ff2cdc3 ≈02ddc1a49|核消费|
|1766 1c91ee0f1|.gitmodules|M +3/−0||改 a9ed5b201 ≈8738ec7b7|核消费|
|1766 1c91ee0f1|clients/windows|A +1/−0|5641cb201bdc|同 a9ed5b201 ≈8738ec7b7|核消费|
|1774 f4ff2cdc3|go.mod|M +1/−1|见 pins.md|改 1561c2b10 ≈c331b7e37|核消费|
|1774 f4ff2cdc3|go.sum|M +2/−2||改 e4a8e1969 ≈c331b7e37|核消费|
|1780 1561c2b10|go.mod|M +1/−1|见 pins.md|改 e4a8e1969 ≈1800cc11a|核消费|
|1781 e4a8e1969|go.mod|M +1/−1|见 pins.md|改 6969d8e2d ≈98228c11a|核消费|
|1781 e4a8e1969|go.sum|M +2/−2||改 6969d8e2d ≈98228c11a|核消费|
|1782 6969d8e2d|go.mod|M +2/−2|见 pins.md|改 45cae7209 ≈35336d802|核消费|
|1782 6969d8e2d|go.sum|M +6/−4||改 45cae7209 ≈35336d802|核消费|
|1783 45cae7209|go.mod|M +1/−0|见 pins.md|改 0f8a77f3c ≈702e76541|核消费|
|1783 45cae7209|go.sum|M +2/−0||改 0f8a77f3c ≈702e76541|核消费|
|1784 0f8a77f3c|go.mod|M +1/−1|见 pins.md|改 d24eba00c ≈8777bbc0c|核消费|
|1784 0f8a77f3c|go.sum|M +2/−2||改 d24eba00c ≈8777bbc0c|核消费|
|1786 d24eba00c|go.mod|M +2/−2|见 pins.md|改 360da2744|核消费|
|1786 d24eba00c|go.sum|M +4/−4||改 360da2744|核消费|
|1789 360da2744|go.mod|M +2/−2|见 pins.md|改 4a0bcf0bb|核消费|
|1789 360da2744|go.sum|M +4/−4||改 4a0bcf0bb|核消费|
|1792 4a0bcf0bb|go.mod|M +31/−31|见 pins.md|改 a9ed5b201 ≈e2e2a245b|核消费|
|1792 4a0bcf0bb|go.sum|M +62/−62||改 a9ed5b201 ≈e2e2a245b|核消费|
|1797 a9ed5b201|.gitmodules|M +3/−0||改 86b1724a2 ≈8738ec7b7|核消费|
|1797 a9ed5b201|clients/android|M +1/−1|532c73b9f030 → fc61ee31227b|改 b66874723|核消费|
|1797 a9ed5b201|clients/apple|M +1/−1|2136aed2fe5d → 2e711da1c4a1|改 b66874723|核消费|
|1797 a9ed5b201|clients/desktop|M +1/−1|6ba25806b074 → b2f513a74965|改 b66874723|核消费|
|1797 a9ed5b201|clients/windows|A +1/−0|5641cb201bdc|同 8738ec7b7 ≈8738ec7b7|核消费|
|1797 a9ed5b201|go.mod|M +58/−58|见 pins.md|改 f5bd99fde|核消费|
|1797 a9ed5b201|go.sum|M +90/−106||改 f5bd99fde|核消费|
|1848 b66874723|clients/android|M +1/−1|fc61ee31227b → dccb1e2af242|改 f5bd99fde|核消费|
|1848 b66874723|clients/apple|M +1/−1|2e711da1c4a1 → be83252ecb69|改 f5bd99fde|核消费|
|1848 b66874723|clients/desktop|M +1/−1|b2f513a74965 → ee58c783ade7|改 f5bd99fde|核消费|
|1849 f5bd99fde|clients/android|M +1/−1|532c73b9f030 → dccb1e2af242|改 dd41fd809|核消费|
|1849 f5bd99fde|clients/apple|M +1/−1|2136aed2fe5d → be83252ecb69|改 dd41fd809|核消费|
|1849 f5bd99fde|clients/desktop|M +1/−1|6ba25806b074 → ee58c783ade7|改 dd41fd809|核消费|
|1849 f5bd99fde|go.mod|M +7/−7|见 pins.md|改 86b1724a2|核消费|
|1849 f5bd99fde|go.sum|M +10/−10||改 86b1724a2|核消费|
|1849 f5bd99fde|submodules/sing-tun|M +1/−1|475c580afdc9 → 382ff0baf83f|改 b7cc4b827|核消费|
|1920 86b1724a2|.gitmodules|M +4/−0||改 f827d6d49|核消费|
|1920 86b1724a2|go.mod|M +13/−0|见 pins.md|改 f827d6d49|核消费|
|1920 86b1724a2|go.sum|M +0/−2||改 f827d6d49|核消费|
|1920 86b1724a2|submodules/sing-quic|A +1/−0|39411bc86807|离 f827d6d49|核消费|
|1922 f827d6d49|.gitmodules|M +4/−0||改 6b55e8eb2|核消费|
|1922 f827d6d49|go.mod|M +13/−0|见 pins.md|改 4ea181293|核消费|
|1922 f827d6d49|go.sum|M +0/−2||改 13fe6bf2e|核消费|
|1922 f827d6d49|submodules/sing-quic|A +1/−0|9185de37774b|离 b7cc4b827|核消费|
|1923 4ea181293|go.mod|M +1/−1|见 pins.md|改 575591292 ≈575591292|核消费|
|1924 575591292|go.mod|M +1/−1|见 pins.md|改 13fe6bf2e ≈4ea181293|核消费|
|1947 429bb28f3|submodules/wireguard-go|M +1/−1|2a1d5c99382c → 2774bcedfa0e|改 ffe4db96e ≈ef29fcb68|核消费|
|1948 ffe4db96e|submodules/wireguard-go|M +1/−1|3fcd4242194e → 719d42be460c|改 ef29fcb68|核消费|
|1955 ef29fcb68|submodules/wireguard-go|M +1/−1|2a1d5c99382c → 2774bcedfa0e|改 97fad22ed ≈429bb28f3|核消费|
|2068 6b55e8eb2|.gitmodules|M +1/−1||改 8738ec7b7|核消费|
|2125 97fad22ed|submodules/wireguard-go|M +1/−1|719d42be460c → 39a5e884ae60|同 08cda8133|核消费|
|2323 13fe6bf2e|go.mod|M +1/−1|见 pins.md|改 cddbb596e|核消费|
|2323 13fe6bf2e|go.sum|M +2/−2||改 cddbb596e|核消费|
|2335 cddbb596e|go.mod|M +1/−1|见 pins.md|改 de01b8af0|核消费|
|2335 cddbb596e|go.sum|M +2/−2||改 de01b8af0|核消费|
|2338 de01b8af0|go.mod|M +1/−1|见 pins.md|改 ba7ac658b|核消费|
|2338 de01b8af0|go.sum|M +2/−2||改 ba7ac658b|核消费|
|2339 ba7ac658b|go.mod|M +5/−5|见 pins.md|改 0c61bcfc0|核消费|
|2339 ba7ac658b|go.sum|M +10/−10||改 0c61bcfc0|核消费|
|2340 dd41fd809|clients/android|M +1/−1|dccb1e2af242 → 7c8204b4ae8d|同 b7cc4b827 ≈2d6273d73|核消费|
|2340 dd41fd809|clients/apple|M +1/−1|be83252ecb69 → 072d7c659d05|同 b7cc4b827 ≈2d6273d73|核消费|
|2340 dd41fd809|clients/desktop|M +1/−1|ee58c783ade7 → 52a20b975831|同 b7cc4b827 ≈2d6273d73|核消费|
|2346 0c61bcfc0|go.mod|M +1/−1|见 pins.md|改 0797627d7|核消费|
|2346 0c61bcfc0|go.sum|M +2/−2||改 0797627d7|核消费|
|2351 0797627d7|go.mod|M +11/−11|见 pins.md|改 cd7b85f4f|核消费|
|2351 0797627d7|go.sum|M +22/−22||改 cd7b85f4f|核消费|
|2354 cd7b85f4f|go.mod|M +1/−1|见 pins.md|改 8d035c948 ≈34717e4d8|核消费|
|2354 cd7b85f4f|go.sum|M +2/−2||改 8d035c948 ≈34717e4d8|核消费|
|2355 8d035c948|go.mod|M +1/−1|见 pins.md|改 ea1d4fbac ≈d667b3cac|核消费|
|2355 8d035c948|go.sum|M +2/−2||改 d61d0b24e ≈d667b3cac|核消费|
|2360 ea1d4fbac|go.mod|M +1/−1|见 pins.md|改 0dc59c075 ≈10b0c6df0|核消费|
|2361 0dc59c075|go.mod|M +1/−1|见 pins.md|改 d61d0b24e ≈bd358c670|核消费|
|2370 d61d0b24e|go.mod|M +1/−1|见 pins.md|改 367438220 ≈3bd1f606e|核消费|
|2370 d61d0b24e|go.sum|M +2/−2||改 367438220 ≈3bd1f606e|核消费|
|2377 367438220|go.mod|M +1/−1|见 pins.md|改 1f69a7bf3 ≈be0456e75|核消费|
|2377 367438220|go.sum|M +2/−2||改 1f69a7bf3 ≈be0456e75|核消费|
|2394 1f69a7bf3|go.mod|M +1/−1|见 pins.md|改 3b79e280d ≈94679f0b5|核消费|
|2394 1f69a7bf3|go.sum|M +2/−2||改 3b79e280d ≈94679f0b5|核消费|
|2398 3b79e280d|go.mod|M +3/−3|见 pins.md|改 b79ef3eaa|核消费|
|2398 3b79e280d|go.sum|M +6/−6||改 b79ef3eaa|核消费|
|2400 b79ef3eaa|go.mod|M +16/−16|见 pins.md|改 92ea9a04f ≈36f3ea666|核消费|
|2400 b79ef3eaa|go.sum|M +32/−50||改 92ea9a04f ≈36f3ea666|核消费|
|2404 92ea9a04f|go.mod|M +22/−20|见 pins.md|改 6ddcfb685|核消费|
|2404 92ea9a04f|go.sum|M +53/−51||改 6ddcfb685|核消费|
|2415 6ddcfb685|go.mod|M +1/−1|见 pins.md|改 ff237b51d ≈532228da1|核消费|
|2415 6ddcfb685|go.sum|M +2/−2||改 ff237b51d ≈532228da1|核消费|
|2416 ff237b51d|go.mod|M +2/−2|见 pins.md|改 b1da7d357|核消费|
|2416 ff237b51d|go.sum|M +4/−4||改 b1da7d357|核消费|
|2417 b1da7d357|go.mod|M +1/−1|见 pins.md|改 a236f2c5b ≈6cb56bd51|核消费|
|2417 b1da7d357|go.sum|M +2/−2||改 a236f2c5b ≈6cb56bd51|核消费|
|2429 a236f2c5b|go.mod|M +2/−0|见 pins.md|改 ce1e4a5f7 ≈08eeb394d|核消费|
|2429 a236f2c5b|go.sum|M +4/−0||改 ce1e4a5f7 ≈08eeb394d|核消费|
|2437 ce1e4a5f7|go.mod|M +3/−1|见 pins.md|改 1cf19ba38 ≈f084c7b87|核消费|
|2437 ce1e4a5f7|go.sum|M +2/−2||改 1cf19ba38 ≈f084c7b87|核消费|
|2440 1cf19ba38|go.mod|M +1/−1|见 pins.md|改 21da15b5a ≈5edb6a7b8|核消费|
|2440 1cf19ba38|go.sum|M +2/−2||改 21da15b5a ≈5edb6a7b8|核消费|
|2441 21da15b5a|go.mod|M +31/−31|见 pins.md|改 1d88c4072 ≈2edec954e|核消费|
|2441 21da15b5a|go.sum|M +62/−62||改 1d88c4072 ≈2edec954e|核消费|
|2451 1d88c4072|go.mod|M +1/−1|见 pins.md|改 02ddc1a49 ≈e61b468d7|核消费|
|2451 1d88c4072|go.sum|M +2/−2||改 02ddc1a49 ≈e61b468d7|核消费|
|2452 02ddc1a49|go.mod|M +1/−1|见 pins.md|改 c331b7e37 ≈835a7d843|核消费|
|2452 02ddc1a49|go.sum|M +2/−2||改 c331b7e37 ≈835a7d843|核消费|
|2456 8738ec7b7|.gitmodules|M +3/−0||改 b7cc4b827 ≈a9ed5b201|核消费|
|2456 8738ec7b7|clients/windows|A +1/−0|5641cb201bdc|同  ≈a9ed5b201|核消费|
|2464 c331b7e37|go.mod|M +1/−1|见 pins.md|改 1800cc11a ≈f4ff2cdc3|核消费|
|2464 c331b7e37|go.sum|M +2/−2||改 98228c11a ≈f4ff2cdc3|核消费|
|2470 1800cc11a|go.mod|M +1/−1|见 pins.md|改 98228c11a ≈1561c2b10|核消费|
|2471 98228c11a|go.mod|M +1/−1|见 pins.md|改 35336d802 ≈e4a8e1969|核消费|
|2471 98228c11a|go.sum|M +2/−2||改 35336d802 ≈e4a8e1969|核消费|
|2472 35336d802|go.mod|M +2/−2|见 pins.md|改 702e76541 ≈6969d8e2d|核消费|
|2472 35336d802|go.sum|M +6/−4||改 702e76541 ≈6969d8e2d|核消费|
|2473 702e76541|go.mod|M +1/−0|见 pins.md|改 8777bbc0c ≈45cae7209|核消费|
|2473 702e76541|go.sum|M +2/−0||改 8777bbc0c ≈45cae7209|核消费|
|2474 8777bbc0c|go.mod|M +1/−1|见 pins.md|改 c0434a928 ≈0f8a77f3c|核消费|
|2474 8777bbc0c|go.sum|M +2/−2||改 c0434a928 ≈0f8a77f3c|核消费|
|2476 c0434a928|go.mod|M +1/−1|见 pins.md|改 68a3d2fff|核消费|
|2476 c0434a928|go.sum|M +2/−2||改 68a3d2fff|核消费|
|2478 68a3d2fff|go.mod|M +1/−1|见 pins.md|改 e2e2a245b|核消费|
|2478 68a3d2fff|go.sum|M +2/−2||改 e2e2a245b|核消费|
|2481 e2e2a245b|go.mod|M +31/−31|见 pins.md|改 17ff31318 ≈4a0bcf0bb|核消费|
|2481 e2e2a245b|go.sum|M +62/−62||改 17ff31318 ≈4a0bcf0bb|核消费|
|2491 17ff31318|go.mod|M +1/−1|见 pins.md|改 0f829e32f|核消费|
|2491 17ff31318|go.sum|M +2/−2||改 0f829e32f|核消费|
|2493 0f829e32f|go.mod|M +1/−1|见 pins.md|改 69cd4bdcb|核消费|
|2493 0f829e32f|go.sum|M +2/−2||改 69cd4bdcb|核消费|
|2494 69cd4bdcb|go.mod|M +4/−4|见 pins.md|改 6868bc801|核消费|
|2494 69cd4bdcb|go.sum|M +8/−8||改 6868bc801|核消费|
|2495 6868bc801|go.mod|M +1/−1|见 pins.md|改 916921c7f|核消费|
|2495 6868bc801|go.sum|M +2/−2||改 916921c7f|核消费|
|2496 916921c7f|go.mod|M +6/−24|见 pins.md|改 7562c17e6|核消费|
|2496 916921c7f|go.sum|M +29/−65||改 7562c17e6|核消费|
|2498 7562c17e6|go.mod|M +2/−2|见 pins.md|改 574ef4ffb|核消费|
|2498 7562c17e6|go.sum|M +4/−4||改 574ef4ffb|核消费|
|2501 574ef4ffb|go.mod|M +3/−3|见 pins.md|改 d087cf393|核消费|
|2501 574ef4ffb|go.sum|M +6/−6||改 d087cf393|核消费|
|2502 d087cf393|go.mod|M +1/−1|见 pins.md|改 e35d05d45|核消费|
|2502 d087cf393|go.sum|M +2/−2||改 e35d05d45|核消费|
|2503 e35d05d45|go.mod|M +1/−1|见 pins.md|改 362e5e2d1|核消费|
|2503 e35d05d45|go.sum|M +2/−2||改 362e5e2d1|核消费|
|2504 362e5e2d1|go.mod|M +1/−1|见 pins.md|改 6edadaf6a|核消费|
|2504 362e5e2d1|go.sum|M +2/−2||改 6edadaf6a|核消费|
|2507 6edadaf6a|go.mod|M +1/−1|见 pins.md|改 cb190ae4e|核消费|
|2507 6edadaf6a|go.sum|M +2/−2||改 cb190ae4e|核消费|
|2508 cb190ae4e|go.mod|M +1/−1|见 pins.md|改 bc8634055|核消费|
|2508 cb190ae4e|go.sum|M +2/−2||改 bc8634055|核消费|
|2510 bc8634055|go.mod|M +1/−1|见 pins.md|改 c87812c25|核消费|
|2510 bc8634055|go.sum|M +2/−2||改 c87812c25|核消费|
|2512 c87812c25|go.mod|M +1/−1|见 pins.md|改 cf7e1616a|核消费|
|2512 c87812c25|go.sum|M +2/−2||改 cf7e1616a|核消费|
|2513 cf7e1616a|go.mod|M +1/−1|见 pins.md|改 6ac8385dd|核消费|
|2513 cf7e1616a|go.sum|M +2/−2||改 6ac8385dd|核消费|
|2514 6ac8385dd|go.mod|M +1/−1|见 pins.md|改 cee6cf1bf|核消费|
|2514 6ac8385dd|go.sum|M +2/−2||改 cee6cf1bf|核消费|
|2515 cee6cf1bf|go.mod|M +1/−1|见 pins.md|改 744473e94|核消费|
|2515 cee6cf1bf|go.sum|M +2/−2||改 744473e94|核消费|
|2516 744473e94|go.mod|M +3/−2|见 pins.md|改 b7cc4b827|核消费|
|2516 744473e94|go.sum|M +6/−4||改 b7cc4b827|核消费|
|2517 b7cc4b827|.gitmodules|M +0/−4||改 2c6e1de24|核消费|
|2517 b7cc4b827|clients/android|M +1/−1|fc61ee31227b → 7c8204b4ae8d|同 2d6273d73|核消费|
|2517 b7cc4b827|clients/apple|M +1/−1|2e711da1c4a1 → 072d7c659d05|同 2d6273d73|核消费|
|2517 b7cc4b827|clients/desktop|M +1/−1|b2f513a74965 → 52a20b975831|同 2d6273d73|核消费|
|2517 b7cc4b827|go.mod|M +29/−59|见 pins.md|改 2c6e1de24|核消费|
|2517 b7cc4b827|go.sum|M +65/−91||改 2c6e1de24|核消费|
|2517 b7cc4b827|submodules/sing-quic|D +0/−1|9185de37774b|离 2d6273d73|核消费|
|2517 b7cc4b827|submodules/sing-tun|M +1/−1|9bd8573fe283 → eec8477147e7|改 005104640|核消费|
|2518 2c6e1de24|.gitmodules|M +8/−0||同 |核消费|
|2518 2c6e1de24|go.mod|M +23/−3|见 pins.md|改 2d6273d73|核消费|
|2518 2c6e1de24|go.sum|M +8/−14||同 2d6273d73|核消费|
|2518 2c6e1de24|submodules/sing-tailscale|A +1/−0|a120868f4808|改 7e5f31ec5|核消费|
|2518 2c6e1de24|submodules/sing-wireguard|A +1/−0|7a63ea64dcb4|改 a51ebbb98|核消费|
|2527 a51ebbb98|submodules/sing-wireguard|M +1/−1|7a63ea64dcb4 → 0e99da1ebf4d|改 2e5872beb|核消费|
|2538 2e5872beb|submodules/sing-wireguard|M +1/−1|0e99da1ebf4d → 2ab0e3da191a|改 4ea5bbb05|核消费|
|2540 7e5f31ec5|submodules/sing-tailscale|M +1/−1|a120868f4808 → 732dfa28bce7|改 7845a64a4|核消费|
|2545 7845a64a4|submodules/sing-tailscale|M +1/−1|732dfa28bce7 → 49660a48fd3e|同 |核消费|
|2625 08cda8133|submodules/wireguard-go|M +1/−1|2774bcedfa0e → b7b549064094|改 |核消费|
|2626 005104640|submodules/sing-tun|M +1/−1|382ff0baf83f → 26306a0826c3|改 4a8b9ba28|核消费|
|2754 2d6273d73|clients/android|M +1/−1|dccb1e2af242 → 7c8204b4ae8d|同  ≈dd41fd809|核消费|
|2754 2d6273d73|clients/apple|M +1/−1|be83252ecb69 → 072d7c659d05|同  ≈dd41fd809|核消费|
|2754 2d6273d73|clients/desktop|M +1/−1|ee58c783ade7 → 52a20b975831|同  ≈dd41fd809|核消费|
|2754 2d6273d73|go.mod|M +12/−11|见 pins.md|改 4a8b9ba28|核消费|
|2754 2d6273d73|go.sum|M +14/−14||改 |核消费|
|2754 2d6273d73|submodules/sing-quic|M +1/−1|39411bc86807 → 30e3acfeeeb8|离 |核消费|
|2766 4a8b9ba28|go.mod|M +3/−2|见 pins.md|同 41e9c7cc0 ≈41e9c7cc0|核消费|
|2766 4a8b9ba28|submodules/sing-tun|M +1/−1|eec8477147e7 → 133f6833e500|改 2dd6a047a|核消费|
|2769 2dd6a047a|submodules/sing-tun|M +1/−1|133f6833e500 → bcbfab128c7b|改 41e9c7cc0|核消费|
|2772 41e9c7cc0|go.mod|M +3/−2|见 pins.md|同  ≈4a8b9ba28|核消费|
|2772 41e9c7cc0|submodules/sing-tun|M +1/−1|eec8477147e7 → bcbfab128c7b|改 52a969e2c|核消费|
|2785 4ea5bbb05|submodules/sing-wireguard|M +1/−1|2ab0e3da191a → ac5d22e51843|改 b0edd8ce7|核消费|
|2786 b0edd8ce7|submodules/sing-wireguard|M +1/−1|ac5d22e51843 → 2fa4e261643c|改 c58933457|核消费|
|2788 c58933457|submodules/sing-wireguard|M +1/−1|2ab0e3da191a → 2fa4e261643c|改 b6798473a|核消费|
|2790 b6798473a|submodules/sing-wireguard|M +1/−1|2fa4e261643c → ea1d79159100|改 0623eb7be|核消费|
|2799 0623eb7be|submodules/sing-wireguard|M +1/−1|ea1d79159100 → 3d1ce7dbb879|改 affbf9a1f|核消费|
|2800 affbf9a1f|submodules/sing-wireguard|M +1/−1|3d1ce7dbb879 → 495f88c574f9|改 a2f879b96|核消费|
|2801 a2f879b96|submodules/sing-wireguard|M +1/−1|ea1d79159100 → 495f88c574f9|改 f9ed69f2c ≈f9ed69f2c|核消费|
|2802 f9ed69f2c|submodules/sing-wireguard|M +1/−1|ea1d79159100 → 495f88c574f9|改 a4576f599 ≈a2f879b96|核消费|
|2811 a4576f599|submodules/sing-wireguard|M +1/−1|495f88c574f9 → 5620c266913c|改 bb520e7b3 ≈bb520e7b3|核消费|
|2812 bb520e7b3|submodules/sing-wireguard|M +1/−1|495f88c574f9 → 5620c266913c|改 3adc95969 ≈a4576f599|核消费|
|2815 3adc95969|submodules/sing-wireguard|M +1/−1|5620c266913c → f30fcf94dd55|同 |核消费|
|2828 52a969e2c|submodules/sing-tun|M +1/−1|bcbfab128c7b → 0e4e31517b75|同 |核消费|
