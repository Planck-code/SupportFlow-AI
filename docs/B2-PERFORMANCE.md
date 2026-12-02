# B2 工单查询与基础统计实测

2026-12-02，Windows amd64，Intel Core i5-12500H。本机独立回环 MySQL 8.0.26、InnoDB、128 MiB buffer pool，Go 1.27.0。项目 Compose 使用 MySQL 8.4.13，不同版本和数据分布可能产生不同计划。原开发库与 A4 演示库均未参与测试。

## 方法与复现

从仓库根目录运行以下命令。宿主机需要 Go、Node/npm、PowerShell 7.3+、Docker 和 Edge 或 Chrome。脚本启动随机名称的独立容器，自动分配回环端口，结束时清理容器及匿名卷。设 `E2E_BROWSER=chrome` 可选择 Chrome。

```powershell
$env:E2E_BROWSER = 'chrome'
pwsh -NoProfile -File ./scripts/test-b2.ps1 -Benchmark
```

本次使用本机 MySQL 独立数据目录。已有独占空测试库时，也可配置 DB_HOST、DB_PORT、DB_USER、DB_PASSWORD 和 TEST_DATABASE_NAME（以 _test 结尾，区别于 DB_NAME），直接执行以下基准。测试只在核验空库后运行，结束时回收本次创建的表。

```powershell
foreach ($n in 1000,10000,100000) {
    $env:B2_ROWS = "$n"
    go test -count=1 -v -timeout 12m -tags='integration,b2bench' -run '^TestB2Benchmark$' ./tests/integration
    if ($LASTEXITCODE) { throw 'benchmark failed' }
}
```

数据生成和测量入口为 `tests/integration/b2_bench_test.go`。在版本 5 创建 100 个用户、20 个客服，按序号与不同字段后缀计算 CRC32，分配分类、请求人、状态、负责人及 20,000 个时间槽。每批最多 1,000 张，支持 1,000～1,000,000 张。10 万张合成工单中有 22,015 张 open（未分配）、29,965 张 in_progress、17,933 张 resolved、30,087 张 closed。四类工单均有样本，同秒记录以 ID 排序。

基准 SQL 与 Repository 的列表字段、WHERE、排序和 LIMIT 对应，队列使用单独的五字段投影。每个规模先运行 v5，再在同一数据集应用真实 v6 迁移。每阶段执行 ANALYZE TABLE 与 SHOW INDEX，逐查询核对迁移前后所有结果行及顺序，聚合行按状态对齐。每个场景用单连接预热 3 次再计时 20 次，中位数取中间两次均值，P95 取第 19 个样本。计时包括本地 SQL 往返和客户端读取结果。执行计划内的 actual time 是单次服务端测量。旧卡片的 SQL 工作量按四个 COUNT 和四个摘要 SELECT 串行测量，浏览器原本并发发 HTTP，请勿将表中差值当作页面延迟。未测 HTTP 延迟分位数或吞吐量。

## 结果

单位为毫秒，每格为中位数 / P95。客户端单次样本受 Windows 计时粒度影响，原始输出中的 0.000 以“低于分辨率”表示；服务器的 EXPLAIN ANALYZE 可查看亚毫秒查询。计时先后和缓存热度可能引入波动。

