# 近海多波束测线改正与成果封存服务

## 项目目标

面向近海测深团队构建单体 Go Web 服务，以 SQLite 关系型数据库、持久化任务租约和有界工作池实现“数据接入—剖面匹配—改正计算—质量判定—成果封存”闭环。后端规划为 cmd/server、internal/api、ingest、profile、normalize、correction、workflow、storage 等职责明确的包，预计 24—27 个生产 Go 文件、2300—2700 行有效生产代码；前端采用锁定版本的 TypeScript 与 Vite，提供 package.json、package-lock.json，并通过 npm ci 与固定构建命令生成由 Go 服务托管的静态页面。所有业务配置、输入快照、算法版本、状态事件及清单均持久化，公开夹具使用假时钟、固定排序、定点量化和 SHA-256 获得可复现结果。

## 端到端业务流程

1. 接入航段、测线边界、坐标基准和声呐配置，创建处于 RECEIVING（接收中）的首个测线修订版；批量观测先写入持久化收件箱，再由有界归一化队列校验和入库。
2. 上传声速剖面时校验深度采样、声速范围、时空有效域和质量等级；每次上传形成不可变 profile_id/version，旧版本不得覆盖。
3. 客户端携带期望版本提交测线；系统检查序号缺口、设备时钟回拨和必需元数据，冻结已接受观测清单并将修订版从 RECEIVING 迁移至 AWAITING_PROFILE（待剖面）。
4. 启动改正时携带期望版本和操作幂等号；匹配器生成完整候选解释，唯一最高分剖面被固定到修订版，事务性创建一个改正任务并迁移至 CORRECTING（改正中）。
5. 工作池按 ping 分块执行分层射线改正，任务支持租约、心跳、取消、超时和有限重试；尝试结果先进入不可见暂存区，全部完成后一次性发布，并由质量门控迁移至 PENDING_REVIEW（待复核）或 QUARANTINED（已隔离）。
6. 复核命令批准后仍保持 PENDING_REVIEW 但记录批准版本，封存命令生成稳定排序清单并迁移至 SEALED（已封存）；驳回复核进入 QUARANTINED。新剖面只能显式创建后继改正修订版并复用冻结观测快照，旧结果继续可查；允许的未封存修订版可按版本作废为 VOIDED（已作废）。

## 核心组件与职责

1. 航段与观测接入 API：登记航段、测线首尾边界、跨经度边界标志、EPSG 坐标基准及不可变声呐配置版本。批量 ping 包含序号、UTC 时间、导航位置和 beam_index、双程传播时间、波束角；单位必须显式声明并转换为 SI。时间须落在测线允许窗口，纬度为 [-90,90]，经度规范化到 [-180,180)，波束角限制在配置范围且不得达到奇异的 ±90°，传播时间和估算深度必须在配置上下界内。乱序到达可在接收期接受，但提交时按序号检查缺口与设备时间回拨。
2. 声速剖面管理器：剖面由定位点、采集时间、有效时间窗、质量等级及深度—声速采样构成。采样深度必须从非负值严格递增，相邻缺口不得超过配置阈值，声速须处于配置的物理范围，最深采样须与声明覆盖一致。更新操作始终创建新版本，并保存规范化内容哈希、创建时间和来源信息。
3. 并发归一化队列：使用 leg_id/line_id/ping_sequence 作为业务幂等键，将 JSON 字段顺序、显式单位换算和定点精度统一后计算载荷哈希。相同键与相同规范化载荷只返回一次确认；相同键不同载荷保存原始载荷、规范化差异及双方哈希，并在接收期将测线修订版隔离，但绝不改写已接受观测或质量统计。持久化收件箱、有限容量和租约使重启后可继续处理；队列饱和返回可重试错误。
4. 剖面适用性匹配器：时间距离取剖面采集时刻到测线采集闭区间的最短毫秒数，空间距离使用反经度边界归一化后的剖面点到测线导航点集合的最小毫米距离，所需深度取最大未改正垂深估计加配置余量。候选必须同时满足最大时间距离、最大空间距离、最低质量和覆盖深度。合格候选的时间、空间、覆盖余量、质量分别量化为 0—10000 整数分，再使用随配置版本持久化的整数权重求和；质量 A/B/C 固定映射为 10000/7000/4000。唯一最高分才可选中；最高分相同返回 E_PROFILE_TIE，解释按 profile_id、version 排序而不以标识符暗中破局。仅深度不合格时返回 E_PROFILE_DEPTH_SHORT，其他无候选情形返回 E_PROFILE_NO_COVERAGE，并列出每个候选的原始距离、分项分数及淘汰原因。
5. 改正与质量状态机：分层射线计算使用剖面相邻采样形成的确定性声速层，以表层入射角和 Snell 参数逐层推进半程传播时间，累计垂向与横向距离；跨层时先精确耗尽到层界面的时间，最后一层处理剩余时间。结果统一量化为毫米整数，非有限数、全反射条件或超范围结果直接形成硬失败。质量规则包括中心深度连续性、相邻波束突跳比例、左右覆盖角达标率和无效波束比例，违规项按规则码、ping 序号、beam_index 稳定排序。唯一活动任务由数据库约束保证；取消与完成通过同一乐观事务竞争，取消先提交则清除选择并回到 AWAITING_PROFILE，任何迟到结果均不可发布，完成先提交则取消返回 E_JOB_ALREADY_FINISHED。
6. 持久化与恢复模块：SQLite 事务保存输入版本、收件箱、冲突证据、匹配决策、任务租约、尝试清单、暂存结果、可见结果集、质量报告、状态事件和封存清单。所有状态写入使用 WHERE version=expected_version 的乐观更新；启动任务另有活动任务唯一约束。重启时扫描未确认收件箱、过期任务租约和未完成尝试，按持久化重试预算恢复；公开查询只连接已发布结果集。封存清单按 ping_sequence、beam_index 排序，包含观测快照、声呐配置、剖面版本、匹配配置、算法版本、质量摘要及各内容哈希，使用规范 JSON 和 SHA-256 生成最终哈希。

