# B-gap-1202-quicgo-396

> 来源：本机原件 `C:\Deepseek\.codex-collab\JiejieBox-三项工作统筹-2026-12-05\audit\B-gap-1202-quicgo-396.tsv`
> 形态：原 `.tsv` 的表格内容，置于 `tsv` 代码块；仅增加本页标题与出处行，表格内容未改。
> 快照：2026-12-05～12-07 历史债务专项；不是当前树。

````tsv
sha	date	subject	files_changed	adjudicated_file_units	covered_by_63_file_units	disposition
65dfae751cb1479acf32bfdcb1d87af4bdf0a398	2026-11-30	Fix Transport packet codec capabilities, receive sizing, and raw packet I/O	11	client.go;connection.go;packet_codec.go;transport.go	YES	covered_by_file_adjudication
086ba0c42a41c694af784a4a4fb3780485d4a572	2026-11-26	http3: don't set Request.TLS for requests with the http :scheme	4	http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
4529d8683f9d31a8d1b61357e4d901695f769b7f	2026-11-24	Export ErrNoMoreStreams	1	http3/client.go	YES	covered_by_file_adjudication
b999835b8c57bb3932b03802e8a19d107d221722	2026-11-24	Add packet codec and interceptor to Transport	3	packet_codec.go;transport.go	YES	covered_by_file_adjudication
21fc514f23995266e8f5f80453029b4467cf0369	2026-11-14	Export SetDesiredBufferSizes	2	transport.go	YES	covered_by_file_adjudication
697a4977b6aeb2e6e48f8a2703264f273199d546	2026-11-09	Fix ACK-only packets consuming pacing budget	1		NO	unadjudicated_files
af60709640bc3f11e194e60ab7ded6c8add6eda6	2026-10-19	Fix application limited detection	4	connection.go;framer.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
e34ab763ca79bef3337cfac4812b88370440ea39	2026-10-04	feat: add trust_anchors extension to the Chrome ClientHello	1		NO	unadjudicated_files
87ebe25182a115badb3fc0be49502fc050996488	2026-10-18	Use Chrome's IPv6 packet size for ChromeParrot	2	chrome_parrot.go;transport.go	YES	covered_by_file_adjudication
4e82553dae1ca980108e243e6498e1785a7317cd	2026-10-20	Ignore EMSGSIZE on connected socket reads	6	internal/udp/conn_darwin.go;send_queue.go;transport.go	YES	covered_by_file_adjudication
7434af7f95946db92192e3ed8c55df12edeb53df	2026-09-29	Fix OOB conn batch reads	4		NO	unadjudicated_files
b5ddb033143e4f17d9f480f06fb95ff099607da6	2026-08-30	Fix application limited reporting to injected congestion controllers	3	connection.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
f57bfedbb0e03f6ad819df4428c6581c03a040cd	2026-08-28	Fix reporting to injected congestion controllers	4	congestion/interface.go;connection.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
1a1c638318cec856947dcb93397e84e1b16f930b	2026-08-23	add I/O activity callbacks for the file descriptor path	3	transport.go	YES	covered_by_file_adjudication
709adc09915d78d7b9b2237aa5d00dfd143741e0	2023-06-03	expose `createdConn` and `isSingleUse` for Transport	1	transport.go	YES	covered_by_file_adjudication
3efe3ece89683188c81b6d264379cd946f4883a6	2026-08-07	Enable msgx for connected sockets on iOS	8	transport.go	YES	covered_by_file_adjudication
2aeb35c9b858411052ce1f5c94f632d10cebdeec	2026-08-07	Tolerate ENOBUFS on the send path	4	send_queue.go	YES	covered_by_file_adjudication
6c8d8bafac993d867eee99e3ed2aed3a43755dbb	2026-08-06	fix: chrome parrot packet number length, Initial ACK and coalescing	5	connection.go;internal/ackhandler/sent_packet_handler.go;packet_packer.go	YES	covered_by_file_adjudication
c412274deea87021a68b836cf1b9298b903c33ee	2026-08-06	Batch darwin packet I/O with recvmsg_x and sendmsg_x	5	internal/udp/conn_darwin.go	YES	covered_by_file_adjudication
08b504f56588f59168abce0aee03679ff28606e9	2026-08-05	Probe socket capabilities through syscall.Conn and add DialConn/DialEarlyConn	10	client.go;transport.go	YES	covered_by_file_adjudication
8b02872089af249b63f7ae94e708cdd3370b5ad7	2026-08-04	Use zero-length connection IDs for ChromeParrot in dial helpers	1	client.go	YES	covered_by_file_adjudication
7b2e89abf01806dfd9315cc5fcf8014dce4c045d	2026-07-31	feat: chrome parrot	24	chrome_parrot.go;config.go;connection.go;go.mod;go.sum;internal/ackhandler/sent_packet_handler.go;internal/handshake/crypto_setup.go;internal/handshake/tls_conn_utls.go;internal/wire/transport_parameters.go;internal/wire/transport_parameters_chrome.go;packet_packer.go;transport.go	YES	covered_by_file_adjudication
aa1e9b2d4fa26c67e48add6f4b549c836ccbd250	2026-08-03	feat: expose Conn.InitialPacketSize for congestion controller seeding	1	connection.go	YES	covered_by_file_adjudication
b70dbc9b50ab02839b75d19eb4a5c8b00ea0695e	2026-04-25	feat: support omitted DATAGRAM TP with assumed peer size	3	config.go;connection.go	YES	covered_by_file_adjudication
e7a07d36bdab8b7f1125a41b143be60da719c038	2026-02-13	fix: Modify UDP GSO request logic for payload segmentation	1		NO	unadjudicated_files
bfae30b79e17c7835228da649d9bfa0b21c0c0be	2026-01-28	allow MTU discovery working on non-raw connections	1		NO	unadjudicated_files
b7f0416431259be57153d1aa715b8ffb1ac1a288	2026-11-26	Rename module	139	client.go;closed_conn.go;config.go;congestion/interface.go;conn_id_generator.go;conn_id_manager.go;connection.go;datagram_queue.go;frame_sorter.go;framer.go;go.mod;http3/client.go;http3/conn.go;http3/qlog.go;http3/qlog/event.go;http3/qlog/frame.go;http3/server.go;http3/server_conn.go;http3/stream.go;internal/ackhandler/ecn.go;internal/ackhandler/sent_packet_handler.go;internal/congestion/interface.go;internal/handshake/aead.go;internal/handshake/crypto_setup.go;internal/handshake/session_ticket.go;internal/handshake/token_generator.go;internal/wire/transport_parameters.go;packet_packer.go;path_manager_outgoing.go;qlog/event.go;send_conn.go;send_queue.go;server.go;transport.go	YES	covered_by_file_adjudication
7f3ec8a2c6b33e2b4906bb4621d39d9cc1b29f1c	2026-01-11	http3: add StreamDispatcher prefetch hook	1	http3/server.go	YES	covered_by_file_adjudication
573612a72517a771605ba2dc01c9eb9f04e88697	2025-12-18	Add CongestionControl.ExOnPacketsLost and OnPacketsLost	4	congestion/interface.go;connection.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
0cee1df78639669131025206976e2d752fd417a5	2025-12-18	Add AckedPacketInfo.SentTime	2	congestion/interface.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
437163dce01b161533a232dc1526c6bf504bba7d	2025-04-23	add DisablePathManager for hysteria2 port hopping, direct change remote address without connection migration logic	3	config.go;connection.go	YES	covered_by_file_adjudication
d1ec26dcc7e5e1a949f4f00378a772b4641dd1d5	2023-08-21	don't automatically set the tls.Config.ServerName if unset	1	transport.go	YES	covered_by_file_adjudication
b67da7dc6a35189e01b2fce9990dc960e83856a2	2024-05-21	expose Config to Connection	1	connection.go	YES	covered_by_file_adjudication
8fbc3ba02f9b0ce06757213d054784c1493f1b82	2024-03-08	expose SetRemoteAddr to Connection	2	connection.go;send_conn.go	YES	covered_by_file_adjudication
b9c118b91b70f8291a3d6525e3c54ab8b6d850ae	2023-03-22	release unused buffer when error	2	packet_packer.go	YES	covered_by_file_adjudication
bdba63351b432ae400deccd12fcbdecc6a01bd24	2024-01-20	handle quic-go's DatagramTooLargeError in sendQueue too	1	send_queue.go	YES	covered_by_file_adjudication
4c393bb5f2f3ca6c3fef89367672c0191567abec	2023-03-16	add DatagramFrameMaxPeekTimes to avoid big packet hang whole connection	1	packet_packer.go	YES	covered_by_file_adjudication
e656ab9194e5023b1c1a131950512c3097847d5b	2023-03-16	expose MaxDatagramFrameSize config	3	config.go;connection.go	YES	covered_by_file_adjudication
adc91626dd94c06065f7d459a58d287e25d1a8aa	2024-01-20	change DatagramTooLargeError message	1		NO	unadjudicated_files
453c1059da8b821147cac367f99d4eb5a53910d5	2024-06-10	feat: custom congestion control interface	5	congestion/interface.go;connection.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
f5447e7b74c144366afda37acb9323a6111c1c3d	2025-10-04	export monotime	1		NO	unadjudicated_files
5b6d2328ce5f4587697bffe6b734bd978421e200	2023-09-21	fix: isGSOError	1		NO	unadjudicated_files
f706a3e7cdbaae5d727bbd3844b877f57a877685	2024-06-10	feat: tuned default parameters	7	frame_sorter.go;internal/protocol/params.go;internal/udp/conn_darwin.go	YES	covered_by_file_adjudication
ecc313235cb379202d56ebe17f8795263b13c38f	2023-08-01	feat: disable buffer warning	1		NO	unadjudicated_files
5b1432691a5fd713102e41359803b83f14e4e0a9	2024-06-10	feat: disable set DF errors	2		NO	unadjudicated_files
d1e492b3913aa6af19e8e82d5a33d0773229ab85	2026-11-26	Remove unused	324	conn_id_generator_test.go;go.mod;go.sum;http3/qlog.go;http3/stream.go	YES	covered_by_file_adjudication
9afbefaa52b47c5d055cc724f543579d2e3f6f12	2024-01-20	Add scripts	3	remove-unused.sh;rename-module.sh	YES	covered_by_file_adjudication
634e5c64c939cab43849b34156b784ce3c8eeafe	2025-09-16	Update .gitignore	1		NO	unadjudicated_files
d08d86670a1b480bb81a216fb59f6a2b23e8d444	2026-11-23	send DATA_BLOCKED when the peer's connection limit is 0 (#6358)	4	framer.go	YES	covered_by_file_adjudication
3232c18cd85b21291dfe23c531f7a8c29adb14b6	2026-11-23	don't schedule streams that are blocked on flow control (#6357)	10	connection.go;framer.go	YES	covered_by_file_adjudication
bbaf7610042d9c532cbcb58ac1c740e4131e8e35	2026-11-22	send STREAM_DATA_BLOCKED when the peer's stream limit is 0 (#6301)	3		NO	unadjudicated_files
cb08e8f26d1042a2f1b933f5e0d120c1c18bbfdf	2026-11-23	ci: bump cross-platform-actions/action from 1.7.0 to 1.8.0 (#6355)	1		NO	unadjudicated_files
0498b7cb8cd3f1e91d4f7c69a6e6de8cfde46e3b	2026-11-22	ci: report the required ClusterFuzzLite check on Dependabot PRs (#6356)	1		NO	unadjudicated_files
098776f6acce57190f41178fa488ea3c14110595	2026-11-22	http3: abort requests without datagram semantics on HTTP Datagrams (#6322)	8	http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
18d0e710246665bc05979d09f1e3fa7b45112567	2026-11-22	http3: don't interrupt unread response bodies in CloseIdleConnections (#6353)	6	http3/client.go;http3/conn.go	YES	covered_by_file_adjudication
8e67d639adbf8eabcee0b64766272ea08f27a5b8	2026-11-21	http3: reset streams closed in the middle of a DATA frame (#6318)	2	http3/stream.go	YES	covered_by_file_adjudication
3797431c494bff14ba2ebccf03adfa683f50e8ab	2026-11-21	http3: read the request header in the Stream (#6351)	2	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
8dc86adddf3405b78578d579cc08331f081bd294	2026-11-21	http3: read the response header in the Stream (#6350)	2	http3/stream.go	YES	covered_by_file_adjudication
4fb809e2939d88669800eebe99d632645bfeb402	2026-11-21	http3: treat HEADERS frames on CONNECT streams as H3_FRAME_UNEXPECTED (#6321)	4	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
20537ac8687c1ed26a08733c9ec26580dff479d8	2026-11-21	http3: decode trailers in the Stream instead of using a callback (#6343)	11	http3/client.go;http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
3befef3e5047be76f8afe7c98ce15c6746493e12	2026-11-21	http3: move the QPACK decoder and field section limit to the rawConn (#6349)	10	http3/client.go;http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
3f4b7aafece3a9ab302b39ace4e151c515a4014d	2026-11-21	http3: collect decoded header fields only when qlog is enabled (#6348)	3	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
18192ed56bd400ec5ae49fa76dcc5c4a4a90381d	2026-11-21	http3: don't send trailers on CONNECT streams (#6320)	4		NO	unadjudicated_files
81d1aff7094f19c6c8f2a1e155ecb9a061e98b9f	2026-11-21	utils: fix flaky TestRandomNumbers (#6347)	1		NO	unadjudicated_files
75a14060a642933891adbf1100b056a3392da7e7	2026-11-21	http3: don't send the response header from HTTPStream (#6245)	8	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
b46b6107db2cbc070c55c9cccb969f0ee555b6d2	2026-11-21	fix flaky TestHandshakePacketBuffering (#6346)	1		NO	unadjudicated_files
3f8632b6db5c653fbeba5a9e172d299b905c3b3a	2026-11-21	handshake: derive the 1-RTT integrity limit from the cipher suite (#6341)	3		NO	unadjudicated_files
5d415583b4b1ed2a74c60a5291a334c1f335420e	2026-11-21	handshake: apply the AEAD integrity limit across all keys (#6340)	4	internal/handshake/aead.go	YES	covered_by_file_adjudication
2131d06edd9072dab917828baaac1a081b1277e8	2026-11-21	ci: run all handshake package tests in FIPS mode (#6339)	4		NO	unadjudicated_files
5a86f92118706b3cf1192d93132c4a43480fac33	2026-11-21	http3: close the connection when a stream ends inside a frame (#6336)	4		NO	unadjudicated_files
ea3b271aee9338267fc1d2c9164f3ad5e7dee506	2026-11-21	http3: read all frame payloads through the frame parser (#6335)	10	http3/client.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
d15873318d02055fd782a1f7ffbb66648aa71f3f	2026-11-21	http3: document why the client doesn't accept bidirectional streams (#6314)	1		NO	unadjudicated_files
b98bc228852947fc5e1862d7c5a961434210df32	2026-11-21	use synctest for the handshake tests, remove the QUIC proxy (#6334)	3		NO	unadjudicated_files
5626d56be4078ce35d271fdaef20fc026256a8e4	2026-11-20	http3: don't modify the caller's quic.Config in the Transport (#6333)	2		NO	unadjudicated_files
b0f4a05189a98e576a92f2f82ad1e38ec66c00fd	2026-11-20	reject empty datagrams if the peer's max_datagram_frame_size is 1 (#6316)	2	connection.go	YES	covered_by_file_adjudication
836389000b4e79cd5955f86c3464d80d9e089cf2	2026-11-20	drop DATAGRAM frames exceeding the peer's max_datagram_frame_size (#6278)	5	connection.go;packet_packer.go	YES	covered_by_file_adjudication
c005a897d224854fa12aa678fa834c44ecafccaf	2026-11-20	don't apply a reliable boundary to 0-RTT streams that were already reset (#6331)	2		NO	unadjudicated_files
3a605aeff8850ab36b61a559862b130e9342ce80	2026-11-20	http3: make SendRequestHeader wait for SETTINGS for Extended CONNECT (#6315)	4	http3/client.go;http3/conn.go;http3/stream.go	YES	covered_by_file_adjudication
fb5af35c80480c6b7b537c430d40a3c854645291	2026-11-20	avoid allocations when generating stateless reset tokens (#6328)	2		NO	unadjudicated_files
df125bcd67ca1b40c8228b4d2876ebda5fb707d8	2026-11-20	handshake: document why we don't wait 3 PTOs between key updates (#6309)	1		NO	unadjudicated_files
2142b2c997f3c65d591ff2496362f48717fbcd6d	2026-11-20	http3: reset the stream with H3_MESSAGE_ERROR on malformed trailers (#6312)	4	http3/client.go;http3/server_conn.go	YES	covered_by_file_adjudication
9c0ad7ddc4361a795afd5f4b3777544001293919	2026-11-20	http3: don't send a Content-Length in 2xx responses to CONNECT (#6325)	4	http3/server_conn.go	YES	covered_by_file_adjudication
c777cbb23b2a35b8e5a7104cb39632e82c63f48c	2026-11-20	include max_ack_delay in the closing and draining period (#6305)	2	connection.go	YES	covered_by_file_adjudication
8157f30c288e78d21328ca4cda24cda9c73b3c53	2026-11-20	wire: document why some transport parameters aren't saved for 0-RTT (#6306)	1	internal/wire/transport_parameters.go	YES	covered_by_file_adjudication
e506eb9c49e4e2802c5678259b982a8afa0917c5	2026-11-20	http3: document why the server doesn't validate GOAWAY push IDs (#6313)	1	http3/server_conn.go	YES	covered_by_file_adjudication
48250ad655408a61bb43dd0686cf5672e8f8453f	2026-11-20	ackhandler: reject packets from discarded ACK ranges (#6308)	2		NO	unadjudicated_files
90eebbaf0d0952f1567b9cc415b7f0f4cbe2b767	2026-11-19	refuse Conn.AddPath during the 0-RTT handshake (#6281)	2	connection.go	YES	covered_by_file_adjudication
4cfc2ea94ee053d181091466a1b5a93d8e1fe060	2026-11-19	keep the Final Size when STOP_SENDING follows a RESET_STREAM_AT (#6262)	2		NO	unadjudicated_files
70daf2e506f5e837fcd96dea40a783f628343eef	2026-11-19	only send RESET_STREAM_AT once the reliable data has flow control credit (#6263)	3		NO	unadjudicated_files
52f11da021c99cebed72efdffabe56baf1a098b3	2026-11-19	decode 0-RTT and 1-RTT packet numbers in one packet number space (#6299)	9	internal/handshake/aead.go	YES	covered_by_file_adjudication
d430c39f0c922a5a311d58fba0744b5cd259381e	2026-11-19	handshake: use a quicvarint-based encoding for tokens (#6295)	2	internal/handshake/token_generator.go	YES	covered_by_file_adjudication
a9ebf9c296c05b9b926e88f0d64b1bf2c4fde0dc	2026-11-19	always check for reduced server limits when 0-RTT is accepted (#6291)	4	connection.go;internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
56348c1459a57e94e727b662a103c7baa4e7ddd2	2026-11-19	fix data race on the peer's transport parameters during 0-RTT (#6297)	2	connection.go	YES	covered_by_file_adjudication
ca30d479f4a8b59d2446e5c306e8f7c45d8805ee	2026-11-19	discard Handshake packets with a different source connection ID (#6288)	2	connection.go	YES	covered_by_file_adjudication
69780821806477bfc73e5a323e762b0f40b34b87	2026-11-19	githooks: fix go.mod tidy check in git worktrees (#6298)	1		NO	unadjudicated_files
15c43f9c2d51520f779c17159374e91e87e37bdf	2026-11-19	send Version Negotiation for destination connection IDs over 20 bytes (#6294)	3	transport.go	YES	covered_by_file_adjudication
0132cc288cf27f138b22b7d29b385b7fb603ab44	2026-11-19	reject preferred_address from servers using zero-length connection IDs (#6286)	2	connection.go	YES	covered_by_file_adjudication
034af22724e726760d52ce93689321a31f41aac7	2026-11-19	reject 0-RTT for session tickets from a different QUIC version (#6292)	4	internal/handshake/crypto_setup.go;internal/handshake/session_ticket.go	YES	covered_by_file_adjudication
867529a0f2b5a6dac5472237ca4b1f32094d49d4	2026-11-19	reject tokens from a different QUIC version (#6283)	5	connection.go;internal/handshake/token_generator.go;server.go	YES	covered_by_file_adjudication
a4a56ff7835b79bae809b7e75e03ff1a68876bcd	2026-11-19	drop Initial packets in small datagrams on existing connections (#6287)	2	connection.go	YES	covered_by_file_adjudication
d87f153cf728621b9f9fa3011ea4985182fd0263	2026-11-19	issue a new connection ID when the peer retires the initial one (#6280)	2	conn_id_generator.go;conn_id_generator_test.go	YES	covered_by_file_adjudication
813be42417129490b9792660bc0612db4df5398b	2026-11-19	don't send NEW_CONNECTION_ID frames in 0-RTT packets (#6279)	2	connection.go	YES	covered_by_file_adjudication
1b3f89279d2d6b341324446482c9fae61af18d82	2026-11-19	drop Initial packets with a non-zero Token Length on the client (#6285)	2	connection.go	YES	covered_by_file_adjudication
a02d45147721620b89342334e20febf4d9f4a013	2026-11-19	don't set the FIN bit on STREAM frames sent after RESET_STREAM_AT (#6261)	2		NO	unadjudicated_files
a55c66deb838bb3bb14c3346e09ffa105132d3ec	2026-11-19	ackhandler: only use ECN after the handshake is confirmed (#6276)	3	internal/ackhandler/ecn.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
785de96f85a7594b50d4d469d5c2bce9b8b9996c	2026-11-19	ackhandler: report lost ACK-only packets to the ECN tracker (#6275)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
2f12c6454b2b0a84a370bcc466a5a3a7a66e1f21	2026-11-18	send a new address validation token after a client migrates (#6272)	2	connection.go	YES	covered_by_file_adjudication
494ed4dc8a9f2cd23daec01e98a96bfa26ba703b	2026-11-18	don't treat datagrams shorter than 21 bytes as stateless resets (#6273)	2	transport.go	YES	covered_by_file_adjudication
fc303d20ded14c62b600d6a292c7aa2bf770acab	2026-11-18	http3: don't send connection-specific header fields (#6264)	6		NO	unadjudicated_files
85c847d4d4e221727e4ffecfc5064dd5e3c1999e	2026-11-18	handshake: only use old keys for packets below every new-key packet (#6267)	2		NO	unadjudicated_files
5ee231316ef6a4799ec42569e7e4777781115156	2026-11-18	limit out-of-order CRYPTO data instead of the crypto stream offset (#6265)	4	frame_sorter.go;internal/protocol/params.go	YES	covered_by_file_adjudication
d1b4746607d054c7f57e31d3ca8e0d2359387717	2026-11-18	handshake: close with TRANSPORT_PARAMETER_ERROR on invalid parameters (#6266)	2	internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
bf790727c694a0df9032de68bbca1f1ee2f9c0b7	2026-11-18	handshake: keep 0-RTT keys for 3 PTOs after the first 1-RTT packet (#6260)	2	internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
e1304c33f13e31fc203b7ffd73e01e91878949be	2026-11-18	wire: document how frames of unnegotiated extensions are handled (#6259)	1		NO	unadjudicated_files
be186a578ac993cc7b2280a71421918f5a72a7f1	2026-11-18	wire: reject frame types that aren't minimally encoded (#6258)	2		NO	unadjudicated_files
f32b269bac789610e4524543f0261a030ae1d1ad	2026-11-18	wire: use PROTOCOL_VIOLATION for frames at the wrong encryption level (#6254)	2		NO	unadjudicated_files
dcc7295ec182c3268ac64914b13ca6913db67c3f	2026-11-18	wire: reject HANDSHAKE_DONE frames in 0-RTT packets (#6255)	2		NO	unadjudicated_files
23800fa545e4f28d6f6ecff64d5ab863ecf99abc	2026-11-18	wire: allow transport CONNECTION_CLOSE frames in 0-RTT packets (#6253)	2		NO	unadjudicated_files
12625b6bba51acce92e0809a91f0d7cd94fa2ede	2026-11-17	http3: announce each port only once in the Alt-Svc header (#6252)	2	http3/server.go	YES	covered_by_file_adjudication
ebcbd4bf2bfb0f3814d9969f95fe040ba0a8ff6a	2026-11-16	add an integration test for congestion control with and without ECN (#6248)	1		NO	unadjudicated_files
96ef91d02e36037f447eaa872019ab133f7810c9	2026-11-16	simnet: add a bandwidth limit with a CoDel queue (#6247)	5		NO	unadjudicated_files
bbb09b6c7d362fc6a9aa4d91cdc51013314c2c13	2026-11-16	ci: replace the ECN-disabled integration test run with a unit test (#6246)	2		NO	unadjudicated_files
32e814febbd75e23575ad03faab0d2d7123ea52e	2026-11-16	wire: fix CONNECTION_CLOSE reason phrase length check on 32-bit (#6244)	2		NO	unadjudicated_files
f714fdc884e972885bd9d73894cc8c49ce35da18	2026-11-16	ci: add ClusterFuzzLite coverage job to skip unaffected PR fuzzers (#6243)	1		NO	unadjudicated_files
e33363a89393c696a41048f8a44e5545da931d77	2026-11-16	ci: post the Codecov status once all coverage is uploaded (#6241)	2		NO	unadjudicated_files
ce7f758bd7ab65b7061bec336a3880a9735dbb7f	2026-11-16	ci: add aggregate checks with stable names for branch protection (#6240)	5		NO	unadjudicated_files
b399c116dfc81970a2415c7a6445dc9fc0c6728b	2026-11-16	http3: ignore 101 (Switching Protocols) responses (#6237)	3	http3/client.go	YES	covered_by_file_adjudication
038a01b2d58d30bdc3c459dbbd465243e6531ec9	2026-11-16	http3: document why we skip CANCEL_PUSH, PUSH_PROMISE and MAX_PUSH_ID (#6239)	1		NO	unadjudicated_files
903612ec48074fd97c2bc343ac4eb342c4df0e21	2026-11-16	http3: ignore Content-Length in successful CONNECT responses (#6238)	2	http3/stream.go	YES	covered_by_file_adjudication
9a70ef89c2756f7de150d5416c9a1da7150da148	2026-11-16	http3: reject responses with an invalid :status (#6236)	2		NO	unadjudicated_files
dd6ac8fee297c15aa2d70057e130653cd45132bd	2026-11-16	http3: reject requests with a malformed :authority (#6231)	2		NO	unadjudicated_files
7ed54fdfd0a94cb72cad54c9680663d63e1ae2cb	2026-11-15	http3: close the connection on DATA or HEADERS frames after trailers (#6232)	2	http3/stream.go	YES	covered_by_file_adjudication
290a67d332ca1741bee6253dd05c11f500595863	2026-11-15	http3: reject requests without an http or https :scheme (#6228)	2		NO	unadjudicated_files
05836b4f0b28ecce2bb44392a64e37fd900b6076	2026-11-15	destroy quic.Listen connections when the net.PacketConn is closed (#6227)	2	transport.go	YES	covered_by_file_adjudication
b638c8b53731c23d9a5471ba9829fc84e93ed2ec	2026-11-15	remove outdated Listen doc about closing established connections (#6226)	1	server.go	YES	covered_by_file_adjudication
5a6c94ec6cec49d927eef5881e322f7572cc0b0d	2026-11-15	fix stall when the send queue frees up before the run loop checks (#6223)	2	connection.go	YES	covered_by_file_adjudication
eab9cbb019a08acb21770f4cdb541113d3ad2ea6	2026-11-15	add configuration for Anthropic's OSS Scanner (#6222)	4		NO	unadjudicated_files
e18ca1d898e9cfc17e4eddbf532a220c2d6cd346	2026-11-15	move the ListenAddr socket close check to the address helpers test (#6221)	1		NO	unadjudicated_files
45ee45062a17abb0fb8a94d26e2f884dfeef7065	2026-11-15	ackhandler: revalidate ECN after path migration (#6219)	5	internal/ackhandler/ecn.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
ae2ac386c87dc555f2f5f8803f3254406a828c99	2026-11-15	stop single-use transports when the last connection is destroyed (#6218)	2	transport.go	YES	covered_by_file_adjudication
6dd1dae4a91259e568d5e9ae29c0ace33d640c80	2026-11-15	use synctest for the connection migration integration test (#6216)	1		NO	unadjudicated_files
d79d6e4c9060ad586e73e301a33e467f1575b82e	2026-11-15	use synctest for the early data integration test (#6215)	1		NO	unadjudicated_files
1d3df0769c91901a738b9d19aa6e520d77e1771a	2026-11-15	ci: limit push triggers to master and release branches (#6214)	5		NO	unadjudicated_files
59b8e04b4c7e8e315bcbf4dfb46431cf866a1a7a	2026-11-15	use synctest for the version negotiation integration tests (#6213)	3		NO	unadjudicated_files
6433a6b6d746a5da79f78a1192069939fd78f53f	2026-11-15	ci: disable setup-go's built-in cache (#6210)	7		NO	unadjudicated_files
6844301a563cfc3a5c3057abb14bfd523a088ae2	2026-11-15	ci: use a daily Go build cache for golangci-lint (#6209)	1		NO	unadjudicated_files
35e0af55765b04fadf820b0ed4bd64af0510ea95	2026-11-15	use synctest for the server close and accept queue tests (#6208)	1		NO	unadjudicated_files
2f22322bb81564fab26beefa274a6d418c8abcda	2026-11-15	qlogwriter: test that the qlog file type can be sniffed (#6207)	1		NO	unadjudicated_files
7dfdd075de139b1414fe67fd484b3e11398c4bf0	2026-11-14	ackhandler: disable ECN after path migration (#6206)	5	internal/ackhandler/ecn.go;internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
9a267db0deaaec5eec01e907dbe9bebc7155a1b1	2026-11-14	ackhandler: count the last ECN testing packet as ECT(0) (#6203)	2	internal/ackhandler/ecn.go	YES	covered_by_file_adjudication
b273c05b8ac448b5cf2d697a679044e6165e7def	2026-11-14	qlogwriter: replace code_version with the implementation field (#6200)	2		NO	unadjudicated_files
6128c23eb245ae084c45ddf685255027980efb51	2026-11-14	qlogwriter: log the replacement version when quic-go is replaced (#6199)	1		NO	unadjudicated_files
21e738576159a8e5891c6cc662468817480a1870	2026-11-14	drop the Initial and Handshake crypto streams with their keys (#6197)	5	connection.go;packet_packer.go	YES	covered_by_file_adjudication
a25e4be74ad0cdbd1aaf449345a3785915b292ef	2026-11-14	http3: use H3_NO_ERROR when the Transport closes connections (#6193)	3		NO	unadjudicated_files
900ea49ebec79020bf43678ddd0cf305cb0a1104	2026-11-14	ci: build OSS-Fuzz with Go 1.27.4 to fix inflated coverage counts (#6196)	1		NO	unadjudicated_files
8d34dbcccc219375fa9fbaa9b7b22caeebd7d49d	2026-11-11	use a two-level slice for the frame sorter gaps, raise limit to 4096 (#6185)	3	frame_sorter.go;internal/protocol/params.go	YES	covered_by_file_adjudication
7bc7b722fabfff706348c7726f145fa928c49728	2026-11-11	add benchmarks for the frame sorter (#6184)	1		NO	unadjudicated_files
b7964ff1869ca0532960086a5a97eba184385c9f	2026-11-10	use synctest for the HTTP integration tests (#6173)	11		NO	unadjudicated_files
28f46208865b1692fc9cfb2494fd0b10008a5da1	2026-11-10	simnet: start links in NewEndpoint, remove Simnet.Start (#6165)	15		NO	unadjudicated_files
1515bdad6fef5030988fce297eea7a83fdeb4671	2026-11-10	congestion: unexport identifiers only used inside the package (#6183)	8		NO	unadjudicated_files
d8963d1bd8e59d0f6220a59740c1f386b7029a12	2026-11-09	ci: bump docker/login-action from 4.7.0 to 4.8.0 (#6188)	1		NO	unadjudicated_files
057500b3f1d62538f50cb867c7e461fee7729e5c	2026-11-09	ci: bump CodSpeedHQ/action from 5.6.0 to 5.6.3 (#6187)	1		NO	unadjudicated_files
2d95e479adb9d8bc707675b5ba5c2a53b77692b9	2026-11-08	congestion: use the configured InitialPacketSize in the pacer (#6182)	4		NO	unadjudicated_files
325ffc4c3d290ddcc2b8b6eb5d14de0d80081f2c	2026-11-08	congestion: remove dead code from the Reno sender (#6180)	5	internal/congestion/interface.go	YES	covered_by_file_adjudication
d4ad67960d4d8c06b9a522a09bbc0ac195f2a77c	2026-11-08	congestion: merge SendAlgorithmWithDebugInfos into SendAlgorithm (#6178)	6	internal/ackhandler/sent_packet_handler.go;internal/congestion/interface.go	YES	covered_by_file_adjudication
d45648dabb2b91745db2789ebae5cf3a239fc35d	2026-11-08	congestion: drop unused parameters from SendAlgorithm methods (#6177)	6	internal/ackhandler/sent_packet_handler.go;internal/congestion/interface.go	YES	covered_by_file_adjudication
2f766d1f463260c653898644ef74087787551ea2	2026-11-08	congestion: remove the unused OnConnectionMigration method (#6176)	2		NO	unadjudicated_files
1c07d8bf72238a0b7a264011f5f63554e68609e4	2026-11-08	congestion: remove unused Cubic code, rename cubicSender to renoSender (#6175)	9	internal/ackhandler/sent_packet_handler.go;internal/congestion/clock.go;internal/congestion/cubic.go;internal/congestion/interface.go	YES	covered_by_file_adjudication
254a5393706bc15f9d412cbf2ef0f43ec0084c03	2026-11-08	fix leak of send streams reset during a blocked Write (#6157)	2		NO	unadjudicated_files
ab98fc2ad5e67767eb411f8478836951e40a2fb3	2026-11-08	move the congestion window stat from the cubic sender to the ackhandler (#6171)	4	internal/ackhandler/sent_packet_handler.go;internal/congestion/cubic_sender.go;internal/congestion/cubic_sender_test.go	YES	covered_by_file_adjudication
d5a8ae6bb7e9b9138cd428c3fe93f0e36dfe9a5d	2026-11-08	ackhandler: subtract spurious losses from PacketsLost and BytesLost (#6169)	7	connection.go;internal/ackhandler/sent_packet_handler.go;internal/congestion/cubic_sender.go	YES	covered_by_file_adjudication
42cba33383fe63011ebf846643421e4a7512bacc	2026-11-07	fix flaky TestHTTP3ListenerGracefulShutdown (#6164)	1		NO	unadjudicated_files
82b5d81b06a99b63c1a435b84bbf43b1eb2d67d5	2026-11-07	use synctest for the MITM integration tests (#6158)	1		NO	unadjudicated_files
1e5c48c26068869524e07d81ac6d16fdd79bac41	2026-11-07	http3: fix Server.Close deadlock when a handler calls SetQUICHeaders (#6162)	1	http3/server.go	YES	covered_by_file_adjudication
abfd7048d28c5b0336efaa6f83f475a94bbe8159	2026-11-07	http3: use an atomic for the Alt-Svc header and a plain server mutex (#6163)	1	http3/server.go	YES	covered_by_file_adjudication
ed723f9e9b232e955b87f754edd3c352a6415ee2	2026-11-07	use synctest for the NAT rebinding integration tests (#6159)	2		NO	unadjudicated_files
dae2e71cb011421a794f950d5003ebdc4ad3d7e0	2026-11-07	use synctest for the ACK bundling integration test (#6156)	1		NO	unadjudicated_files
66e7553417ff4b2f90d11ad40508fb18ed706e50	2026-11-07	add integration tests for ECN validation (#6154)	1		NO	unadjudicated_files
0d39eb7c01bb8070ceb7b3d10d2699d9d541c615	2026-11-07	simnet: carry ECN marks (#6153)	2		NO	unadjudicated_files
3dcf64dcee00f7b06761f65bd28e3ec791d920a7	2026-11-07	use synctest for the MTU tests by making SimConn implement udp.Conn (#6152)	5		NO	unadjudicated_files
2042fa0a492a2702f8e579c8477bd46137741b89	2026-11-07	start the servers in TestMultiplexingServerAndClientOnSameConn (#6151)	1		NO	unadjudicated_files
d7df639575d261746c926170a0cd1ceed221446c	2026-11-07	ackhandler: count ECN testing packets declared lost on PTO (#6149)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
22153b8f0194b9683823795546362f862af8d3c4	2026-11-07	fix the source address of IPv4 packets sent on macOS (#6146)	3	internal/udp/conn_darwin.go	YES	covered_by_file_adjudication
192a63a8201b449123c6e732f6684fb14a9266b7	2026-11-07	set the source address of IPv4 packets sent on FreeBSD (#6145)	6	internal/udp/conn_darwin.go	YES	covered_by_file_adjudication
06372df45c4f44c9164f22a1ebb58fae94ee24a6	2026-11-07	ci: run UDP tests on FreeBSD and OpenBSD (#6139)	1		NO	unadjudicated_files
72c826bbcf275322032151540bc5a43eedc2ecf2	2026-11-07	http3: reject writes exceeding a Content-Length of 0 (#6142)	3		NO	unadjudicated_files
ef34756266885f3617e54f274d1445f4a159cbe9	2026-11-07	http3: add Server.ReadHeaderTimeout (#6144)	3	http3/server.go;http3/server_conn.go	YES	covered_by_file_adjudication
8d24944738e84a1c092aacf9790f4e4796a85c75	2026-11-06	move UDP connection handling and packet buffers to internal/udp (#5944)	56	closed_conn.go;connection.go;internal/udp/conn_darwin.go;packet_packer.go;send_conn.go;send_queue.go;server.go;sys_conn_df_linux.go;sys_conn_helper_darwin.go;sys_conn_no_oob.go;sys_conn_windows.go;transport.go	YES	covered_by_file_adjudication
4ba9d8a7886e6baab5d84460e86f75ff07b91ec6	2026-11-04	remove leftover rawConn type assertion from Transport initialization (#6135)	1	transport.go	YES	covered_by_file_adjudication
aa265c3fc6489e3bfa8071b333be95e0e887a51d	2026-11-03	http3: don't cancel a shared dial when the first request is canceled (#6132)	2		NO	unadjudicated_files
7c2906f61acad1957bbd9e4838e6ceef49cf0016	2026-11-03	qlog: close the trace of a connection abandoned after version negotiation (#6130)	3	connection.go	YES	covered_by_file_adjudication
faa3b8310a99af0e2b858ce717c4b22f3cc7136e	2026-11-03	remove the old connection immediately after version negotiation (#6129)	5	connection.go;transport.go	YES	covered_by_file_adjudication
946bda49dfa76545d552b34e042fdd859f4c4370	2026-11-02	ci: use a daily Go build cache for unit and integration tests (#6124)	5		NO	unadjudicated_files
99d6d1ede124adaef76343412957d852e2dcbdb1	2026-11-02	qlog: map packet drop reasons to packet_dropped triggers (#6055)	5	connection.go;qlog/event.go	YES	covered_by_file_adjudication
91d541ca871e525354e3ecab0a340bf388e4048c	2026-11-02	ci: delete outdated cross-compilation build caches (#6122)	1		NO	unadjudicated_files
3ee97eb40ba620b8e8d7b6b858e9b7d40275a4ac	2026-11-02	README: list tools supporting quic-go (#6123)	1		NO	unadjudicated_files
3316624c150145a0239d134ef513af9799ef42db	2026-11-02	ci: run benchmarks for a fixed number of iterations (#6121)	2		NO	unadjudicated_files
220eda836eb84114f188ad7841c787da6fd5ae7e	2026-11-02	ci: cancel outdated PR runs (#6118)	6		NO	unadjudicated_files
0bf3ea568cafccbd6b90c41fa9736829698fb097	2026-11-02	qlog: update event schema URIs to quic-events-14 and h3-events-14 (#6120)	3	http3/qlog/event.go	YES	covered_by_file_adjudication
ceaa48d19a0704dbcff3b2b53c57f81de25f144c	2026-11-02	http3: log stream_type_set for unidirectional streams (#6113)	6	http3/conn.go;http3/qlog.go;http3/qlog/event.go	YES	covered_by_file_adjudication
1d5ee94254e48dd9f7965366b29ba47264ead936	2026-11-02	http3: use -1 for unset settings in qlog SETTINGS frames (#6119)	7	http3/conn.go;http3/qlog/frame.go	YES	covered_by_file_adjudication
3f2830d913b10210f7d4bad7bc99240a5ae33d67	2026-11-02	interop: cross-compile the Docker image instead of building under QEMU (#6116)	2		NO	unadjudicated_files
840f61cbbac6e51274e16a606d269ea2e7f0706a	2026-11-02	ci: run unit tests with the race detector again (#6117)	4	internal/israce/norace.go;internal/israce/race.go	YES	covered_by_file_adjudication
56396876be5bc38629487239f79f80640f2668e5	2026-11-02	qlog: log connection_state_updated (#6111)	5	connection.go;qlog/event.go	YES	covered_by_file_adjudication
5a7eba85116973471af03b3c8636bd257a39f8d9	2026-11-02	qlogwriter: declare the event schemas in transport traces (#6108)	3		NO	unadjudicated_files
c5d208c91855871587a976febc1d86adddf521ab	2026-11-02	qlog: rename LossTimerUpdated to TimerUpdated (#6106)	5	internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
43c7b44ca4c0d89ebaff9aab3bd77114c8dfee38	2026-11-02	qlog: rename PathEndpointInfo to TupleEndpointInfo (#6105)	6	qlog/event.go	YES	covered_by_file_adjudication
0881431f5a0cee8e5b3efe84bd1e7dc7357ed9e2	2026-11-02	qlog: use a separate type for parameters_restored (#6104)	4	connection.go;qlog/event.go	YES	covered_by_file_adjudication
6f875c56f0526518f2ef1760df3028f3652485ac	2026-11-01	handshake: seal tokens into the final buffer (#6096)	1		NO	unadjudicated_files
d1f6ef89b7186ed9e025b8df0e24a40be700ca2a	2026-11-01	use errors.AsType when handling connection close errors (#6095)	1	connection.go	YES	covered_by_file_adjudication
ba8d83751e22d695b6186010b8dc4b4e8cde261f	2026-11-01	avoid allocating CONNECTION_CLOSE frames for unavailable keys (#6098)	1	packet_packer.go	YES	covered_by_file_adjudication
2dbe3790a0cea7399d4e161bc5177cd05bd9ee35	2026-11-01	avoid allocations for disabled connection ID registration logs (#6097)	1	transport.go	YES	covered_by_file_adjudication
d026697a800967111da735d5d7000b8b9835af3d	2026-11-01	handshake: embed the 1-RTT nonce buffer (#6093)	1		NO	unadjudicated_files
c0f87970b0cf8680bc088850b9fe4b350830f443	2026-11-01	http3: rename qlog header_fields, log invalid fields as bytes (#6065)	10	http3/qlog.go;http3/qlog/frame.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
d9b584aff2e009739f03e6b0ff20640f1f37cf37	2026-11-01	http3: count goroutines and calls as qlog producers instead of streams (#6090)	7	http3/client.go;http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
c218425d27064cd80427f77b1384b52d66872ed9	2026-11-01	qlog: log known zero-length connection IDs in packet headers (#6091)	3		NO	unadjudicated_files
120376d5e675cefa0b6667c623319aa0ddc53432	2026-11-01	use invalid ConnectionIDs instead of pointers for absent connection IDs (#6088)	12	conn_id_generator.go;conn_id_generator_test.go;connection.go;internal/wire/transport_parameters.go;qlog/event.go;server.go	YES	covered_by_file_adjudication
5c7e4bddded341e431b86022cf1deca85df9c901	2026-11-01	make the zero value of ConnectionID invalid (#6087)	8	conn_id_manager.go;transport.go	YES	covered_by_file_adjudication
1499be7b3347463e5fa3756e6c5730dc02b3b0b3	2026-11-01	http3: ignore qlog producers that start after the qlogger was closed (#6083)	2	http3/conn.go	YES	covered_by_file_adjudication
8d7e8acf2629ccf8eb82c3eba8fb54c8e2248dfe	2026-11-01	http3: log GOAWAY before closing the qlogger (#6041)	2	http3/server.go	YES	covered_by_file_adjudication
593b2df61d461e6965edae9fb44fdeab5accd6a0	2026-11-01	qlog: log the trigger frame type of CONNECTION_CLOSE frames (#6081)	2		NO	unadjudicated_files
f9f02400620a510eeb24b845cef720648337d081	2026-11-01	qlog: encode CONNECTION_CLOSE frames using the current schema (#6073)	4	qlog/event.go	YES	covered_by_file_adjudication
fb50a65002f5ae0cef67d0df00129667864fc3d3	2026-11-01	qlog: omit connection ID lengths from packet headers (#6071)	3		NO	unadjudicated_files
cf26af51c08866d6d9dda9a152b82f00b56eff6c	2026-11-01	http3: nest qlog raw information inside frames (#6064)	4	http3/qlog/event.go;http3/qlog/frame.go	YES	covered_by_file_adjudication
10a3ff6271d9a0a90514deab8b9d94a0ed3b6194	2026-11-01	qlog: log is_mtu_probe_packet for sent and lost MTU probe packets (#6076)	6	internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
ba985d9d5fde33260289cb5e52f1e75ff11cb35e	2026-11-01	qlog: only log restored transport parameters in parameters_restored (#6077)	3	connection.go;qlog/event.go	YES	covered_by_file_adjudication
872bda48983fec09ff2eef84c92322fc5eb6259d	2026-11-01	qlog: remove is_coalesced from packet_sent and packet_received (#6075)	1	qlog/event.go	YES	covered_by_file_adjudication
e797300a2250f5779f9534471f45cf4ecfe12c8c	2026-11-01	qlog: log an ack_delay_exponent of 0 in parameters_set (#6074)	2	qlog/event.go	YES	covered_by_file_adjudication
370c83bc2ea473b7805f37a3eb3708079f1a39fc	2026-10-31	qlog: fix logging of loss timer cancellations (#6060)	2	qlog/event.go	YES	covered_by_file_adjudication
f2c9e90952fab927c995263f83a5cae879fffd6e	2026-10-31	qlog: fix logging of zero in-flight metrics (#6059)	4	internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
874b0bbed3e5cf266ff3e09da35081c29bc0b7fe	2026-10-31	qlog: stop logging unknown packet numbers as zero (#6054)	9	connection.go;server.go;transport.go	YES	covered_by_file_adjudication
4a05343bcee1ba8bf0582274deca92ef5f9df79c	2026-10-31	qlog: nest token bytes under raw (#6056)	4		NO	unadjudicated_files
94b7bef9e5d41e22d754e4a35f05b7570824f4f0	2026-10-31	http3: log boolean SETTINGS as numeric values (#6066)	7	http3/conn.go;http3/qlog/frame.go	YES	covered_by_file_adjudication
6825d40a8859f837346e2c0276cb96a0916f07f2	2026-10-31	qlog: encode ALPN identifiers as objects (#6049)	2	qlog/event.go	YES	covered_by_file_adjudication
20f1a357c072748d773e6e288a73f1266559d4f9	2026-10-31	qlog: encode the key phase bit as a boolean (#6053)	3		NO	unadjudicated_files
31ada500922cdcfaf28e16fd2930b45c0226912d	2026-10-31	qlog: omit the packet number space from recovery_parameters_set (#6061)	4	internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
27b9d813f15b5abc473c2fd57055ff5a428e8348	2026-10-31	qlog: use new for the updated MTU value (#6058)	2	qlog/event.go	YES	covered_by_file_adjudication
3261baa00341e376ef2a8f00929536f2a0c4f6bd	2026-10-31	http3: include skipped payloads in qlog frame lengths (#6067)	2		NO	unadjudicated_files
a31caf3ee6e154b2989307ccbffa1865bda97f27	2026-10-31	qlog: omit the NEW_CONNECTION_ID length field (#6070)	2		NO	unadjudicated_files
80455e8b7229c0bd13e03a1e8fcf29e9f0223ae6	2026-10-31	qlog: log transport timeouts as integer milliseconds in parameters_set (#6051)	2	qlog/event.go	YES	covered_by_file_adjudication
0c94dc318ac8e0daf4107ed90f3d00887a052795	2026-10-31	qlog: encode empty connection IDs as empty hex strings (#6048)	4	qlog/event.go	YES	covered_by_file_adjudication
92f40b5901b1efe8984d24fd44e9b2894e15da2a	2026-10-31	qlog: identify stateless resets as remote closures (#6063)	2	connection.go	YES	covered_by_file_adjudication
c88ac1eb4b71c0019b93bdd8ce8e1c846418a337	2026-10-31	qlog: preserve the transport parameter sender (#6050)	2		NO	unadjudicated_files
5d22d6faa109f97977c6fb3a3110a52a0616791c	2026-10-31	qlog: update the endpoint address field names (#6046)	3	qlog/event.go	YES	covered_by_file_adjudication
6e42ad3e4425ae1c5e47e9d9bd9e4bc3529545d3	2026-10-31	avoid quadratic copying when TryWriteAll appends to queued data (#6043)	1		NO	unadjudicated_files
cc046027e8f5c4af1ed5a12e12ed336d798001dd	2026-10-31	avoid quadratic copying when sending data queued by TryWriteAll (#6042)	2		NO	unadjudicated_files
491e84c5c8a25606e21fad756dc4b7a603636f74	2026-10-29	use synctest for the DATA_BLOCKED and STREAM_DATA_BLOCKED tests (#6036)	1		NO	unadjudicated_files
334119846354383ea441954c5f92353958ae709b	2026-10-30	http3: reject bodies shorter than the announced Content-Length (#5913)	7	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
4640735beba713336ca04a4daafe0c60191225af	2026-10-29	http3: don't add Content-Length to 204 and 304 responses (#6032)	4	http3/server_conn.go	YES	covered_by_file_adjudication
b4d9a6faa5200ac76e7dda8c0e2e01cc100c0420	2026-10-29	http3: send Content-Length 0 for requests with http.NoBody (#6029)	2		NO	unadjudicated_files
5f5143c060fe3aff96af3f43dfc99bbcca17e14f	2026-10-29	add integration tests for Content-Length handling against HTTP/2 (#6028)	2		NO	unadjudicated_files
ede8e51f8a4cefbfb55a5724e28f5e364059f9b4	2026-10-29	use a new connection ID and retire the old one when switching paths (#6015)	7	conn_id_manager.go;connection.go;path_manager_outgoing.go	YES	covered_by_file_adjudication
e40e5162e93297b7357ad850ed82ab77dfaab35e	2026-10-29	drop Handshake packets sent to the client's Initial connection ID (#6021)	4	conn_id_generator.go;conn_id_generator_test.go;connection.go	YES	covered_by_file_adjudication
13fcdf51b00b939791770fbc0cd263e379384f37	2026-10-29	allow probing a path again after it was validated (#6019)	2	path_manager_outgoing.go	YES	covered_by_file_adjudication
38cdc6324c6d1662b8158478d45df22a2d7cc195	2026-10-29	fix validation of Version Negotiation packets (#6024)	2	connection.go	YES	covered_by_file_adjudication
a1c1220fc2dbe34a046d325f80d4a69b3b733a1c	2026-10-29	qlog: fix swapped connection IDs of received Version Negotiation packets (#6023)	2	connection.go	YES	covered_by_file_adjudication
4e3018a2cc09451bcce207b5a7788defb4fd857d	2026-10-29	http3: stop waiting for SETTINGS when Extended CONNECT is canceled (#6020)	2	http3/client.go	YES	covered_by_file_adjudication
8a934f9b9e7e1aa9e89f406a3ef2664028145e6a	2026-10-29	unblock Read and Peek on CancelRead after receiving RESET_STREAM_AT (#6022)	2		NO	unadjudicated_files
cbf4b204a2fdedec67311ccc24e0c5c398389780	2026-10-28	don't retire or reuse connection IDs on retransmitted NEW_CONNECTION_ID (#6007)	2	conn_id_manager.go	YES	covered_by_file_adjudication
37a22dd9de8312ad125061a4be6d915cc4885262	2026-10-28	process Retire Prior To for every NEW_CONNECTION_ID frame (#6009)	2	conn_id_manager.go	YES	covered_by_file_adjudication
d202f0012ea813316ba783e63bb3add09f291b7d	2026-10-27	http3: cancel incomplete responses instead of closing the stream (#6003)	4	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
c4c7603f0a19d778966ba43f752808235b24c8fa	2026-10-27	http3: resume writing DATA frames after a partial write (#6002)	5	http3/stream.go	YES	covered_by_file_adjudication
7222ae1a0d575d5ade6234987c5c6be2afc87b05	2026-10-27	send client’s PATH_RESPONSE on the probed path (#5980)	5	connection.go;path_manager_outgoing.go	YES	covered_by_file_adjudication
1837bf01eaba5051672ca401836a3f602bdc103c	2026-10-27	http3: only count written body bytes towards Content-Length (#6001)	2		NO	unadjudicated_files
79aeb6a0ea755a40441593d30c819393fa163d77	2026-10-27	http3: return http.ErrHijacked from Write after HTTPStream (#5998)	2		NO	unadjudicated_files
d468dc2465356e9a4f64ea762e5b084676f94104	2026-10-27	http3: return an error from HTTPStream if sending the header fails (#5994)	6		NO	unadjudicated_files
c980015a93b9589785923f93d573bac5e08776f0	2026-10-27	http3: resume writing the response header after a partial write (#5993)	2		NO	unadjudicated_files
2bb41edd8a7baf9baa695c4dc2159752136b5934	2026-10-27	http3: fail writes on HTTPStream without a response header (#5989)	4	http3/stream.go	YES	covered_by_file_adjudication
190af6975b030cf8207e7c14bca3bec03f3edba6	2026-10-27	http3: don't send an implicit 200 response from HTTPStream (#5988)	4		NO	unadjudicated_files
6519bf540567d8c6b6c5483909e385c85e21a75d	2026-10-27	qlog: log tuples for server path probing and migration (#5979)	4	connection.go	YES	covered_by_file_adjudication
a429ac4ee4dee3dc34fb9a934b607e5fc772e3c0	2026-10-27	qlog: log tuples for client path probing and migration (#5977)	14	conn_id_generator.go;conn_id_generator_test.go;connection.go;path_manager_outgoing.go;qlog/event.go	YES	covered_by_file_adjudication
01eb6ac7bb36a066cf9ed5cfbc024552c1800d23	2026-10-26	expose ReleaseStreamCredit on the ConnectionState (#5982)	3	connection.go	YES	covered_by_file_adjudication
11f740e40b5e60f525f6930949d84984d084d075	2026-10-26	allow the application to explicitly release stream credit (#5981)	16	config.go;connection.go;http3/conn.go;http3/server.go;http3/server_conn.go	YES	covered_by_file_adjudication
d83de988cc999a4dc9c27b6d16075ed70f5bb2a1	2026-10-26	ci: bump CodSpeedHQ/action from 5.5.0 to 5.6.0 (#5984)	1		NO	unadjudicated_files
be6c5c9fba838b114b3c199835e2533865961ac2	2026-10-26	ci: bump docker/login-action from 4.6.0 to 4.7.0 (#5985)	1		NO	unadjudicated_files
b7bbc62021aecb294662993b22b4e29a0a49a763	2026-10-25	 queue packets received on inactive client paths separately  (#5976)	7	conn_id_generator.go;conn_id_generator_test.go;connection.go	YES	covered_by_file_adjudication
d961427ce89f4c1b574d8ec9884516440360e0ed	2026-10-24	handshake: fix the key update label for QUIC v2 (#5973)	2		NO	unadjudicated_files
6dfb89eb64a80edde0fe42accb776ee43b9daca9	2026-10-23	prioritize control frames and retransmissions over DATAGRAM frames (#5970)	6	framer.go;packet_packer.go	YES	covered_by_file_adjudication
141c0e7391bf308ff1e337e61c68727c8e9ec5d9	2026-10-23	qlog: distinguish zero lengths from omitted lengths (#5969)	21	connection.go;datagram_queue.go;http3/conn.go;http3/qlog.go;http3/qlog/event.go;http3/server.go;packet_packer.go;qlog/event.go;server.go;transport.go	YES	covered_by_file_adjudication
d1349c3335558ff9bd3abb64ca33d142856194a2	2026-10-23	qlog: support redacting IP addresses and ports (#5943)	5	qlog/event.go	YES	covered_by_file_adjudication
1ba95a962171dfa6e1f5760a69c6054ca5196bca	2026-10-22	qlog: register event schemas on init, remove Trace.SupportsSchemas (#5966)	24	http3/client.go;http3/qlog/event.go;http3/qlog/qlog_dir.go;http3/server.go	YES	covered_by_file_adjudication
af32ede95380f1fd3f989b47386b3179652987a5	2026-10-22	pack multiple DATAGRAM frames into a packet (#5961)	2	packet_packer.go	YES	covered_by_file_adjudication
2a09d373300bff53f50ba3f56dabd7afcc58097a	2026-10-22	handshake: remove obsolete session ticket error workaround (#5967)	1	internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
adfaeddceb9a4bcfffaebd6bebd2f25c81f3a319	2026-10-22	remove obsolete curve ID helpers from handshake tests (#5968)	3		NO	unadjudicated_files
54d1c1bc626c28fba9596f8e2433e0e06ed64b5c	2026-10-22	omit the length field of the last DATAGRAM frame in a packet (#5960)	2	packet_packer.go	YES	covered_by_file_adjudication
2ccf27f2a1883b1a08cbbbe65bd3db168b4f8dd4	2026-10-22	qlogwriter: fix ordering of concurrently recorded events (#5956)	1		NO	unadjudicated_files
fe4e6bc38f07e17584a5fb8256bdf5b3259a5994	2026-10-21	ci: bump CodSpeedHQ/action from 5.4.0 to 5.5.0 (#5945)	1		NO	unadjudicated_files
ed90516797ec8ed7314c2b163797eca58fd5a2b8	2026-10-19	http3: fail Stream.ReceiveDatagram if the context is already canceled (#5948)	2		NO	unadjudicated_files
1170056b2bc4c2b04631535fe889d2724bf6d818	2026-10-19	fail Conn.ReceiveDatagram if the context is already canceled (#5947)	2	datagram_queue.go	YES	covered_by_file_adjudication
5a5e6b7dba6120cddafe73db7c69a4f9c0b67569	2026-10-19	ignore reliable boundary updates after stream cancellation (#5950)	2		NO	unadjudicated_files
9abbbad05626e3e9609e850cd98d375b73a3d2e7	2026-10-16	retry server path challenges with exponential backoff (#5930)	3		NO	unadjudicated_files
15baf535923198e0b074dca29bd5ca931c7f601f	2026-10-16	only enforce the candidate path limit for new paths (#5929)	2		NO	unadjudicated_files
8754e958c2faaaba87ffd9fd6329a03724dc5630	2026-10-16	reject oversized packets before serialization (#5937)	2	packet_packer.go	YES	covered_by_file_adjudication
54cf12e7c24dd65fae1559ddc8c87cab97fab0e2	2026-10-15	http3: expose the connection's qlog trace on streams (#5935)	2	http3/stream.go	YES	covered_by_file_adjudication
4b404ee15e68d5be15ebac25665665355600e41f	2026-10-14	http3/qlog: implement redacting of header fields (#5932)	3		NO	unadjudicated_files
432b15667ad488f176bdbe94ff578dafee7f2985	2026-10-12	README: link OSS-Fuzz badge to the introspector (#5928)	1		NO	unadjudicated_files
d4981bc740265579cc4b96d4a32d2cf4ace46c05	2026-10-11	qlog initial recovery parameters and loss threshold updates (#5926)	5	connection.go;internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
99c743630f4a96a3c584ed64fb189db6ebd84f38	2026-10-11	fall back to 1200 bytes initial packet size on EMSGSIZE (#5911)	8	config.go;connection.go;internal/congestion/cubic_sender.go;internal/congestion/cubic_sender_test.go	YES	covered_by_file_adjudication
53a52d50e877f8d7522790da400a7a2776dbe5c4	2026-10-11	ackhandler: increase the time threshold after spurious losses (#5925)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
6b98bc98d0b59292f9eaebc5b2defb757a11e594	2026-10-11	restore congestion control state after spurious packet loss (#5923)	6	internal/ackhandler/sent_packet_handler.go;internal/congestion/cubic_sender.go;internal/congestion/cubic_sender_test.go;internal/congestion/interface.go	YES	covered_by_file_adjudication
d05f943bff0e8421f06b17e2fba1ec13dba80a2f	2026-10-11	use packet numbers from a single packet number space (#5920)	9	internal/ackhandler/sent_packet_handler.go;packet_packer.go	YES	covered_by_file_adjudication
c839256a4eb7b9b047972717299c6c6fe6b52f14	2026-10-10	introduce a dedicated type for packet number spaces (#5921)	12	connection.go;internal/ackhandler/sent_packet_handler.go;packet_packer.go	YES	covered_by_file_adjudication
6d6c1aa3ac2bbd404d658b8286d8aebc39ac063a	2026-10-10	ackhandler: use a uint32 countdown for packet number skipping (#5917)	2		NO	unadjudicated_files
f9c3925778dbb45b8cd3f01538fd9f9b7f60be96	2026-10-10	utils: use uint32 for random number generation (#5916)	5	conn_id_manager.go	YES	covered_by_file_adjudication
3b5f1190f384e8c9f00bed8d9b16ddce50988efe	2026-10-10	ci: update golangci-lint to v2.14.0 (#5919)	1		NO	unadjudicated_files
431fe2e3946b8d75c6db436a6866a83a91a24a7d	2026-10-05	ci: bump CodSpeedHQ/action from 5.2.1 to 5.4.0 (#5912)	1		NO	unadjudicated_files
fcc8c82bcf459d774d349759bc3271777e1b7830	2026-10-05	qlog locally dropped QUIC datagrams (#5907)	9	connection.go;datagram_queue.go;packet_packer.go;qlog/event.go	YES	covered_by_file_adjudication
eda54d3d00bf63b839b8ebe92340ce3416f9d63f	2026-10-04	fix MTU probing after path changes (#5887)	4	connection.go	YES	covered_by_file_adjudication
0376d1b8af0442a97d8ffd9d132f963943c989b1	2026-10-04	ackhandler: exclude MTU and path probes from lost packet tracking (#5906)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
fca19c3214295a857bd6be2ea4e6ab107bfaa268	2026-10-04	ackhandler: disable packet-threshold loss detection on spurious losses (#5905)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
78d9eab4758ad1ca282dff02086a8701269b3e34	2026-10-03	expose the sender's congestion window in ConnectionStats (#5901)	4	connection.go;internal/congestion/cubic_sender.go	YES	covered_by_file_adjudication
b140c11cdeec6f37fbb2e16f3f2d8addf9df3135	2026-10-03	ackhandler: move packet number skipping consts from the protocol package (#5904)	4	internal/ackhandler/sent_packet_handler.go;internal/protocol/params.go	YES	covered_by_file_adjudication
6a7d632feee14c83d36fb5039c1b4f98d9335233	2026-10-03	ackhandler: clear lost packet history on path migration (#5903)	3	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
2eab30fb8ba404c4fa8d96eb233c647196c325e4	2026-10-03	remove the fixed size cap on post-handshake CRYPTO frames (#5902)	7	connection.go;framer.go;internal/protocol/params.go	YES	covered_by_file_adjudication
b2ee66ba9ab5fc17835aabfaeb91998a24f4f9ca	2026-10-03	move 0-RTT queue constants from the protocol package (#5890)	4	internal/protocol/params.go;server.go	YES	covered_by_file_adjudication
3225efceb2b9932394b81cf616e9f375d53c3b08	2026-10-03	ackhandler: detect spurious losses in reordered ACKs (#5900)	3	internal/ackhandler/sent_packet_handler.go;qlog/event.go	YES	covered_by_file_adjudication
7c3a98eeb4144e77876ba77c9292da9b5b27a0e1	2026-10-02	handshake: move the KeyUpdateInterval from the protocol package (#5891)	3	internal/protocol/params.go	YES	covered_by_file_adjudication
4780fa80be79a9a3d5fb0df0d7c85594ff1d438c	2026-10-02	congestion: move MinPacingDelay constant from the protocol package (#5889)	3	internal/protocol/params.go	YES	covered_by_file_adjudication
20c5fce43e333457456a10a33e6ea5207749f3bf	2026-10-02	ackhandler: don’t store MaxAckDelay on the appDataReceivedPacketTracker (#5893)	1		NO	unadjudicated_files
5d84d2147832c6300a77c592d3edd2cf140c58b8	2026-10-02	ackhandler: move MaxAckDelay constant from the protocol package (#5892)	5	connection.go;internal/protocol/params.go	YES	covered_by_file_adjudication
8920e2309a300b428932aa2938185eacb9ecf4ce	2026-10-02	ackhandler: avoid floating point math for time threshold calculations (#5896)	1	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
3c77707abe6a3c3d5c7e2a89ba542461f5e0d2de	2026-10-02	ackhandler: fix spurious loss detection for ACKs only acking lost packets (#5895)	2	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
30c39ffba51ee0720b7cc2864676c7f9b2e9b2ac	2026-10-02	ackhandler: use a fixed cap for tracked lost packets (#5888)	3	internal/ackhandler/sent_packet_handler.go	YES	covered_by_file_adjudication
7e44f95432fc100b782390b641aa9501ad93fd1d	2026-10-02	http3: grow header block buffers as data arrives (#5886)	4	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
55019eb35371b9ac3e3d62353ff5f884e00f415c	2026-10-01	congestion: increase slow start pacing factor to 2 (#5882)	2	internal/congestion/cubic_sender.go;internal/congestion/cubic_sender_test.go	YES	covered_by_file_adjudication
b5fd1bf2f12399aab818cf0f5ebb4b27052a9c36	2026-10-01	congestion: pass the pacing rate explicitly to the pacer (#5881)	3	internal/congestion/cubic_sender.go	YES	covered_by_file_adjudication
cf73fe7d3136db6628481701b2f4acf1601e460d	2026-09-29	use ErrStreamClosed instead of context.Canceled for closed streams (#5885)	8		NO	unadjudicated_files
e1fbf93ace25f240bbf6d66549a9d84eddb5fd5f	2026-09-29	http3: fail SendDatagram as soon as the send side is closed (#5884)	2		NO	unadjudicated_files
168430275d80e7374023def56eed7132271c9671	2026-09-28	return an error from Conn.SendDatagram when the connection is closed (#5880)	2	datagram_queue.go	YES	covered_by_file_adjudication
9d085cc690f7c96451e8ae5659eb0e64671da47a	2026-09-22	quicvarint: handle data returned with errors when reading and peeking (#5876)	4		NO	unadjudicated_files
02fba56b1ca79295d8d3999de0d11bfe438e9d95	2026-09-22	http3: allow unwrapping stream and application errors (#5873)	3		NO	unadjudicated_files
3c2c36b259ce06fd8cc14458cc8b0c8f408462fd	2026-09-21	fix issue and pull request template (#5874)	3		NO	unadjudicated_files
9f98c6aaab5ad346cd0bf4846a921aefdc42c8f0	2026-09-21	add an AI policy (#5870)	3		NO	unadjudicated_files
43213a3e27a27c291844467f33c070b71406918f	2026-09-21	http3: add LocalAddr and RemoteAddr to ClientConn (#5871)	2	http3/client.go	YES	covered_by_file_adjudication
7ff87de82e48a7c5dc3a84374de1001f97662035	2026-09-21	use more specific require assertions for errors (#5872)	59		NO	unadjudicated_files
418c938d95d4b844fae7566fc898318c5589741a	2026-09-21	fix flaky TestDial by closing transports in server tests (#5869)	1		NO	unadjudicated_files
4edf5ee16226ec647a6a12e124e43abc1240deb0	2026-09-21	use more specific require assertions in tests (#5855)	35	conn_id_generator_test.go;internal/congestion/cubic_sender_test.go	YES	covered_by_file_adjudication
510e6fa00c66419d4a4d836036aae8671aa6d0a3	2026-09-21	http3: return consistent error types from stream APIs (#5852)	9	http3/client.go;http3/server.go;http3/stream.go	YES	covered_by_file_adjudication
aeeb23195744cc288aec27301cd10aaab6299643	2026-09-21	ci: bump docker/setup-buildx-action from 4.3.0 to 4.4.1 (#5866)	1		NO	unadjudicated_files
f20f79b45fbd3031ad3e8e41ac61bbf2d4410555	2026-09-21	ci: bump codecov/codecov-action from 7.0.0 to 7.1.1 (#5868)	4		NO	unadjudicated_files
25ec3932d71330b2cb6f6a8c66b28f81becab1d0	2026-09-21	ci: bump docker/setup-qemu-action from 4.3.0 to 4.4.0 (#5867)	1		NO	unadjudicated_files
b5d182029358242b69a8e8089172ed9dbceae200	2026-09-21	ci: bump docker/build-push-action from 7.3.0 to 7.4.0 (#5865)	1		NO	unadjudicated_files
fcb5bedbbcd74a3a80cd247f9f02660b98fc36f6	2026-09-15	account for 1-RTT AEAD overhead in coalesced CONNECTION_CLOSE packets (#5858)	2	packet_packer.go	YES	covered_by_file_adjudication
fcc5f13aa99a9ef658ebcbf70e6026063b2704a9	2026-09-13	use require.JSONEq in qlog and qlogwriter tests (#5853)	8		NO	unadjudicated_files
211327e1a9105ace1a586f082aa3fa05c85020bb	2026-09-12	reenable OSS-Fuzz by rebuilding fuzz utils (#5851)	7		NO	unadjudicated_files
908f9b5fe2613fc210c69c7adb0ed26e45698bf5	2026-09-07	ci: bump docker/setup-qemu-action from 4.2.0 to 4.3.0 (#5847)	1		NO	unadjudicated_files
816f839038f72256fa7b7a971f64cc7411f0f426	2026-09-06	ackhandler: remove unused sentPacketHistory.LowestPacketNumber (#5846)	1		NO	unadjudicated_files
80ff6f69e441c99c86cbc878cc2899efdacee6ee	2026-09-05	honor packet loss direction in handshake integration test (#5843)	1		NO	unadjudicated_files
c6efd617e0a6abc92571f93ef094d13a7334be08	2026-09-05	http3: use :path for Extended CONNECT request targets (#5841)	3		NO	unadjudicated_files
c834ffaed084c49eedbeb99dc702809774829e36	2026-09-05	http3: validate request :path pseudo-header values (#5842)	2		NO	unadjudicated_files
ea5cf3087e70d9841e181a7bb270fcb7fe8d4b71	2026-09-05	http3: parse non-extended request URLs like net/http (#5839)	3		NO	unadjudicated_files
c2877d14c1382829f78966ccb4bde09a8ec487c9	2026-09-01	ci: bump CodSpeedHQ/action from 5.0.3 to 5.2.1 (#5836)	1		NO	unadjudicated_files
793f74d8e03368c5aded128af6f48d21dbb47f73	2026-08-30	add an integration test for stream priorities (#5835)	2		NO	unadjudicated_files
eb1fe05f7f148c7c004cffbef1d867d37674abbf	2026-08-30	http3: don't use gzip to decompress successful CONNECT responses (#5834)	2	http3/stream.go	YES	covered_by_file_adjudication
1e19960079dca218890ddcde096c0291aa5e6bc0	2026-08-30	http3: distinguish empty pseudo-header fields from omitted ones (#5833)	2		NO	unadjudicated_files
1818db9333d35e3cc6a969243b49cf3e7b33f102	2026-08-30	http3: reject duplicate Host header fields (#5830)	2		NO	unadjudicated_files
74b7cb73fa00da3108c3c8d2f91a6d28e7c12868	2026-08-30	http3: support Host when :authority is omitted (#5828)	2		NO	unadjudicated_files
4aac58a3afa5f7e7deeecf4ca1d6322b65dc9bac	2026-08-30	http3: reject regular CONNECT requests with :scheme (#5829)	2		NO	unadjudicated_files
a2aaf5899b48cfa1f8816566b11873576c7843d6	2026-08-30	http3: validate request method syntax (#5827)	2		NO	unadjudicated_files
cb8e1ec587527b29b2cf9fd777c985da7dad530e	2026-08-30	http3: normalize request schemes to lowercase (#5826)	2		NO	unadjudicated_files
148fd03afdbe81dd2e9c4719bf5472431917c7c0	2026-08-30	http3: reject userinfo subcomponent in URIs (#5825)	2		NO	unadjudicated_files
1d6a463e68f095e893dc25a63f3a7ffe8eee2775	2026-08-29	check for unread CRYPTO data when advancing encryption levels (#5824)	7	connection.go;internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
620d2865dfbc745907e1b0e8525ac1465cf20381	2026-08-29	prevent path closure from racing connection shutdown (#5823)	2	conn_id_manager.go	YES	covered_by_file_adjudication
4f94c2390b28a00efd8e18dc66cabbe26283760e	2026-08-29	retire the connection ID when closing a validated path (#5798)	2	path_manager_outgoing.go	YES	covered_by_file_adjudication
a6eb8f013e3a1277e99ebe87079fa43d9659ddfb	2026-08-29	return an error for unsupported OOBCapablePacketConns (#5820)	5	client.go;server.go;sys_conn.go;sys_conn_oob.go	YES	covered_by_file_adjudication
eaa210e6463fc5d212cc2ba3f157ec3c80d9cbd8	2026-08-28	update github.com/stretchr/testify to v1.12.1 (#5821)	5	go.mod;go.sum	YES	covered_by_file_adjudication
e11a2c76db975797c162f82bf1299b5762bef2fd	2026-08-25	use crypto/fips140.WithoutEnforcement directly (#5806)	6	internal/handshake/retry_go125.go	YES	covered_by_file_adjudication
4358ab9cbd1e2638ed1837a1a2d41f65307d7169	2026-08-25	use tls.QUICErrorEvent directly (#5805)	3	internal/handshake/crypto_setup.go	YES	covered_by_file_adjudication
4dd162b7a02f65fd494d740cf79a52ad8f794a82	2026-08-25	use tls.ClientHelloInfo.HelloRetryRequest in tests (#5802)	2		NO	unadjudicated_files
c124d66f3335f93ff830584f2aa318823b4b3b9c	2026-08-25	update to Go 1.27, drop Go 1.25 (#5801)	30	connection.go;go.mod;http3/client.go;http3/conn.go;http3/server.go;http3/server_conn.go;http3/stream.go;internal/handshake/crypto_setup.go;transport.go	YES	covered_by_file_adjudication
800420e9c77fe5a462a962c7c994433ad8cf71ad	2026-08-24	ci: disable ClusterFuzz until OSS-Fuzz supports Go 1.27 (#5808)	5		NO	unadjudicated_files
d79ab88a5e1a7ba4d265fec6569e381b8922d979	2026-08-24	ci: bump docker/setup-buildx-action from 4.2.0 to 4.3.0 (#5811)	1		NO	unadjudicated_files
cf0c4ffd0ce6af5172fa59cde9b82ec19b2bf029	2026-08-19	ci: update golangci-lint to v2.13.0 (#5800)	6	connection.go;http3/conn.go	YES	covered_by_file_adjudication
cea2e60cea0e3ce5248d1ec2003c0a2b73051547	2026-08-16	add qlog support for QUIC stream prioritites (#5795)	8	connection.go;qlog/event.go	YES	covered_by_file_adjudication
e9815918f2df5e8e0fd81f0628ac5085128567de	2026-08-15	link API references in documentation (#5794)	23	client.go;connection.go;http3/client.go;http3/server.go;http3/server_conn.go;http3/stream.go;path_manager_outgoing.go;qlog/event.go;server.go;sys_conn.go;transport.go	YES	covered_by_file_adjudication
a1517564c742b1a6ed3852fc9983198fec0ce36f	2026-08-15	cap the socket buffer size at 2 MB on OpenBSD (#5787)	11	internal/protocol/params.go;sys_conn_buffers.go;sys_conn_buffers_write.go;sys_conn_no_oob.go;sys_conn_oob.go	YES	covered_by_file_adjudication
f4ada2c13337ee16997de01fb738ba16f2e33bac	2026-08-15	README: organize specifications and list related projects (#5793)	1		NO	unadjudicated_files
1da5d676f258d981a66f47a0dbebee5a866f94a4	2026-08-15	README: add RFC 9218 (#5788)	1		NO	unadjudicated_files
d6794dca8fe0158660d4e3374e475baeb33f542c	2026-08-15	http3: add qlog support for PRIORITY_UPDATE frames (#5790)	4	http3/qlog/frame.go	YES	covered_by_file_adjudication
bcf22961dd91cec054d7ce116040286ce53f25d9	2026-08-15	remove unused mtuDiscoverer interface (#5792)	4	connection.go	YES	covered_by_file_adjudication
ff053bfd0985348de99aa6976b61ec9127f7e2b3	2026-08-15	remove receive-side checks from connection flow controller reset (#5791)	3	connection.go	YES	covered_by_file_adjudication
138aed7a80a58bb9cef9e23226249f3c6f46aa12	2026-08-15	http3: add support for handling RFC 9218 PRIORITY_UPDATE frames (#5789)	11	http3/client.go;http3/conn.go;http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
e937eb8f99b7963ed88ee8495734eadc1c3ad819	2026-08-14	offer both draft-09 and draft-07 of Reliable Stream Resets (#5782)	1	internal/wire/transport_parameters.go	YES	covered_by_file_adjudication
9bdf5153b9362fbcc0c82204ce1cc1f6ba2de513	2026-08-13	http3: implement handling of RFC 9218 priority headers (#5783)	6	http3/server_conn.go;http3/stream.go	YES	covered_by_file_adjudication
ee21d3e0238513a7e9b4c7def7ee907a33e2e8c2	2026-08-11	avoid locking stream mutex when reading priorities in the framer (#5781)	4	framer.go	YES	covered_by_file_adjudication
80563142fda3c371b66918cd61df7484d3935b8d	2026-08-10	inline stream priority buckets in the framer (#5779)	1	framer.go	YES	covered_by_file_adjudication
c03564aff5aa2e4e319bf9d91069c8d0f1f5cd58	2026-08-10	implement RFC 9218-style stream priorities for Stream and SendStream (#5774)	10	connection.go;framer.go	YES	covered_by_file_adjudication
075d16ed3fa322cb2a5c1c7904db0f1d7b4b0e59	2026-08-10	ci: bump CodSpeedHQ/action from 5.0.1 to 5.0.3 (#5778)	1		NO	unadjudicated_files
2cfe6ee0b5ac905f7f7cecc0f2107d3b7bec2e93	2026-08-03	ci: bump docker/login-action from 4.5.1 to 4.6.0 (#5776)	1		NO	unadjudicated_files
215817c473d2fe7f33ebe73a8d5c0838ac6cdd2c	2026-08-03	ci: bump CodSpeedHQ/action from 4.18.5 to 5.0.1 (#5775)	1		NO	unadjudicated_files
b0918454e678a7b906b9641475073959e4310fac	2026-08-02	ringbuffer: optimize memory consumption of the ring buffer data structure (#5773)	3		NO	unadjudicated_files
f1cdf4e08b24c6dfaf20a36c5023c7e4aa3e830f	2026-08-02	prioritize retransmissions over sending new stream data (#5770)	9	connection.go;framer.go	YES	covered_by_file_adjudication
f0f2112f4f0534caaade985ba1744db3470f9d40	2026-08-02	http3: make server reject 0-RTT when settings are incompatible (#5771)	5	http3/server.go	YES	covered_by_file_adjudication
7635590cb3017f590087d405d887ce784198cba1	2026-08-01	http3: expose TryWriteAll method on Stream and RequestStream (#5765)	4	http3/stream.go	YES	covered_by_file_adjudication
9bfbf4cd052b5927e6ba31f2376493f057b1142e	2026-07-27	ci: bump docker/login-action from 4.4.0 to 4.5.1 (#5766)	1		NO	unadjudicated_files
a9aa9dc5a5a22c27cd8075f914bc152068647a77	2026-07-26	return error from Conn.NextConnection when the connection is closed (#5764)	1	connection.go	YES	covered_by_file_adjudication
````