| 工单数 | 场景 | v5 | v6 |
|---:|---|---:|---:|
| 1,000 | admin-page | 0.575 / 0.639 | 低于分辨率 / 0.563 |
| 1,000 | admin-deep | 0.634 / 0.856 | 0.688 / 1.051 |
| 1,000 | old-four-cards | 2.425 / 3.074 | 2.138 / 2.505 |
| 1,000 | stats-all | 0.255 / 0.540 | 低于分辨率 / 0.762 |
| 10,000 | admin-page | 4.059 / 4.788 | 低于分辨率 / 0.553 |
| 10,000 | admin-deep | 8.864 / 10.157 | 9.563 / 11.061 |
| 10,000 | old-four-cards | 14.015 / 15.012 | 2.919 / 3.487 |
| 10,000 | stats-all | 1.628 / 2.580 | 1.714 / 1.812 |
| 100,000 | requester-count | 低于分辨率 / 0.664 | 低于分辨率 / 0.538 |
| 100,000 | requester-page | 0.513 / 0.529 | 低于分辨率 / 0.528 |
| 100,000 | agent-count | 0.555 / 1.064 | 0.662 / 0.739 |
| 100,000 | agent-page | 6.003 / 9.195 | 0.720 / 1.172 |
| 100,000 | agent-state-count | 0.503 / 0.815 | 0.502 / 1.087 |
| 100,000 | agent-state-page | 低于分辨率 / 0.735 | 低于分辨率 / 0.740 |
| 100,000 | admin-count | 3.866 / 4.717 | 3.476 / 4.224 |
| 100,000 | admin-page | 37.375 / 39.878 | 低于分辨率 / 0.591 |
| 100,000 | admin-state-count | 4.505 / 5.411 | 4.473 / 5.461 |
| 100,000 | admin-state-page | 35.263 / 40.326 | 0.498 / 0.737 |
| 100,000 | admin-category-count | 17.350 / 18.264 | 17.388 / 19.065 |
| 100,000 | admin-category-page | 33.082 / 33.980 | 低于分辨率 / 0.720 |
| 100,000 | admin-state-category-count | 32.477 / 35.657 | 28.695 / 30.802 |
| 100,000 | admin-state-category-page | 33.475 / 38.421 | 0.630 / 1.024 |
| 100,000 | queue-count | 3.756 / 4.877 | 3.779 / 4.482 |
| 100,000 | queue-page | 低于分辨率 / 0.853 | 0.267 / 0.735 |
| 100,000 | admin-deep | 85.823 / 90.401 | 85.873 / 88.870 |
| 100,000 | stats-all | 13.984 / 14.922 | 14.317 / 15.155 |
| 100,000 | stats-billing | 92.718 / 103.892 | 94.070 / 102.091 |
| 100,000 | stats-agent | 1.031 / 1.681 | 0.873 / 1.355 |
| 100,000 | stats-unassigned | 4.393 / 5.246 | 3.794 / 4.591 |
| 100,000 | old-four-cards | 135.223 / 144.523 | 16.691 / 19.022 |

## 索引选择与计划读法

- 用户按 requester_id 查询时，idx_ticket_requester 的左列固定，后续 created_at、id 可直接反向读取一页。客服同时指定 assignee_id 与 status 时，idx_ticket_assignee 同理。队列指定 status=open 与 assignee_id IS NULL，idx_ticket_queue 的前两列均固定。
- 客服只指定负责人时，idx_ticket_assignee 中的 status 隔在负责人和时间之间，各状态内部有序，但这些记录合在一起还需排序。v5 样本查到 3,919 条再取 20 条。v6 针对同一负责人改扫时间索引，检查 554 条便凑足 20 条。若某客服工单很少，按时间找够一页的成本可能更高。管理员指定单个负责人时具有相同谓词。
- 管理员首页 v5 扫全表再做 top-N 排序，v6 走 idx_ticket_created(created_at,id) 反向取 20 条。状态、分类等低选择性条件也可能从按时间找够一页中受益。仅增加这一条二级索引，代价是额外的 B-tree 页、插入和修改索引列时的维护。写入延迟、索引字节数未测量。
- 无筛选状态聚合扫描以 status 开头的队列索引即可计数，Using index 表示覆盖读取。筛选分类时该索引没有 category，需访问聚簇记录，10 万条中实际有 25,003 条 billing。列表还要取标题等字段，也需回表。精确 COUNT 需要处理全部匹配项，分页 SELECT 可在凑够一页后停止。当前样本未比较额外分类组合索引的读写收益。
- OFFSET 90000 的两个计划均扫描 100,000 行，排序输出 90,020 行，上层跳过 90,000 行再返回 20 行。大量回表时，顺序扫描后排序可能更便宜。Using filesort 表明执行了额外排序，仅凭这个标记不能判断是否落盘。保留 page/page_size 以及 created_at DESC, id DESC。
- 传统 EXPLAIN 中 type 是访问方式（ALL 全表、index 扫索引、ref 等值查找），possible_keys 为可用于行查找的备选，key 为选用索引，key_len 为使用键长度（字节）。仅为排序选择的索引也可能出现在 possible_keys=NULL 的计划中。rows 是估计访问行数，filtered 是估计条件保留百分比，Extra 提供覆盖、额外排序或反向扫描等信息。树形计划中的 actual time 为每次循环首行与末行耗时，rows 为每次循环实际输出行数，loops 为执行次数。读取量需查看子扫描节点，例如深页最上层只返回 20 行。

## 10 万张工单的实际计划

