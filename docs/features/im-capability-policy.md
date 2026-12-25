# IM B3 功能规则：先看懂，再看流程图

> 学习用辅助材料，不是权威规格。权威内容以 [spec](../../openspec/changes/add-im-capability-policy/specs/im-capability-policy/spec.md) 和 [design](../../openspec/changes/add-im-capability-policy/design.md) 为准；内容变化时以两份权威文档为准更新本页。
>
> 这里的 Mermaid 图可在支持 Mermaid 的 Markdown 预览中查看，也可以把代码块粘贴到 mermaid.live 预览。

## 1. 一分钟看懂

**一句话：给每个 App 的每个功能加规则，决定哪些身份能用。管理员可以改规则；用户使用功能前，系统先按规则判断。**

它管三个功能：

| 功能 | 功能名（代码里用） | 没改过规则时的默认设置 |
|---|---|---|
| 发消息 | `im.message.send` | 默认允许；人、机器人、Agent、运营、服务都能用 |
| 建会话 | `im.conversation.create` | 默认允许；五类身份都能用 |
| 语音通话 | `im.voice.call` | 默认拒绝；只允许人 `HUMAN` |

要注意：

- 规则按 App 设置，不是每个会话单独设置。
- 它不是登录检查、成员检查、个人禁言、全员禁言；那些检查先做，功能规则在其后。
- 消息类型（文字、图片等）只是附带信息，不是单独功能；发消息规则对所有消息类型生效。
- 语音的实际入口在 B7，B3 只定义“语音能不能用”的规则和判断。

## 2. 三个场景例子

1. **普通成员在群聊发消息**
   管理员没改过规则 → 发消息默认允许 → 200 发送成功（前提是没有被个人禁言或全员禁言）。
2. **管理员不让机器人发消息**
   管理员把“机器人 BOT”从发消息的“谁能用”名单里去掉 → 机器人发消息返回 403；人和 Agent 不受影响。
3. **Agent 发起语音**
   语音默认只允许人 `HUMAN` → Agent 不在名单里 → 返回 403。即使细化规则写“允许”，身份不在“谁能用”名单也会被拒。

## 3. 管理员能配什么

管理员通过 `GET/PUT /v1/im/capability-policy` 看当前规则、改规则，必须使用带管理员权限（`im_admin`）的服务端 API key；操作哪个 App 由服务端身份决定，不能跨 App 修改。

每个功能可以配三样：

1. **默认设置**：没有任何细化规则命中时，允许还是拒绝。
2. **谁能用**：从五类身份里选，至少选一个，不能重复：`HUMAN`（人）、`BOT`（机器人）、`AGENT`、`OPERATOR`、`SERVICE`。不在名单里的身份，细化规则写得再允许也会被拒。
3. **细化规则**（每个功能最多 20 条）：按“会话里的身份”和“会话类型”决定允许还是拒绝；两个条件都可以不写（不写表示不限）。同样的条件不能写两条。

细化规则的两个条件：

- **会话里的身份**：`OWNER`（群主/创建者）、`ADMIN`（管理员）、`MEMBER`（普通成员）；建会话时没有会话身份，传空。
- **会话类型**：`DIRECT`（私聊）、`GROUP`（群聊）、`SUPPORT`（客服会话）、`BUSINESS`（业务会话）。

命中细化规则时找最具体的：

`会话身份 + 会话类型` ＞ `只有会话身份` ＞ `只有会话类型` ＞ `所有人`

同一精确度出现冲突时拒绝优先；都没命中就按默认设置。

注意：细化规则只能按“会话里的身份”和“会话类型”区分，**不能按人/机器人/Agent 区分**。身份类型只通过“谁能用”名单统一开关，所以目前做不到“只禁群里的机器人、群里的真人还能发”；去掉 `BOT` 是整个功能都不能用机器人。

## 4. 会怎么失败

| 情况 | 结果 |
|---|---|
| 没登录或身份无效 | 401 |
| 会话不存在或不是成员 | 404 |
| 个人被禁言 | 403 |
| 群开了全员禁言，且是普通成员 | 403（群主/管理员不受全员禁言影响，但仍受个人禁言影响） |
| 功能规则不允许 | 403，不发消息，不留下任何半成品数据 |
| 系统读不到规则，或规则数据坏了 | 503，暂时判断不了，可以重试 |
| 管理员请求内容不合法 | 400 |
| 管理员带的版本号不是当前版本 | 409，重新读取后再改 |
| 发消息用了同一个防重复编号但内容不同 | 409；内容相同直接返回原消息，不再查禁言和规则 |

