# XrayR 0.9.2 + Xray-core 26.3.27 + Vision #6834

非官方构建。面板 api 目录与 XrayR-project/XrayR v0.9.2 一致。compat/app/mydispatcher 适配自 XTLS/Xray-core v26.3.27 的 app/dispatcher，保留设备检查、流量统计、规则、限速和同标签出口。许可证见各源码目录。内核从 v26.3.27 移植上游 e5e85ca9dada936ae736197ad2b7a685972e8e0f，作者 Fangliding、Artem Lytkin。仅修改 proxy/proxy.go 和 TLS、REALITY 的关闭处理。REALITY 模块保持 9234c772ba8f。源码包中 march 已打补丁，勿重复应用。

## 安装与回滚

选一个包解压，在该包 Dockerfile 所在目录执行以下命令。fast 仅适合 Linux amd64，内含预编译静态文件。bundle 为源码版，需要 BuildKit、Go 模块网络和测试回环网络。均基于原 GHCR 镜像。

    docker build -t xrayr:0.9.2-core26327-6834 .

备份 Compose 文件，保留原镜像。只修改单个测试服务的 image 为 xrayr:0.9.2-core26327-6834，保持原配置和端口，检查是否挂载旧程序覆盖 /usr/local/bin/XrayR。在原 Compose 目录将 SERVICE 替换成服务名。重建会断开该节点的现有连接。

    docker compose up -d --no-deps --pull never --force-recreate SERVICE
    docker compose logs --tail=100 SERVICE

确认日志含 Xray Core Version: 26.3.27，检查面板用户数、新旧客户端连接、原故障页面和流量上报。回滚时恢复原 Compose 文件，再执行相同 up 命令。

## 验证边界

本机 Go 1.27.4 模拟面板测试，同一端口通过两个指纹分别请求本机 TLS 1.3 站点。hellochrome_120 仅提供传统 X25519（另有 GREASE），chrome 同时提供 X25519MLKEM768 和 X25519。两种指纹均由同版客户端内核生成。检查内容、上下行计数及在线设备。限速与不限速分别执行，未测限速精度。自签名目标可能记录 REALITY 探测的握手告警。另有四种连接封装的关闭回归测试。参见 TEST.log。

未连接真实面板、安卓客户端或 Google。未运行 Docker 或 Linux splice。保留原配置的 MinClientVer / MaxClientVer，设置后仍可能限制客户端。旧内核不含后续所有安全更新。旧 HTTP/H2、QUIC 和部分 Shadowsocks 选项不能保证兼容，混合节点请单独验证。