以下按 SQL 列出传统计划和执行树。传统行的列顺序为 id、select_type、table、partitions、type、possible_keys、key、key_len、ref、rows、filtered、Extra。重复出现的旧卡片查询保留在同组。原始 SHOW INDEX 可由上述命令复现。

<details>
<summary>版本 5 · SHOW INDEX、EXPLAIN、EXPLAIN ANALYZE</summary>

```text
[[tickets 0 PRIMARY 1 id A 97968 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 1 requester_id A 101 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 2 created_at A 89369 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 3 id A 97968 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 1 assignee_id A 20 NULL NULL YES BTREE   YES NULL] [tickets 1 idx_ticket_assignee 2 status A 58 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 3 created_at A 95105 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 4 id A 96419 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 1 status A 3 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 2 assignee_id A 62 NULL NULL YES BTREE   YES NULL] [tickets 1 idx_ticket_queue 3 created_at A 86224 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 4 id A 97968 NULL NULL  BTREE   YES NULL]]

requester-count
SELECT COUNT(*) FROM tickets WHERE requester_id=2
[[1 SIMPLE tickets NULL ref idx_ticket_requester idx_ticket_requester 8 const 1010 100 Using index]]
[[-> Aggregate: count(0)  (cost=203.23 rows=1010) (actual time=0.171..0.171 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_requester (requester_id=2)  (cost=102.23 rows=1010) (actual time=0.014..0.142 rows=1010 loops=1)]]

requester-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE requester_id=2 ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_requester idx_ticket_requester 8 const 1010 100 Backward index scan]]
[[-> Limit: 20 row(s)  (cost=353.50 rows=20) (actual time=0.230..0.235 rows=20 loops=1)
    -> Index lookup on tickets using idx_ticket_requester (requester_id=2; iterate backwards)  (cost=353.50 rows=1010) (actual time=0.230..0.233 rows=20 loops=1)]]

agent-count
SELECT COUNT(*) FROM tickets WHERE assignee_id=101
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 7336 100 Using index]]
[[-> Aggregate: count(0)  (cost=1489.54 rows=7336) (actual time=0.615..0.615 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101)  (cost=755.94 rows=7336) (actual time=0.013..0.497 rows=3919 loops=1)]]

agent-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE assignee_id=101 ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_assignee idx_ticket_assignee 9 const 7336 100 Using filesort]]
[[-> Limit: 20 row(s)  (cost=2296.60 rows=20) (actual time=12.843..12.845 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 20 row(s) per chunk  (cost=2296.60 rows=7336) (actual time=12.842..12.844 rows=20 loops=1)
        -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101)  (actual time=0.035..12.183 rows=3919 loops=1)]]

agent-state-count
SELECT COUNT(*) FROM tickets WHERE assignee_id=101 AND status='in_progress'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 75 const,const 1566 100 Using index]]
[[-> Aggregate: count(0)  (cost=318.16 rows=1566) (actual time=0.404..0.404 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101, status='in_progress')  (cost=161.56 rows=1566) (actual time=0.021..0.354 rows=1566 loops=1)]]

agent-state-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE assignee_id=101 AND status='in_progress' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 75 const,const 1566 100 Backward index scan]]
[[-> Limit: 20 row(s)  (cost=548.10 rows=20) (actual time=0.140..0.145 rows=20 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101, status='in_progress'; iterate backwards)  (cost=548.10 rows=1566) (actual time=0.140..0.143 rows=20 loops=1)]]

admin-count
SELECT COUNT(*) FROM tickets
[[1 SIMPLE tickets NULL index NULL idx_ticket_requester 24 NULL 97968 100 Using index]]
[[-> Count rows in tickets  (actual time=2.930..2.930 rows=1 loops=1)]]

admin-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 100 Using filesort]]
[[-> Limit: 20 row(s)  (cost=10317.80 rows=20) (actual time=39.878..39.881 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 20 row(s) per chunk  (cost=10317.80 rows=97968) (actual time=39.877..39.878 rows=20 loops=1)
        -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.035..27.163 rows=100000 loops=1)]]

admin-state-count
SELECT COUNT(*) FROM tickets WHERE status='closed'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=6.005..6.005 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=5046.19 rows=48984) (actual time=0.018..5.072 rows=30087 loops=1)]]

admin-state-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using filesort]]
[[-> Limit: 20 row(s)  (cost=6461.40 rows=20) (actual time=33.250..33.253 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 20 row(s) per chunk  (cost=6461.40 rows=48984) (actual time=33.250..33.251 rows=20 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='closed')  (actual time=0.022..29.587 rows=30087 loops=1)]]

admin-category-count
SELECT COUNT(*) FROM tickets WHERE category='billing'
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 10 Using where]]
[[-> Aggregate: count(0)  (cost=11297.48 rows=9797) (actual time=20.489..20.490 rows=1 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=10317.80 rows=9797) (actual time=0.026..19.750 rows=25003 loops=1)
        -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.024..14.397 rows=100000 loops=1)]]

admin-category-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE category='billing' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 10 Using where; Using filesort]]
[[-> Limit: 20 row(s)  (cost=10317.80 rows=20) (actual time=36.553..36.555 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 20 row(s) per chunk  (cost=10317.80 rows=97968) (actual time=36.552..36.554 rows=20 loops=1)
        -> Filter: (tickets.category = 'billing')  (cost=10317.80 rows=97968) (actual time=0.034..33.082 rows=25003 loops=1)
            -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.032..27.467 rows=100000 loops=1)]]

admin-state-category-count
SELECT COUNT(*) FROM tickets WHERE status='closed' AND category='billing'
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 10 Using where]]
[[-> Aggregate: count(0)  (cost=2542.68 rows=4898) (actual time=30.781..30.782 rows=1 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=2052.84 rows=4898) (actual time=0.126..30.551 rows=7486 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=2052.84 rows=48984) (actual time=0.124..28.943 rows=30087 loops=1)]]

admin-state-category-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' AND category='billing' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 10 Using where; Using filesort]]
[[-> Limit: 20 row(s)  (cost=2052.84 rows=20) (actual time=36.065..36.068 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 20 row(s) per chunk  (cost=2052.84 rows=48984) (actual time=36.065..36.066 rows=20 loops=1)
        -> Filter: (tickets.category = 'billing')  (actual time=0.028..35.033 rows=7486 loops=1)
            -> Index lookup on tickets using idx_ticket_queue (status='closed')  (actual time=0.026..33.355 rows=30087 loops=1)]]

queue-count
SELECT COUNT(*) FROM tickets WHERE status='open' AND assignee_id IS NULL
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 75 const,const 40472 100 Using where; Using index]]
[[-> Aggregate: count(0)  (cost=8216.55 rows=40472) (actual time=5.480..5.480 rows=1 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=4169.35 rows=40472) (actual time=0.022..4.849 rows=22015 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='open', assignee_id=NULL)  (cost=4169.35 rows=40472) (actual time=0.022..3.702 rows=22015 loops=1)]]

queue-page
SELECT id,title,category,priority,created_at FROM tickets WHERE status='open' AND assignee_id IS NULL ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 75 const,const 40472 100 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=5610.20 rows=20) (actual time=0.150..0.155 rows=20 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=5610.20 rows=40472) (actual time=0.149..0.153 rows=20 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='open', assignee_id=NULL; iterate backwards)  (cost=5610.20 rows=40472) (actual time=0.149..0.152 rows=20 loops=1)]]

admin-deep
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets ORDER BY created_at DESC, id DESC LIMIT 20 OFFSET 90000
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 100 Using filesort]]
[[-> Limit/Offset: 20/90000 row(s)  (cost=10317.80 rows=20) (actual time=90.871..90.873 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 90020 row(s) per chunk  (cost=10317.80 rows=97968) (actual time=81.533..88.659 rows=90020 loops=1)
        -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.037..28.197 rows=100000 loops=1)]]

stats-all
SELECT status,COUNT(*) AS n FROM tickets GROUP BY status
[[1 SIMPLE tickets NULL index idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 91 NULL 97968 100 Using index]]
[[-> Group aggregate: count(0)  (cost=20114.60 rows=97968) (actual time=5.144..17.350 rows=4 loops=1)
    -> Index scan on tickets using idx_ticket_queue  (cost=10317.80 rows=97968) (actual time=0.019..13.432 rows=100000 loops=1)]]

stats-billing
SELECT status,COUNT(*) AS n FROM tickets WHERE category='billing' GROUP BY status
[[1 SIMPLE tickets NULL index idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 91 NULL 97968 10 Using where]]
[[-> Group aggregate: count(0)  (cost=11297.48 rows=9797) (actual time=28.439..92.088 rows=4 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=10317.80 rows=9797) (actual time=0.101..91.110 rows=25003 loops=1)
        -> Index scan on tickets using idx_ticket_queue  (cost=10317.80 rows=97968) (actual time=0.099..85.961 rows=100000 loops=1)]]

stats-agent
SELECT status,COUNT(*) AS n FROM tickets WHERE assignee_id=101 GROUP BY status
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 7336 100 Using index]]
[[-> Group aggregate: count(0)  (cost=1489.54 rows=7336) (actual time=0.314..0.797 rows=3 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101)  (cost=755.94 rows=7336) (actual time=0.020..0.639 rows=3919 loops=1)]]

stats-unassigned
SELECT status,COUNT(*) AS n FROM tickets WHERE assignee_id IS NULL GROUP BY status
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 45964 100 Using where; Using index]]
[[-> Group aggregate: count(0)  (cost=9331.49 rows=45964) (actual time=5.490..5.491 rows=1 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=4735.09 rows=45964) (actual time=0.018..4.634 rows=22015 loops=1)
        -> Index lookup on tickets using idx_ticket_assignee (assignee_id=NULL)  (cost=4735.09 rows=45964) (actual time=0.018..3.477 rows=22015 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='open'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 40472 100 Using index]]
[[-> Aggregate: count(0)  (cost=8216.55 rows=40472) (actual time=3.805..3.805 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='open')  (cost=4169.35 rows=40472) (actual time=0.015..3.163 rows=22015 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='open' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 40472 100 Using filesort]]
[[-> Limit: 1 row(s)  (cost=5610.20 rows=1) (actual time=25.292..25.292 rows=1 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 1 row(s) per chunk  (cost=5610.20 rows=40472) (actual time=25.291..25.291 rows=1 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='open')  (actual time=0.023..22.442 rows=22015 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='in_progress'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=5.041..5.041 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='in_progress')  (cost=5046.19 rows=48984) (actual time=0.019..4.228 rows=29965 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='in_progress' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using filesort]]
[[-> Limit: 1 row(s)  (cost=6461.40 rows=1) (actual time=36.848..36.848 rows=1 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 1 row(s) per chunk  (cost=6461.40 rows=48984) (actual time=36.847..36.847 rows=1 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='in_progress')  (actual time=0.026..33.055 rows=29965 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='resolved'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 39124 100 Using index]]
[[-> Aggregate: count(0)  (cost=7942.89 rows=39124) (actual time=3.161..3.161 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='resolved')  (cost=4030.49 rows=39124) (actual time=0.017..2.645 rows=17933 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='resolved' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 39124 100 Using filesort]]
[[-> Limit: 1 row(s)  (cost=5475.40 rows=1) (actual time=21.025..21.025 rows=1 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 1 row(s) per chunk  (cost=5475.40 rows=39124) (actual time=21.024..21.024 rows=1 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='resolved')  (actual time=0.022..18.949 rows=17933 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='closed'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=5.880..5.880 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=5046.19 rows=48984) (actual time=0.017..5.032 rows=30087 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using filesort]]
[[-> Limit: 1 row(s)  (cost=6461.40 rows=1) (actual time=38.599..38.599 rows=1 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 1 row(s) per chunk  (cost=6461.40 rows=48984) (actual time=38.598..38.598 rows=1 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='closed')  (actual time=0.021..34.714 rows=30087 loops=1)]]


```