## 5. 展开看：流程图和脑图

### 5.1 总览脑图

```mermaid
mindmap
  root((IM 功能规则))
    一句话
      给每个 App 的每个功能加规则
      这个身份 + 这种会话 + 这个功能 → 能不能用
    它不是什么
      不是登录检查 401
      不是成员检查 404
      不是个人禁言
      不是全员禁言
      不存在会话表里
    管哪些功能
      发消息 im.message.send 默认允许
      建会话 im.conversation.create 默认允许
      语音通话 im.voice.call 默认拒绝 只允许 HUMAN
      消息类型只是附带信息 不是单独功能
    判断时看什么
      App 服务端决定 不能自己填
      功能名
      身份类型 HUMAN / BOT / AGENT / OPERATOR / SERVICE
      会话类型 DIRECT / GROUP / SUPPORT / BUSINESS
      会话里的身份 OWNER / ADMIN / MEMBER
      建会话时没有会话身份 传空
    规则怎么写
      默认设置 没找到规则时用 ALLOW 或 DENY
      谁能用 allowed_actor_types 是硬门槛
      规则最多 20 条
      一条规则 可选会话身份 + 可选会话类型 → 允许或拒绝
      同样的条件不能写两条
      规则表不能乱写 写入前会校验
    怎么判断
      先过身份类型硬门槛
      找最具体规则 会话身份+会话类型 ＞ 只有会话身份 ＞ 只有会话类型 ＞ 所有人
      同一精确度有冲突 拒绝优先
      没找到规则 用默认设置
      未知功能 拒绝
      结果 允许或拒绝 + 当前版本号
    怎么改
      服务端 API key 且带 im_admin 管理员权限
      默认拒绝 只有 OPERATOR 身份或只有普通 im 权限都不够
      app_id 只能来自服务端身份 不能跨 App
      请求内容不合法 → 400
      必须带当前版本号 版本不一致 → 409
      同一批操作：写新版本 + 切到当前版本 + 写操作记录
      这批操作要么全成功 要么全撤销；失败 → 503
    存在哪
      历史版本表 只增不改 每一版一份规则表 JSON
      当前用第几版 指向当前生效版本
      操作记录表 只增不改 记录谁改了什么
      conversations 表 只存会话/成员/禁言 不存功能规则
    用在哪
      发消息前
      建会话前
      以后语音通话前
      拒绝 → 403 且不产生副作用
      系统取不到规则或规则数据损坏 → 503
    容易搞混
      401 没登录或身份无效
      404 会话不存在或不是成员
      403 被个人禁言
      403 被全员禁言 只拦普通成员
      403 功能规则拒绝
      409 冲突 版本或防重复编号
      503 系统暂时判断不了 可以重试
```

### 5.2 发消息决策树

```mermaid
flowchart TD
  start(["入口：用户点发送消息"]) --> q1{"① 登录有效吗？"}
  q1 -->|否| r401["结果：401 未登录或身份无效"]
  q1 -->|是| q2{"② 会话存在，而且我是成员吗？"}
  q2 -->|否| r404["结果：404 会话不存在或不是成员"]
  q2 -->|是| q3{"③ 之前用过同一个防重复编号吗？"}
  q3 -->|否| q4{"④ 我个人被禁言了吗？"}
  q3 -->|是| qdup{"内容一样吗？"}
  qdup -->|否| r409["结果：409 防重复编号冲突"]
  qdup -->|是| rreplay["结果：返回原消息<br/>不再检查禁言和规则"]
  q4 -->|是| r403mute["结果：403 被个人禁言"]
  q4 -->|否| q5{"⑤ 群开了全员禁言，<br/>而且我是普通成员吗？"}
  q5 -->|是| r403all["结果：403 被全员禁言"]
  q5 -->|否| q6{"⑥ 系统能正常读取这个 App 的规则吗？"}
  q6 -->|否| r503["结果：503 系统暂时不可用<br/>取不到规则或规则数据坏了"]
  q6 -->|是| q7{"⑦ 发消息功能在支持列表里吗？"}
  q7 -->|否| r403feat["结果：403 功能不支持"]
  q7 -->|是| q8{"⑧ 我的身份类型在“谁能用”名单里吗？"}
  q8 -->|否| r403actor["结果：403 这类身份不能用"]
  q8 -->|是| q9{"⑨ 按精确度找规则，最终允许吗？"}
  q9 -->|否| r403policy["结果：403 被功能规则拒绝"]
  q9 -->|是| r200["结果：200 发消息成功"]

  classDef entry fill:#ede7f6,stroke:#5e35b1,color:#311b92;
  classDef question fill:#e3f2fd,stroke:#1565c0,color:#0d47a1;
  classDef allow fill:#e8f5e9,stroke:#2e7d32,color:#14532d;
  classDef deny fill:#ffebee,stroke:#c62828,color:#b71c1c;
  classDef warn fill:#fff8e1,stroke:#f9a825,color:#795548;
  classDef tech fill:#eceff1,stroke:#546e7a,color:#263238;
  classDef auth fill:#f3e5f5,stroke:#7b1fa2,color:#4a148c;
  class start entry;
  class q1,q2,q3,q4,q5,q6,q7,q8,q9,qdup question;
  class r200,rreplay allow;
  class r403mute,r403all,r403feat,r403actor,r403policy deny;
  class r401,r404 auth;
  class r409 warn;
  class r503 tech;
```

