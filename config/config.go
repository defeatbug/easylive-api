// Package config 负责从环境变量读取配置。
// 约定：所有配置项都来自 .env（由 docker compose 的 env_file 注入），代码里只给默认值，不硬编码密钥。
package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppName     string
	AppPort     string
	AppBasePath string
	AppEnv      string
	LogLevel    string

	// 媒体面
	MediaUDPPort int
	AdvertiseIP  string
	StunURLs     []string
	TurnURLs     []string
	// ExternalTurn* 是可选的**静态凭证**外部 TURN 服务。
	//
	// 用途（重要）：本机若是 NAT 型 VPS——公网只放行了 22/80/443、媒体端口无法开放——
	// 那么"直连候选"对公网访客永远不可达。此时让 SFU 自己以 TURN 客户端身份申请中继候选，
	// 媒体就变成「客户端 ↔ 公网 TURN ↔ SFU」，**不需要本机开放任何入向端口**。
	// 固定凭证只给 SFU 使用。浏览器通过 TURN_URLS 和 TURN_SECRET 获取临时凭证。
	ExternalTurnURLs       []string
	ExternalTurnUsername   string
	ExternalTurnCredential string
	TurnSecret             string
	// TurnCredTTL 是下发给客户端的 TURN 临时凭证有效期。
	// 短一点更安全（泄漏窗口小），但要大于一次会议的典型时长，否则中途失效会掉中继。
	TurnCredTTL     time.Duration
	ICETCPPort      int
	IncludeLoopback bool

	// 数据
	PostgresDSN string
	// MigrationsDir 是迁移文件目录（服务启动时按文件名顺序执行，幂等）
	MigrationsDir string
	// AutoMigrate 决定启动时是否自动执行迁移。
	// 默认开启：全新部署若没人手动跑迁移，业务接口会以"表不存在"告终，
	// 而媒体功能完全正常——这种组合极易被误判成"接口写错了"。
	AutoMigrate bool
	// RecordEnabled 打开会议录制：把每条视频轨的 RTP **原样落盘**（IVF/VP8，零转码）。
	//
	// **默认开启**（RECORD_ENABLED 默认 true）：录制是本项目的核心功能之一，默认关掉
	// 会表现为"主持人看得到录制按钮、一按就失败"——功能看起来是坏的。
	// 要关闭请显式设 RECORD_ENABLED=false（启动日志会明确报出"录制=关"）。
	RecordEnabled bool
	// RecordDir 录制文件输出目录
	RecordDir string

	// SessionSecret 是登录会话 Cookie 的签名密钥。
	// 未单独配置时回落到 JWT_SECRET（同一条密钥管令牌与会话，少一个配置项），
	// 两者都缺且启用了鉴权时启动会被 config.Validate 拦下。
	SessionSecret string
	// SessionTTL 是登录会话有效期。
	SessionTTL time.Duration
	// AdminUsername/AdminPassword 用于**引导**第一个主持人账号（仅当该用户不存在时创建）。
	// 它是"第一次怎么进门"的答案：没有它，启用鉴权后没有任何账号能登录。
	AdminUsername string
	AdminPassword string
	// RecordRawDump 额外落一份原始 RTP 转储（.rtp），供离线分析录制缺陷用。
	// 默认关闭：磁盘占用翻倍。
	RecordRawDump bool
	// MetricsInterval 指标采样周期（0 表示不采样）
	MetricsInterval time.Duration
	// MetricsRetention 指标保留时长（<=0 表示不清理）
	MetricsRetention time.Duration

	// 信令保护
	WSMaxConnections    int
	HTTPRateLimitPerIP  int
	WSHeartbeat         time.Duration
	WSSessionTTL        time.Duration
	RoomMaxParticipants int
	// ResumeGrace 是连接断开后保留参与者身份与轨道的宽限期（0 = 立即离会）。
	// 取值依据见 ADR：小于 10s 会让弱网抖动直接变成"离会重入"，大于 60s 会长期占住人数上限。
	ResumeGrace time.Duration

	// Fiber 服务端参数。长连接（WebSocket）场景下读写超时保持 0（不限制），
	// 活性检测交给 WebSocket 层的 ping/pong deadline。
	FiberConcurrency  int
	FiberReadTimeout  time.Duration
	FiberWriteTimeout time.Duration

	// 前端来源（CORS）
	WebOrigins []string

	// 调试端点开关（/debug/stats：各参与者的连接状态与 RTP 计数）
	EnableDebugEndpoint bool

	// 鉴权（准入与权限模型）
	//
	// AuthMode 三态：off（默认，不校验）/ optional（带令牌则校验）/ required（必须带）。
	// 之所以默认 off：开题与答辩演示常在局域网、无 HTTPS 环境下进行，必须能一键跑通；
	// 部署到公网时把 AUTH_MODE 改成 required 即可，代码不用动。
	AuthMode    string
	JWTSecret   string
	TokenTTL    time.Duration
	TokenAPIKey string
}

