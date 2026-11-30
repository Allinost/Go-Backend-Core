# 真实视觉服务部署手册（Docker Compose）

> 适用范围：`external/goodser-vision` 从 fallback 模式切换到真实 CLIP / YOLO / OCR。
> 目标：在 RTX 5060 Ti 16GB 上与 embedding / TTS 等服务共享显存，视觉服务预算 ≤ 8GB。
> 代码目录：`Go-Backend-Core/external/goodser-vision`

---

## 1. 前置条件

| 项 | 要求 |
|---|---|
| 宿主机 | Linux（推荐）或 Windows + WSL2 |
| GPU | NVIDIA，驱动 ≥ 550，支持 CUDA 12.8+（Blackwell / RTX 50 系） |
| 容器 | Docker 24+，NVIDIA Container Toolkit |
| 基础镜像 | `pytorch/pytorch:2.10.0-cuda12.8-cudnn9-runtime`（直接用官方镜像，不派生） |
| 显存 | 16GB 共享；视觉服务 ≤ 8GB |
| 网络 | 仅内网；不把 8000 暴露公网 |
| 模型 | YOLO 检测权重、Chinese-CLIP、PaddleOCR（可选） |

验证 GPU：

```bash
nvidia-smi
docker run --rm --gpus all nvidia/cuda:12.8.0-base-ubuntu22.04 nvidia-smi
```

> RTX 5060 Ti 是 Blackwell（sm_120），必须使用 CUDA 12.8+ / PyTorch 2.7+。
> `docker-compose.yml` 直接使用官方镜像 `pytorch/pytorch:2.10.0-cuda12.8-cudnn9-runtime`，
> **不构建派生镜像**；业务依赖在首次启动时安装到挂载目录 `./deps/venv`。
> 若该镜像在目标机器上出现兼容性问题，可回退到 `2.7.1-cuda12.8-cudnn9-runtime`（Blackwell 最低稳定版本）。

---

## 2. 目录与模型

```text
external/goodser-vision/
├── app/                          # 业务代码（挂载进容器，改完重启即可）
├── scripts/entrypoint.py         # 容器入口：首次启动装依赖，然后起 uvicorn
├── deps/                         # 依赖安装目录（自动生成，已 gitignore）
├── models/
│   ├── yolo11s-goods.pt          # 谷子检测权重（首批 100–300 张标注后训练）
│   └── .gitkeep
├── hf-cache/                     # HuggingFace 缓存
├── paddle-cache/                 # PaddleOCR 模型缓存
├── data/                         # VLM 配置等运行数据
├── Dockerfile.real               # 可选：需要预构建镜像时才用
├── docker-compose.yml       # 真实服务/GPU（官方镜像 + 挂载）
├── requirements.txt
└── requirements-real*.txt
```

所有会增长的内容（`deps/`、`models/`、`hf-cache/`、`paddle-cache/`、`data/`）
都在宿主机该目录下，重建容器不会丢失，也不会产生新的镜像层。

模型下载（示例）：

```bash
# Chinese-CLIP 首次启动会自动下载到 hf-cache
# YOLO 权重放到 models/yolo11s-goods.pt
# PaddleOCR 首次启动会自动下载到 paddle-cache
```

> 模型权重不要提交 Git；`.gitignore` 已排除 `models/*`。

---

## 3. 启动真实服务

前置条件：

```bash
# 1Panel 默认创建的外部网络，必须先存在
docker network ls | Select-String 1panel-network    # Linux: docker network ls | grep 1panel-network
```

> `docker-compose.yml` 不再创建 `goodser-internal`，而是直接加入外部网络 `1panel-network`。
> 后端容器（Go-Backend-Core）也必须加入 `1panel-network`，之后才能用
> `GOODSER_VISION_URL=http://goodser-vision:8000` 访问。
>
> 如果后端不在 Docker 网络里（例如 dev 跨主机访问），宿主机端口已固定映射为：
>
> ```text
> 0.0.0.0:58000 -> 容器 8000
> ```
>
> 用 `GOODSER_VISION_URL=http://<GPU主机IP>:58000` 访问。
> 如需只允许本机或指定 IP，直接改 `docker-compose.yml` 的 `ports`：
> `"127.0.0.1:58000:8000"` 或 `"10.144.144.10:58000:8000"`。
> 生产后端与视觉容器同属 `1panel-network` 时，用 `http://goodser-vision:8000`，不需要宿主机端口。
> 如果网络不存在，`docker compose up` 会直接报 `network 1panel-network declared as external, but could not be found`。

