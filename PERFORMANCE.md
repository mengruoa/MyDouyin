# MyDouyin 性能记录

当前版本 0.1.0 为精简后的单窗口桌面客户端，以下为保留能力的实测要点（历史数据来自保留代码路径，不代表已删除功能）：

- **macOS 1080p 解码约 65 MB**：使用 `AVPlayerLayer` 原生视频层后，`VTDecoderXPCService` 物理内存由约 180 MB 降至约 65 MB。
- **macOS 刷视频零写盘**：显式启用 `AVURLAssetUsesNoPersistentCacheKey`，避免连看 8 条视频向 `$TMPDIR/MediaCache` 写入约 300 MB 临时文件。
- **按需签名页闲置自动释放**：抖音写操作签名页约 80 MB（闲置 10 秒销毁）；YouTube 隐藏 WebView 仅在铸造 PoToken / 签名时拉起（闲置 3 分钟销毁）。
- **起播延迟与并发控制**：虚拟化列表与封面下载 / 解码并发受控，GPU 上传后及时释放 CPU 像素；红果 CENC 首轮 512 KiB 单次探测拉齐 `moov` 盒；代理分块缓存与 B 站多 CDN 并发加速缩短起播与拖拽等待。
- **Windows 播放**：Media Foundation + D3D11 硬解；HEVC 无硬解时使用内置软件回退与流水线解码，后台最小化或托盘时停止硬解纹理占用。