func Load() *Config {
	c := &Config{
		AppName:                getStr("APP_NAME", "easylive-api"),
		AppPort:                getStr("APP_PORT", "8080"),
		AppBasePath:            strings.TrimRight(getStr("APP_BASE_PATH", ""), "/"),
		AppEnv:                 getStr("APP_ENV", "development"),
		LogLevel:               getStr("LOG_LEVEL", "debug"),
		MediaUDPPort:           getInt("MEDIA_UDP_PORT", 7881),
		AdvertiseIP:            getStr("SFU_ADVERTISE_IP", ""),
		StunURLs:               getList("STUN_URLS", "stun:stun.l.google.com:19302"),
		TurnURLs:               getList("TURN_URLS", ""),
		TurnSecret:             getStr("TURN_SECRET", ""),
		ExternalTurnURLs:       getList("EXTERNAL_TURN_URLS", ""),
		ExternalTurnUsername:   getStr("EXTERNAL_TURN_USERNAME", ""),
		ExternalTurnCredential: getStr("EXTERNAL_TURN_CREDENTIAL", ""),
		TurnCredTTL:            getDuration("TURN_CRED_TTL", time.Hour),
		ICETCPPort:             getInt("ICE_TCP_PORT", 7882),
		IncludeLoopback:        getBool("ICE_INCLUDE_LOOPBACK", true),
		PostgresDSN:            buildDSN(),
		MigrationsDir:          getStr("MIGRATIONS_DIR", "migrations"),
		// 诊断端点（/debug/stats）：默认关闭——它会调用 GetStats()，属于"耗时的观测"，
		// 不该在生产常态开启；需要排查媒体问题时临时打开。
		// 之前这里漏了赋值，导致端点写了却永远打不开（排查时白折腾了一轮）。
		EnableDebugEndpoint: getBool("ENABLE_DEBUG_ENDPOINT", false),
		AutoMigrate:         getBool("AUTO_MIGRATE", true),
		RecordEnabled:       getBool("RECORD_ENABLED", true),
		SessionSecret:       sessionSecret(getStr("SESSION_SECRET", ""), getStr("JWT_SECRET", "")),
		SessionTTL:          getDuration("SESSION_TTL", 12*time.Hour),
		AdminUsername:       getStr("ADMIN_USERNAME", ""),
		AdminPassword:       getStr("ADMIN_PASSWORD", ""),
		RecordDir:           getStr("RECORD_DIR", "recordings"),
		RecordRawDump:       getBool("RECORD_RAW_DUMP", false),
		MetricsInterval:     getDuration("METRICS_INTERVAL", 5*time.Second),
		MetricsRetention:    getDuration("METRICS_RETENTION", 72*time.Hour),
		WSMaxConnections:    getInt("WS_MAX_CONNECTIONS", 200),
		HTTPRateLimitPerIP:  getInt("HTTP_RATE_LIMIT_PER_IP", 50),
		WSHeartbeat:         getDuration("WS_HEARTBEAT_INTERVAL", 30*time.Second),
		WSSessionTTL:        getDuration("WS_SESSION_TTL", 24*time.Hour),
		RoomMaxParticipants: getInt("ROOM_MAX_PARTICIPANTS", 16),
		ResumeGrace:         getDuration("RESUME_GRACE", 30*time.Second),
		FiberConcurrency:    getInt("FIBER_CONCURRENCY", 256*1024),
		FiberReadTimeout:    getDuration("FIBER_READ_TIMEOUT", 0),
		FiberWriteTimeout:   getDuration("FIBER_WRITE_TIMEOUT", 0),
		WebOrigins:          getList("WEB_ORIGIN", "http://localhost:5173"),
		AuthMode:            getStr("AUTH_MODE", "off"),
		JWTSecret:           getStr("JWT_SECRET", ""),
		TokenTTL:            getDuration("TOKEN_TTL", 12*time.Hour),
		TokenAPIKey:         getStr("TOKEN_API_KEY", ""),
	}
	c.WebOrigins = append(c.WebOrigins, getList("WEB_EXTRA_ORIGINS", "")...)
	return c
}