### 5.3 管理员改规则决策树

```mermaid
flowchart TD
  start(["入口：管理员操作功能规则"]) --> q1{"① 有服务端 API key 且带 im_admin 管理员权限吗？"}
  q1 -->|否| r401["结果：401/403 未授权"]
  q1 -->|是| q2{"② app_id 来自服务端身份吗？"}
  q2 -->|否| rdeny["结果：拒绝，不能跨 App 操作"]
  q2 -->|是| q3{"③ 要修改规则吗？<br/>否 = 只看当前规则"}
  q3 -->|否| rget["结果：200 返回当前版本 + 规则表"]
  q3 -->|是| q4{"④ 请求内容合法吗？"}
  q4 -->|否| r400["结果：400 请求不合法<br/>未知功能/身份/规则重复/超限"]
  q4 -->|是| q5{"⑤ 带的是当前版本号吗？"}
  q5 -->|否| r409["结果：409 版本冲突<br/>重新读取后再改"]
  q5 -->|是| q6{"⑥ 同一批操作：写新版本、切到当前版本、<br/>写操作记录，能全部成功吗？"}
  q6 -->|否| r503["结果：503 写入失败，全部撤销"]
  q6 -->|是| r200["结果：200 修改成功<br/>提交后新请求按新版本判断"]

  classDef entry fill:#ede7f6,stroke:#5e35b1,color:#311b92;
  classDef question fill:#e3f2fd,stroke:#1565c0,color:#0d47a1;
  classDef allow fill:#e8f5e9,stroke:#2e7d32,color:#14532d;
  classDef deny fill:#ffebee,stroke:#c62828,color:#b71c1c;
  classDef warn fill:#fff8e1,stroke:#f9a825,color:#795548;
  classDef tech fill:#eceff1,stroke:#546e7a,color:#263238;
  classDef auth fill:#f3e5f5,stroke:#7b1fa2,color:#4a148c;
  class start entry;
  class q1,q2,q3,q4,q5,q6 question;
  class rget,r200 allow;
  class rdeny deny;
  class r401 auth;
  class r400,r409 warn;
  class r503 tech;
```

### 5.4 系统判定内部决策树

```mermaid
flowchart TD
  start(["入口：收到一次功能使用请求"]) --> q1{"① 输入信息完整有效吗？"}
  q1 -->|否| r503["结果：503 系统暂时无法判断<br/>失败时默认不执行"]
  q1 -->|是| q2{"② 功能在支持列表里吗？"}
  q2 -->|否| rdenyfeat["结果：拒绝（未知功能）<br/>返回当前版本"]
  q2 -->|是| q3{"③ 身份类型在“谁能用”名单里吗？"}
  q3 -->|否| rdenyactor["结果：拒绝（硬门槛，规则不能绕过）<br/>返回当前版本"]
  q3 -->|是| q4{"④ 找到匹配的规则了吗？"}
  q4 -->|否| q5{"⑤ 默认设置允许吗？"}
  q5 -->|否| rdenydef["结果：拒绝（按默认设置）<br/>返回当前版本"]
  q5 -->|是| rallowdef["结果：允许（按默认设置）<br/>返回当前版本"]
  q4 -->|是| q6{"⑥ 同一精确度有多条规则吗？"}
  q6 -->|是| rdenytie["结果：拒绝优先（防御性）<br/>返回当前版本"]
  q6 -->|否| q7{"⑦ 这条规则写的是允许吗？"}
  q7 -->|否| rdenyrule["结果：拒绝（按规则）<br/>返回当前版本"]
  q7 -->|是| rallowrule["结果：允许（按规则）<br/>返回当前版本"]

  classDef entry fill:#ede7f6,stroke:#5e35b1,color:#311b92;
  classDef question fill:#e3f2fd,stroke:#1565c0,color:#0d47a1;
  classDef allow fill:#e8f5e9,stroke:#2e7d32,color:#14532d;
  classDef deny fill:#ffebee,stroke:#c62828,color:#b71c1c;
  classDef tech fill:#eceff1,stroke:#546e7a,color:#263238;
  class start entry;
  class q1,q2,q3,q4,q5,q6,q7 question;
  class rallowdef,rallowrule allow;
  class rdenyfeat,rdenyactor,rdenydef,rdenytie,rdenyrule deny;
  class r503 tech;
```