## 领域规则与不变量

1. 状态仅允许 RECEIVING→AWAITING_PROFILE、RECEIVING→QUARANTINED、AWAITING_PROFILE→CORRECTING、CORRECTING→PENDING_REVIEW、CORRECTING→QUARANTINED、CORRECTING→AWAITING_PROFILE（取消）、PENDING_REVIEW→QUARANTINED，以及已批准的 PENDING_REVIEW→SEALED；未封存且无活动任务的修订版可转为 VOIDED。其他迁移统一返回 E_STATE_TRANSITION。
2. 提交、启动改正、复核、封存及创建后继修订版必须提供 expected_version；版本不符返回 E_VERSION_STALE。相同 operation_id 与相同请求可返回原结果，不同请求复用 operation_id 返回 E_IDEMPOTENCY_CONFLICT。重复封存只有在操作号和内容一致时返回原清单。
3. 提交成功后观测快照冻结。后续 ping 不得进入该修订版：未封存状态返回 E_LINE_CLOSED 并保存迟到证据，已封存状态返回 E_SEALED_IMMUTABLE；两者均不得改变输入清单、统计或清单哈希。
4. 设备时间是否回拨按 ping 序号排序判断，不以网络到达顺序判断；超过配置容差时提交失败并返回 E_CLOCK_ROLLBACK。跨 ±180° 经度的距离计算必须先使用最短经差归一化，禁止直接比较原始经度。
5. 剖面匹配配置本身带版本并进入计算输入哈希。匹配成功后固定具体 profile_id/version；并发上传的新剖面不会改变运行任务，使用新剖面必须创建后继修订版。
6. 改正尝试的部分结果始终不可见。只有任务仍为当前活动任务、修订版版本匹配、未取消且全部分块成功时，才能在一个事务内发布结果集和状态事件；超时按假时钟控制，达到重试上限后进入 QUARANTINED。
7. 质量门控任一硬规则失败即进入 QUARANTINED；全部规则通过才进入 PENDING_REVIEW。复核批准记录 reviewer、decision、reason、reviewed_result_hash 和版本，封存必须验证批准所针对的结果哈希仍为当前结果。
8. SEALED 修订版、其状态事件、输入快照、结果集和成果清单全部不可变。后继修订版使用新的 revision_no 和状态历史，父修订版通过 parent_revision_id 保留可查询谱系。

## 数据模型与持久化

1. survey_legs：航段标识、名称、坐标基准、时间范围、创建版本。
2. sonar_configs：不可变配置版本，包括换能器吃水、角度定义、允许单位、传播时间、角度和深度范围及内容哈希。
3. survey_lines 与 line_revisions：测线边界、反经度标志、父修订版、状态、乐观版本、冻结输入哈希、已选剖面版本和复核信息。
4. ingress_items、pings 与 beams：持久化收件箱、业务幂等键、规范载荷哈希、原始接收元数据，以及通过校验的 ping/beam 记录；pings 对业务键设置唯一约束。
5. ingress_conflicts：冲突键、首个接受哈希、冲突哈希、原始载荷、规范字段差异、发现时间和处置状态。
6. sound_speed_profiles 与 profile_samples：不可变剖面头、质量等级、有效时空域、版本哈希及按深度排序的采样点。
7. match_decisions 与 match_candidates：配置版本、所需深度、每个候选的时间/空间距离、覆盖余量、质量分、总分、淘汰原因和最终决策码。
8. correction_jobs、job_attempts 与 job_chunks：任务状态、租约所有者、心跳、截止时间、重试次数、取消标志、分块范围和故障注入点。
9. staged_corrections、result_sets 与 corrected_beams：尝试级不可见结果、一次性发布的结果集以及毫米量化后的深度、横向距离和标志。
10. quality_reports、state_events 与 sealed_manifests：规则统计和违规明细、带聚合版本的有序状态事件、规范清单正文、输入哈希、结果哈希及最终 SHA-256。

