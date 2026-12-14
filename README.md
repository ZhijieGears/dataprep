# dataprep

清洗、检查与改形表格：找出杂乱表格的表头与每列的类型，剖析每列，按声明的规则逐行校验，把列与码值映射到另一种模式，整列标准化，透视与逆透视，拆分与合并。表格是一格一格的文字（读 CSV、Excel 等格式不在这里，由读文件的 Gear 做）：有表头的表是 `columns`（列名，互不相同）加 `rows`；行与列都按在请求里的下标（从 0 起）指称。数据里查出的问题是正常的结果（行、列、规则与原因），错误只给处理不了的请求。

| 操作 | 做什么 |
| --- | --- |
| `detectLayout` | 在一格一格的网格里找标题行、空行、一行或几行的表头（上一行是分组标签）、数据区、合计与小计行、末尾的备注，并按类型的写法推断每列的类型 |
| `profileColumns` | 每列的类型、空值、不同值、重复、最常见的值与长度；数值列的精确的和、最值、均值、标准差、四分位数与 Tukey 栅栏外的离群值 |
| `validateRows` | 按列的规则逐行校验：类型、必填、范围、长度、正则、枚举、唯一，唯一键与引用；规则可带条件 |
| `mapTable` | 按输出的列建新表：取一列、拼几列或常量，默认值，码值对照 |
| `normalizeColumns` | 整列的空白、大小写、Unicode 规范化，单位与日期（调 D1） |
| `pivotTable`、`unpivotTable` | 长表转宽表（带聚合）、宽表转长表 |
| `splitTable`、`mergeTables` | 按行数或按键拆分；上下拼接或按键连接 |

## 与规则书和 D1 的分工

- **条件用规则书的写法**：`validateRows` 的规则可带 `when`，只认数据里的名字——某列有值、为真、等于某个值，几个条件都要成立；不写表达式（launchpad `gears/README.md` 1.1 节，规则书第 7 节）。要算的判断（金额大于某个数、两列之间的关系）由 launchpad 的能力事先算好，作为一列传进来。
- **单个值的规则在 D1**：`normalizeColumns` 的 `unit` 与 `date` 经 `gear.yaml` 的 `needs` 在进程内调 quantity（`convertUnits`、`calculateQuantities`）与 calendar（`parseDateText`、`parseCalendarDate`）：每列的不同值只换算一次、按它们每批 1000 个的上限分批、再填回每一格；换算不了的格子保留原文，报出 D1 给的原因。两个 Gear 是这里的加载单位 `quantity` 与 `calendar`，配置的 `lazy` 可以让它们第一次用到时才加载，它们自己的配置写在 `needs.<Gear>` 下。空白、大小写与 Unicode 规范化不是哪个 D1 Gear 的规则，在这里做（golang.org/x/text）。
- **日期文字照给定的格式读，不猜**：`date` 步骤的公历（`gregorian`）调 calendar 的 `parseDateText`，`formats` 列出这一列会出现的写法：LDML 模式（`dd/MM/yyyy`）、地区的日期格式（`short` 到 `full`）、`iso8601`。两种格式读出不同日期的格子（`03/04/2026`）、没给 `two_digit_year_start` 的两位年份都保留原文并报 `incomplete`。读出来是什么就写什么：日期、时间，或两者（带时区偏移），写法与 `profileColumns`、`validateRows` 认的 `date`、`time`、`datetime` 相同，标准化之后可以直接按类型校验。别的历法（和历、民国历、佛历……）调 `parseCalendarDate`，按地区的四种格式读。

## 大表