```bash
cd external/goodser-vision
# 需要改配置时，直接编辑 docker-compose.yml 的 environment
# 不要加 --build：这里直接用官方镜像
docker compose up -d
```

> 首次启动会拉取官方镜像并在 `./deps/venv` 创建继承系统 torch 的 venv 安装业务依赖（transformers、
> ultralytics、paddleocr），可能需要几分钟；之后重启/重建容器都会复用 `./deps`。
> 不要用 `pip --target`：它会忽略镜像自带的 torch，再装一份，导致
> `torch can only be initialized once per process`，CLIP/OCR 都加载失败。
> 代码目录以只读方式挂到 `/app`，所以**改代码后只需
> `docker compose restart goodser-vision`，不需要重建镜像、也不需要 docker cp**。
>
> compose 必须在仓库的 `external/goodser-vision` 目录执行（`./app`、`./scripts` 都相对它）。
>
> 依赖清单变化（`requirements*.txt`）会在下次启动时自动重新安装；
> 想强制重装，删除 `deps/.installed.sha256` 后重启即可。
>
> PaddleOCR 是可选依赖：`paddlepaddle-gpu` 安装失败时服务仍会启动（CLIP/检测可用），
> 日志会打印 `PaddleOCR 依赖安装失败`。GPU 版从官方 cu126 索引安装（cu128 索引的
> wheel 工程名不匹配，pip 会拒绝）。
>
> `docker-compose.yml` 是自包含的，`environment` 里已经给了默认值；
> 要改 VLM Key、OCR、显存等，直接改 compose 的 `environment`。
> 不需要 `.env` / `env_file`，仓库里也不提供 env 文件。
>
> 没有 GPU 或想用 CPU 版 Paddle：默认就是 CPU 版。想试 GPU OCR 时改：
>
> ```yaml
>       PADDLE_REQUIREMENTS: "requirements-real-cpu.txt"
> ```
>
> 改完 `docker compose up -d` 即会重装依赖（因为清单变了）。

GPU / PyTorch 兼容性检查：

```bash
docker compose run --rm --entrypoint python goodser-vision scripts/check_runtime.py
```

看到 `device capability: (12, 0)` 且 `torch arch list` 包含 `sm_120` 即可。

查看状态：

```bash
docker compose ps
docker logs -f goodser-vision
curl -s http://127.0.0.1:58000/healthz
curl -s http://127.0.0.1:58000/v1/models
```

预期：

```json
{"status":"ok","embedder":"clip-v1","detector":"yolo-v1","device":"cuda"}
```

### 3.1 预下载 Chinese-CLIP 与离线启动

容器没有外网时，先把模型下到宿主机 `./models`（对应容器 `/app/models`）。
依赖在 `./deps` 装好之后，直接用容器里的 Python 下载即可（不需要额外镜像）：

```bash
cd external/goodser-vision
mkdir -p models

docker exec -e HF_HUB_OFFLINE=0 -e TRANSFORMERS_OFFLINE=0 \
  -e HF_ENDPOINT=https://hf-mirror.com \
  goodser-vision /app/deps/venv/bin/python -c \
  "from huggingface_hub import snapshot_download; snapshot_download('OFA-Sys/chinese-clip-vit-base-patch16', cache_dir='/app/models')"
```

确认缓存：

```bash
ls models/models--OFA-Sys--chinese-clip-vit-base-patch16/snapshots
```

compose 默认 `HF_HUB_OFFLINE=1`、`TRANSFORMERS_OFFLINE=1`，启动只读本地缓存，不会联网。
如果模型没缓存，会快速回退 fallback，端口仍然可用。

> 必须使用 `--cache-dir` 的 HF 缓存布局，不要用 `--local-dir`。
> 容器里跑需要带 `/app/deps/venv/bin/python`（上面命令已用）；
> 如果默认网络也不通，用 `-e HTTPS_PROXY=...` 或配置宿主机代理。

---