</details>

<details>
<summary>版本 6 · SHOW INDEX、EXPLAIN、EXPLAIN ANALYZE</summary>

```text
[[tickets 0 PRIMARY 1 id A 97968 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 1 requester_id A 101 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 2 created_at A 90214 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_requester 3 id A 97968 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 1 assignee_id A 20 NULL NULL YES BTREE   YES NULL] [tickets 1 idx_ticket_assignee 2 status A 58 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 3 created_at A 90159 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_assignee 4 id A 97968 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 1 status A 3 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 2 assignee_id A 62 NULL NULL YES BTREE   YES NULL] [tickets 1 idx_ticket_queue 3 created_at A 89862 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_queue 4 id A 97274 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_created 1 created_at A 19943 NULL NULL  BTREE   YES NULL] [tickets 1 idx_ticket_created 2 id A 97968 NULL NULL  BTREE   YES NULL]]

requester-count
SELECT COUNT(*) FROM tickets WHERE requester_id=2
[[1 SIMPLE tickets NULL ref idx_ticket_requester idx_ticket_requester 8 const 1010 100 Using index]]
[[-> Aggregate: count(0)  (cost=203.23 rows=1010) (actual time=0.163..0.163 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_requester (requester_id=2)  (cost=102.23 rows=1010) (actual time=0.017..0.131 rows=1010 loops=1)]]

requester-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE requester_id=2 ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_requester idx_ticket_requester 8 const 1010 100 Backward index scan]]
[[-> Limit: 20 row(s)  (cost=353.50 rows=20) (actual time=0.117..0.121 rows=20 loops=1)
    -> Index lookup on tickets using idx_ticket_requester (requester_id=2; iterate backwards)  (cost=353.50 rows=1010) (actual time=0.117..0.120 rows=20 loops=1)]]

agent-count
SELECT COUNT(*) FROM tickets WHERE assignee_id=101
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 7336 100 Using index]]
[[-> Aggregate: count(0)  (cost=1489.54 rows=7336) (actual time=0.664..0.664 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101)  (cost=755.94 rows=7336) (actual time=0.015..0.549 rows=3919 loops=1)]]

agent-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE assignee_id=101 ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL index idx_ticket_assignee idx_ticket_created 16 NULL 267 7.49 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=4.27 rows=20) (actual time=0.149..0.835 rows=20 loops=1)
    -> Filter: (tickets.assignee_id = 101)  (cost=4.27 rows=20) (actual time=0.148..0.833 rows=20 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=4.27 rows=267) (actual time=0.145..0.813 rows=554 loops=1)]]

agent-state-count
SELECT COUNT(*) FROM tickets WHERE assignee_id=101 AND status='in_progress'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 75 const,const 1566 100 Using index]]
[[-> Aggregate: count(0)  (cost=318.16 rows=1566) (actual time=0.361..0.361 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101, status='in_progress')  (cost=161.56 rows=1566) (actual time=0.020..0.308 rows=1566 loops=1)]]

agent-state-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE assignee_id=101 AND status='in_progress' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 75 const,const 1566 100 Backward index scan]]
[[-> Limit: 20 row(s)  (cost=548.10 rows=20) (actual time=0.144..0.149 rows=20 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101, status='in_progress'; iterate backwards)  (cost=548.10 rows=1566) (actual time=0.144..0.147 rows=20 loops=1)]]

admin-count
SELECT COUNT(*) FROM tickets
[[1 SIMPLE tickets NULL index NULL idx_ticket_created 16 NULL 97968 100 Using index]]
[[-> Count rows in tickets  (actual time=2.962..2.988 rows=1 loops=1)]]

admin-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL index NULL idx_ticket_created 16 NULL 20 100 Backward index scan]]
[[-> Limit: 20 row(s)  (cost=0.11 rows=20) (actual time=0.045..0.048 rows=20 loops=1)
    -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.11 rows=20) (actual time=0.044..0.047 rows=20 loops=1)]]

admin-state-count
SELECT COUNT(*) FROM tickets WHERE status='closed'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=5.377..5.377 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=5046.19 rows=48984) (actual time=0.015..4.460 rows=30087 loops=1)]]

admin-state-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 40 50 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=0.64 rows=20) (actual time=0.070..0.127 rows=20 loops=1)
    -> Filter: (tickets.`status` = 'closed')  (cost=0.64 rows=20) (actual time=0.069..0.125 rows=20 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.64 rows=40) (actual time=0.066..0.121 rows=56 loops=1)]]

admin-category-count
SELECT COUNT(*) FROM tickets WHERE category='billing'
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 10 Using where]]
[[-> Aggregate: count(0)  (cost=11297.48 rows=9797) (actual time=21.209..21.210 rows=1 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=10317.80 rows=9797) (actual time=0.024..20.495 rows=25003 loops=1)
        -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.023..15.059 rows=100000 loops=1)]]

admin-category-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE category='billing' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL index NULL idx_ticket_created 16 NULL 20 10 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=1.91 rows=2) (actual time=0.060..0.172 rows=20 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=1.91 rows=2) (actual time=0.059..0.170 rows=20 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=1.91 rows=20) (actual time=0.055..0.165 rows=100 loops=1)]]

admin-state-category-count
SELECT COUNT(*) FROM tickets WHERE status='closed' AND category='billing'
[[1 SIMPLE tickets NULL ref idx_ticket_queue idx_ticket_queue 66 const 48984 10 Using where]]
[[-> Aggregate: count(0)  (cost=2542.68 rows=4898) (actual time=28.359..28.360 rows=1 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=2052.84 rows=4898) (actual time=0.099..28.122 rows=7486 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=2052.84 rows=48984) (actual time=0.097..26.412 rows=30087 loops=1)]]

admin-state-category-page
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' AND category='billing' ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 40 5 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=0.64 rows=2) (actual time=0.055..0.402 rows=20 loops=1)
    -> Filter: ((tickets.category = 'billing') and (tickets.`status` = 'closed'))  (cost=0.64 rows=2) (actual time=0.054..0.400 rows=20 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.64 rows=40) (actual time=0.050..0.380 rows=330 loops=1)]]

queue-count
SELECT COUNT(*) FROM tickets WHERE status='open' AND assignee_id IS NULL
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 75 const,const 40472 100 Using where; Using index]]
[[-> Aggregate: count(0)  (cost=8216.55 rows=40472) (actual time=5.551..5.551 rows=1 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=4169.35 rows=40472) (actual time=0.017..4.929 rows=22015 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='open', assignee_id=NULL)  (cost=4169.35 rows=40472) (actual time=0.017..3.744 rows=22015 loops=1)]]

queue-page
SELECT id,title,category,priority,created_at FROM tickets WHERE status='open' AND assignee_id IS NULL ORDER BY created_at DESC, id DESC LIMIT 20
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 75 const,const 40472 100 Using where; Backward index scan]]
[[-> Limit: 20 row(s)  (cost=5610.20 rows=20) (actual time=0.136..0.141 rows=20 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=5610.20 rows=40472) (actual time=0.135..0.139 rows=20 loops=1)
        -> Index lookup on tickets using idx_ticket_queue (status='open', assignee_id=NULL; iterate backwards)  (cost=5610.20 rows=40472) (actual time=0.135..0.138 rows=20 loops=1)]]

admin-deep
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets ORDER BY created_at DESC, id DESC LIMIT 20 OFFSET 90000
[[1 SIMPLE tickets NULL ALL NULL NULL NULL NULL 97968 100 Using filesort]]
[[-> Limit/Offset: 20/90000 row(s)  (cost=10317.80 rows=20) (actual time=85.915..85.917 rows=20 loops=1)
    -> Sort: tickets.created_at DESC, tickets.id DESC, limit input to 90020 row(s) per chunk  (cost=10317.80 rows=97968) (actual time=76.398..83.653 rows=90020 loops=1)
        -> Table scan on tickets  (cost=10317.80 rows=97968) (actual time=0.050..26.922 rows=100000 loops=1)]]

stats-all
SELECT status,COUNT(*) AS n FROM tickets GROUP BY status
[[1 SIMPLE tickets NULL index idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 91 NULL 97968 100 Using index]]
[[-> Group aggregate: count(0)  (cost=20114.60 rows=97968) (actual time=5.016..16.758 rows=4 loops=1)
    -> Index scan on tickets using idx_ticket_queue  (cost=10317.80 rows=97968) (actual time=0.020..12.999 rows=100000 loops=1)]]

stats-billing
SELECT status,COUNT(*) AS n FROM tickets WHERE category='billing' GROUP BY status
[[1 SIMPLE tickets NULL index idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 91 NULL 97968 10 Using where]]
[[-> Group aggregate: count(0)  (cost=11297.48 rows=9797) (actual time=27.912..94.722 rows=4 loops=1)
    -> Filter: (tickets.category = 'billing')  (cost=10317.80 rows=9797) (actual time=0.171..93.663 rows=25003 loops=1)
        -> Index scan on tickets using idx_ticket_queue  (cost=10317.80 rows=97968) (actual time=0.167..88.366 rows=100000 loops=1)]]

stats-agent
SELECT status,COUNT(*) AS n FROM tickets WHERE assignee_id=101 GROUP BY status
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 7336 100 Using index]]
[[-> Group aggregate: count(0)  (cost=1489.54 rows=7336) (actual time=0.316..0.802 rows=3 loops=1)
    -> Index lookup on tickets using idx_ticket_assignee (assignee_id=101)  (cost=755.94 rows=7336) (actual time=0.018..0.651 rows=3919 loops=1)]]

stats-unassigned
SELECT status,COUNT(*) AS n FROM tickets WHERE assignee_id IS NULL GROUP BY status
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_assignee 9 const 45964 100 Using where; Using index]]
[[-> Group aggregate: count(0)  (cost=9331.49 rows=45964) (actual time=5.533..5.534 rows=1 loops=1)
    -> Filter: (tickets.assignee_id is null)  (cost=4735.09 rows=45964) (actual time=0.016..4.688 rows=22015 loops=1)
        -> Index lookup on tickets using idx_ticket_assignee (assignee_id=NULL)  (cost=4735.09 rows=45964) (actual time=0.015..3.516 rows=22015 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='open'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 40472 100 Using index]]
[[-> Aggregate: count(0)  (cost=8216.55 rows=40472) (actual time=3.598..3.598 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='open')  (cost=4169.35 rows=40472) (actual time=0.015..2.968 rows=22015 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='open' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 2 41.31 Using where; Backward index scan]]
[[-> Limit: 1 row(s)  (cost=0.03 rows=1) (actual time=0.014..0.014 rows=1 loops=1)
    -> Filter: (tickets.`status` = 'open')  (cost=0.03 rows=1) (actual time=0.014..0.014 rows=1 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.03 rows=2) (actual time=0.013..0.013 rows=1 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='in_progress'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=5.408..5.408 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='in_progress')  (cost=5046.19 rows=48984) (actual time=0.019..4.425 rows=29965 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='in_progress' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 2 50 Using where; Backward index scan]]
[[-> Limit: 1 row(s)  (cost=0.03 rows=1) (actual time=0.015..0.015 rows=1 loops=1)
    -> Filter: (tickets.`status` = 'in_progress')  (cost=0.03 rows=1) (actual time=0.015..0.015 rows=1 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.03 rows=2) (actual time=0.013..0.014 rows=2 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='resolved'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 39124 100 Using index]]
[[-> Aggregate: count(0)  (cost=7942.89 rows=39124) (actual time=3.191..3.191 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='resolved')  (cost=4030.49 rows=39124) (actual time=0.016..2.662 rows=17933 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='resolved' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 2 39.94 Using where; Backward index scan]]
[[-> Limit: 1 row(s)  (cost=0.03 rows=1) (actual time=0.025..0.025 rows=1 loops=1)
    -> Filter: (tickets.`status` = 'resolved')  (cost=0.03 rows=1) (actual time=0.024..0.024 rows=1 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.03 rows=2) (actual time=0.015..0.023 rows=7 loops=1)]]

old-four-cards
SELECT COUNT(*) FROM tickets WHERE status='closed'
[[1 SIMPLE tickets NULL ref idx_ticket_assignee,idx_ticket_queue idx_ticket_queue 66 const 48984 100 Using index]]
[[-> Aggregate: count(0)  (cost=9944.59 rows=48984) (actual time=5.083..5.083 rows=1 loops=1)
    -> Index lookup on tickets using idx_ticket_queue (status='closed')  (cost=5046.19 rows=48984) (actual time=0.029..4.217 rows=30087 loops=1)]]

old-four-cards
SELECT id, requester_id, assignee_id, title, category, priority, status, created_at, updated_at FROM tickets WHERE status='closed' ORDER BY created_at DESC, id DESC LIMIT 1
[[1 SIMPLE tickets NULL index idx_ticket_queue idx_ticket_created 16 NULL 2 50 Using where; Backward index scan]]
[[-> Limit: 1 row(s)  (cost=0.03 rows=1) (actual time=0.027..0.027 rows=1 loops=1)
    -> Filter: (tickets.`status` = 'closed')  (cost=0.03 rows=1) (actual time=0.026..0.026 rows=1 loops=1)
        -> Index scan on tickets using idx_ticket_created (reverse)  (cost=0.03 rows=2) (actual time=0.013..0.025 rows=9 loops=1)]]


```

</details>

## 验收记录

Go 全量普通测试、vet、命令入口构建、前端生产构建通过。独立 MySQL 验证空库完整迁移、5 升 6、新索引回滚至 5、全量 down/up，以及真实 HTTP 的权限、参数、四状态计数、筛选和工单状态流转。Playwright 使用 Chrome、Vite 预览和真实 API，验证管理员每个筛选范围只发一次统计请求、切换状态不重算、迟到响应与统计失败的显示。测试用户通过夹具签发 JWT，权限仍由 API 从数据库判定。Edge 在当前环境的启动管道失败，Docker 管道也拒绝访问，本轮未执行 Compose 版全量回归。真实模型调用 0 次。A3 真实模型验收、B1 修正后的完整隔离复验继续待办。
