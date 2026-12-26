# OTHER 文件事件 1

[提交目录](commits.md) · [主报告](../JiejieBox-LX-1.15全量修复与架构演进三方对照调查台账.md)

记录第一父差异。符号优先列变动函数或测试，其次列新增调用线索，至多五项。多父提交另查侧线合入点。仅保留任务文档主版本。

|序号/提交|LX 路径|动作/行数|符号/依赖|末态/后继/同补丁|JJB 对照|
|---|---|---|---|---|---|
|23 da47aa948|common/httpclient/apple_transport_darwin.m|M +9/−3||同 d83f565da ≈d1979042c|构建或辅助|
|38 cb631600b|.fpm_pacman|M +0/−2||改 d83f565da ≈12b74e1fb|构建或辅助|
|38 cb631600b|.fpm_systemd|M +0/−2||改 d83f565da ≈12b74e1fb|构建或辅助|
|46 d83f565da|.fpm_pacman|M +0/−2||改 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|.fpm_systemd|M +0/−2||改 626964e7b ≈12b74e1fb|构建或辅助|
|46 d83f565da|Makefile.lx|M +1/−1||改 66fd04e19|构建或辅助|
|46 d83f565da|common/httpclient/apple_transport_darwin.m|M +9/−3||同 b8026930e ≈d1979042c|构建或辅助|
|132 b8026930e|common/httpclient/apple_transport_darwin.m|M +9/−3||同 72815f8ab ≈d1979042c|构建或辅助|
|147 626964e7b|.fpm_pacman|M +0/−2||改 bc12d808a ≈12b74e1fb|构建或辅助|
|147 626964e7b|.fpm_systemd|M +0/−2||改 bc12d808a ≈12b74e1fb|构建或辅助|
|175 4cd72d95f|lx-test/sniffguard/.gitignore|A +2/−0||同 4802351f7 ≈4802351f7|构建或辅助|
|175 4cd72d95f|lx-test/sniffguard/gen.py|A +321/−0||改 96a880bfc|构建或辅助|
|190 96a880bfc|lx-test/sniffguard/gen.py|M +3/−1||同 4802351f7|构建或辅助|
|218 4802351f7|lx-test/sniffguard/.gitignore|A +2/−0||同  ≈4cd72d95f|构建或辅助|
|218 4802351f7|lx-test/sniffguard/gen.py|A +323/−0||同 |构建或辅助|
|240 72815f8ab|common/httpclient/apple_transport_darwin.m|M +9/−3||同 5935461bf ≈d1979042c|构建或辅助|
|255 bc12d808a|.fpm_pacman|M +0/−2||改 ee9a5c969 ≈12b74e1fb|构建或辅助|
|255 bc12d808a|.fpm_systemd|M +0/−2||改 ee9a5c969 ≈12b74e1fb|构建或辅助|
|328 5935461bf|common/httpclient/apple_transport_darwin.m|M +9/−3||同 b47e01092 ≈d1979042c|构建或辅助|
|343 ee9a5c969|.fpm_pacman|M +0/−2||改 e3647efd3 ≈12b74e1fb|构建或辅助|
|343 ee9a5c969|.fpm_systemd|M +0/−2||改 e3647efd3 ≈12b74e1fb|构建或辅助|
|384 6772650c1|scripts-lx/git/prepare-commit-msg|A +75/−0||同 6c1b8b3bc ≈6c1b8b3bc|构建或辅助|
|426 4f152445a|daemon/started_service.proto|M +17/−0||改 90c0ddd5f|构建或辅助|
|518 90c0ddd5f|daemon/started_service.proto|M +3/−3||改 e9000c491|构建或辅助|
|579 66fd04e19|Makefile.lx|M +6/−1||改 6c1b8b3bc|构建或辅助|
|587 e9000c491|daemon/started_service.proto|M +33/−0||改 fea58b6e3|构建或辅助|
|603 fea58b6e3|daemon/started_service.proto|M +6/−3||改 19b3bd497|构建或辅助|
|720 19b3bd497|daemon/started_service.proto|M +28/−38||改 afb5959ce ≈afb5959ce|构建或辅助|
|738 afb5959ce|daemon/started_service.proto|M +28/−38||改 6c1b8b3bc ≈19b3bd497|构建或辅助|
|742 6c1b8b3bc|Makefile.lx|M +6/−1||改 226baaa7b|构建或辅助|
|742 6c1b8b3bc|daemon/started_service.proto|M +81/−38||改 5fb636750|构建或辅助|
|742 6c1b8b3bc|scripts-lx/git/prepare-commit-msg|A +75/−0||同  ≈6772650c1|构建或辅助|
|764 b47e01092|common/httpclient/apple_transport_darwin.m|M +9/−3||同 ece76e0cb ≈d1979042c|构建或辅助|
|779 e3647efd3|.fpm_pacman|M +0/−2||改 2e4933ac3 ≈12b74e1fb|构建或辅助|
|779 e3647efd3|.fpm_systemd|M +0/−2||改 2e4933ac3 ≈12b74e1fb|构建或辅助|
|822 23ec94118|Dockerfile|M +1/−1||改 c2b9ebd5d ≈8f44a59c5|构建或辅助|
|828 c2b9ebd5d|Dockerfile|M +1/−1||改 463c44e7f ≈8f44a59c5|构建或辅助|
|854 5fb636750|daemon/started_service.proto|M +4/−0||改 479ebbce0|构建或辅助|
|860 479ebbce0|daemon/started_service.proto|M +14/−0||改 2bda63606|构建或辅助|
|865 2bda63606|daemon/started_service.proto|M +6/−1||改 008a4f10a|构建或辅助|
|877 008a4f10a|daemon/started_service.proto|M +11/−5||改 ca6e0c939|构建或辅助|
|888 463c44e7f|Dockerfile|M +1/−1||改 1070f8f50 ≈8f44a59c5|构建或辅助|
|893 1070f8f50|Dockerfile|M +1/−1||改 1f19c7214|构建或辅助|
|914 ca6e0c939|daemon/started_service.proto|M +12/−0||改 81ca3d63c|构建或辅助|
|968 81ca3d63c|daemon/started_service.proto|M +3/−0||改 f6b37d803|构建或辅助|
|1000 f6b37d803|daemon/started_service.proto|M +25/−0||改 77a6cc696|构建或辅助|
|1005 77a6cc696|daemon/started_service.proto|M +3/−2||改 c21545f43|构建或辅助|
|1021 c21545f43|daemon/started_service.proto|M +22/−3||改 3a05f6298|构建或辅助|
|1024 3a05f6298|daemon/started_service.proto|M +3/−3||改 af2b25dca|构建或辅助|
|1072 af2b25dca|daemon/started_service.proto|M +3/−2||改 82c4194a0|构建或辅助|
|1080 82c4194a0|daemon/started_service.proto|M +97/−7||改 7bb2a8068|构建或辅助|
|1100 ece76e0cb|common/httpclient/apple_transport_darwin.m|M +9/−3||同 74dfc6182 ≈d1979042c|构建或辅助|
|1114 2e4933ac3|.fpm_pacman|M +0/−2||改 b353b5e44 ≈12b74e1fb|构建或辅助|
|1114 2e4933ac3|.fpm_systemd|M +0/−2||改 b353b5e44 ≈12b74e1fb|构建或辅助|
|1135 1f19c7214|Dockerfile|M +1/−1||改 9d7c66e23 ≈8f44a59c5|构建或辅助|
|1155 7bb2a8068|daemon/started_service.proto|M +5/−0||改 9a65820a1 ≈4db4ea92d|构建或辅助|
|1160 9a65820a1|daemon/started_service.proto|M +5/−0||改 81e59290b ≈4db4ea92d|构建或辅助|
|1208 226baaa7b|Makefile.lx|M +4/−1||改 5a5aa3dc4 ≈5a5aa3dc4|构建或辅助|
|1209 5a5aa3dc4|Makefile.lx|M +4/−1||改 a14fccf20 ≈226baaa7b|构建或辅助|
|1271 5bf7cf53d|.gitignore|M +3/−0||同 24ca2e998 ≈24ca2e998|构建或辅助|
|1295 24ca2e998|.gitignore|M +3/−0||同  ≈5bf7cf53d|构建或辅助|
|1423 74dfc6182|common/httpclient/apple_transport_darwin.m|M +9/−3||同 9a8935de4 ≈d1979042c|构建或辅助|
|1437 b353b5e44|.fpm_pacman|M +0/−2||改 e1c2816da ≈12b74e1fb|构建或辅助|
|1437 b353b5e44|.fpm_systemd|M +0/−2||改 e1c2816da ≈12b74e1fb|构建或辅助|
|1458 9d7c66e23|Dockerfile|M +1/−1||改 043ced230 ≈8f44a59c5|构建或辅助|
|1478 81e59290b|daemon/started_service.proto|M +5/−0||改 ae97ff2fd ≈4db4ea92d|构建或辅助|
|1489 ae97ff2fd|daemon/started_service.proto|M +26/−0||改 a14fccf20 ≈a236f2c5b|构建或辅助|
|1499 a14fccf20|Makefile.lx|M +3/−1||改 a37749f03|构建或辅助|
|1499 a14fccf20|daemon/started_service.proto|M +26/−0||改 e6c0a9b72 ≈a236f2c5b|构建或辅助|
|1549 a37749f03|Makefile.lx|M +5/−1||改 a9ed5b201|构建或辅助|
|1675 9a8935de4|common/httpclient/apple_transport_darwin.m|M +9/−3||同 d1979042c ≈d1979042c|构建或辅助|
|1689 e1c2816da|.fpm_pacman|M +0/−2||改 985373a4f ≈12b74e1fb|构建或辅助|
|1689 e1c2816da|.fpm_systemd|M +0/−2||改 bbd1a6b05 ≈12b74e1fb|构建或辅助|
|1709 043ced230|Dockerfile|M +1/−1||改 8f44a59c5 ≈8f44a59c5|构建或辅助|
|1728 e6c0a9b72|daemon/started_service.proto|M +5/−0||改 08eeb394d ≈4db4ea92d|构建或辅助|
|1738 08eeb394d|daemon/started_service.proto|M +26/−0||改 983fa7b8c ≈a236f2c5b|构建或辅助|
|1754 983fa7b8c|daemon/started_service.proto|M +1/−0||改 c050da825 ≈3d7d70e76|构建或辅助|
|1762 835a7d843|experimental/libbox/internal/desktop/service.proto|A +106/−0||改 4a631e3a1 ≈02ddc1a49|构建或辅助|
|1765 4a631e3a1|experimental/libbox/internal/desktop/service.proto|M +14/−0||改 a9ed5b201 ≈14d9325d5|构建或辅助|
|1771 c050da825|daemon/started_service.proto|M +1/−0||改 6969d8e2d ≈9902f4bff|构建或辅助|
|1782 6969d8e2d|daemon/started_service.proto|M +120/−77||改 a9ed5b201 ≈35336d802|构建或辅助|
|1797 a9ed5b201|Makefile.lx|M +33/−6||改 211561d86|构建或辅助|
|1797 a9ed5b201|daemon/started_service.proto|M +122/−77||改 cb803d007|构建或辅助|
|1797 a9ed5b201|experimental/libbox/internal/desktop/service.proto|A +120/−0||改 02ddc1a49|构建或辅助|
|1817 cb803d007|daemon/started_service.proto|M +39/−0||改 365fea571|构建或辅助|
|1818 365fea571|daemon/started_service.proto|M +16/−37||改 58286100c|构建或辅助|
|1825 58286100c|daemon/started_service.proto|M +18/−0||改 3229038f6|构建或辅助|
|1888 3229038f6|daemon/started_service.proto|M +15/−1||改 c11d90ee2 ≈1c9549419|构建或辅助|
|1892 c11d90ee2|daemon/started_service.proto|M +1/−0||改 9613fa9ac ≈485d52ce9|构建或辅助|
|1894 9613fa9ac|daemon/started_service.proto|M +4/−11||改 1c9549419|构建或辅助|
|1908 1c9549419|daemon/started_service.proto|M +15/−1||改 485d52ce9 ≈3229038f6|构建或辅助|
|1912 485d52ce9|daemon/started_service.proto|M +1/−0||改 f6fa67011 ≈c11d90ee2|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/.gitignore|A +2/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/gen.lua|A +63/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/00-probe.sc|A +14/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/01-current-domain-shift.sc|A +22/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/02-current-dead-everywhere.sc|A +20/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/03-current-others-unchanged.sc|A +30/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/05-current-vless-close-without-byte.sc|A +16/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/39-site-one-host-moves.sc|A +20/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/40-site-host-dead-everywhere.sc|A +18/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/41-site-two-hosts-conflict.sc|A +40/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/42-site-own-shift-then-site-moves.sc|A +21/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/43-site-close-without-byte.sc|A +20/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/44a-site-pool-of-one.sc|A +12/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/44b-site-pool-of-two.sc|A +17/−0||同 aca846519 ≈aca846519|构建或辅助|
|1916 b6b4c0010|lx-test/urltest-sticky/scenarios/90-tick-probe.sc|A +11/−0||同 aca846519 ≈aca846519|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/.gitignore|A +2/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/gen.lua|A +63/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/00-probe.sc|A +14/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/01-current-domain-shift.sc|A +22/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/02-current-dead-everywhere.sc|A +20/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/03-current-others-unchanged.sc|A +30/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/05-current-vless-close-without-byte.sc|A +16/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/39-site-one-host-moves.sc|A +20/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/40-site-host-dead-everywhere.sc|A +18/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/41-site-two-hosts-conflict.sc|A +40/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/42-site-own-shift-then-site-moves.sc|A +21/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/43-site-close-without-byte.sc|A +20/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/44a-site-pool-of-one.sc|A +12/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/44b-site-pool-of-two.sc|A +17/−0||同  ≈b6b4c0010|构建或辅助|
|1917 aca846519|lx-test/urltest-sticky/scenarios/90-tick-probe.sc|A +11/−0||同  ≈b6b4c0010|构建或辅助|
|2061 211561d86|Makefile.lx|M +8/−2||改 5fa1bc1bf ≈4cfe027e7|构建或辅助|
|2067 5fa1bc1bf|Makefile.lx|M +3/−4||改 4cfe027e7|构建或辅助|
|2257 f6fa67011|daemon/started_service.proto|M +30/−1||改 ac7f29276|构建或辅助|
|2290 ac7f29276|daemon/started_service.proto|M +3/−0||改 4db4ea92d|构建或辅助|
|2341 bbd1a6b05|.fpm_systemd|M +5/−0||改 12b74e1fb ≈2d6273d73|构建或辅助|
|2342 985373a4f|.fpm_pacman|M +4/−0||改 12b74e1fb ≈2d6273d73|构建或辅助|
|2368 d1979042c|common/httpclient/apple_transport_darwin.m|M +9/−3||同  ≈9a8935de4|构建或辅助|
|2382 12b74e1fb|.fpm_pacman|M +0/−2||同 b7cc4b827 ≈e1c2816da|构建或辅助|
|2382 12b74e1fb|.fpm_systemd|M +0/−2||同 b7cc4b827 ≈e1c2816da|构建或辅助|
|2402 8f44a59c5|Dockerfile|M +1/−1||改 744473e94 ≈043ced230|构建或辅助|
|2419 4db4ea92d|daemon/started_service.proto|M +5/−0||改 a236f2c5b ≈e6c0a9b72|构建或辅助|
|2429 a236f2c5b|daemon/started_service.proto|M +26/−0||改 3d7d70e76 ≈08eeb394d|构建或辅助|
|2444 3d7d70e76|daemon/started_service.proto|M +1/−0||改 9902f4bff ≈983fa7b8c|构建或辅助|
|2452 02ddc1a49|experimental/libbox/internal/desktop/service.proto|A +106/−0||改 14d9325d5 ≈835a7d843|构建或辅助|
|2455 14d9325d5|experimental/libbox/internal/desktop/service.proto|M +14/−0||改 5529ea58e ≈4a631e3a1|构建或辅助|
|2461 9902f4bff|daemon/started_service.proto|M +1/−0||改 35336d802 ≈c050da825|构建或辅助|
|2472 35336d802|daemon/started_service.proto|M +120/−77||改 744473e94 ≈6969d8e2d|构建或辅助|
|2486 5529ea58e|experimental/boxdd/desktop_service.proto|M +2/−0||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2486 5529ea58e|experimental/libbox/internal/desktop/service.proto|M +1/−0||改 deb301cd7|构建或辅助|
|2489 deb301cd7|experimental/libbox/internal/desktop/service.proto|M +1/−0||同 b7cc4b827|构建或辅助|
|2516 744473e94|Dockerfile|M +1/−0||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2516 744473e94|Dockerfile.binary|M +1/−0||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2516 744473e94|LICENSE|M +770/−0||同 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2516 744473e94|daemon/started_service.proto|M +111/−0||改 b7cc4b827 ≈b7cc4b827|构建或辅助|
|2517 b7cc4b827|.fpm_pacman|M +4/−0||同 2d6273d73 ≈2d6273d73|构建或辅助|
|2517 b7cc4b827|.fpm_systemd|M +5/−0||同 2d6273d73 ≈2d6273d73|构建或辅助|
|2517 b7cc4b827|Dockerfile|M +1/−0||同  ≈744473e94|构建或辅助|
|2517 b7cc4b827|Dockerfile.binary|M +1/−0||同  ≈744473e94|构建或辅助|
|2517 b7cc4b827|LICENSE|M +770/−0||同  ≈744473e94|构建或辅助|
|2517 b7cc4b827|daemon/started_service.proto|M +111/−0||改 4c49b0ad0 ≈744473e94|构建或辅助|
|2517 b7cc4b827|experimental/boxdd/desktop_service.proto|M +2/−0||同  ≈5529ea58e|构建或辅助|
|2517 b7cc4b827|experimental/libbox/internal/desktop/service.proto|M +2/−0||同 |构建或辅助|
|2559 4cfe027e7|Makefile.lx|M +8/−2||改 09a1924b9 ≈211561d86|构建或辅助|
|2564 09a1924b9|Makefile.lx|M +2/−3||改 68dc25007|构建或辅助|
|2568 68dc25007|Makefile.lx|M +3/−2||改 3d9cbd124 ≈41e9c7cc0|构建或辅助|
|2754 2d6273d73|.fpm_pacman|M +4/−0||改  ≈b7cc4b827|构建或辅助|
|2754 2d6273d73|.fpm_systemd|M +5/−0||改  ≈b7cc4b827|构建或辅助|
|2763 3d9cbd124|Makefile.lx|M +3/−2||改 41e9c7cc0 ≈41e9c7cc0|构建或辅助|
|2772 41e9c7cc0|Makefile.lx|M +3/−2||改 25b50c871 ≈3d9cbd124|构建或辅助|
|2776 25b50c871|Makefile.lx|M +1/−1||改 c1f4f7724|构建或辅助|
|2777 c1f4f7724|Makefile.lx|M +16/−1||改 2f20e1d79|构建或辅助|
|2777 c1f4f7724|kotlin.version|A +1/−0||同 2f20e1d79 ≈2f20e1d79|构建或辅助|
|2781 2f20e1d79|Makefile.lx|M +17/−2||改 03da6baa4|构建或辅助|
|2781 2f20e1d79|kotlin.version|A +1/−0||同  ≈c1f4f7724|构建或辅助|
|2789 03da6baa4|Makefile.lx|M +6/−2||同 |构建或辅助|
|2818 4c49b0ad0|daemon/started_service.proto|M +56/−0||同 |构建或辅助|
