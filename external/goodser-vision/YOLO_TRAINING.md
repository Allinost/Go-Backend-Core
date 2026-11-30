# 训练 yolo11s-goods.pt（谷子检测权重）

> 目标：让视觉服务从「整图单框」升级为「一张图多个谷子各自出框」。
> 权重放置路径固定为 `models/yolo11s-goods.pt`，容器内 `/app/models/yolo11s-goods.pt`。

---

## 1. 先明确模型负责什么

YOLO 只负责 **“画面里哪里有谷子”**，不负责“这是哪款谷子”。

- 单类检测：`goods`（或 `merch`）。
- “是哪款、和库里哪个商品相似”仍然交给 CLIP + Top-K。

这样标注成本最低，后续加新商品也不用重训检测模型。

---

## 2. 数据要求

| 项 | 建议 |
|---|---|
| 数量 | 起步 100 张 / 300+ 框；正式 300–500 张 |
| 场景 | 桌面平铺、手持、收纳盒、叠放、弱光、反光、遮挡各来一些 |
| 每张目标数 | 1–10 个；特意收集一些“多谷子同框” |
| 背景 | 白桌、木桌、床单、地毯、海报底、透明袋等 |
| 角度 | 正拍、斜 30–60°、局部特写 |
| 负样本 | 10–20 张“没有谷子”的照片，标签文件留空（YOLO 会当背景） |
| 划分 | train : val ≈ 8 : 2 |

> 不要直接用商品主图/白底图训练。主图没有真实背景和透视，模型到现场会失效。
> 主图可以用来做合成数据补量，但最终要以真实拍摄为主。

---

## 3. 标注

工具任选：`labelImg`、`Label Studio`、`CVAT`、`Roboflow`。

规范：

1. 框住 **单个谷子本体**（含少量边缘，不含大面积桌面）。
2. 被遮挡超过 70% 的目标不标。
3. 同类目标统一标签 `goods`，不要按角色/系列分标签。
4. 导出 **YOLO 格式**：每张图对应一个 `.txt`，每行 `class cx cy w h`（归一化 0–1）。

---

## 4. 目录结构

```text
external/goodser-vision/training/yolo/
├── dataset.yaml
├── images/
│   ├── train/*.jpg
│   └── val/*.jpg
└── labels/
    ├── train/*.txt
    └── val/*.txt
```

`dataset.yaml` 已放在同目录：

```yaml
path: /app/training/yolo
train: images/train
val: images/val
names:
  0: goods
```

> `images/`、`labels/`、`runs/` 已加入 `.gitignore`，原始照片和训练产物不要提交。

---

## 5. 训练

在 L1MATX26 上，复用已经装好的依赖（`./deps/venv` 里有 ultralytics 和 torch），
用一个临时容器跑训练，不要占用正在服务的容器：

```bash
cd /path/Go-Backend-Core/external/goodser-vision

docker run --rm --gpus all --shm-size=4g \
  -v "$PWD:/app" -w /app \
  pytorch/pytorch:2.10.0-cuda12.8-cudnn9-runtime \
  /app/deps/venv/bin/yolo detect train \
    data=/app/training/yolo/dataset.yaml \
    model=yolo11s.pt \
    imgsz=1280 \
    epochs=120 \
    batch=8 \
    device=0 \
    project=/app/training/yolo/runs \
    name=goods
```

说明：

- `yolo11s.pt` 会自动从 ultralytics 下载（需要外网/mirror）。
- 16GB 显存下 `imgsz=1280 batch=8` 一般够用；OOM 就降到 `batch=4` 或 `imgsz=1024`。
- 训练时视觉服务可以先停掉，避免抢显存：
  `docker compose stop goodser-vision`，训练完再 `up -d`。
- 数据少时加 `patience=30` 早停即可。

---

## 6. 评估

```bash
docker run --rm --gpus all -v "$PWD:/app" -w /app \
  pytorch/pytorch:2.10.0-cuda12.8-cudnn9-runtime \
  /app/deps/venv/bin/yolo detect val \
    model=/app/training/yolo/runs/goods/weights/best.pt \
    data=/app/training/yolo/dataset.yaml \
    imgsz=1280
```

关注：

- `mAP50` ≥ 0.85 可用；≥ 0.92 较好。
- 重点看 **漏检**（数量少报）和 **重复框**（同一谷子两个框）。
- 用真实拍摄的 10–20 张做人工回归，别只看 val 指标。

---

## 7. 部署

```bash
cd /path/Go-Backend-Core/external/goodser-vision
cp training/yolo/runs/goods/weights/best.pt models/yolo11s-goods.pt
docker compose restart goodser-vision
```

验证：

```bash
curl -s http://127.0.0.1:58000/v1/models
# detector 的 version 应变成 0.2.0:loaded

# 用一张多谷子照片测试
curl -s -X POST http://127.0.0.1:58000/v1/segment -F image=@samples/multi.jpg
```

返回 `boxes` 数量 > 1 就说明多目标检测生效；之后识别、图鉴切割都会自动用上。

---

## 8. 常见问题

| 现象 | 处理 |
|---|---|
| 只出 1 个框 | 权重没生效（路径不对/未重启）；或训练数据几乎没有多目标同框 |
| 到处乱框 | 负样本太少；标注框过大包含桌面 |
| 小目标漏检 | 提高 `imgsz`（1280 或 1536）、增加远景照片 |
| 同类重叠只出 1 个 | 增加叠放/遮挡样本，必要时调低 `conf`/`iou` |
| 换新商品后漏检 | 检测是「谷子」单类，正常不需要重训；若新品类差异大，补 50 张再训 |

> 合成数据快速起步：把 32 张商品主图按随机缩放/旋转贴到随机背景上，
> 自动生成框和标签，可先训一版验证链路；正式上线仍建议补真实拍摄。