- 表在 launchpad 的主程序里以 Go 的切片直接传进来（进程内调用，不经序列化）。拆分时每份直接引用原表的行（比列短的行补齐空格子时才复制那一行）；列相同、次序也相同的表上下拼接时引用原来的行；逆透视的输出行共用一块底层数组。每个操作对表只扫一遍（剖析的四分位数另要一次按值排序，`detectLayout` 的合计行只看紧挨空行或末尾的行）。
- 常驻内存的读数（`bench/footprint`）在每个部分都带一张生成的 2 万行的表量（`bench/cases/sources.go`），不只量小用例。
- 单独部署经 HTTP 调用时，请求与回答都是整张表的 JSON，大小受请求体限制；比请求体还大的表要按引用传（文件存储的短期链接、写进 Gear 的临时区）。gearkit 还没有这一层，等第一个项目要传上百 MB 的表时再做（[#2](https://github.com/ZhijieGears/dataprep/issues/2)）。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。改了契约后跑 `go generate ./gen/...`，再 `go mod tidy`：骨架没有操作，`gen/` 不引用 `github.com/go-faster/errors` 与 `github.com/go-faster/jx`，它们在 `go.mod` 里是 `// indirect`；第一个操作生成后 `gen/` 直接引用它们，`go mod tidy` 把它们改成直接依赖，不提交这一步 gearcheck 的整洁检查就失败。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项（`a_text:a` 把用例的 `a_text` 放进那一项的 `a`，用例里没有的字段不放进那一项；只写一个不带 `:` 的字段时，那一项就是这个字段的值本身），其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。`note` 是用例的说明，不参与比较。用例里的数读成 `json.Number`，保留原文（`1.10` 不变成 `1.1`）原样发出；结果与用例按数值精确比、不按写法（`1.1` 等于 `1.10`，超出 float64 精度的整数也分得开）；结果只能近似时（浮点计算、迭代求解），期望的对象里写 `tolerance`（相对容差，一个数），这个对象自己那一层两边都是数的字段（JSON 数，或两边都是写成数的字符串）在 |实际−期望| ≤ 容差×|期望| 时算相等，嵌套的对象照样精确比，结果里出现 `tolerance` 算不等——读与比只在 `internal/casejson`，`gear_test.go` 与 `bench/` 都用它。同一组 `params` 的用例合成一批发出，超过契约里那个字段的 `maxItems` 时分成几批。
- Go：`github.com/ZhijieGears/dataprep`；`dataprep.New(数据目录, 配置)` 实现生成的 `gen.Handler`，`Open`、`Handler`、`Manifest` 与 `New` 的签名每个 Gear 都一样（没有数据的也收数据目录、不用它；gearcheck 核对），launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-dataprep serve --socket PATH` 或 `--port N`，有数据时加 `--data DIR`，有模型时加 `--models DIR`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 每个期望值写明出处（launchpad `gears/README.md` 2.4 节）：每个用例的 `source` 是外部出处的网址（`https://…`：法规或官方的例题、官方计算器的输出、标准的测试向量），或 `reference`（`tests/make/` 的参照实现算出、或 `tests/sources/` 下存的参照输出，两者至少有一个）；实现回显的字段（例如所用规则的版本）列在文件的 `echo` 里，不参与比较；结果里嵌套的字段写成路径（`symbols.position`，经过列表时对每一项）。`TestCaseSources` 查每个用例都写了。
- 要靠构建标签才编进来的部分（默认不该编进来的：要专利许可的编解码，例如 image 的 `heic`；要 C 库的）：标签写进 `gear.yaml` 的 `build_tags`。用例里写 `without: {<标签>: {<字段>: <没编进它时的期望值>, …}}`，值为 `null` 的字段那时不出现；带这个标签编译的测试文件里写 `func init() { casejson.Built["<标签>"] = true }`。`gear_test.go` 与 `bench/cases` 读用例时按这次编进了哪些换上对应的期望值。gearcheck 核对代码里用到的标签（`//go:build` 与 `casejson.Built` 的键）正是 `build_tags` 声明的，并对每个标签多跑一轮 lint 与测试（devkit 的 README），Gear 自己不写再跑一遍测试的代码；标签要 C 库时，`ci.yml` 给 `go-gear.yml` 加 `apt-packages: <Ubuntu 包名>`。
- `tests/make/`：程序生成的用例的生成器与参照实现，一个 Go 的 `main` 包：`go run ./tests/make <目录>` 把它生成的文件按在 `tests/` 下的相对路径（`cases/<操作>.json`、`sources/…`）写进那个目录；`TestGeneratedCasesAreCurrent` 重新生成、逐字节比提交的文件，CI 里随测试一起跑；它不能导入被测的实现（模块里只许 `internal/casejson`），否则写进去的是实现回显。改了生成器后跑 `go run ./tests/make tests` 再提交。没有 `tests/make/` 时这项不跑。
- 加载单位（数据包、原始文件、模型与从代码或数据建出来的东西）在 `New` 里登记进 `gearkit.Units`，默认启动时加载，配置的 `lazy` 改成第一次用到时（只由项目选）。测试在启动时加载的方式下跑全部用例；懒加载只验证两件事（launchpad `gears/README.md` 2.5 节）：`gear_test.go` 的 `unitCase` 给每个单位指定一条用到它的用例（文件与 `note`），`TestLazyUnitsLoadOnFirstUse` 在全懒的 Gear 上跑它，再让 8 个请求同时第一次用到它；CI 带 `-race`（`ci.yml` 的 `race: true`）。数据包与原始文件的构建程序在 `data/`：`go run ./data/build`（用法见 gearkit 的 README）。
- 测试用发布了的数据包，不在每次运行时重建数据或重新生成表：要从代码或来源建出来的，缓存在临时目录之外、以输入的哈希为键；生成的文件是不是最新的，只在 `TestGeneratedCasesAreCurrent` 里比一次（calendar 的整套测试由此从 28.9 s 降到 1.8 s）。
- 比较分配次数的测试在 `-race` 下数不准（竞态检测时 `sync.Pool` 随机丢掉放回的对象）：这项比较放进一对文件，`//go:build !race` 的那份比，`//go:build race` 的那份只跳过这一项，其余照常跑。

功能目录分给这个 Gear 的功能：

- 杂乱表格的表头定位与类型推断
- 数据质量剖析：空值、唯一性、分布、异常值
- 按声明式约束逐行校验并报出位置与原因：类型、范围、枚举、正则、唯一、引用（条件判断用规则书）
- 字段与码值映射、模式转换
- 整列的标准化：单位、日期格式、大小写、空白（逐个值调 D1 的规则）
- 透视、逆透视、宽表与长表互转
- 大表拆分与合并

每个功能做到了哪一步、依据哪些标准与法规、五类候选找到了什么、比过哪些、选了哪个：[`candidates.yaml`](candidates.yaml)（写法见 devkit 的 README）。

## 候选与选择

结论（各项数字与五类候选见 [`candidates.yaml`](candidates.yaml)）：

- **自己写的实现**：每个部分用例全过，并与参照的输出逐条比对（`sources_test.go`）：
  - 表头定位比 DuckDB 2.0.1 的 `sniff_csv`（`tests/sources/duckdb-sniff-layout.json`）：17 个用例里 9 个不同，每个都写了原因，主要是它不认多行表头、标题行与合计行。
  - 逐行校验比 Table Schema 规范作者的 frictionless-py 5.21.0：它能表达的 7 个用例逐条一致。
  - 剖析、映射、空白与大小写、透视、拆分与按键合并比 pandas 3.1.2，一致。
  - 逆透视与追加合并比 Miller 6.23.0，在 `bench/compare` 的正确性测试里直接跑。
- **计时的结论**：映射、逆透视、拆分、追加合并、按键合并这五个部分，还有进程内的 Go 候选用例全过，同条件计时后都选自己写的。每个用例的耗时（两轮，含一张 2 万行的表；`bench/results/2026-12-09-6de7f91`，性能电源模式；别的程序两轮分别用了 1.85 与 2.94 个核，差距远大于这个干扰）：

  | 部分 | 自己写 | 别的候选 |
  | --- | --- | --- |
  | 映射 | 0.50/0.57 ms | go-sqlite3 13.1/14.2 ms |
  | 逆透视 | 0.12/0.13 ms | Miller 3.5 ms，go-sqlite3 4.0 ms |
  | 拆分 | 0.15/0.16 ms | golars 0.48/0.53 ms，go-sqlite3 9.7/10.7 ms |
  | 追加合并 | 0.24/0.28 ms | golars 0.40/0.47 ms，Miller 2.0/2.3 ms，go-sqlite3 7.0/7.9 ms |
  | 按键合并 | 0.57/0.63 ms | go-sqlite3 9.1/10.4 ms |

  - 分配的内存也是自己写的最少，只有按键合并与 go-sqlite3 相当。
  - 常驻内存约 0.15 MB，是 Gear 本身固定的部分，不随表变大。SQLite 与 golars 约 0.08–0.10 MB；Miller 12.5 MB，是它包初始化时建的表。
  - SQL 引擎这条路要把每格装进引擎再读出，这一步就比整个操作多。所以同源的 filesql（另一种 SQLite 翻译）与 go-mysql-server 不再测。
- **加载**（`gearbench -load`，一轮）：两个加载单位都在启动时加载，共 2.2 ms、0.30 MB 堆。其中 calendar 1.05 ms、0.27 MB，quantity 0.77 ms、0.03 MB（`bench/results/2026-12-14-5b7ea5b`）。只用不到单位与日期的项目，可以把它们设成懒加载（`lazy: ["quantity", "calendar"]`）。
- **其余部分只有自己写的通过适配，记“适配已定，不测”**，理由如下（每个候选的理由见 `candidates.yaml`）：
  - 别的语言的候选要另起运行时。跨进程传整张表这一步，就不少于在进程内处理它。
  - Go 的统计库（x/exp/stats、montanaflynn/stats、gonum）与 SQLite 的 SUM 都按浮点算。新加的用例（0.1 + 0.2，超过 2^53 的整数）守着契约要的精确十进制。
- **剖析的均值与标准差**：由精确的和与方差只舍入一次到 float64，所以同一列得到同一个浮点数，用例按值精确比，不再用容差。
- **什么时候该复测**：Go 升级、这五个部分的代码改了，或 golars 有了新的大版本时重测这五个部分（golars 是离得最近的候选，追加合并只差 1.6 倍）。quantity 或 calendar 升级时重量加载。DuckDB、frictionless 或 pandas 换大版本时，重跑 `tests/sources/*.sh` 再看差别。Miller v6.24.0 的 Go 模块因为测试数据的文件名打不成模块包，现在用 v6.23.0。

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`；报“可以测了”之前跑 `gearbench -check <部分名>…`。`bench/` 的分工：

- `bench/cases`：每个部分的用例，`Sources[<部分名>] = cases.Source{…}`：`File` 是 `tests/cases/` 下的文件，`Select` 从中挑；要靠程序生成的（太大不便提交，或由参数造出来）写 `Generate`，接在选出的之后，只用生成的时不写 `File`。
- `bench/adapt/<候选>`：每个候选怎样调，`Prepare(用例) 输入` 与 `Run(输入) 结果`。把用例变成候选要的输入（编码、组请求、建对象）都放在 `Prepare` 里：每个用例只做一次、在计时之外，计时的只有 `Run`；不要在 `Run` 里再按用例内容找缓存。
- `bench/compare/parts.go`：每个部分的 `Part`，列出候选（`Name`、`Footprint`、它的 `Prepare` 与 `Run`；没通过适配、不计时的候选不写 `Footprint`，只跑正确性测试，`bench/list` 照样列出它、程序名留空）；结果不能按 JSON 原样比的（像素、有损编码）写 `Check`，代替原样比较。
- `bench/footprint/<程序>/main.go`：只有一行 `measure.Run(<部分名>, <候选>.Prepare, <候选>.Run)`，`baseline` 是 `measure.Run("", nil, nil)`；经 cgo 在 C 的堆上分配的候选用 `cheap.RunC`（`bench/footprint/measure/cheap`，把 glibc `mallinfo2` 量到的 C 堆的增长加进读数，只有它要 C 编译器；没有这种候选的 Gear 删掉 `cheap/`，别的不用改）。`measure` 带着每个程序共有的部分（Gear 的 `gen`、读用例），所以 `baseline` 不会比候选重；测试守着每个程序都从 `measure` 起。
- `bench/load`：量加载（`gearbench -load`）：装上已发布的数据包，项目提供的表（`gear.yaml` 的 `provided`）从 `tests/data/<表>.csv` 的样例行建出来。
- 别的语言按原生方式量的候选列在 `bench/native.yaml`。

## 版本

Go 1.27.5。

## 许可证

Apache-2.0。