// ComposeHostHint 检查一个很常见、也很难自查的配置错误：
// 在**宿主机**上跑服务，但 POSTGRES_HOST 填的是 docker compose 的服务名
// （postgresql / postgres / db）。这个域名只在 compose 网络里能解析，
// 宿主机上必然连不上——而失败表现只是"数据层被跳过"，看起来就像根本没接数据库。
//
// 返回非空字符串表示命中了这种情况，调用方把它打给用户。
func (c *Config) ComposeHostHint() string {
	host := strings.ToLower(strings.TrimSpace(os.Getenv("POSTGRES_HOST")))
	switch host {
	case "postgres", "postgresql", "db", "database":
	default:
		return ""
	}
	// 容器内（有 /.dockerenv 或 /.containerenv）这是正确写法，不需要提示
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return ""
	}
	if _, err := os.Stat("/.containerenv"); err == nil {
		return ""
	}
	return fmt.Sprintf(
		"POSTGRES_HOST=%s 只在 docker compose 网络内可解析，看起来你是在宿主机上直接跑。"+
			"宿主机请改用 POSTGRES_HOST=127.0.0.1（或直接设 DATABASE_URL）。",
		host)
}

// LogSummary 打印关键配置（不打印任何密钥），便于容器里一眼确认环境是否正确。
func (c *Config) LogSummary() {
	log.Printf("config: env=%s port=%s basePath=%q", c.AppEnv, c.AppPort, c.AppBasePath)
	log.Printf("config: media udp=%d iceTcp=%d advertiseIP=%q stun=%v turn=%d 个（临时凭证 %s）",
		c.MediaUDPPort, c.ICETCPPort, c.AdvertiseIP, c.StunURLs, len(c.TurnURLs), c.TurnCredTTL)
	if len(c.ExternalTurnURLs) > 0 {
		log.Printf("config: 外部 TURN 已配置 %d 个地址（静态凭证仅供 SFU 申请中继候选）", len(c.ExternalTurnURLs))
	}
	if len(c.TurnURLs) > 0 && c.TurnSecret == "" {
		log.Printf("config: 警告 配置了 TURN_URLS 但没有 TURN_SECRET，将不下发 TURN（无凭证的中继只会拖慢建连）")
	}
	// 只打印"是否配置"，绝不打印密钥本身
	if c.AuthMode != "off" && c.JWTSecret == "" {
		log.Printf("config: 警告 AUTH_MODE=%s 但未配置 JWT_SECRET，鉴权将降级为不校验", c.AuthMode)
	}
	log.Printf("config: auth mode=%s secret=%v tokenTTL=%s", c.AuthMode, c.JWTSecret != "", c.TokenTTL)
	if c.RecordEnabled {
		log.Printf("config: 会议录制已开启，输出目录 %s（每轨一个 IVF 文件，零转码）", c.RecordDir)
	}
	log.Printf("config: db autoMigrate=%v migrationsDir=%s metricsInterval=%s retention=%s",
		c.AutoMigrate, c.MigrationsDir, c.MetricsInterval, c.MetricsRetention)
	log.Printf("config: ws maxConn=%d roomMax=%d heartbeat=%s resumeGrace=%s origins=%v",
		c.WSMaxConnections, c.RoomMaxParticipants, c.WSHeartbeat, c.ResumeGrace, c.WebOrigins)
}

func getStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		log.Printf("config: %s=%q 不是整数，使用默认值 %d", key, os.Getenv(key), def)
	}
	return def
}