## 4. 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `DEVICE` | `cuda` | `cuda` / `cpu` |
| `GOODSER_VISION_EMBEDDER` | `clip` | `fallback` / `clip` |
| `GOODSER_VISION_DETECTOR` | `yolo` | `fallback` / `yolo` |
| `GOODSER_VISION_EMBED_DIM` | `512` | 与数据库向量维度一致 |
| `GOODSER_VISION_MAX_CONCURRENCY` | `1` | 真实模型建议 1–2 |
| `GOODSER_VISION_MAX_IMAGE_SIDE` | `1920` | 检测输入最长边 |
| `GOODSER_VISION_MODEL_DIR` | `/app/models` | YOLO 权重目录 |
| `GOODSER_VISION_DEPS_DIR` | `/app/deps` | 依赖安装目录（对应宿主机 `./deps`） |
| `PADDLE_REQUIREMENTS` | `requirements-real-cpu.txt` | 默认 CPU 版 Paddle；GPU 版见下文 |
| `HF_ENDPOINT` | `https://hf-mirror.com` | HuggingFace 国内镜像 |
| `HF_HUB_OFFLINE` / `TRANSFORMERS_OFFLINE` | `1` | 只读本地模型缓存 |
| `HF_HOME` | `/app/hf-cache` | Chinese-CLIP 缓存 |
| `PADDLEOCR_HOME` | `/app/paddle-cache` | PaddleOCR 缓存 |
| `GOODSER_VISION_WARMUP` | `1` | 启动预热 |
| `GOODSER_VISION_IDLE_UNLOAD_SECONDS` | `0` | 不活跃卸载秒数；0=常驻不卸载 |
| `GOODSER_VISION_IDLE_CHECK_SECONDS` | `30` | 空闲扫描间隔 |
| `GOODSER_VISION_GPU_MEMORY_FRACTION` | `0.5` | 视觉服务显存上限比例（16GB → 8GB） |
| `GOODSER_VISION_GPU_HEADROOM_MB` | `1024` | 预留显存，低于阈值拒绝新请求 |
| `GOODSER_VISION_VLM_ENABLED` | `0` | 是否启用 VLM 复核 |
| `GOODSER_VISION_VLM_MODE` | `auto` | `auto` / `primary` / `backup` |
| `GOODSER_VISION_VLM_COOLDOWN_SECONDS` | `60` | 主失败后的冷却秒数 |
| `GOODSER_VISION_VLM_PROVIDER` | `disabled` | `disabled` / `newapi`（旧单槽位） |
| `GOODSER_VISION_VLM_BASE_URL` | — | 旧单槽位地址 |
| `GOODSER_VISION_VLM_API_KEY` | — | 旧单槽位 Key |
| `GOODSER_VISION_VLM_MODEL` | — | 旧单槽位模型 |
| `GOODSER_VISION_VLM_MAX_IMAGE_SIDE` | `1280` | 传给 VLM 的图片最长边 |
| `GOODSER_VISION_VLM_PRIMARY_ENABLED` | `0` | 主槽位开关 |
| `GOODSER_VISION_VLM_PRIMARY_PROVIDER` | `disabled` | 主槽位协议，通常 `newapi` |
| `GOODSER_VISION_VLM_PRIMARY_BASE_URL` | — | 主槽位 New API 地址 |
| `GOODSER_VISION_VLM_PRIMARY_API_KEY` | — | 主槽位 New API Token |
| `GOODSER_VISION_VLM_PRIMARY_MODEL` | — | 主槽位模型名 |
| `GOODSER_VISION_VLM_BACKUP_ENABLED` | `0` | 备槽位开关 |
| `GOODSER_VISION_VLM_BACKUP_PROVIDER` | `disabled` | 备槽位协议 |
| `GOODSER_VISION_VLM_BACKUP_BASE_URL` | — | 备槽位 New API 地址 |
| `GOODSER_VISION_VLM_BACKUP_API_KEY` | — | 备槽位 Key |
| `GOODSER_VISION_VLM_BACKUP_MODEL` | — | 备槽位模型名 |
| `GOODSER_VISION_OCR_ENABLED` | `1` | 是否启用 OCR |
| `GOODSER_VISION_OCR_DEVICE` | `cpu` | `cpu` / `gpu` / `auto`；GPU 版 Paddle 可用时可切 `gpu` |
| `GOODSER_VISION_OCR_LANG` | `ch` | PaddleOCR 语言 |

