# 制香作坊湿度监控系统 (JOSS)

制香作坊线香阴干和烘干过程的湿度监控系统。

## 系统架构

```
joss-agent (Python) → joss-core (Go + MySQL) → joss-ui (Vue3)
    ↓                       ↓                       ↓
模拟湿度传感器          数据存储与API          实时监控界面
```

## 模块说明

### 1. joss-agent - 数据采集端

模拟多路湿度传感器，定时发送晾香房不同高度的空气湿度数据。

**启动方式：**
```bash
cd joss-agent
pip install -r requirements.txt
python main.py
```

**环境变量：**
- `JOSS_CORE_URL`: 后端服务地址 (默认: http://localhost:8080)
- `SEND_INTERVAL`: 发送间隔秒数 (默认: 5)

### 2. joss-core - 后端服务

Go 语言编写的后端服务，接收传感器数据并存储到 MySQL 数据库。

**启动方式：**
```bash
cd joss-core
go mod download
go run main.go
```

**环境变量：**
```bash
DB_HOST=localhost
DB_PORT=3306
DB_USER=root
DB_PASSWORD=password
DB_NAME=joss_db
SERVER_PORT=8080
HUMIDITY_THRESHOLD=70.0
```

**API 接口：**
- `POST /api/humidity` - 上传湿度数据
- `GET /api/humidity/latest` - 获取最新湿度数据
- `GET /api/humidity/history?shelfId=xxx&level=xxx` - 获取历史数据

### 3. joss-ui - 前端监控界面

Vue3 编写的实时监控界面，显示每个货架各层的湿度数据。

**启动方式：**
```bash
cd joss-ui
npm install
npm run dev
```

**功能特性：**
- 实时显示每个货架各层（低、中、高）的湿度数据
- 湿度超过 65% 显示黄色警告
- 湿度超过 70% 闪红灯报警
- 顶部状态栏显示系统状态和异常数量

## 快速启动

### 方式一：无需数据库（演示模式）

1. 启动后端服务：
```bash
cd joss-core
go run main.go
```

2. 启动数据采集端（新终端）：
```bash
cd joss-agent
pip install -r requirements.txt
python main.py
```

3. 启动前端（新终端）：
```bash
cd joss-ui
npm install
npm run dev
```

4. 打开浏览器访问: http://localhost:3000

### 方式二：使用 MySQL 数据库

1. 创建数据库：
```sql
CREATE DATABASE joss_db CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

2. 设置环境变量后启动后端服务

3. 其余步骤同上

## 阈值说明

- **正常**: 湿度 < 65%，绿色显示
- **警告**: 65% ≤ 湿度 < 70%，黄色显示
- **异常**: 湿度 ≥ 70%，红色闪烁报警