## 公开接口

1. JSON HTTP API：POST /api/v1/legs、POST /api/v1/legs/{leg}/lines 和 POST /api/v1/sonar-configs 登记基础数据；所有写接口返回聚合版本。
2. 观测与剖面 API：POST /api/v1/lines/{line}/pings:batch 接收批次，POST /api/v1/profiles 创建不可变剖面，GET /api/v1/lines/{line}/conflicts 查询隔离证据。
3. 闭环命令 API：POST /api/v1/revisions/{revision}:submit、:start-correction、:cancel、:review、:seal、:void，以及 POST /api/v1/revisions/{revision}/successors 创建后继改正修订版；命令体包含 expected_version 和 operation_id。
4. 查询 API：GET /api/v1/revisions/{revision} 返回状态、进度和版本，GET /matches 返回候选解释，GET /results 返回指定修订版结果，GET /manifest 返回封存清单，GET /events 返回稳定排序的状态事件。
5. 错误响应统一为 {code,class,retryable,message,details}；class 仅取 RETRYABLE、NEEDS_DATA、CONCURRENCY、FATAL_INPUT。公开断言依赖 code、class 和结构化 details，不依赖数据库文本或随机请求标识。
6. 真实前端页面提供航段与测线登记、JSON 批量上传、剖面候选解释、任务启动/取消、进度轮询、质量违规查看、复核、封存及清单下载。前端直接调用上述 API，使用固定依赖版本的 package.json 和 package-lock.json，通过 npm ci && npm run build 确定性构建，并由 Go 服务嵌入或托管 dist。

## 失败边界

1. 乱序 ping 在 RECEIVING 内按幂等键正常接收；提交时发现序号缺口返回 E_DATA_INCOMPLETE/NEEDS_DATA。提交后的迟到记录单独留证，不进入冻结快照。
2. 冲突重传在唯一键事务中检测；并发竞争失败方重新读取已落库哈希后确认重复或写入冲突证据，避免覆盖接受记录。
3. 剖面深度不足、时空不覆盖、低质量及最高分并列均不创建任务，并通过稳定错误码和排序候选解释区分。
4. 经度边界使用规范经差和局部坐标计算；设备时钟回拨按序号检测，两者均有独立纯函数测试。
5. 计算出现 NaN、Inf、全反射条件或层迭代越界时终止当前尝试，不发布暂存结果，并按不可恢复计算输入隔离修订版。
6. 工作进程中断或租约过期后，恢复器只重排未发布分块；已经发布的结果集不重算，暂存尝试可安全清理或覆盖。
7. 取消与完成、两个启动请求及剖面上传与启动之间均通过版本条件和活动任务唯一约束裁决，失败方获得 E_VERSION_STALE、E_JOB_ALREADY_ACTIVE 或 E_JOB_ALREADY_FINISHED。
8. 在入库确认、结果发布和封存清单提交前设置确定性故障注入点；事务回滚后不得出现半个批次、可见的部分结果或缺少哈希的封存记录。
9. 封存后的迟到数据、冲突重传、复核或重新封存不能修改既有修订版；合法的重新计算只能创建有父链接的新修订版。

## 验收标准

1. 公开提供 JSON 测线、声呐配置、分层声速剖面和倾斜海床夹具，可完成接入、提交、匹配、改正、复核和封存；固定输入、配置、算法版本及假时钟产生完全相同的状态事件、规范清单和 SHA-256。
2. 多个客户端并发提交同一 ping 时，接受记录至多一份；同载荷请求得到相同确认，不同载荷进入冲突证据且不改变已接受观测、质量统计或冻结输入哈希。
3. 剖面选择严格执行整数评分和禁止暗中破局的并列规则；无时空覆盖、深度不足及最高分并列分别返回可断言错误码，并提供稳定排序的候选解释。
4. 公开数值夹具中的分层改正结果在 1 毫米深度与横向距离容差内；单位换算、反经度边界、层界面和极端合法波束角由独立纯计算测试覆盖。
5. 状态机拒绝所有非法迁移及旧版本写入；并发启动只产生一个活动任务，取消先成功后任何工作结果均不可发布，完成先成功时取消返回稳定冲突。
6. 新剖面只能产生后继修订版，父修订版结果仍可查询；SEALED 成果与输入清单不可变，相同操作号的重复封存返回同一清单和哈希。
7. 在接收入库、分块计算、结果发布和封存阶段注入确定性故障时事务不暴露半成品；重启可恢复一致状态，假时钟能够精确断言租约超时、取消和最大重试次数。
8. 后端可编译运行，生产 Go 代码保持 2000—3000 行并以约 2500 行为目标，至少 20 个职责明确的生产 Go 文件和 4 个有业务意义的包；前端可通过锁文件确定性构建，公开测试至少分布于 4 个文件并包含 12 个用例，组件边界足以承载 10 个互不耦合的缺陷验证分支。

