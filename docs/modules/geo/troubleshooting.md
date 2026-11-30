# 自部署 OSM 故障排查

## 1. Tile Server 日志出现

```text
Received request for map layer default which failed to load
```

含义：Apache/mod_tile 已经在运行，但 renderd 没有成功加载 `default` 图层的 style / 导入数据。

### 常见原因

1. **导入没有完成**
   - `/data/database` 里只有 `postgres/`，没有 `planet-import-complete` 标记。
2. **PBF 没有挂载或路径不对**
   - 容器内看不到 `/data/region.osm.pbf`。
3. **导入中途退出**
   - 内存不足、磁盘不足、权限问题。
4. **run 模式启动过早**
   - import 还没结束就切到 run，renderd 找不到 style。

### 检查命令

```bash
docker exec tile-server ls -lh /data/region.osm.pbf
docker exec tile-server ls -lh /data/database
docker exec tile-server ls -lh /data/database/planet-import-complete
```

正常导入完成后，`/data/database` 应包含：

```text
planet-import-complete
postgres/
```

### 重新导入

```bash
docker compose stop tile-server
docker compose run --rm tile-server import
```

导入时间取决于 PBF 大小，期间不要切到 run。导入完成后：

```bash
docker exec tile-server ls -lh /data/database/planet-import-complete
docker compose up -d tile-server
```

`command` 保持：

```yaml
command: run
```

### 导入报 `role "renderer" already exists`

原因：`tile-db` 卷里已经有一个**未完成导入**的 PostgreSQL 数据目录。再次执行 import 时，脚本会重新 `createuser renderer`，角色已存在就报错。

处理方式：清空 tile 专用卷后重新导入。

```bash
# 1. 找到 compose 项目名和 tile 卷
docker compose ls
docker volume ls | grep tile-db

# 2. 停掉 tile 容器
docker compose stop tile-server
docker compose rm -f tile-server

# 3. 只删除 tile 卷，不要用 docker compose down -v（会连 nominatim-db 一起删）
docker volume rm <project>_tile-db

# 4. 重新导入
docker compose run --rm tile-server import

# 5. 确认导入标记
docker compose run --rm tile-server sh -c 'ls -lh /data/database/planet-import-complete'

# 6. 启动
docker compose up -d tile-server
```

> 如果只是 `createuser` 报错但 `planet-import-complete` 已经存在，说明导入可能已完成，可以先验证瓦片；否则按上面重置。

如果删除卷后仍然报 `role "renderer" already exists`，说明角色在另一个数据目录里。可以直接在 tile 数据库内重置：

```bash
# 确认 tile-server 容器已停止
docker compose stop tile-server
docker compose rm -f tile-server
docker ps -a | grep tile-server

# 进入导入用的 PostgreSQL，删除旧库和角色
docker compose run --rm tile-server sh -c '
set -e
service postgresql start
su postgres -c "psql -v ON_ERROR_STOP=1 -c \"DROP DATABASE IF EXISTS gis;\""
su postgres -c "psql -v ON_ERROR_STOP=1 -c \"DROP ROLE IF EXISTS renderer;\""
'

# 再重新导入
docker compose run --rm tile-server import
```

先确认数据库名：

```bash
docker compose run --rm tile-server sh -c '
service postgresql start
su postgres -c "psql -l"
'
```

常见库名是 `gis`；如果实际不是，把上面的 `gis` 替换成实际库名。

> 不要在 `tile-server` run 容器还在运行时，同时用另一个临时容器执行 import；两个 PostgreSQL 会争用同一个数据目录。先 `stop` 再 `run --rm import`。

### 如果导入仍然失败

查看完整日志：

```bash
docker logs --tail 300 tile-server
```

重点看：

- `No space left on device`
- `Killed` / OOM
- `permission denied`
- `region.osm.pbf: No such file`
- `osm2pgsql` / `renderd` / `mapnik` 错误

> 导入期间执行 `docker compose stop tile-server` 后，容器 DNS 名称 `tile-server` 会暂时消失；`/api/v1/geo/tile-status` 报 `no such host` 属正常，导入完成并 `up -d` 后恢复。

导入完成后可通过后端确认：

```bash
GET /api/v1/geo/tile-status
# {"ready":true,"status_code":200,...}
```

如果数据库处于半初始化状态，且确认可以重建：

```bash
docker compose stop tile-server
docker volume rm <project>_tile-db
docker compose run --rm tile-server import
docker compose up -d tile-server
```

> 注意：`tile-db` 是本项目的瓦片数据库卷；不要误删 `nominatim-db`。

## 1.1 外部数据下载慢 / 失败（water polygons 等）

`overv/openstreetmap-tile-server` 在 osm2pgsql 之后会调用 `get-external-data.py` 下载：

```text
simplified-water-polygons-split-3857.zip
water-polygons-split-3857.zip
antarctica-icesheet-polygons-3857.zip
antarctica-icesheet-outlines-3857.zip
ne_110m_admin_0_boundary_lines_land.zip
```

前四个来自：

```text
https://osmdata.openstreetmap.de/download/
```

第五个来自 Natural Earth（S3）。

国内直连可能很慢或超时。先在宿主机测试：

```bash
curl -I --max-time 20 \
  https://osmdata.openstreetmap.de/download/simplified-water-polygons-split-3857.zip
```

如果慢/失败，给 import 容器加代理：

```bash
# 代理在宿主机 7890 端口，使用 host 网络让容器访问 127.0.0.1
docker compose run --rm --network host \
  -e HTTP_PROXY=http://127.0.0.1:7890 \
  -e HTTPS_PROXY=http://127.0.0.1:7890 \
  -e NO_PROXY=localhost,127.0.0.1 \
  tile-server import
```

如果代理在另一台机器：