> 显存比例通过 `torch.cuda.set_per_process_memory_fraction` 限制；实际占用仍需压测。
> VLM 默认关闭；启用时通过 OpenAI 兼容接口调用，不在本进程加载 7B 权重。

### 4.1 模型常驻、预热与空闲卸载

- 启动时加载并预热：Chinese-CLIP、YOLO、PaddleOCR。
- 常驻单例：请求复用同一份模型，不再每次 `from_pretrained` / `YOLO(...)`。
- `GOODSER_VISION_IDLE_UNLOAD_SECONDS=0`：所有已加载模型常驻，不卸载（推荐高频使用）。
- 设置为 `>0`：超过该秒数无请求时释放模型显存；下一次请求会重新加载。
- `GOODSER_VISION_MAX_CONCURRENCY=1`：连续高频时排队，避免重复分配显存。
- 不要多 worker：`uvicorn --workers 1`，否则每个 worker 复制一份模型。

### 4.2 VLM 复核

VLM = Vision Language Model，能看图 + 文本并输出判断/描述。适合：

- 识别低置信度时复核 Top-K 候选；
- 读取包装/标签文字；
- 判断同系列不同角色是否混淆。

启用方式（New API 主/备双槽位）：

```env
GOODSER_VISION_VLM_ENABLED=1

# 主
GOODSER_VISION_VLM_PRIMARY_ENABLED=1
GOODSER_VISION_VLM_PRIMARY_PROVIDER=newapi
GOODSER_VISION_VLM_PRIMARY_BASE_URL=http://new-api:3000/v1
GOODSER_VISION_VLM_PRIMARY_API_KEY=<New API Token A>
GOODSER_VISION_VLM_PRIMARY_MODEL=deepseek-v4.1-flash

# 备
GOODSER_VISION_VLM_BACKUP_ENABLED=1
GOODSER_VISION_VLM_BACKUP_PROVIDER=newapi
GOODSER_VISION_VLM_BACKUP_BASE_URL=http://new-api:3000/v1
GOODSER_VISION_VLM_BACKUP_API_KEY=<New API Token B>
GOODSER_VISION_VLM_BACKUP_MODEL=<备用视觉模型名>
```

说明：

- 主/备可以指向同一个 New API，但建议使用不同渠道/Token 或不同模型，避免同一渠道故障时一起失败。
- `goodser-vision` 只填 New API 地址、Token、模型名，不直接接触 opencode/commandcode 订阅 Token。
- `/v1/verify` 先调主；主超时/报错/无结果时自动调备；返回结果里带 `slot=primary|backup`。
- 主备都失败时返回 `503`，**不回退本地模型**。
- 兼容旧单槽位变量：`GOODSER_VISION_VLM_BASE_URL/API_KEY/MODEL` 会作为主槽位默认值。

**VLM 开关策略：**

```env
# 默认关闭
GOODSER_VISION_VLM_ENABLED=0
```

运行时配置（无需重启）：

```bash
# 查看当前主/备配置（不返回密钥明文，只返回 api_key_set）
curl -s http://127.0.0.1:58000/v1/system/vlm

# 设置主/备并启用
curl -X PUT http://127.0.0.1:58000/v1/system/vlm \
  -H 'Content-Type: application/json' \
  -d '{
    "enabled": true,
    "primary": {
      "enabled": true,
      "provider": "newapi",
      "base_url": "http://new-api:3000/v1",
      "model": "deepseek-v4.1-flash",
      "api_key": "<New API Token A>"
    },
    "backup": {
      "enabled": true,
      "provider": "newapi",
      "base_url": "http://new-api:3000/v1",
      "model": "<备用视觉模型名>",
      "api_key": "<New API Token B>"
    }
  }'

# 测试主/备；也可以加 ?slot=primary 或 ?slot=backup
curl -X POST http://127.0.0.1:58000/v1/system/vlm/test

# 临时关闭
curl -X POST http://127.0.0.1:58000/v1/system/vlm \
  -H 'Content-Type: application/json' \
  -d '{"enabled": false}'
```

主/备切换：

