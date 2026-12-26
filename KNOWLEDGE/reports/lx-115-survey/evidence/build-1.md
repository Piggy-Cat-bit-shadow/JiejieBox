# BUILD 文件事件 1

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|13 3c5862c6b|cmd/internal/build_libbox/main.go|M +1/−1|init|离 d83f565da ≈ea1d4fbac|构建或辅助|
|13 3c5862c6b|release/DEFAULT_BUILD_TAGS|M +1/−1||改 d83f565da ≈383b046cb|构建或辅助|
|13 3c5862c6b|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 d83f565da ≈383b046cb|构建或辅助|
|13 3c5862c6b|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 d83f565da ≈383b046cb|构建或辅助|
|33 943c1349f|.github/workflows/build.yml|M +0/−1||改 d83f565da ≈cb707b5fc|构建或辅助|
|38 cb631600b|release/config/sing-box-split-dns.xml|M +0/−5||同 d83f565da ≈12b74e1fb|构建或辅助|
|38 cb631600b|release/config/sing-box.postinst|M +0/−2||同 d83f565da ≈e1c2816da|构建或辅助|
|38 cb631600b|release/config/sing-box.rules|D +0/−8||离 d83f565da ≈b353b5e44|构建或辅助|
|38 cb631600b|release/config/sing-box.service|M +0/−3||同 d83f565da ≈12b74e1fb|构建或辅助|
|38 cb631600b|release/config/sing-box.sysusers|D +0/−1||离 d83f565da ≈12b74e1fb|构建或辅助|
|38 cb631600b|release/config/sing-box@.service|M +0/−3||同 d83f565da ≈12b74e1fb|构建或辅助|
|38 cb631600b|release/local/sing-box.service|M +0/−2||同 d83f565da ≈12b74e1fb|构建或辅助|
|43 aa839ba76|.github/workflows/stale.yml|D +0/−16||离 d83f565da ≈0b4f6772e|构建或辅助|
|46 d83f565da|.github/workflows/build.yml|M +0/−1||改 1e8736edc ≈cb707b5fc|构建或辅助|
|46 d83f565da|.github/workflows/lx-ci.yml|M +1/−1||改 7c9932dc8|构建或辅助|
|46 d83f565da|.github/workflows/stale.yml|D +0/−16||离 4e0917774 ≈0b4f6772e|构建或辅助|
|46 d83f565da|cmd/internal/build_libbox/main.go|M +6/−5|init|离 c1cc12b3f|构建或辅助|
|46 d83f565da|release/DEFAULT_BUILD_TAGS|M +1/−1||改 c1cc12b3f ≈383b046cb|构建或辅助|
|46 d83f565da|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 c1cc12b3f ≈383b046cb|构建或辅助|
|46 d83f565da|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 c1cc12b3f ≈383b046cb|构建或辅助|
|46 d83f565da|release/config/sing-box-split-dns.xml|M +0/−5||同 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|release/config/sing-box.postinst|M +0/−2||同 626964e7b ≈e1c2816da|构建或辅助|
|46 d83f565da|release/config/sing-box.rules|D +0/−8||离 626964e7b ≈b353b5e44|构建或辅助|
|46 d83f565da|release/config/sing-box.service|M +0/−3||同 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|release/config/sing-box.sysusers|D +0/−1||离 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|release/config/sing-box@.service|M +0/−3||同 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|release/local/sing-box.service|M +0/−2||同 626964e7b ≈12b74e1fb|构建或辅助|
|57 b91e86dd2|upstream.version|M +1/−1||同 f5db1730c|构建或辅助|
|66 556dbc0a9|.github/workflows/lx-release.yml|M +6/−4||改 cd8a9eec8 ≈cd8a9eec8|构建或辅助|
|69 cd8a9eec8|.github/workflows/lx-release.yml|M +6/−4||改 ad617cb83 ≈556dbc0a9|构建或辅助|
|122 c1cc12b3f|cmd/internal/build_libbox/main.go|M +1/−1|init|离 bb3e3b132 ≈ea1d4fbac|构建或辅助|
|122 c1cc12b3f|release/DEFAULT_BUILD_TAGS|M +1/−1||改 bb3e3b132 ≈383b046cb|构建或辅助|
|122 c1cc12b3f|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 bb3e3b132 ≈383b046cb|构建或辅助|
|122 c1cc12b3f|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 bb3e3b132 ≈383b046cb|构建或辅助|
|142 1e8736edc|.github/workflows/build.yml|M +0/−1||改 1cec96733 ≈cb707b5fc|构建或辅助|
|147 626964e7b|release/config/sing-box-split-dns.xml|M +0/−5||同 bc12d808a ≈12b74e1fb|构建或辅助|
|147 626964e7b|release/config/sing-box.postinst|M +0/−2||同 bc12d808a ≈e1c2816da|构建或辅助|
|147 626964e7b|release/config/sing-box.rules|D +0/−8||离 bc12d808a ≈b353b5e44|构建或辅助|
|147 626964e7b|release/config/sing-box.service|M +0/−3||同 bc12d808a ≈12b74e1fb|构建或辅助|
|147 626964e7b|release/config/sing-box.sysusers|D +0/−1||离 bc12d808a ≈12b74e1fb|构建或辅助|
|147 626964e7b|release/config/sing-box@.service|M +0/−3||同 bc12d808a ≈12b74e1fb|构建或辅助|
|147 626964e7b|release/local/sing-box.service|M +0/−2||同 bc12d808a ≈12b74e1fb|构建或辅助|
|152 4e0917774|.github/workflows/stale.yml|D +0/−16||离 77d023f4b ≈0b4f6772e|构建或辅助|
|182 7c9932dc8|.github/workflows/lx-ci.yml|M +17/−0||改 4802351f7 ≈4802351f7|构建或辅助|
|218 4802351f7|.github/workflows/lx-ci.yml|M +17/−0||改 49e669d2b ≈7c9932dc8|构建或辅助|
|230 bb3e3b132|cmd/internal/build_libbox/main.go|M +1/−1|init|离 f312124af ≈ea1d4fbac|构建或辅助|
|230 bb3e3b132|release/DEFAULT_BUILD_TAGS|M +1/−1||改 f312124af ≈383b046cb|构建或辅助|
|230 bb3e3b132|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 f312124af ≈383b046cb|构建或辅助|
|230 bb3e3b132|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 f312124af ≈383b046cb|构建或辅助|
|250 1cec96733|.github/workflows/build.yml|M +0/−1||改 1e1f6e60c ≈cb707b5fc|构建或辅助|
|255 bc12d808a|release/config/sing-box-split-dns.xml|M +0/−5||同 ee9a5c969 ≈12b74e1fb|构建或辅助|
|255 bc12d808a|release/config/sing-box.postinst|M +0/−2||同 ee9a5c969 ≈e1c2816da|构建或辅助|
|255 bc12d808a|release/config/sing-box.rules|D +0/−8||离 ee9a5c969 ≈b353b5e44|构建或辅助|
|255 bc12d808a|release/config/sing-box.service|M +0/−3||同 ee9a5c969 ≈12b74e1fb|构建或辅助|
|255 bc12d808a|release/config/sing-box.sysusers|D +0/−1||离 ee9a5c969 ≈12b74e1fb|构建或辅助|
|255 bc12d808a|release/config/sing-box@.service|M +0/−3||同 ee9a5c969 ≈12b74e1fb|构建或辅助|
|255 bc12d808a|release/local/sing-box.service|M +0/−2||同 ee9a5c969 ≈12b74e1fb|构建或辅助|
|260 77d023f4b|.github/workflows/stale.yml|D +0/−16||离 ae5f7f946 ≈0b4f6772e|构建或辅助|
|280 49e669d2b|.github/workflows/lx-ci.yml|M +1/−1||改 563dfa745|构建或辅助|
|283 563dfa745|.github/workflows/lx-ci.yml|M +1/−1||改 f45b5a326|构建或辅助|
|285 f45b5a326|.github/workflows/lx-ci.yml|M +1/−1||改 c93fba322 ≈c93fba322|构建或辅助|
|294 f4e75a44e|.github/CRONET_GO_VERSION|M +1/−1||改 567655d3f ≈c93fba322|构建或辅助|
|298 567655d3f|.github/CRONET_GO_VERSION|M +1/−1||改 c93fba322 ≈c93fba322|构建或辅助|
|305 c93fba322|.github/CRONET_GO_VERSION|M +1/−1||改 060f54a9a ≈567655d3f|构建或辅助|
|305 c93fba322|.github/workflows/lx-ci.yml|M +1/−1||改 50b7d67f3 ≈f45b5a326|构建或辅助|
|318 f312124af|cmd/internal/build_libbox/main.go|M +1/−1|init|离 cb9611662 ≈ea1d4fbac|构建或辅助|
|318 f312124af|release/DEFAULT_BUILD_TAGS|M +1/−1||改 d319942c0 ≈383b046cb|构建或辅助|
|318 f312124af|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 d319942c0 ≈383b046cb|构建或辅助|
|318 f312124af|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 d319942c0 ≈383b046cb|构建或辅助|
|338 1e1f6e60c|.github/workflows/build.yml|M +0/−1||改 3b5647672 ≈cb707b5fc|构建或辅助|
|343 ee9a5c969|release/config/sing-box-split-dns.xml|M +0/−5||同 e3647efd3 ≈12b74e1fb|构建或辅助|
|343 ee9a5c969|release/config/sing-box.postinst|M +0/−2||同 e3647efd3 ≈e1c2816da|构建或辅助|
|343 ee9a5c969|release/config/sing-box.rules|D +0/−8||离 e3647efd3 ≈b353b5e44|构建或辅助|
|343 ee9a5c969|release/config/sing-box.service|M +0/−3||同 e3647efd3 ≈12b74e1fb|构建或辅助|
|343 ee9a5c969|release/config/sing-box.sysusers|D +0/−1||离 e3647efd3 ≈12b74e1fb|构建或辅助|
|343 ee9a5c969|release/config/sing-box@.service|M +0/−3||同 e3647efd3 ≈12b74e1fb|构建或辅助|
|343 ee9a5c969|release/local/sing-box.service|M +0/−2||同 e3647efd3 ≈12b74e1fb|构建或辅助|
|348 ae5f7f946|.github/workflows/stale.yml|D +0/−16||离 9c3dc6b29 ≈0b4f6772e|构建或辅助|
|367 cb9611662|cmd/internal/build_libbox/main.go|M +2/−2|init|离 4a85f780a|构建或辅助|
|371 4a85f780a|cmd/internal/build_libbox/main.go|M +2/−2|init|离 30da904dd|构建或辅助|
|375 30da904dd|cmd/internal/build_libbox/main.go|M +2/−2|init|离 66fd04e19|构建或辅助|
|388 ad617cb83|.github/workflows/lx-release.yml|M +8/−2||改 6c1b8b3bc ≈6c1b8b3bc|构建或辅助|
|394 50b7d67f3|.github/workflows/lx-ci.yml|M +3/−0||改 02801ae1c ≈02801ae1c|构建或辅助|
|405 02801ae1c|.github/workflows/lx-ci.yml|M +3/−0||改 76d0c841b ≈50b7d67f3|构建或辅助|
|423 76d0c841b|.github/workflows/lx-ci.yml|M +3/−0||改 0a9cae2e3|构建或辅助|
|433 0a9cae2e3|.github/workflows/lx-ci.yml|M +4/−1||改 66fd04e19|构建或辅助|
|579 66fd04e19|.github/workflows/lx-ci.yml|M +11/−1||改 790e53bb4|构建或辅助|
|579 66fd04e19|cmd/internal/build_libbox/main.go|M +6/−0|init|离 6c1b8b3bc ≈6c1b8b3bc|构建或辅助|
|650 f365a5ac9|Makefile|M +0/−11||改 eee84c384 ≈e58fda600|构建或辅助|
|701 060f54a9a|.github/CRONET_GO_VERSION|M +1/−1||改 eee84c384 ≈e58fda600|构建或辅助|
|702 eee84c384|.github/CRONET_GO_VERSION|M +1/−1||改 1831b0e29 ≈e58fda600|构建或辅助|
|702 eee84c384|Makefile|M +0/−11||改 1831b0e29 ≈e58fda600|构建或辅助|
|709 1831b0e29|.github/CRONET_GO_VERSION|M +1/−1||改 e58fda600 ≈e58fda600|构建或辅助|
|709 1831b0e29|Makefile|M +0/−11||改 e58fda600 ≈e58fda600|构建或辅助|
|712 790e53bb4|.github/workflows/lx-ci.yml|M +3/−3||改 f856abdae ≈f856abdae|构建或辅助|
|718 f856abdae|.github/workflows/lx-ci.yml|M +3/−3||改 6c1b8b3bc ≈790e53bb4|构建或辅助|
|742 6c1b8b3bc|.github/workflows/lx-ci.yml|M +20/−1||改 7ea64e642|构建或辅助|
|742 6c1b8b3bc|.github/workflows/lx-release.yml|M +8/−2||改 c7fe71a39 ≈ad617cb83|构建或辅助|
|742 6c1b8b3bc|cmd/internal/build_libbox/main.go|M +6/−0|init|离 d319942c0 ≈66fd04e19|构建或辅助|
|754 d319942c0|cmd/internal/build_libbox/main.go|M +1/−1|init|离 f19d29f65 ≈ea1d4fbac|构建或辅助|
|754 d319942c0|release/DEFAULT_BUILD_TAGS|M +1/−1||改 f19d29f65 ≈383b046cb|构建或辅助|
|754 d319942c0|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 f19d29f65 ≈383b046cb|构建或辅助|
|754 d319942c0|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 f19d29f65 ≈383b046cb|构建或辅助|
|774 3b5647672|.github/workflows/build.yml|M +0/−1||改 23ec94118 ≈cb707b5fc|构建或辅助|
|779 e3647efd3|release/config/sing-box-split-dns.xml|M +0/−5||同 2e4933ac3 ≈12b74e1fb|构建或辅助|
|779 e3647efd3|release/config/sing-box.postinst|M +0/−2||同 2e4933ac3 ≈e1c2816da|构建或辅助|
|779 e3647efd3|release/config/sing-box.rules|D +0/−8||离 2e4933ac3 ≈b353b5e44|构建或辅助|
|779 e3647efd3|release/config/sing-box.service|M +0/−3||同 2e4933ac3 ≈12b74e1fb|构建或辅助|
|779 e3647efd3|release/config/sing-box.sysusers|D +0/−1||离 2e4933ac3 ≈12b74e1fb|构建或辅助|
|779 e3647efd3|release/config/sing-box@.service|M +0/−3||同 2e4933ac3 ≈12b74e1fb|构建或辅助|
|779 e3647efd3|release/local/sing-box.service|M +0/−2||同 2e4933ac3 ≈12b74e1fb|构建或辅助|
|783 9c3dc6b29|.github/workflows/stale.yml|D +0/−16||离 a137bb933 ≈0b4f6772e|构建或辅助|
|806 e58fda600|.github/CRONET_GO_VERSION|M +1/−1||改 8dbc70bec ≈1831b0e29|构建或辅助|
|806 e58fda600|Makefile|M +0/−11||改 7cca54037 ≈1831b0e29|构建或辅助|
|822 23ec94118|.github/go_ios_cpu_features.patch|M +2/−2||离 c2b9ebd5d ≈8f44a59c5|构建或辅助|
|822 23ec94118|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 c2b9ebd5d ≈8f44a59c5|构建或辅助|
|822 23ec94118|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 c2b9ebd5d ≈8f44a59c5|构建或辅助|
|822 23ec94118|.github/setup_go_for_macos1013.sh|M +8/−9||改 c2b9ebd5d ≈463c44e7f|构建或辅助|
|822 23ec94118|.github/setup_go_for_windows7.sh|M +16/−12||改 c2b9ebd5d ≈463c44e7f|构建或辅助|
|822 23ec94118|.github/workflows/build.yml|M +15/−23||改 c2b9ebd5d ≈463c44e7f|构建或辅助|
|822 23ec94118|.github/workflows/docker.yml|M +1/−1||改 c2b9ebd5d ≈463c44e7f|构建或辅助|
|822 23ec94118|.github/workflows/lint.yml|M +1/−1||同 c2b9ebd5d ≈8f44a59c5|构建或辅助|
|822 23ec94118|.github/workflows/linux.yml|M +2/−2||离 c2b9ebd5d ≈463c44e7f|构建或辅助|
|822 23ec94118|.github/workflows/test.yml|M +1/−1||改 c2b9ebd5d ≈463c44e7f|构建或辅助|
|824 7cca54037|Makefile|M +1/−1||改 c2b9ebd5d ≈169c60e4a|构建或辅助|
|828 c2b9ebd5d|.github/go_ios_cpu_features.patch|M +2/−2||离 463c44e7f ≈8f44a59c5|构建或辅助|
|828 c2b9ebd5d|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 463c44e7f ≈8f44a59c5|构建或辅助|
|828 c2b9ebd5d|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 463c44e7f ≈8f44a59c5|构建或辅助|
|828 c2b9ebd5d|.github/setup_go_for_macos1013.sh|M +8/−9||改 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|.github/setup_go_for_windows7.sh|M +16/−12||改 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|.github/workflows/build.yml|M +15/−23||改 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|.github/workflows/docker.yml|M +1/−1||改 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|.github/workflows/lint.yml|M +1/−1||同 463c44e7f ≈8f44a59c5|构建或辅助|
|828 c2b9ebd5d|.github/workflows/linux.yml|M +2/−2||离 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|.github/workflows/test.yml|M +1/−1||改 463c44e7f ≈463c44e7f|构建或辅助|
|828 c2b9ebd5d|Makefile|M +1/−1||改 b3724b5b6 ≈169c60e4a|构建或辅助|
|828 c2b9ebd5d|go.version|M +1/−1||改 f5db1730c ≈f5db1730c|构建或辅助|
|831 7ea64e642|.github/workflows/lx-ci.yml|M +2/−2||改 3fbd6463b|构建或辅助|
|855 3fbd6463b|.github/workflows/lx-ci.yml|M +3/−1||改 d7b6db35e|构建或辅助|
|866 d7b6db35e|.github/workflows/lx-ci.yml|M +3/−2||改 26a7dd7d3|构建或辅助|
|887 8dbc70bec|.github/CRONET_GO_VERSION|M +1/−1||改 169c60e4a ≈9a65820a1|构建或辅助|
|888 463c44e7f|.github/go_ios_cpu_features.patch|M +2/−2||离 1070f8f50 ≈8f44a59c5|构建或辅助|
|888 463c44e7f|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 1070f8f50 ≈8f44a59c5|构建或辅助|
|888 463c44e7f|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 1070f8f50 ≈8f44a59c5|构建或辅助|
|888 463c44e7f|.github/setup_go_for_macos1013.sh|M +8/−9||改 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|888 463c44e7f|.github/setup_go_for_windows7.sh|M +16/−12||改 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|888 463c44e7f|.github/workflows/build.yml|M +15/−23||改 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|888 463c44e7f|.github/workflows/docker.yml|M +1/−1||改 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|888 463c44e7f|.github/workflows/lint.yml|M +1/−1||同 1070f8f50 ≈8f44a59c5|构建或辅助|
|888 463c44e7f|.github/workflows/linux.yml|M +2/−2||离 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|888 463c44e7f|.github/workflows/test.yml|M +1/−1||改 1070f8f50 ≈c2b9ebd5d|构建或辅助|
|890 b3724b5b6|Makefile|M +1/−1||改 169c60e4a ≈169c60e4a|构建或辅助|
|893 1070f8f50|.github/go_ios_cpu_features.patch|M +2/−2||离 1f19c7214|构建或辅助|
|893 1070f8f50|.github/go_windows_arm64_cpu_features.patch|A +94/−0||离 1f19c7214|构建或辅助|
|893 1070f8f50|.github/patch_go_for_windows_arm64.sh|A +31/−0||离 1f19c7214|构建或辅助|
|893 1070f8f50|.github/setup_go_for_macos1013.sh|M +9/−8||改 169c60e4a|构建或辅助|
|893 1070f8f50|.github/setup_go_for_windows7.sh|M +12/−16||改 169c60e4a|构建或辅助|
|893 1070f8f50|.github/workflows/build.yml|M +23/−15||改 169c60e4a|构建或辅助|
|893 1070f8f50|.github/workflows/docker.yml|M +1/−1||改 169c60e4a|构建或辅助|
|893 1070f8f50|.github/workflows/lint.yml|M +1/−1||改 1f19c7214|构建或辅助|
|893 1070f8f50|.github/workflows/linux.yml|M +2/−2||离 169c60e4a|构建或辅助|
|893 1070f8f50|.github/workflows/test.yml|M +1/−1||改 4840891bb|构建或辅助|
|894 4840891bb|.github/workflows/test.yml|M +0/−1||改 169c60e4a ≈169c60e4a|构建或辅助|
|905 169c60e4a|.github/CRONET_GO_VERSION|M +1/−1||改 9a65820a1 ≈9a65820a1|构建或辅助|
|905 169c60e4a|.github/setup_go_for_macos1013.sh|M +1/−1||改 1f19c7214|构建或辅助|
|905 169c60e4a|.github/setup_go_for_windows7.sh|M +1/−1||改 1f19c7214|构建或辅助|
|905 169c60e4a|.github/workflows/build.yml|M +15/−15||改 598b3d9f5|构建或辅助|
|905 169c60e4a|.github/workflows/docker.yml|M +1/−1||改 b119c4509|构建或辅助|
|905 169c60e4a|.github/workflows/linux.yml|M +2/−2||离 b119c4509|构建或辅助|
|905 169c60e4a|.github/workflows/test.yml|M +0/−1||改 1f19c7214 ≈4840891bb|构建或辅助|
|905 169c60e4a|Makefile|M +1/−1||改 598b3d9f5 ≈b3724b5b6|构建或辅助|
|906 f5db1730c|go.version|M +1/−1||改 4e66531af ≈c2b9ebd5d|构建或辅助|
|906 f5db1730c|upstream.version|M +1/−1||改 7be691602|构建或辅助|
|925 26a7dd7d3|.github/workflows/lx-ci.yml|M +1/−1||改 c78b74de9|构建或辅助|
|930 c78b74de9|.github/workflows/lx-ci.yml|M +11/−0||改 01fec038c|构建或辅助|
|953 7be691602|upstream.version|M +1/−1||改 474f5c2f3|构建或辅助|
|956 01fec038c|.github/workflows/lx-ci.yml|M +4/−3||改 c06f8052c|构建或辅助|
|970 c7fe71a39|.github/workflows/lx-release.yml|M +10/−0||改 27b854a7d|构建或辅助|
|974 27b854a7d|.github/workflows/lx-release.yml|M +71/−1||改 6eb24f99a|构建或辅助|
|976 6eb24f99a|.github/workflows/lx-release.yml|M +4/−1||改 fd31e9ea0|构建或辅助|
|983 fd31e9ea0|.github/workflows/lx-release.yml|M +5/−3||改 82c4194a0|构建或辅助|
|985 c06f8052c|.github/workflows/lx-ci.yml|M +8/−0||改 82c4194a0|构建或辅助|
|1041 598b3d9f5|.github/workflows/build.yml|M +1/−0||改 b119c4509|构建或辅助|
|1041 598b3d9f5|Makefile|M +3/−3||改 474f5c2f3 ≈9a65820a1|构建或辅助|
|1046 b119c4509|.github/cronet_get_openwrt.patch|A +24/−0||同 474f5c2f3 ≈9a65820a1|构建或辅助|
|1046 b119c4509|.github/workflows/build.yml|M +3/−0||改 474f5c2f3|构建或辅助|
|1046 b119c4509|.github/workflows/docker.yml|M +3/−2||改 474f5c2f3 ≈9a65820a1|构建或辅助|
|1046 b119c4509|.github/workflows/linux.yml|M +3/−0||离 474f5c2f3 ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|.github/cronet_get_openwrt.patch|A +24/−0||同 9a65820a1 ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|.github/workflows/build.yml|M +4/−0||改 d6a5dae3f ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|.github/workflows/docker.yml|M +3/−2||改 1f19c7214 ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|.github/workflows/linux.yml|M +3/−0||离 1f19c7214 ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|Makefile|M +3/−3||改 9a65820a1 ≈9a65820a1|构建或辅助|
|1053 474f5c2f3|upstream.version|M +1/−1||改 4ff7b16ad|构建或辅助|
|1080 82c4194a0|.github/workflows/lx-ci.yml|M +28/−5||改 5d4531bc9|构建或辅助|
|1080 82c4194a0|.github/workflows/lx-release.yml|M +86/−1||改 b26b29afc|构建或辅助|
|1092 f19d29f65|cmd/internal/build_libbox/main.go|M +1/−1|init|离 5e867275e ≈ea1d4fbac|构建或辅助|
|1092 f19d29f65|release/DEFAULT_BUILD_TAGS|M +1/−1||改 5e867275e ≈383b046cb|构建或辅助|
|1092 f19d29f65|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 5e867275e ≈383b046cb|构建或辅助|
|1092 f19d29f65|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 5e867275e ≈383b046cb|构建或辅助|
|1110 d6a5dae3f|.github/workflows/build.yml|M +0/−1||改 1f19c7214 ≈cb707b5fc|构建或辅助|
|1114 2e4933ac3|release/config/sing-box-split-dns.xml|M +0/−5||同 b353b5e44 ≈12b74e1fb|构建或辅助|
|1114 2e4933ac3|release/config/sing-box.postinst|M +0/−2||同 b353b5e44 ≈e1c2816da|构建或辅助|
|1114 2e4933ac3|release/config/sing-box.rules|D +0/−8||离 b353b5e44 ≈b353b5e44|构建或辅助|
|1114 2e4933ac3|release/config/sing-box.service|M +0/−3||同 b353b5e44 ≈12b74e1fb|构建或辅助|
|1114 2e4933ac3|release/config/sing-box.sysusers|D +0/−1||离 b353b5e44 ≈12b74e1fb|构建或辅助|
|1114 2e4933ac3|release/config/sing-box@.service|M +0/−3||同 b353b5e44 ≈12b74e1fb|构建或辅助|
|1114 2e4933ac3|release/local/sing-box.service|M +0/−2||同 b353b5e44 ≈12b74e1fb|构建或辅助|
|1117 a137bb933|.github/workflows/stale.yml|D +0/−16||离 1364d2c8b ≈0b4f6772e|构建或辅助|
|1135 1f19c7214|.github/go_ios_cpu_features.patch|M +2/−2||离 9d7c66e23 ≈8f44a59c5|构建或辅助|
|1135 1f19c7214|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 9d7c66e23 ≈8f44a59c5|构建或辅助|
|1135 1f19c7214|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 9d7c66e23 ≈8f44a59c5|构建或辅助|
|1135 1f19c7214|.github/setup_go_for_macos1013.sh|M +8/−9||改 9d7c66e23 ≈9d7c66e23|构建或辅助|
|1135 1f19c7214|.github/setup_go_for_windows7.sh|M +16/−12||改 9d7c66e23 ≈9d7c66e23|构建或辅助|
|1135 1f19c7214|.github/workflows/build.yml|M +15/−23||改 9a65820a1 ≈9d7c66e23|构建或辅助|
|1135 1f19c7214|.github/workflows/docker.yml|M +1/−1||改 9a65820a1 ≈9d7c66e23|构建或辅助|
|1135 1f19c7214|.github/workflows/lint.yml|M +1/−1||同 9d7c66e23 ≈8f44a59c5|构建或辅助|
|1135 1f19c7214|.github/workflows/linux.yml|M +2/−2||离 9a65820a1 ≈9d7c66e23|构建或辅助|
|1135 1f19c7214|.github/workflows/test.yml|M +1/−0||改 023ef0c2f|构建或辅助|
|1160 9a65820a1|.github/CRONET_GO_VERSION|M +1/−1||改 2edec954e ≈169c60e4a|构建或辅助|
|1160 9a65820a1|.github/cronet_get_openwrt.patch|A +24/−0||同  ≈474f5c2f3|构建或辅助|
|1160 9a65820a1|.github/workflows/build.yml|M +4/−0||改 62d6fd375 ≈474f5c2f3|构建或辅助|
|1160 9a65820a1|.github/workflows/docker.yml|M +3/−2||改 9d7c66e23 ≈474f5c2f3|构建或辅助|
|1160 9a65820a1|.github/workflows/linux.yml|M +3/−0||离 9d7c66e23 ≈474f5c2f3|构建或辅助|
|1160 9a65820a1|Makefile|M +3/−3||改 f084c7b87 ≈474f5c2f3|构建或辅助|
|1184 5d4531bc9|.github/workflows/lx-ci.yml|M +5/−4||改 14d080c22 ≈14d080c22|构建或辅助|
|1203 14d080c22|.github/workflows/lx-ci.yml|M +5/−4||改 0b1a0d8bf ≈5d4531bc9|构建或辅助|
|1212 cdbdd5032|.github/workflows/lx-rebase.yml|D +0/−167||离 37dce3d72 ≈37dce3d72|构建或辅助|
|1213 37dce3d72|.github/workflows/lx-rebase.yml|D +0/−167||离  ≈cdbdd5032|构建或辅助|
|1216 0b1a0d8bf|.github/workflows/lx-ci.yml|M +1/−1||改 6f3a8743d|构建或辅助|
|1277 6f3a8743d|.github/workflows/lx-ci.yml|M +1/−1||改 7a8369c7c ≈24ca2e998|构建或辅助|
|1280 7a8369c7c|.github/workflows/lx-ci.yml|M +1/−1||改 24ca2e998 ≈24ca2e998|构建或辅助|
|1295 24ca2e998|.github/workflows/lx-ci.yml|M +1/−1||改 821ba641e ≈7a8369c7c|构建或辅助|
|1305 821ba641e|.github/workflows/lx-ci.yml|M +2/−1||改 cc9a1d179|构建或辅助|
|1315 cc9a1d179|.github/workflows/lx-ci.yml|M +17/−0||改 a1b70b8fc ≈a1b70b8fc|构建或辅助|
|1331 a1b70b8fc|.github/workflows/lx-ci.yml|M +17/−0||改 affacd7c3 ≈cc9a1d179|构建或辅助|
|1343 62d6fd375|.github/workflows/build.yml|M +2/−1||改 4ff7b16ad ≈806db354a|构建或辅助|
|1347 4ff7b16ad|.github/workflows/build.yml|M +2/−1||改 e784ce5a6 ≈806db354a|构建或辅助|
|1347 4ff7b16ad|upstream.version|M +1/−1||改 e784ce5a6 ≈e784ce5a6|构建或辅助|
|1363 e784ce5a6|.github/workflows/build.yml|M +2/−1||改 806db354a ≈806db354a|构建或辅助|
|1363 e784ce5a6|upstream.version|M +1/−1||改 940e776f9 ≈4ff7b16ad|构建或辅助|
|1371 806db354a|.github/workflows/build.yml|M +2/−1||改 bb7110bb8 ≈e784ce5a6|构建或辅助|
|1382 b26b29afc|.github/workflows/lx-release.yml|M +4/−3||改 36445a3d1|构建或辅助|
|1383 4e66531af|go.version|M +1/−1||同 a7f1320fa ≈a7f1320fa|构建或辅助|
|1384 affacd7c3|.github/workflows/lx-arch-map.yml|A +38/−0||改 06da52336|构建或辅助|
|1384 affacd7c3|.github/workflows/lx-ci.yml|M +2/−2||改 a14fccf20|构建或辅助|
|1392 06da52336|.github/workflows/lx-arch-map.yml|M +7/−1||改 f213996c5|构建或辅助|
|1394 f213996c5|.github/workflows/lx-arch-map.yml|M +4/−1||同 |构建或辅助|
|1400 5e867275e|cmd/internal/build_libbox/main.go|M +1/−1|init|离 955e71e5b|构建或辅助|
|1400 5e867275e|release/DEFAULT_BUILD_TAGS|M +1/−1||改 955e71e5b ≈bc74b2031|构建或辅助|
|1400 5e867275e|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 955e71e5b ≈bc74b2031|构建或辅助|
|1400 5e867275e|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 955e71e5b ≈bc74b2031|构建或辅助|
|1401 023ef0c2f|.github/workflows/test.yml|M +10/−1||改 4a4e37710 ≈bc74b2031|构建或辅助|
|1403 955e71e5b|cmd/internal/build_libbox/main.go|M +1/−1|init|离 383b046cb ≈cd8610640|构建或辅助|
|1403 955e71e5b|release/DEFAULT_BUILD_TAGS|M +1/−1||改 383b046cb|构建或辅助|
|1403 955e71e5b|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 383b046cb|构建或辅助|
|1403 955e71e5b|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 383b046cb|构建或辅助|
|1415 383b046cb|cmd/internal/build_libbox/main.go|M +1/−1|init|离 ae97ff2fd ≈ea1d4fbac|构建或辅助|
|1415 383b046cb|release/DEFAULT_BUILD_TAGS|M +1/−1||改 ae97ff2fd ≈f19d29f65|构建或辅助|
|1415 383b046cb|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 ae97ff2fd ≈f19d29f65|构建或辅助|
|1415 383b046cb|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 ae97ff2fd ≈f19d29f65|构建或辅助|
|1433 bb7110bb8|.github/workflows/build.yml|M +0/−1||改 9d7c66e23 ≈cb707b5fc|构建或辅助|
|1437 b353b5e44|release/config/sing-box-split-dns.xml|M +0/−5||同 e1c2816da ≈12b74e1fb|构建或辅助|
|1437 b353b5e44|release/config/sing-box.postinst|M +0/−2||同 e1c2816da ≈e1c2816da|构建或辅助|
|1437 b353b5e44|release/config/sing-box.rules|D +0/−8||离 4c612add7 ≈2e4933ac3|构建或辅助|
|1437 b353b5e44|release/config/sing-box.service|M +0/−3||同 e1c2816da ≈12b74e1fb|构建或辅助|
|1437 b353b5e44|release/config/sing-box.sysusers|D +0/−1||离 e1c2816da ≈12b74e1fb|构建或辅助|
|1437 b353b5e44|release/config/sing-box@.service|M +0/−3||同 e1c2816da ≈12b74e1fb|构建或辅助|
|1437 b353b5e44|release/local/sing-box.service|M +0/−2||同 e1c2816da ≈12b74e1fb|构建或辅助|
|1440 1364d2c8b|.github/workflows/stale.yml|D +0/−16||离 db32bd16a ≈0b4f6772e|构建或辅助|
|1458 9d7c66e23|.github/go_ios_cpu_features.patch|M +2/−2||离 043ced230 ≈8f44a59c5|构建或辅助|
|1458 9d7c66e23|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 043ced230 ≈8f44a59c5|构建或辅助|
|1458 9d7c66e23|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 043ced230 ≈8f44a59c5|构建或辅助|
|1458 9d7c66e23|.github/setup_go_for_macos1013.sh|M +8/−9||改 cc9de13b8 ≈1f19c7214|构建或辅助|
|1458 9d7c66e23|.github/setup_go_for_windows7.sh|M +16/−12||改 cc9de13b8 ≈1f19c7214|构建或辅助|
|1458 9d7c66e23|.github/workflows/build.yml|M +15/−23||改 cc9de13b8 ≈1f19c7214|构建或辅助|
|1458 9d7c66e23|.github/workflows/docker.yml|M +1/−1||改 cc9de13b8 ≈1f19c7214|构建或辅助|
|1458 9d7c66e23|.github/workflows/lint.yml|M +1/−1||同 043ced230 ≈8f44a59c5|构建或辅助|
|1458 9d7c66e23|.github/workflows/linux.yml|M +2/−2||离 cc9de13b8 ≈1f19c7214|构建或辅助|
|1489 ae97ff2fd|cmd/internal/build_libbox/main.go|M +1/−1|init|离 a14fccf20 ≈a236f2c5b|构建或辅助|
|1489 ae97ff2fd|release/DEFAULT_BUILD_TAGS|M +1/−1||改 a14fccf20 ≈a14fccf20|构建或辅助|
|1489 ae97ff2fd|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 a14fccf20 ≈a14fccf20|构建或辅助|
|1489 ae97ff2fd|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 a14fccf20 ≈a14fccf20|构建或辅助|
|1492 cc9de13b8|.github/setup_go_for_macos1013.sh|M +1/−1||同 a14fccf20 ≈5a4526d1b|构建或辅助|
|1492 cc9de13b8|.github/setup_go_for_windows7.sh|M +1/−1||同 a14fccf20 ≈5a4526d1b|构建或辅助|
|1492 cc9de13b8|.github/workflows/build.yml|M +15/−15||改 a14fccf20 ≈5a4526d1b|构建或辅助|
|1492 cc9de13b8|.github/workflows/docker.yml|M +1/−1||同 a14fccf20 ≈5a4526d1b|构建或辅助|
|1492 cc9de13b8|.github/workflows/linux.yml|M +2/−2||离 a14fccf20 ≈a86f231b4|构建或辅助|
|1497 4a4e37710|.github/workflows/test.yml|M +1/−1||改 a14fccf20|构建或辅助|
|1499 a14fccf20|.github/setup_go_for_macos1013.sh|M +1/−1||同 dd137b2c1 ≈5a4526d1b|构建或辅助|
|1499 a14fccf20|.github/setup_go_for_windows7.sh|M +1/−1||同 dd137b2c1 ≈5a4526d1b|构建或辅助|
|1499 a14fccf20|.github/workflows/build.yml|M +15/−15||改 c23e2ed67 ≈5a4526d1b|构建或辅助|
|1499 a14fccf20|.github/workflows/docker.yml|M +1/−1||同 dd137b2c1 ≈5a4526d1b|构建或辅助|
|1499 a14fccf20|.github/workflows/linux.yml|M +2/−2||离 dd137b2c1 ≈a86f231b4|构建或辅助|
|1499 a14fccf20|.github/workflows/lx-ci.yml|M +3/−2||改 83bcc62db|构建或辅助|
|1499 a14fccf20|.github/workflows/test.yml|M +9/−1||改 bc74b2031|构建或辅助|
|1499 a14fccf20|cmd/internal/build_libbox/main.go|M +4/−2|init|离 b21ad4407|构建或辅助|
|1499 a14fccf20|release/DEFAULT_BUILD_TAGS|M +1/−1||改 bc74b2031 ≈ae97ff2fd|构建或辅助|
|1499 a14fccf20|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 bc74b2031 ≈ae97ff2fd|构建或辅助|
|1499 a14fccf20|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 bc74b2031 ≈ae97ff2fd|构建或辅助|
|1508 83bcc62db|.github/workflows/lx-ci.yml|M +9/−0||改 db0a183fa|构建或辅助|
|1509 db0a183fa|.github/workflows/lx-ci.yml|M +11/−1||改 e1cc39ac1 ≈634bdfbdc|构建或辅助|
|1512 b21ad4407|cmd/internal/build_libbox/main.go|M +2/−2|init|离 bc74b2031 ≈092a1de5a|构建或辅助|
|1513 e1cc39ac1|.github/workflows/lx-ci.yml|M +7/−0||改 e2f8b1b2c ≈ceb8c6c04|构建或辅助|
|1524 e2f8b1b2c|.github/workflows/lx-ci.yml|M +7/−0||改 83233759d|构建或辅助|
|1529 83233759d|.github/workflows/lx-ci.yml|M +12/−2||改 a37749f03|构建或辅助|
|1547 bc74b2031|.github/workflows/test.yml|M +10/−1||改 a5d137cd5 ≈023ef0c2f|构建或辅助|
|1547 bc74b2031|cmd/internal/build_libbox/main.go|M +1/−1|init|离 092a1de5a|构建或辅助|
|1547 bc74b2031|release/DEFAULT_BUILD_TAGS|M +1/−1||改 ff7715f07 ≈5e867275e|构建或辅助|
|1547 bc74b2031|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 ff7715f07 ≈5e867275e|构建或辅助|
|1547 bc74b2031|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 ff7715f07 ≈5e867275e|构建或辅助|
|1549 a37749f03|.github/workflows/lx-ci.yml|M +1/−1||改 438d97e78|构建或辅助|
|1550 36445a3d1|.github/workflows/lx-release.yml|M +4/−3||改 a9ed5b201|构建或辅助|
|1551 a7f1320fa|go.version|M +1/−1||同  ≈4e66531af|构建或辅助|
|1561 438d97e78|.github/workflows/lx-ci.yml|M +8/−0||改 634bdfbdc|构建或辅助|
|1562 634bdfbdc|.github/workflows/lx-ci.yml|M +11/−1||改 ceb8c6c04 ≈db0a183fa|构建或辅助|
|1563 092a1de5a|cmd/internal/build_libbox/main.go|M +2/−2|init|离 7ba4758de ≈b21ad4407|构建或辅助|
|1564 ceb8c6c04|.github/workflows/lx-ci.yml|M +7/−0||改 00c214177 ≈e1cc39ac1|构建或辅助|
|1567 4c612add7|release/config/sing-box.rules|M +2/−1||离 3adaf962a ≈3adaf962a|构建或辅助|
|1569 ff7715f07|release/DEFAULT_BUILD_TAGS|M +1/−1||改 3adaf962a ≈3adaf962a|构建或辅助|
|1569 ff7715f07|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 3adaf962a ≈3adaf962a|构建或辅助|
|1569 ff7715f07|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 3adaf962a ≈3adaf962a|构建或辅助|
|1594 8e0803b53|.github/ISSUE_TEMPLATE/bug_report.yml|M +10/−80||改 3adaf962a ≈3adaf962a|构建或辅助|
|1594 8e0803b53|.github/ISSUE_TEMPLATE/bug_report_zh.yml|D +0/−90||改 3adaf962a ≈3adaf962a|构建或辅助|
|1595 3adaf962a|.github/ISSUE_TEMPLATE/bug_report.yml|M +10/−80||改 2eb37e183 ≈8e0803b53|构建或辅助|
|1595 3adaf962a|.github/ISSUE_TEMPLATE/bug_report_zh.yml|D +0/−90||改 2eb37e183 ≈8e0803b53|构建或辅助|
|1595 3adaf962a|release/DEFAULT_BUILD_TAGS|M +1/−1||改 7ba4758de ≈ff7715f07|构建或辅助|
|1595 3adaf962a|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 7ba4758de ≈ff7715f07|构建或辅助|
|1595 3adaf962a|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 7ba4758de ≈ff7715f07|构建或辅助|
|1595 3adaf962a|release/config/sing-box.rules|M +2/−1||离 e1c2816da ≈4c612add7|构建或辅助|
|1601 2eb37e183|.github/ISSUE_TEMPLATE/bug_report.yml|M +80/−10||同 |构建或辅助|
|1601 2eb37e183|.github/ISSUE_TEMPLATE/bug_report_zh.yml|A +90/−0||同 |构建或辅助|
|1627 00c214177|.github/workflows/lx-ci.yml|M +2/−1||改 be825e366 ≈be825e366|构建或辅助|
|1636 be825e366|.github/workflows/lx-ci.yml|M +2/−1||改 a9ed5b201 ≈00c214177|构建或辅助|
|1647 c23e2ed67|.github/workflows/build.yml|M +2/−2||改 dd137b2c1|构建或辅助|
|1648 dd137b2c1|.github/setup_go_for_macos1013.sh|M +1/−1||改 043ced230 ≈f5bd99fde|构建或辅助|
|1648 dd137b2c1|.github/setup_go_for_windows7.sh|M +1/−1||改 043ced230 ≈f5bd99fde|构建或辅助|
|1648 dd137b2c1|.github/workflows/build.yml|M +15/−15||改 b28881c98|构建或辅助|
|1648 dd137b2c1|.github/workflows/docker.yml|M +1/−1||改 043ced230 ≈f5bd99fde|构建或辅助|
|1648 dd137b2c1|.github/workflows/linux.yml|M +2/−2||离 043ced230 ≈f5bd99fde|构建或辅助|
|1651 a5d137cd5|.github/workflows/test.yml|M +0/−3||同 a9ed5b201 ≈f5bd99fde|构建或辅助|
|1653 b28881c98|.github/workflows/build.yml|M +0/−3||改 f12d21fb7|构建或辅助|
|1655 7ba4758de|cmd/internal/build_libbox/main.go|M +1/−1|init|离 10b0c6df0 ≈cd8610640|构建或辅助|
|1655 7ba4758de|release/DEFAULT_BUILD_TAGS|M +1/−1||改 10b0c6df0 ≈cd8610640|构建或辅助|
|1655 7ba4758de|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 10b0c6df0 ≈cd8610640|构建或辅助|
|1655 7ba4758de|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 10b0c6df0 ≈cd8610640|构建或辅助|
|1667 10b0c6df0|cmd/internal/build_libbox/main.go|M +1/−1|init|离 08eeb394d ≈ea1d4fbac|构建或辅助|
|1667 10b0c6df0|release/DEFAULT_BUILD_TAGS|M +1/−1||改 08eeb394d ≈ea1d4fbac|构建或辅助|
|1667 10b0c6df0|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 08eeb394d ≈ea1d4fbac|构建或辅助|
|1667 10b0c6df0|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 08eeb394d ≈ea1d4fbac|构建或辅助|
|1685 f12d21fb7|.github/workflows/build.yml|M +0/−1||改 043ced230 ≈cb707b5fc|构建或辅助|
|1689 e1c2816da|release/config/sing-box-split-dns.xml|M +0/−5||同 12b74e1fb ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|release/config/sing-box.postinst|M +0/−2||同 dd0a21081 ≈b353b5e44|构建或辅助|
|1689 e1c2816da|release/config/sing-box.rules|D +0/−9||离 12b74e1fb ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|release/config/sing-box.service|M +0/−3||同 12b74e1fb ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|release/config/sing-box.sysusers|D +0/−1||离 12b74e1fb ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|release/config/sing-box@.service|M +0/−3||同 12b74e1fb ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|release/local/sing-box.service|M +0/−2||同 12b74e1fb ≈12b74e1fb|构建或辅助|
|1691 db32bd16a|.github/workflows/stale.yml|D +0/−16||离 0b4f6772e ≈0b4f6772e|构建或辅助|
|1709 043ced230|.github/go_ios_cpu_features.patch|M +2/−2||离 8f44a59c5 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离 8f44a59c5 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/patch_go_for_windows_arm64.sh|D +0/−31||离 8f44a59c5 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/setup_go_for_macos1013.sh|M +8/−9||改 a86f231b4 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/setup_go_for_windows7.sh|M +16/−12||改 a86f231b4 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/workflows/build.yml|M +15/−23||改 a86f231b4 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/workflows/docker.yml|M +1/−1||改 a86f231b4 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/workflows/lint.yml|M +1/−1||同 8f44a59c5 ≈8f44a59c5|构建或辅助|
|1709 043ced230|.github/workflows/linux.yml|M +2/−2||离 a86f231b4|构建或辅助|
|1738 08eeb394d|cmd/internal/build_libbox/main.go|M +1/−1|init|离 f084c7b87 ≈a236f2c5b|构建或辅助|
|1738 08eeb394d|release/DEFAULT_BUILD_TAGS|M +1/−1||改 45cae7209 ≈a236f2c5b|构建或辅助|
|1738 08eeb394d|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 45cae7209 ≈a236f2c5b|构建或辅助|
|1738 08eeb394d|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 45cae7209 ≈a236f2c5b|构建或辅助|
|1740 a86f231b4|.github/setup_go_for_macos1013.sh|M +1/−1||同 f5bd99fde ≈5a4526d1b|构建或辅助|
|1740 a86f231b4|.github/setup_go_for_windows7.sh|M +1/−1||同 f5bd99fde ≈5a4526d1b|构建或辅助|
|1740 a86f231b4|.github/workflows/build.yml|M +15/−15||改 f084c7b87 ≈5a4526d1b|构建或辅助|
|1740 a86f231b4|.github/workflows/docker.yml|M +1/−1||同 f5bd99fde ≈5a4526d1b|构建或辅助|
|1740 a86f231b4|.github/workflows/linux.yml|M +2/−2||离 f5bd99fde ≈a14fccf20|构建或辅助|
|1747 f084c7b87|.github/workflows/build.yml|M +38/−57||改 1c91ee0f1 ≈ce1e4a5f7|构建或辅助|
|1747 f084c7b87|Makefile|M +9/−7||改 977ca22da ≈ce1e4a5f7|构建或辅助|
|1747 f084c7b87|cmd/internal/build_libbox/main.go|D +0/−248|init,main,filterTags,checkJavaVersion,getAndroidBindTarget…|离 a9ed5b201 ≈ce1e4a5f7|构建或辅助|
|1747 f084c7b87|cmd/internal/build_shared/sdk.go|M +0/−17|findNDK,FindMobile|同 a9ed5b201 ≈ce1e4a5f7|构建或辅助|
|1751 2edec954e|.github/CRONET_GO_VERSION|M +1/−1||改 4a0bcf0bb ≈21da15b5a|构建或辅助|
|1753 977ca22da|Makefile|M +1/−14||改 835a7d843 ≈f2784a440|构建或辅助|
|1762 835a7d843|Makefile|M +6/−2||改 1c91ee0f1 ≈02ddc1a49|构建或辅助|
|1766 1c91ee0f1|.github/update_clients.sh|M +2/−1||同 a9ed5b201 ≈8738ec7b7|构建或辅助|
|1766 1c91ee0f1|.github/workflows/build.yml|M +60/−69||改 f1128285e ≈8738ec7b7|构建或辅助|
|1766 1c91ee0f1|Makefile|M +3/−0||改 b2c2ab03d ≈8738ec7b7|构建或辅助|
|1783 45cae7209|release/DEFAULT_BUILD_TAGS|M +1/−1||改 a9ed5b201 ≈702e76541|构建或辅助|
|1783 45cae7209|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 a9ed5b201 ≈702e76541|构建或辅助|
|1783 45cae7209|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 a9ed5b201 ≈702e76541|构建或辅助|
|1785 b2c2ab03d|Makefile|M +0/−3||改 a9ed5b201 ≈71a36dc30|构建或辅助|
|1792 4a0bcf0bb|.github/CRONET_GO_VERSION|M +1/−1||同 a9ed5b201 ≈e2e2a245b|构建或辅助|
|1794 f1128285e|.github/workflows/build.yml|M +12/−1||改 a9ed5b201 ≈39e6796f0|构建或辅助|
|1797 a9ed5b201|.github/CRONET_GO_VERSION|M +1/−1||同 21da15b5a|构建或辅助|
|1797 a9ed5b201|.github/update_clients.sh|M +2/−1||同 8738ec7b7 ≈8738ec7b7|构建或辅助|
|1797 a9ed5b201|.github/workflows/build.yml|M +109/−129||改 f5bd99fde|构建或辅助|
|1797 a9ed5b201|.github/workflows/lx-build.yml|M +10/−14||改 126be538b|构建或辅助|
|1797 a9ed5b201|.github/workflows/lx-ci.yml|M +6/−9||改 cb803d007|构建或辅助|
|1797 a9ed5b201|.github/workflows/lx-release.yml|M +7/−9||改 469b4cbcf|构建或辅助|
|1797 a9ed5b201|.github/workflows/test.yml|M +0/−3||同 f5bd99fde|构建或辅助|
|1797 a9ed5b201|Makefile|M +15/−22||改 404d5d746|构建或辅助|
|1797 a9ed5b201|cmd/internal/build_libbox/main.go|D +0/−333|init,main,filterTags,checkJavaVersion,getAndroidBindTarget…|离 cd8610640|构建或辅助|
|1797 a9ed5b201|cmd/internal/build_shared/sdk.go|M +0/−17|findNDK,FindMobile|同 ce1e4a5f7 ≈ce1e4a5f7|构建或辅助|
|1797 a9ed5b201|release/DEFAULT_BUILD_TAGS|M +1/−1||改 cd8610640|构建或辅助|
|1797 a9ed5b201|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 cd8610640|构建或辅助|
|1797 a9ed5b201|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 cd8610640|构建或辅助|
|1817 cb803d007|.github/workflows/lx-ci.yml|M +1/−1||改 01a66594d|构建或辅助|
|1820 01a66594d|.github/workflows/lx-ci.yml|M +4/−1||改 58286100c|构建或辅助|
|1825 58286100c|.github/workflows/lx-ci.yml|M +5/−2||改 54991f3af|构建或辅助|
|1829 54991f3af|.github/workflows/lx-ci.yml|M +1/−1||改 c2b134d88|构建或辅助|
|1849 f5bd99fde|.github/setup_go_for_macos1013.sh|M +1/−1||改 8f44a59c5 ≈dd137b2c1|构建或辅助|
|1849 f5bd99fde|.github/setup_go_for_windows7.sh|M +1/−1||改 8f44a59c5 ≈dd137b2c1|构建或辅助|
|1849 f5bd99fde|.github/workflows/build.yml|M +17/−20||改 bbd1a6b05|构建或辅助|
|1849 f5bd99fde|.github/workflows/docker.yml|M +1/−1||改 8f44a59c5 ≈dd137b2c1|构建或辅助|
|1849 f5bd99fde|.github/workflows/linux.yml|M +2/−2||离 404d5d746 ≈dd137b2c1|构建或辅助|
|1849 f5bd99fde|.github/workflows/test.yml|M +0/−3||同  ≈a5d137cd5|构建或辅助|
|1850 940e776f9|upstream.version|M +1/−1||改 2d6273d73|构建或辅助|
|1889 c2b134d88|.github/workflows/lx-ci.yml|M +3/−1||改 cb6fed82e ≈cb6fed82e|构建或辅助|
|1909 cb6fed82e|.github/workflows/lx-ci.yml|M +3/−1||改 86b1724a2 ≈c2b134d88|构建或辅助|
|1920 86b1724a2|.github/workflows/lx-ci.yml|M +8/−0||改 f827d6d49 ≈f827d6d49|构建或辅助|
|1922 f827d6d49|.github/workflows/lx-ci.yml|M +8/−0||改 4ea181293 ≈86b1724a2|构建或辅助|
|1923 4ea181293|.github/workflows/lx-ci.yml|M +2/−2||改 575591292 ≈575591292|构建或辅助|
|1924 575591292|.github/workflows/lx-ci.yml|M +2/−2||改 ded911e7a ≈4ea181293|构建或辅助|
|1928 ded911e7a|.github/workflows/lx-ci.yml|M +2/−1||改 416fe277c ≈995b41f5f|构建或辅助|
|1931 416fe277c|.github/workflows/lx-ci.yml|M +2/−1||改 10ae259c9 ≈995b41f5f|构建或辅助|
|1936 10ae259c9|.github/workflows/lx-ci.yml|M +2/−1||改 26cce7f12 ≈995b41f5f|构建或辅助|
|1944 26cce7f12|.github/workflows/lx-ci.yml|M +2/−1||改 995b41f5f ≈995b41f5f|构建或辅助|
|1954 995b41f5f|.github/workflows/lx-ci.yml|M +2/−1||改 37f660e8f ≈26cce7f12|构建或辅助|
|1970 37f660e8f|.github/workflows/lx-ci.yml|M +2/−1||改 781448d2a|构建或辅助|
|1985 781448d2a|.github/workflows/lx-ci.yml|M +1/−1||改 58bd6ee50|构建或辅助|
|2054 469b4cbcf|.github/workflows/lx-release.yml|M +32/−0||改 58bd6ee50 ≈500e265ec|构建或辅助|
|2055 126be538b|.github/workflows/lx-build.yml|M +18/−5||改 866e853e2 ≈f6b5bb6d8|构建或辅助|
|2056 58bd6ee50|.github/workflows/lx-ci.yml|M +13/−5||改 319595f81 ≈75fd1f47d|构建或辅助|
|2056 58bd6ee50|.github/workflows/lx-release.yml|M +9/−4||改 a9144b47b ≈75fd1f47d|构建或辅助|
|2057 866e853e2|.github/workflows/lx-build.yml|M +1/−9||改 319595f81|构建或辅助|
|2058 a9144b47b|.github/workflows/lx-release.yml|M +8/−8||改 319595f81|构建或辅助|
|2059 319595f81|.github/workflows/lx-build.yml|M +4/−1||改 5eec18c23 ≈640c203c6|构建或辅助|
|2059 319595f81|.github/workflows/lx-ci.yml|M +1/−1||改 5eec18c23 ≈640c203c6|构建或辅助|
|2059 319595f81|.github/workflows/lx-release.yml|M +5/−2||改 5eec18c23 ≈640c203c6|构建或辅助|
|2060 5eec18c23|.github/workflows/lx-build.yml|M +16/−4||改 4dac66b04 ≈9b577bb4c|构建或辅助|
|2060 5eec18c23|.github/workflows/lx-ci.yml|M +28/−6||改 dfbb93409 ≈9b577bb4c|构建或辅助|
|2060 5eec18c23|.github/workflows/lx-musl-toolchain-mirror.yml|M +0/−1||改 4dac66b04 ≈9b577bb4c|构建或辅助|
|2060 5eec18c23|.github/workflows/lx-release.yml|M +16/−4||改 211561d86 ≈9b577bb4c|构建或辅助|
|2061 211561d86|.github/workflows/lx-release.yml|M +7/−10||改 b66371e01 ≈4cfe027e7|构建或辅助|
|2064 b66371e01|.github/workflows/lx-release.yml|M +8/−0||改 9e13451d7 ≈6e69162b4|构建或辅助|
|2065 dfbb93409|.github/workflows/lx-ci.yml|M +33/−27||改 e71c3e70b ≈6d9a510b8|构建或辅助|
|2066 9e13451d7|.github/workflows/lx-release.yml|M +1/−1||改 4dac66b04|构建或辅助|
|2072 e71c3e70b|.github/workflows/lx-ci.yml|M +36/−7||改 4dac66b04|构建或辅助|
|2073 4dac66b04|.github/workflows/lx-build.yml|M +6/−6||改 f6b5bb6d8 ≈9ab698d23|构建或辅助|
|2073 4dac66b04|.github/workflows/lx-ci.yml|M +6/−5||改 a8030e14a ≈9ab698d23|构建或辅助|
|2073 4dac66b04|.github/workflows/lx-musl-toolchain-mirror.yml|M +1/−1||同 9b577bb4c ≈9ab698d23|构建或辅助|
|2073 4dac66b04|.github/workflows/lx-release.yml|M +11/−11||改 500e265ec|构建或辅助|
|2075 a8030e14a|.github/workflows/lx-ci.yml|M +1/−7||改 7a4fcb444|构建或辅助|
|2210 7a4fcb444|.github/workflows/lx-ci.yml|M +3/−2||改 a880ad739|构建或辅助|
|2211 a880ad739|.github/workflows/lx-ci.yml|M +7/−1||改 a8b700937 ≈770fcc164|构建或辅助|
|2213 a8b700937|.github/workflows/lx-ci.yml|M +9/−1||改 272dff826 ≈4d3ca8c26|构建或辅助|
|2236 272dff826|.github/workflows/lx-ci.yml|M +1/−1||改 4ac54feec|构建或辅助|
|2264 4ac54feec|.github/workflows/lx-ci.yml|M +1/−1||改 2c6e1de24|构建或辅助|
|2341 bbd1a6b05|.github/workflows/build.yml|M +7/−0||改 985373a4f|构建或辅助|
|2341 bbd1a6b05|.github/workflows/update-packages.yml|A +43/−0||同 b7cc4b827 ≈2d6273d73|构建或辅助|
|2342 985373a4f|.github/workflows/build.yml|M +11/−3||改 cb707b5fc|构建或辅助|
|2343 dd0a21081|release/config/sing-box.postinst|M +3/−1||改 12b74e1fb ≈2d6273d73|构建或辅助|
|2347 404d5d746|.github/workflows/linux.yml|D +0/−246||离 b7cc4b827 ≈2d6273d73|构建或辅助|
|2347 404d5d746|Makefile|M +0/−3||改 ce1e4a5f7 ≈2d6273d73|构建或辅助|
|2348 cd8610640|cmd/internal/build_libbox/main.go|M +1/−1|init|离 ea1d4fbac ≈7ba4758de|构建或辅助|
|2348 cd8610640|release/DEFAULT_BUILD_TAGS|M +1/−1||改 ea1d4fbac ≈7ba4758de|构建或辅助|
|2348 cd8610640|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 ea1d4fbac ≈7ba4758de|构建或辅助|
|2348 cd8610640|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 ea1d4fbac ≈7ba4758de|构建或辅助|
|2360 ea1d4fbac|cmd/internal/build_libbox/main.go|M +1/−1|init|离 a236f2c5b ≈10b0c6df0|构建或辅助|
|2360 ea1d4fbac|release/DEFAULT_BUILD_TAGS|M +1/−1||改 a236f2c5b ≈10b0c6df0|构建或辅助|
|2360 ea1d4fbac|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 a236f2c5b ≈10b0c6df0|构建或辅助|
|2360 ea1d4fbac|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 a236f2c5b ≈10b0c6df0|构建或辅助|
|2378 cb707b5fc|.github/workflows/build.yml|M +0/−1||改 8f44a59c5 ≈f12d21fb7|构建或辅助|
|2382 12b74e1fb|release/config/sing-box-split-dns.xml|M +0/−5||同  ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|release/config/sing-box.postinst|M +0/−4||同 2d6273d73|构建或辅助|
|2382 12b74e1fb|release/config/sing-box.rules|D +0/−9||离  ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|release/config/sing-box.service|M +0/−3||同  ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|release/config/sing-box.sysusers|D +0/−1||离  ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|release/config/sing-box@.service|M +0/−3||同  ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|release/local/sing-box.service|M +0/−2||同  ≈e1c2816da|构建或辅助|
|2384 0b4f6772e|.github/workflows/stale.yml|D +0/−16||离  ≈db32bd16a|构建或辅助|
|2402 8f44a59c5|.github/go_ios_cpu_features.patch|M +2/−2||离 cee6cf1bf ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/go_windows_arm64_cpu_features.patch|D +0/−94||离  ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/patch_go_for_windows_arm64.sh|D +0/−31||离  ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/setup_go_for_macos1013.sh|M +8/−9||改 5a4526d1b ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/setup_go_for_windows7.sh|M +16/−12||改 5a4526d1b ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/workflows/build.yml|M +15/−23||改 5a4526d1b ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/workflows/docker.yml|M +1/−1||改 5a4526d1b ≈043ced230|构建或辅助|
|2402 8f44a59c5|.github/workflows/lint.yml|M +1/−1||同  ≈043ced230|构建或辅助|
|2429 a236f2c5b|cmd/internal/build_libbox/main.go|M +1/−1|init|离 ce1e4a5f7 ≈08eeb394d|构建或辅助|
|2429 a236f2c5b|release/DEFAULT_BUILD_TAGS|M +1/−1||改 702e76541 ≈08eeb394d|构建或辅助|
|2429 a236f2c5b|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 702e76541 ≈08eeb394d|构建或辅助|
|2429 a236f2c5b|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 702e76541 ≈08eeb394d|构建或辅助|
|2431 5a4526d1b|.github/setup_go_for_macos1013.sh|M +1/−1||同  ≈a86f231b4|构建或辅助|
|2431 5a4526d1b|.github/setup_go_for_windows7.sh|M +1/−1||同  ≈a86f231b4|构建或辅助|
|2431 5a4526d1b|.github/workflows/build.yml|M +15/−15||改 ce1e4a5f7 ≈a86f231b4|构建或辅助|
|2431 5a4526d1b|.github/workflows/docker.yml|M +1/−1||同  ≈a86f231b4|构建或辅助|
|2437 ce1e4a5f7|.github/workflows/build.yml|M +38/−57||改 8738ec7b7 ≈f084c7b87|构建或辅助|
|2437 ce1e4a5f7|Makefile|M +9/−7||改 f2784a440 ≈f084c7b87|构建或辅助|
|2437 ce1e4a5f7|cmd/internal/build_libbox/main.go|D +0/−248|init,main,filterTags,checkJavaVersion,getAndroidBindTarget…|离  ≈f084c7b87|构建或辅助|
|2437 ce1e4a5f7|cmd/internal/build_shared/sdk.go|M +0/−17|findNDK,FindMobile|同  ≈a9ed5b201|构建或辅助|
|2441 21da15b5a|.github/CRONET_GO_VERSION|M +1/−1||改 e2e2a245b ≈2edec954e|构建或辅助|
|2443 f2784a440|Makefile|M +1/−14||改 02ddc1a49 ≈977ca22da|构建或辅助|
|2452 02ddc1a49|Makefile|M +6/−2||改 8738ec7b7 ≈835a7d843|构建或辅助|
|2456 8738ec7b7|.github/update_clients.sh|M +2/−1||同  ≈a9ed5b201|构建或辅助|
|2456 8738ec7b7|.github/workflows/build.yml|M +60/−69||改 39e6796f0 ≈1c91ee0f1|构建或辅助|
|2456 8738ec7b7|Makefile|M +3/−0||改 71a36dc30 ≈1c91ee0f1|构建或辅助|
|2473 702e76541|release/DEFAULT_BUILD_TAGS|M +1/−1||改 744473e94 ≈45cae7209|构建或辅助|
|2473 702e76541|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||改 744473e94 ≈45cae7209|构建或辅助|
|2473 702e76541|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||改 744473e94 ≈45cae7209|构建或辅助|
|2475 71a36dc30|Makefile|M +0/−3||同 b7cc4b827 ≈b2c2ab03d|构建或辅助|
|2481 e2e2a245b|.github/CRONET_GO_VERSION|M +1/−1||同  ≈4a0bcf0bb|构建或辅助|
|2483 39e6796f0|.github/workflows/build.yml|M +12/−1||改 cee6cf1bf ≈f1128285e|构建或辅助|
|2515 cee6cf1bf|.github/go_ios_cpu_features.patch|D +0/−28||离 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2515 cee6cf1bf|.github/patch_go_for_ios.sh|D +0/−34||离 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2515 cee6cf1bf|.github/workflows/build.yml|M +0/−3||同 b7cc4b827|构建或辅助|
|2516 744473e94|release/DEFAULT_BUILD_TAGS|M +1/−1||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2516 744473e94|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2516 744473e94|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2517 b7cc4b827|.github/go_ios_cpu_features.patch|D +0/−28||离  ≈cee6cf1bf|构建或辅助|
|2517 b7cc4b827|.github/patch_go_for_ios.sh|D +0/−34||离  ≈cee6cf1bf|构建或辅助|
|2517 b7cc4b827|.github/workflows/build.yml|M +17/−5||同 2d6273d73|构建或辅助|
|2517 b7cc4b827|.github/workflows/linux.yml|D +0/−246||离 2d6273d73|构建或辅助|
|2517 b7cc4b827|.github/workflows/update-packages.yml|A +43/−0||同 2d6273d73 ≈2d6273d73|构建或辅助|
|2517 b7cc4b827|Makefile|M +0/−3||同 2d6273d73 ≈2d6273d73|构建或辅助|
|2517 b7cc4b827|release/DEFAULT_BUILD_TAGS|M +1/−1||同  ≈744473e94|构建或辅助|
|2517 b7cc4b827|release/DEFAULT_BUILD_TAGS_OTHERS|M +1/−1||同  ≈744473e94|构建或辅助|
|2517 b7cc4b827|release/DEFAULT_BUILD_TAGS_WINDOWS|M +1/−1||同  ≈744473e94|构建或辅助|
|2518 2c6e1de24|.github/workflows/lx-ci.yml|M +13/−20||改 2e5872beb|构建或辅助|
|2538 2e5872beb|.github/workflows/lx-ci.yml|M +7/−0||改 75fd1f47d|构建或辅助|
|2552 500e265ec|.github/workflows/lx-release.yml|M +32/−0||改 75fd1f47d ≈469b4cbcf|构建或辅助|
|2553 f6b5bb6d8|.github/workflows/lx-build.yml|M +18/−5||改 cff394ac1 ≈126be538b|构建或辅助|
|2554 75fd1f47d|.github/workflows/lx-ci.yml|M +13/−5||改 640c203c6 ≈58bd6ee50|构建或辅助|
|2554 75fd1f47d|.github/workflows/lx-release.yml|M +9/−4||改 cff394ac1 ≈58bd6ee50|构建或辅助|
|2555 cff394ac1|.github/workflows/lx-build.yml|M +5/−7||改 640c203c6|构建或辅助|
|2555 cff394ac1|.github/workflows/lx-release.yml|M +7/−2||改 4a17efc9e|构建或辅助|
|2556 4a17efc9e|.github/workflows/lx-release.yml|M +4/−4||改 640c203c6|构建或辅助|
|2557 640c203c6|.github/workflows/lx-build.yml|M +4/−1||改 9b577bb4c ≈319595f81|构建或辅助|
|2557 640c203c6|.github/workflows/lx-ci.yml|M +1/−1||改 9b577bb4c ≈319595f81|构建或辅助|
|2557 640c203c6|.github/workflows/lx-release.yml|M +5/−2||改 9b577bb4c ≈319595f81|构建或辅助|
|2558 9b577bb4c|.github/workflows/lx-build.yml|M +16/−4||改 9ab698d23 ≈5eec18c23|构建或辅助|
|2558 9b577bb4c|.github/workflows/lx-ci.yml|M +28/−6||改 6d9a510b8 ≈5eec18c23|构建或辅助|
|2558 9b577bb4c|.github/workflows/lx-musl-toolchain-mirror.yml|M +0/−1||改 9ab698d23 ≈5eec18c23|构建或辅助|
|2558 9b577bb4c|.github/workflows/lx-release.yml|M +16/−4||改 4cfe027e7 ≈5eec18c23|构建或辅助|
|2559 4cfe027e7|.github/workflows/lx-release.yml|M +7/−10||改 6e69162b4 ≈211561d86|构建或辅助|
|2562 6e69162b4|.github/workflows/lx-release.yml|M +8/−0||改 9ab698d23 ≈b66371e01|构建或辅助|
|2563 6d9a510b8|.github/workflows/lx-ci.yml|M +33/−27||改 6de55ca27 ≈dfbb93409|构建或辅助|
|2569 6de55ca27|.github/workflows/lx-ci.yml|M +44/−7||改 9ab698d23|构建或辅助|
|2570 9ab698d23|.github/workflows/lx-build.yml|M +6/−6||改 c1f4f7724 ≈4dac66b04|构建或辅助|
|2570 9ab698d23|.github/workflows/lx-ci.yml|M +6/−5||改 770fcc164 ≈4dac66b04|构建或辅助|
|2570 9ab698d23|.github/workflows/lx-musl-toolchain-mirror.yml|M +1/−1||同  ≈4dac66b04|构建或辅助|
|2570 9ab698d23|.github/workflows/lx-release.yml|M +12/−12||改 c1f4f7724|构建或辅助|
|2707 770fcc164|.github/workflows/lx-ci.yml|M +7/−1||改 4d3ca8c26 ≈a880ad739|构建或辅助|
|2709 4d3ca8c26|.github/workflows/lx-ci.yml|M +9/−1||改 d1b437204 ≈a8b700937|构建或辅助|
|2733 d1b437204|.github/workflows/lx-ci.yml|M +1/−1||改 378d4b2ac|构建或辅助|
|2753 8a645b8ba|.github/FUNDING.yml|M +2/−1||同 8251fcc84 ≈41e9c7cc0|构建或辅助|
|2754 2d6273d73|.github/workflows/build.yml|M +17/−2||改 |构建或辅助|
|2754 2d6273d73|.github/workflows/linux.yml|D +0/−246||离  ≈404d5d746|构建或辅助|
|2754 2d6273d73|.github/workflows/update-packages.yml|A +43/−0||同  ≈b7cc4b827|构建或辅助|
|2754 2d6273d73|Makefile|M +0/−3||改  ≈b7cc4b827|构建或辅助|
|2754 2d6273d73|release/config/sing-box.postinst|M +3/−1||改  ≈dd0a21081|构建或辅助|
|2754 2d6273d73|upstream.version|M +1/−1||改 |构建或辅助|
|2757 378d4b2ac|.github/workflows/lx-ci.yml|M +1/−1||改 4a8b9ba28|构建或辅助|
|2762 8251fcc84|.github/FUNDING.yml|M +2/−1||同 41e9c7cc0 ≈41e9c7cc0|构建或辅助|
|2766 4a8b9ba28|.github/workflows/lx-ci.yml|M +5/−4||改 41e9c7cc0 ≈41e9c7cc0|构建或辅助|
|2772 41e9c7cc0|.github/FUNDING.yml|M +2/−1||同  ≈8251fcc84|构建或辅助|
|2772 41e9c7cc0|.github/workflows/lx-ci.yml|M +5/−4||改 03da6baa4 ≈4a8b9ba28|构建或辅助|
|2777 c1f4f7724|.github/workflows/lx-build.yml|M +12/−0||同 2f20e1d79 ≈2f20e1d79|构建或辅助|
|2777 c1f4f7724|.github/workflows/lx-release.yml|M +13/−0||改 2f20e1d79 ≈2f20e1d79|构建或辅助|
|2781 2f20e1d79|.github/workflows/lx-build.yml|M +12/−0||同  ≈c1f4f7724|构建或辅助|
|2781 2f20e1d79|.github/workflows/lx-release.yml|M +13/−0||改 03da6baa4 ≈c1f4f7724|构建或辅助|
|2789 03da6baa4|.github/workflows/lx-ci.yml|M +2/−1||改 3fd4cce2a|构建或辅助|
|2789 03da6baa4|.github/workflows/lx-release.yml|M +1/−0||改 8a65ac003|构建或辅助|
|2792 3fd4cce2a|.github/workflows/lx-ci.yml|M +39/−0||同 |构建或辅助|
|2833 8a65ac003|.github/workflows/lx-release.yml|M +16/−0||同 |构建或辅助|