// Validate 对安全相关配置做**失败即拒绝启动**的校验，返回错误时调用方必须终止启动。
//
// 为什么必须 fail-closed：以前 AUTH_MODE=required 但漏配 JWT_SECRET 时，服务只打一条警告、
// 然后**降级为不校验**；而「未启用校验」在 grants() 里被当成全权限（含 roomAdmin）——
// 结果是**所有人都成了主持人**。安全配置写错必须启动失败：前者一眼可见，后者线上静默敞开。
//
// 另一条：非开发环境**不允许「默认不校验」**。AUTH_MODE 没显式设置时按 required 处理，
// 于是「忘了配」会走失败路径，而不是「忘了配」变成「完全开放」。
func (c *Config) Validate() error {
	dev := c.AppEnv == "development"
	if !dev && strings.TrimSpace(os.Getenv("AUTH_MODE")) == "" {
		c.AuthMode = "required"
		log.Printf("config: 非开发环境未设置 AUTH_MODE，按 required 处理（安全默认）")
	}
	switch c.AuthMode {
	case "required", "optional":
		if len(strings.TrimSpace(c.JWTSecret)) < 16 {
			return fmt.Errorf("AUTH_MODE=%s 必须配置 JWT_SECRET（至少 16 字符）；拒绝以不校验状态启动（那会让所有人获得全权限）", c.AuthMode)
		}
	case "off":
		if !dev {
			log.Printf("config: 警告 非开发环境（%s）显式关闭了鉴权（AUTH_MODE=off）：信令不做任何身份校验，请确认这是刻意的", c.AppEnv)
		}
		// 开发环境下以前这里什么都不打，于是"为什么看不到登录页"要靠翻代码才能想明白。
		// 明确说清后果：/auth/login 会返回 501，前端据此按**访客**直接入会。
		log.Printf("config: 登录功能已关闭（AUTH_MODE=off）：/auth/login 返回 501，前端会以访客身份直接入会（不会出现登录页）。要启用请设 AUTH_MODE=required 并提供 JWT_SECRET（≥16 字符）")
	default:
		return fmt.Errorf("未知的 AUTH_MODE=%q（可选 off / optional / required）", c.AuthMode)
	}
	// SESSION_SECRET **显式配置**但过短时同样拒绝启动。
	//
	// 为什么单独校验它：SESSION_SECRET 允许留空（留空表示回落到 JWT_SECRET，见 sessionSecret），
	// 所以能校验的只有"配了、但配得太弱"这一种情况。会话 Cookie 是**签名**的，
	// 一个 1 字符的密钥等于没有签名——攻击者可以直接伪造任意用户（包括 admin）的会话，
	// 绕过登录。阈值与 JWT_SECRET 保持一致（16 字符），避免两套标准。
	if v := strings.TrimSpace(os.Getenv("SESSION_SECRET")); v != "" && len(v) < 16 {
		return fmt.Errorf("SESSION_SECRET 显式配置时至少 16 字符（当前 %d）；拒绝以弱会话密钥启动（可被用来伪造任意账号的登录会话）", len(v))
	}
	// 自助注册**跟随鉴权开关**：鉴权开着就可用，没有任何额外开关。
	// 曾经用 SIGNUP_ENABLED 单独控制，结果它同时决定了"能不能注册"和"界面上要不要显示注册入口"——
	// 一个安全开关兼职做 UI 开关，只会让"我明明做了注册页，界面却没有按钮"这种问题反复出现。
	if c.AuthMode != "off" {
		log.Printf("config: 自助注册已开放（跟随 AUTH_MODE=%s）：注册出来的账号一律是 member，不是 host", c.AuthMode)
	}
	// ---- 会影响**界面上出现什么**的开关，集中在这里报一遍 ----
	//
	// 为什么要有这一段：反复出现过"我做的界面元素不见了"，而原因是某个环境变量没设。
	// 用户不会去读 /auth/capabilities 的响应，但一定会看启动日志——把结论写在这里，
	// 这类问题就能被一眼回答，而不是靠翻代码猜。
	if c.RecordEnabled {
		log.Printf("界面能力: 会议录制=开（主持人可见「录制」菜单；关闭设 RECORD_ENABLED=false）")
	} else {
		log.Printf("界面能力: 会议录制=**关**（显式关闭了 RECORD_ENABLED）：主持人看得到按钮但点不动")
	}
	if c.MetricsInterval > 0 {
		log.Printf("界面能力: 报表数据=开（每 %s 采样一次；#/metrics 页面的历史曲线依赖它）", c.MetricsInterval)
	} else {
		log.Printf("界面能力: 报表数据=**关**（METRICS_INTERVAL=0）：#/metrics 页面能打开但历史曲线是空的")
	}
	if c.AutoMigrate {
		log.Printf("界面能力: 自动迁移=开（users 等表会自动创建，登录/注册依赖它）")
	} else {
		log.Printf("界面能力: 自动迁移=**关**：若数据库里还没有 users 表，登录与注册都会失败")
	}
	return nil
}

// sessionSecret 选取会话签名密钥：优先 SESSION_SECRET，其次 JWT_SECRET。
//
// 为什么允许回落：令牌和会话都只需要"一条足够强的对称密钥"，
// 分开配只是更清晰，不分开也不该因为少配一个变量就起不来。
func sessionSecret(session, jwt string) string {
	if v := strings.TrimSpace(session); v != "" {
		return v
	}
	return strings.TrimSpace(jwt)
}

func getBool(key string, def bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func getDuration(key string, def time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		log.Printf("config: %s=%q 不是合法 duration（如 30s），使用默认值 %s", key, os.Getenv(key), def)
	}
	return def
}

// getList 支持逗号分隔；空字符串返回空切片。
func getList(key, def string) []string {
	raw := getStr(key, def)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildDSN() string {
	// DATABASE_URL 优先。这一条以前**只写在提示信息里、代码却没读**：
	// buildDSN 永远按 POSTGRES_* 拼 DSN，于是"设了 DATABASE_URL 却连到别处"，
	// 表现为"迁移报成功、库里却没有表"——实测踩到，很难从日志看出问题。
	if dsn := getStr("DATABASE_URL", ""); dsn != "" {
		return dsn
	}
	host := getStr("POSTGRES_HOST", "localhost")
	port := getStr("POSTGRES_PORT", "5432")
	user := getStr("POSTGRES_USER", "postgres")
	pass := getStr("POSTGRES_PASSWORD", "postgres")
	name := getStr("POSTGRES_DB_NAME", "sfu_dev")
	return "postgres://" + user + ":" + pass + "@" + host + ":" + port + "/" + name + "?sslmode=disable"
}