```bash
# 自动：主健康走主，主失败/冷却走备
curl -X POST http://127.0.0.1:58000/v1/system/vlm/switch \
  -H 'Content-Type: application/json' -d '{"slot":"auto"}'

# 强制主
curl -X POST http://127.0.0.1:58000/v1/system/vlm/switch \
  -H 'Content-Type: application/json' -d '{"slot":"primary"}'

# 强制备
curl -X POST http://127.0.0.1:58000/v1/system/vlm/switch \
  -H 'Content-Type: application/json' -d '{"slot":"backup"}'
```

- `auto`：主健康 → 主；主失败/超时 → 冷却 `GOODSER_VISION_VLM_COOLDOWN_SECONDS` 秒 → 备
- `primary`：强制主，不自动切备（维护/测试用）
- `backup`：强制备
- 主备都失败 → `/v1/verify` 返回 503

### 4.2.1 OCR 为什么默认 CPU

默认：

```env
GOODSER_VISION_OCR_DEVICE=cpu
PADDLE_REQUIREMENTS=requirements-real-cpu.txt
```

- Paddle 官方 cu126 轮子是在 CUDA 12.6 下编译的，**没有 Blackwell（sm_120）内核**；
  在 50 系显卡上初始化会失败。
- PaddleX 3.x 在一个进程内只能初始化一次，GPU 失败后再切 CPU 会报
  `PDX has already been initialized`，所以默认直接用 CPU 更稳。
- CPU 版 OCR 对单张/少量图片足够（PP-OCRv5 mobile 约 1–2s），且省下 ~3GB CUDA 依赖。

想试 GPU OCR（需要轮子支持当前显卡）：

```env
GOODSER_VISION_OCR_DEVICE=gpu
PADDLE_REQUIREMENTS=requirements-real-gpu.txt
```

先确认 Paddle 轮子的 CUDA 版本与显卡架构匹配，再重启容器。

OCR 语言：

```env
# 默认 ch：中文 + 英文 + 数字
GOODSER_VISION_OCR_LANG=ch

# 纯英文/数字为主，可提高英文识别率
# GOODSER_VISION_OCR_LANG=en

# 日文包装
# GOODSER_VISION_OCR_LANG=japan
```

说明：

- `ch` 是 PaddleOCR 的中英文混合模型，不是只认中文。
- 数字、英文编码、中文名称都在同一模型内识别。
- 编码类文本容易混淆：`O/0`、`I/1`、`S/5`、`B/8`、`Z/2`，需要后端做格式校验和字符纠正。
- 小字/反光/遮挡会降低准确率；建议对裁剪图适当放大，并使用 PP-OCRv4/v5 server 模型。
- 若中英文都需要最高准确率，可后续加载 `ch` + `en` 双模型合并；当前单 `ch` 模型对首期足够，且更省显存。
- 代码同时兼容 PaddleOCR 2.x（`use_gpu`/`show_log` + `[[box,(text,score)]]`）与 3.x（`device` + `rec_texts`/`rec_polys`），安装哪个版本都能跑。

> PaddlePaddle 的 GPU 支持与 PyTorch 的 CUDA 支持是两套体系；PyTorch 2.10+cu128 可用不代表 Paddle GPU 可用。

- 配置持久化到 `data/vlm.json`（权限尽量 0600），密钥不会通过 API 回显。
- VLM 关闭/未配置/主备均不可用时，`/v1/verify` 返回 `503`，不会加载本地模型。
- `/v1/analyze`、`/v1/segment`、图鉴切割不依赖 VLM。
- 前端/Android 把 VLM 复核当作“可选增强”：失败时继续人工确认。
- 如果 New API 渠道不支持图片输入，保持关闭即可；主识别链路仍走 CLIP + YOLO + OCR + 人工复核。

调用：

```bash
curl -X POST http://127.0.0.1:58000/v1/verify \
  -F image=@samples/item.jpg \
  -F prompt="判断图中商品是否与候选一致" \
  -F candidates='[{"product_id":"p1","name":"徽章 A","score":0.82}]'
```

### 4.3 显存监控

```bash
curl -s http://127.0.0.1:58000/v1/system/status
curl -s http://127.0.0.1:58000/metrics
```

`/v1/system/status` 返回：