## 确定性测试场景

1. ingest_idempotency_test.go：并发提交 32 份相同 ping，仅产生一个 pings 记录且所有响应指向同一哈希。
2. ingest_idempotency_test.go：相同业务键、不同 beam 载荷生成冲突证据，不改写原记录与统计。
3. ingest_idempotency_test.go：乱序批次成功归一化，缺序提交返回 E_DATA_INCOMPLETE，时间按序回拨返回 E_CLOCK_ROLLBACK。
4. profile_matcher_test.go：唯一最高整数分候选被选中，并固定准确的 profile_id/version 和评分配置版本。
5. profile_matcher_test.go：只有深度不足候选时返回 E_PROFILE_DEPTH_SHORT，并报告所需深度和差额。
6. profile_matcher_test.go：全部候选超出时空域时返回 E_PROFILE_NO_COVERAGE；最高分相同时返回 E_PROFILE_TIE 且解释顺序固定。
7. correction_math_test.go：分层剖面与倾斜海床夹具的深度、横向距离满足 1 毫米容差。
8. correction_math_test.go：米/厘米、度/弧度、秒/微秒输入转换得到相同规范结果。
9. correction_math_test.go：跨 ±180° 经度计算采用最短经差；极端合法角可计算，奇异角及非有限中间值返回稳定错误。
10. workflow_state_test.go：完整合法状态序列与事件版本正确，非法迁移统一返回 E_STATE_TRANSITION。
11. workflow_state_test.go：两个并发启动请求只有一个创建任务，旧 expected_version 返回 E_VERSION_STALE。
12. workflow_state_test.go：取消先提交时暂存结果不可见并回到 AWAITING_PROFILE；完成先提交时取消返回 E_JOB_ALREADY_FINISHED。
13. workflow_state_test.go：质量通过进入 PENDING_REVIEW，突跳、覆盖不足、连续性失败和无效值分别形成稳定排序的隔离报告。
14. recovery_archive_test.go：入库、发布和封存事务的各故障点回滚后无半成品，重启重放得到与无故障运行相同状态。
15. recovery_archive_test.go：假时钟推进租约超时，精确触发配置次数的重试，超过预算后隔离。
16. recovery_archive_test.go：封存清单排序与哈希稳定，重复封存幂等，封存后迟到 ping 被拒绝且清单不变。
17. revision_frontend_test.go：新剖面创建后继修订版，父结果和清单仍可查询，两个修订版具有独立状态历史。
18. revision_frontend_test.go：构建后的真实页面可由 Go 服务访问，并通过测试服务器完成状态查询、进度轮询、复核和清单下载请求。

## 组件追踪关系

1. 组件 1 对应 internal/api 与 internal/ingest，覆盖航段/测线登记、严格输入校验和提交冻结；主要由 ingest_idempotency_test.go 及 HTTP 夹具验证。
2. 组件 2 对应 internal/profile 的模型、校验和不可变仓储接口，数据落入 sound_speed_profiles/profile_samples；由 profile_matcher_test.go 的无效采样与版本固定场景验证。
3. 组件 3 对应 internal/normalize 的收件箱、规范化器和冲突服务，使用 ingress_items/pings/beams/ingress_conflicts；由并发重复、冲突载荷和重启重放场景验证。
4. 组件 4 对应 internal/profile 的 eligibility、score、explain 文件，结果进入 match_decisions/match_candidates；由覆盖不足、深度不足、唯一胜者和并列四类场景验证。
5. 组件 5 对应 internal/correction 与 internal/workflow，包含射线纯计算、有界工作池、质量规则和状态机；由 correction_math_test.go 与 workflow_state_test.go 验证数值、并发、取消和迁移。
6. 组件 6 对应 internal/storage、恢复循环和清单生成器，管理任务租约、暂存/发布事务及封存哈希；由 recovery_archive_test.go 验证故障回滚、超时重试、重启一致性和不可变封存。

## 独特性

本计划聚焦近海多波束测线的声速改正与可交付成果封存，不涉及既有题目中的遥感载荷窗口、浮标漂移搜寻或遥测时间线重建；其核心辨识度来自不可变剖面版本、禁止静默平局的适用性评分、分层射线改正、质量状态机和可恢复封存事务组成的单一测深闭环。