### 5.5 数据流

```mermaid
flowchart LR
  admin["管理员改规则"] --> ver["历史版本表新增一版<br/>只增不改"]
  admin --> head["当前用第几版切到新版本"]
  admin --> audit["操作记录表记一条<br/>只增不改"]
  ver -.-> store["同一批操作写入"]
  head -.-> store
  audit -.-> store
  send["用户发消息"] --> read["读当前用第几版"]
  read --> snapshot["读对应版本的规则表 JSON"]
  snapshot --> hash["校验规则表有没有被改坏<br/>（校验值）"]
  hash --> decide["判断允许 / 拒绝"]
  note["conversations 表<br/>只存会话/成员/禁言<br/>不存功能规则"]

  classDef entry fill:#ede7f6,stroke:#5e35b1,color:#311b92;
  classDef allow fill:#e8f5e9,stroke:#2e7d32,color:#14532d;
  classDef tech fill:#eceff1,stroke:#546e7a,color:#263238;
  class admin,send entry;
  class decide allow;
  class ver,head,audit,read,snapshot,hash,store,note tech;
```

## 6. 人话 ↔ 代码名词对照

| 人话 | 代码 / 字段名 | 说明 |
|---|---|---|
| 功能规则 | `CapabilityPolicy` | 这套“谁能用某个功能”的规则 |
| 规则表 JSON | `CapabilityPolicySnapshot`、数据库 `snapshot` 列 | 某一版的完整规则内容 |
| 默认规则表 | `NewDefaultPolicySnapshot`、`Baseline` | 管理员没改过时的初始规则（版本 0） |
| 默认设置 | `default_effect` | 没命中细化规则时用 `ALLOW` 或 `DENY` |
| 谁能用 | `allowed_actor_types` | 身份类型名单，硬门槛 |
| 细化规则 | `rules` | 会话身份 + 会话类型 → 允许/拒绝 |
| 功能名 | `im.message.send` / `im.conversation.create` / `im.voice.call` | 三个注册功能 |
| 版本号 | `version` | 每次修改加 1，旧版本保留 |
| 当前用第几版 | `im_capability_policy_heads.current_version` | 指向当前生效版本 |
| 校验值 | `snapshot_hash` | 对规则表 JSON 算出的 SHA-256，用来发现内容有没有被改坏 |
| 操作记录 | `audit_events` | 只记录管理员改规则，不记录每次发送 |
| 同一批操作要么全成功要么全撤销 | 事务 / transaction | 写版本、切当前版本、写操作记录在同一批里完成 |
| 防重复编号 | `Idempotency-Key` | 防止同一次发送重复写消息 |

## 7. 给开发看的实现细节

这一节是前面看懂之后再看的实现说明。

- **规则存哪**：按 App 存数据库。两份表：`im_capability_policy_versions` 保存每一版规则表 JSON 和校验值；`im_capability_policy_heads` 保存每个 App 当前用第几版。管理员改规则的操作记录写入 `audit_events`。`conversations` 不存规则。
- **管理员改规则**：先确认有 `im_admin` 权限，再检查请求内容合法，然后带 `expected_version` 在数据库同一批操作里写新版本、切当前版本、写操作记录。任何一步失败全部撤销；版本号对不上返回 409。
- **发消息/建会话判断**：读当前版本和对应规则表 JSON，重新算校验值对比；规则表最多 64 KiB，每个功能最多 20 条细化规则。读不到或校验值不一致返回 503；规则拒绝返回 403。
- **代码位置**：3.1 先写纯内存的 `go/internal/modules/im/domain/capability_policy.go`，不碰数据库和服务层；测试在 `capability_policy_test.go` 和 `capability_policy_snapshot_test.go`（后者需要 `-tags capability_policy_snapshot`）。