- 每个模型的 `loaded` / `last_used` / `device`
- `vram.used_bytes` / `free_bytes` / `total_bytes`
- `torch_allocated` / `torch_reserved`
- 空闲卸载配置

`/metrics` 暴露：

```text
goodser_vision_model_loaded{model="embedder"} 1
goodser_vision_model_loaded{model="detector"} 1
goodser_vision_model_loaded{model="ocr"} 1
goodser_vision_model_loaded{model="vlm"} 0
goodser_vision_gpu_memory_bytes{state="used"} ...
goodser_vision_gpu_memory_bytes{state="free"} ...
goodser_vision_gpu_memory_bytes{state="total"} ...
```

> PaddleOCR 的显存不完全计入 `torch_allocated`；请以 `used/free/total` 与 `nvidia-smi` 为准。

---

## 5. 接入 Go 后端

后端通过 `GOODSER_VISION_URL` 调用视觉服务：

```env
GOODSER_VISION_URL=http://127.0.0.1:58000
```

如果后端也跑在 Docker 同一网络：

```env
GOODSER_VISION_URL=http://goodser-vision:8000
```

> 端口说明：
> - 容器内固定 **8000**；生产后端走 `1panel-network` 用 `http://goodser-vision:8000`。
> - 宿主机映射默认 **58000**；后端不在 Docker 网络时用 `http://127.0.0.1:58000`。
> - dev 跨主机用 `http://<GPU主机IP>:58000`，并确保 `GOODSER_VISION_BIND` 不是 `127.0.0.1`。

验证：

```bash
curl -s http://127.0.0.1:29095/api/v1/health/modules
# 应包含 goodser-catalog
```

图鉴切割调用链：

```text
Web/Android
  -> POST /api/v1/goodser-catalog/catalog-images/:id/segment
  -> goodser-catalog 下载原图
  -> POST http://goodser-vision:8000/v1/segment
  -> 返回 boxes + crops(data URL)
  -> 上传裁剪图到 RustFS
  -> 写 zzz_goodser_catalog_items
```

> 上传原图需要 RustFS/S3；未启用时可先用 `image_url` 添加外链图片做联调。

---

## 6. GPU 共享建议（16GB）

| 服务 | 预算 |
|---|---:|
| 视觉服务（YOLO + CLIP + OCR） | 5–6GB |
| 视觉服务 VLM（可选 3B 4bit） | +3–4GB |
| embedding / TTS | 剩余 8GB |
| 显存余量 | ≥1GB |

策略：

1. `GOODSER_VISION_GPU_MEMORY_FRACTION=0.5`。
2. `GOODSER_VISION_MAX_CONCURRENCY=1`，排队而不是并发抢显存。
3. VLM 懒加载，空闲卸载。
4. 启动/推理记录 `nvidia-smi` 与 `/metrics`。
5. 压测 30 分钟显存不增长才上线。

---

## 7. 常见问题

| 现象 | 处理 |
|---|---|
| `no CUDA-capable device` | 检查 NVIDIA Container Toolkit / `--gpus all` |
| `/healthz` 正常但 `/v1/embed` 很慢 | 首次加载模型；看日志与 GPU 利用率 |
| `CUDA out of memory` | 降低并发、提高 headroom、关闭 VLM |
| 图鉴切割返回单框 | detector 仍是 fallback；确认 `GOODSER_VISION_DETECTOR=yolo` 且权重存在 |
| 上传原图失败 | RustFS/S3 未启用；先配置存储或用 `image_url` |
| 识别 Top-K 为空 | 商品/图鉴向量尚未回填；先跑索引重建 |
| 视觉服务重启后显存未释放 | 检查是否有旧容器占用 GPU；`nvidia-smi` |

---

## 8. 回滚

```bash
# 停掉真实模型，退回 fallback（不删除依赖和模型缓存）
docker compose down
DEVICE=cpu GOODSER_VISION_EMBEDDER=fallback GOODSER_VISION_DETECTOR=fallback \
GOODSER_VISION_OCR_ENABLED=0 GOODSER_VISION_WARMUP=0 \
  docker compose up -d
```

或者直接 `docker compose down` 停掉，Go 后端把 `GOODSER_VISION_URL` 指回 fallback 或直接停用图鉴切割；商品/图鉴数据不受影响。