```bash
docker compose run --rm \
  -e HTTP_PROXY=http://<proxy-host>:7890 \
  -e HTTPS_PROXY=http://<proxy-host>:7890 \
  tile-server import
```

> 外部数据下载发生在 osm2pgsql 之后。不要等它超时才处理；否则前面的 OSM 导入可能白跑。

离线环境可预下载 5 个文件，用本地 HTTP 服务提供，并替换 `external-data.yml` 中的 URL；参考 Overv 项目 issue #378。

### 能不能直接把 zip 放进目录，跳过下载？

**不能。**

`get-external-data.py` 的循环逻辑是：

```python
workingdir = os.path.join(data_dir, name)
shutil.rmtree(workingdir, ignore_errors=True)
os.makedirs(workingdir, exist_ok=True)
...
download = s.get(source["url"], headers=headers)
download.raise_for_status()
...
zipfile.ZipFile(io.BytesIO(download.content))
```

它每次都会：

1. 删除并重建 `/data/style/data/<表名>` 工作目录；
2. 按 `external-data.yml` 里的 `url` 重新请求；
3. 用响应内容解压。

所以把 zip 预先放到 `/data/style/data` **不会生效**。必须让 `url` 指向本地 HTTP，或者改脚本读本地文件。

最省事的做法：

```bash
# 宿主机提供文件
cd /opt/osm-external
python3 -m http.server 8000
```

然后把 `external-data.yml` 的 URL 改成：

```yaml
url: http://127.0.0.1:8000/xxx.zip
```

再用自定义镜像或挂载方式替换容器里的 `external-data.yml`，最后：

```bash
docker compose run --rm --network host tile-server import
```

### BadZipFile / File is not a zip file

日志里出现：

```text
Download complete (4046513 bytes)
BadZipFile: File is not a zip file
```

`simplified-water-polygons-split-3857.zip` 正常约 **23,727,359 字节**。只有 4MB 说明下载被截断，`get-external-data.py` 没有校验 `Content-Length`，把半截文件当成 zip 解压。

检查容器内文件头：

```bash
docker exec tile-server sh -c '
  ls -lh /data/style/data/simplified-water-polygons-split-3857.zip
  od -An -tx1 -N8 /data/style/data/simplified-water-polygons-split-3857.zip
'
```

- `50 4b 03 04`：是 zip，但可能被截断
- `3c 21 44 4f`（`<!DO`）：下载到的是 HTML 错误页

在宿主机验证完整下载：

```bash
curl -L --fail --retry 5 --retry-delay 2 \
  -o /tmp/simplified-water-polygons-split-3857.zip \
  https://osmdata.openstreetmap.de/download/simplified-water-polygons-split-3857.zip

ls -lh /tmp/simplified-water-polygons-split-3857.zip
python3 -m zipfile -t /tmp/simplified-water-polygons-split-3857.zip
```

大小应为约 `23M`，且 `zipfile -t` 输出 `Done testing`。宿主机下载完整后，用本地 HTTP 方式提供给容器，避免容器网络再次截断。

### 文件下载到哪里

`get-external-data.py` 的调用是：

```bash
python3 /data/style/scripts/get-external-data.py \
  -c /data/style/external-data.yml \
  -D /data/style/data
```

所以 zip 默认下载/解压到 **容器内**：

```text
/data/style/data/
```

不是 `/data/database`，也不是宿主机的 `./data`。

只在宿主机下载**不会自动生效**；必须让容器访问到这些文件：

1. 让容器走代理直接下载（最简单）；
2. 或宿主机起本地 HTTP 服务，把 `external-data.yml` 的 URL 改成 `http://<宿主机IP>:8000/xxx.zip`；
3. 或构建自定义镜像，把改好的 `external-data.yml` 放进镜像。

本地镜像方式：

```dockerfile
FROM overv/openstreetmap-tile-server:2.3.0
COPY external-data.local.yml /home/renderer/src/openstreetmap-carto-backup/external-data.yml
```

```bash
docker build -t osm-tile-local:2.3.0 .
```

把 compose 里 tile-server 的 `image` 临时改成 `osm-tile-local:2.3.0`，再：

```bash
docker compose run --rm --network host tile-server import
```

宿主机本地 HTTP 服务：

```bash
cd /path/to/downloaded-zips
python3 -m http.server 8000
```

`external-data.local.yml` 里的 URL 改成：

```yaml
url: http://127.0.0.1:8000/simplified-water-polygons-split-3857.zip
```

配合 `--network host` 使用。

## 2. 验证瓦片

在容器网络内：

```bash
docker exec tile-server wget -qO- http://127.0.0.1/tile/0/0/0.png | head -c 8 | od -An -tx1
```

或从 Go-Backend-Core 容器：

```bash
wget -qO /tmp/tile.png http://tile-server/tile/0/0/0.png
```

正常应返回 PNG（文件头 `89 50 4e 47`）。

## 3. 通过后端代理验证

浏览器不能直接访问 `tile-server`，走：

```text
GET /api/v1/geo/tiles/0/0/0.png
GET /api/v1/geo/tiles/13/{x}/{y}.png
```

返回 404 表示上游 Tile 还没有准备好；返回 `image/png` 表示代理正常。

## 4. OSRM / Nominatim / Overpass

```bash
# OSRM
wget -qO- 'http://osrm-backend:5000/nearest/v1/driving/116.397,39.909?number=1'

# Nominatim
wget -qO- --header='User-Agent: go-backend-core-geo/1.0' \
  'http://nominatim:8080/search?q=北京&format=jsonv2&limit=1'

# Overpass
wget -qO- --post-data='[out:json];node(39.90,116.39,39.91,116.40);out 1;' \
  'http://overpass-api/api/interpreter'
```
